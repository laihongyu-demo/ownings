// Package photos 负责物品照片的纯 Go 处理与本地文件存取。
//
// 上传原图不落盘：解码后按 EXIF 自动转正，压缩为 JPEG 主图并生成缩略图，
// 存到数据目录下的 uploads/items/<itemID>/。数据库只保存相对数据目录的路径。
package photos

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp" // 注册 WebP 解码器，供 image.Decode 使用
)

const (
	// MaxUploadBytes 是单张照片上传上限（默认 20MB）。
	MaxUploadBytes = 20 << 20
	// MaxEdge 是压缩主图的最长边（像素）。
	MaxEdge = 1920
	// ThumbMaxEdge 是缩略图的最长边（像素）。
	ThumbMaxEdge = 320
	// JPEGQuality 是压缩主图的 JPEG 质量。
	JPEGQuality = 85
	// ThumbJPEGQuality 是缩略图的 JPEG 质量。
	ThumbJPEGQuality = 75
	// MaxPixels 防止超大尺寸图片解码消耗过多内存（50MP）。
	MaxPixels = 50_000_000
)

// ErrInvalidImage 表示上传内容不是可处理的图片（格式不支持、损坏、尺寸非法等）。
var ErrInvalidImage = errors.New("无效的图片")

// Processed 是一次图片处理的结果：压缩主图与缩略图（均为 JPEG 字节）。
type Processed struct {
	Primary   []byte
	Thumbnail []byte
}

// ProcessImage 校验并处理上传的图片字节。
//
// 支持 imaging 可解码的常见格式（JPEG/PNG/GIF/BMP/TIFF，另通过 x/image/webp 支持 WebP），
// 不信任扩展名；透明像素合成到白底后统一输出 JPEG，不放大、不保留原始文件。
func ProcessImage(data []byte) (*Processed, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: 文件为空", ErrInvalidImage)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: 无法识别的图片格式或文件已损坏", ErrInvalidImage)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, fmt.Errorf("%w: 图片尺寸非法或超过 %d 像素上限", ErrInvalidImage, MaxPixels)
	}
	img, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("%w: 无法解码图片: %v", ErrInvalidImage, err)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || int64(w)*int64(h) > MaxPixels {
		return nil, fmt.Errorf("%w: 图片尺寸非法或超过 %d 像素上限", ErrInvalidImage, MaxPixels)
	}
	img = flattenOnWhite(img)

	primaryImg := img
	if w > MaxEdge || h > MaxEdge {
		primaryImg = imaging.Fit(img, MaxEdge, MaxEdge, imaging.Lanczos)
	}
	thumbImg := img
	if w > ThumbMaxEdge || h > ThumbMaxEdge {
		thumbImg = imaging.Fit(img, ThumbMaxEdge, ThumbMaxEdge, imaging.Lanczos)
	}
	primary, err := encodeJPEG(primaryImg, JPEGQuality)
	if err != nil {
		return nil, err
	}
	thumb, err := encodeJPEG(thumbImg, ThumbJPEGQuality)
	if err != nil {
		return nil, err
	}
	return &Processed{Primary: primary, Thumbnail: thumb}, nil
}

func flattenOnWhite(img image.Image) image.Image {
	b := img.Bounds()
	bg := imaging.New(b.Dx(), b.Dy(), color.White)
	return imaging.Overlay(bg, img, image.Pt(0, 0), 1.0)
}

func encodeJPEG(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	if err := imaging.Encode(&buf, img, imaging.JPEG, imaging.JPEGQuality(quality)); err != nil {
		return nil, fmt.Errorf("编码 JPEG 失败: %w", err)
	}
	return buf.Bytes(), nil
}

// Manager 管理数据目录下的照片文件。
type Manager struct {
	dataDir string
}

// NewManager 构造照片文件管理器；dataDir 是应用数据目录（绝对或相对均可）。
func NewManager(dataDir string) *Manager { return &Manager{dataDir: dataDir} }

// ThumbnailPath 由主图相对路径派生缩略图相对路径（同目录、.thumb.jpg 后缀）。
func ThumbnailPath(primaryRel string) string {
	ext := path.Ext(primaryRel)
	return strings.TrimSuffix(primaryRel, ext) + ".thumb.jpg"
}

// SaveItemPhoto 处理并保存一张照片，返回相对数据目录的主图路径（形如 uploads/items/<id>/<随机>.jpg）。
//
// 先完成解码与压缩再落盘；两张文件都写入成功才返回路径。失败时清理已写入的部分。
func (m *Manager) SaveItemPhoto(itemID int64, data []byte) (string, error) {
	if m == nil || strings.TrimSpace(m.dataDir) == "" {
		return "", errors.New("数据目录未配置")
	}
	if itemID <= 0 {
		return "", errors.New("物品 ID 非法")
	}
	processed, err := ProcessImage(data)
	if err != nil {
		return "", err
	}
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	dirRel := path.Join("uploads", "items", strconv.FormatInt(itemID, 10))
	primaryRel := path.Join(dirRel, token+".jpg")
	thumbRel := ThumbnailPath(primaryRel)
	primaryFull, err := m.FilePath(primaryRel)
	if err != nil {
		return "", err
	}
	thumbFull, err := m.FilePath(thumbRel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(primaryFull), 0o755); err != nil {
		return "", fmt.Errorf("创建照片目录失败: %w", err)
	}
	if err := os.WriteFile(primaryFull, processed.Primary, 0o644); err != nil {
		return "", fmt.Errorf("写入照片失败: %w", err)
	}
	if err := os.WriteFile(thumbFull, processed.Thumbnail, 0o644); err != nil {
		_ = os.Remove(primaryFull)
		return "", fmt.Errorf("写入缩略图失败: %w", err)
	}
	return primaryRel, nil
}

// FilePath 把数据库里的相对路径解析为数据目录内的绝对/完整路径；拒绝越界与 uploads 之外的路径。
func (m *Manager) FilePath(relPath string) (string, error) {
	if m == nil || strings.TrimSpace(m.dataDir) == "" {
		return "", errors.New("数据目录未配置")
	}
	raw := strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/")
	if raw == "" || strings.ContainsRune(raw, '\x00') {
		return "", errors.New("照片路径非法")
	}
	norm := path.Clean(raw)
	if norm == "." || norm == ".." || strings.HasPrefix(norm, "../") || strings.HasPrefix(norm, "/") ||
		!strings.HasPrefix(norm, "uploads/") {
		return "", errors.New("照片路径非法")
	}
	full := filepath.Join(m.dataDir, filepath.FromSlash(norm))
	rel, err := filepath.Rel(m.dataDir, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", errors.New("照片路径越界")
	}
	return full, nil
}

// ThumbnailFilePath 返回主图对应缩略图的完整路径。
func (m *Manager) ThumbnailFilePath(relPath string) (string, error) {
	return m.FilePath(ThumbnailPath(strings.TrimSpace(relPath)))
}

// RemovePhoto 删除主图与缩略图（文件不存在视为成功）；并尝试移除已空的物品照片目录。
func (m *Manager) RemovePhoto(relPath string) error {
	primaryFull, err := m.FilePath(relPath)
	if err != nil {
		return err
	}
	thumbFull, err := m.ThumbnailFilePath(relPath)
	if err != nil {
		return err
	}
	var firstErr error
	for _, p := range []string{primaryFull, thumbFull} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil {
			firstErr = fmt.Errorf("删除照片文件失败: %w", err)
		}
	}
	if firstErr == nil {
		_ = os.Remove(filepath.Dir(primaryFull)) // 仅在目录为空时成功，失败忽略
	}
	return firstErr
}

func randomToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("生成照片文件名失败: %w", err)
	}
	return hex.EncodeToString(b), nil
}
