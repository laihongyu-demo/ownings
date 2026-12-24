package photos_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/laihongyu-demo/ownings/server/internal/photos"
)

func solidImage(w, h int, c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	return img
}

func jpegBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("测试图片 JPEG 编码失败: %v", err)
	}
	return buf.Bytes()
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("测试图片 PNG 编码失败: %v", err)
	}
	return buf.Bytes()
}

func decodeConfig(t *testing.T, data []byte) (image.Config, string) {
	t.Helper()
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("解码输出图片配置失败: %v", err)
	}
	return cfg, format
}

func TestProcessImage_LargeLandscapeDownscales(t *testing.T) {
	src := jpegBytes(t, solidImage(3000, 2000, color.RGBA{40, 120, 200, 255}))
	out, err := photos.ProcessImage(src)
	if err != nil {
		t.Fatalf("处理大图失败: %v", err)
	}
	pc, pf := decodeConfig(t, out.Primary)
	if pf != "jpeg" || pc.Width != 1920 || pc.Height != 1280 {
		t.Errorf("主图 = %s %dx%d，期望 jpeg 1920x1280", pf, pc.Width, pc.Height)
	}
	tc, tf := decodeConfig(t, out.Thumbnail)
	if tf != "jpeg" || tc.Width != 320 || tc.Height < 212 || tc.Height > 214 {
		t.Errorf("缩略图 = %s %dx%d，期望 jpeg 宽 320、高约 213", tf, tc.Width, tc.Height)
	}
	if len(out.Primary) >= len(src) {
		t.Errorf("主图应被压缩：原图 %d 字节，输出 %d 字节", len(src), len(out.Primary))
	}
	if len(out.Thumbnail) >= len(out.Primary) {
		t.Errorf("缩略图应小于主图：主图 %d，缩略图 %d", len(out.Primary), len(out.Thumbnail))
	}
}

func TestProcessImage_PortraitCappedToMaxEdge(t *testing.T) {
	src := jpegBytes(t, solidImage(1200, 3000, color.RGBA{200, 50, 80, 255}))
	out, err := photos.ProcessImage(src)
	if err != nil {
		t.Fatalf("处理竖图失败: %v", err)
	}
	pc, _ := decodeConfig(t, out.Primary)
	if pc.Height != 1920 || pc.Width != 768 {
		t.Errorf("竖主图 = %dx%d，期望 768x1920", pc.Width, pc.Height)
	}
	tc, _ := decodeConfig(t, out.Thumbnail)
	if tc.Height != 320 || tc.Width < 127 || tc.Width > 129 {
		t.Errorf("竖缩略图 = %dx%d，期望高 320、宽约 128", tc.Width, tc.Height)
	}
}

func TestProcessImage_SmallDoesNotUpscale(t *testing.T) {
	src := pngBytes(t, solidImage(100, 80, color.RGBA{10, 200, 30, 255}))
	out, err := photos.ProcessImage(src)
	if err != nil {
		t.Fatalf("处理小图失败: %v", err)
	}
	pc, pf := decodeConfig(t, out.Primary)
	tc, tf := decodeConfig(t, out.Thumbnail)
	if pf != "jpeg" || tf != "jpeg" {
		t.Errorf("输出应为 JPEG，实际主图 %s 缩略图 %s", pf, tf)
	}
	if pc.Width != 100 || pc.Height != 80 || tc.Width != 100 || tc.Height != 80 {
		t.Errorf("小图不应放大：主图 %dx%d 缩略图 %dx%d", pc.Width, pc.Height, tc.Width, tc.Height)
	}
}

// exifOrientation6 是仅含 Orientation=6（顺时针 90°）的最小 EXIF APP1 段。
var exifOrientation6 = []byte{
	0xFF, 0xE1, 0x00, 0x22,
	'E', 'x', 'i', 'f', 0x00, 0x00,
	0x49, 0x49, 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00,
	0x01, 0x00,
	0x12, 0x01, 0x03, 0x00, 0x01, 0x00, 0x00, 0x00, 0x06, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00,
}

func TestProcessImage_AutoOrientationFromEXIF(t *testing.T) {
	// 原图 60x30：左半红、右半蓝。Orientation=6 表示需顺时针旋转 90°，
	// 输出应变为 30x60 竖图：上半红、下半蓝。
	img := image.NewRGBA(image.Rect(0, 0, 60, 30))
	draw.Draw(img, image.Rect(0, 0, 30, 30), image.NewUniform(color.RGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(30, 0, 60, 30), image.NewUniform(color.RGBA{0, 0, 255, 255}), image.Point{}, draw.Src)
	raw := jpegBytes(t, img)
	withExif := append(append([]byte{}, raw[:2]...), exifOrientation6...)
	withExif = append(withExif, raw[2:]...)

	out, err := photos.ProcessImage(withExif)
	if err != nil {
		t.Fatalf("处理带 EXIF 方向的图片失败: %v", err)
	}
	cfg, format := decodeConfig(t, out.Primary)
	if format != "jpeg" || cfg.Width != 30 || cfg.Height != 60 {
		t.Fatalf("方向纠正后尺寸 = %s %dx%d，期望 jpeg 30x60", format, cfg.Width, cfg.Height)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(out.Primary))
	if err != nil {
		t.Fatalf("解码主图失败: %v", err)
	}
	topR, topG, topB, _ := decoded.At(15, 5).RGBA()
	bottomR, bottomG, bottomB, _ := decoded.At(15, 55).RGBA()
	if !(topR > topB && topR > topG) {
		t.Errorf("旋转后上半应为红色，实际 RGB=(%d,%d,%d)", topR>>8, topG>>8, topB>>8)
	}
	if !(bottomB > bottomR && bottomB > bottomG) {
		t.Errorf("旋转后下半应为蓝色，实际 RGB=(%d,%d,%d)", bottomR>>8, bottomG>>8, bottomB>>8)
	}
}

func TestProcessImage_TransparentFlattenedToWhite(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 40, 30)) // 全透明 PNG
	src := pngBytes(t, img)
	out, err := photos.ProcessImage(src)
	if err != nil {
		t.Fatalf("处理透明 PNG 失败: %v", err)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(out.Primary))
	if err != nil {
		t.Fatalf("解码 JPEG 输出失败: %v", err)
	}
	r, g, b, _ := decoded.At(20, 15).RGBA()
	if r>>8 < 240 || g>>8 < 240 || b>>8 < 240 {
		t.Errorf("透明像素应合成到白色，实际 RGB=(%d,%d,%d)", r>>8, g>>8, b>>8)
	}
}

func TestProcessImage_WebPSupport(t *testing.T) {
	// 最小 1x1 透明 WebP（VP8L）验证 x/image/webp 已注册可解码。
	webp1x1, err := base64.StdEncoding.DecodeString("UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA=")
	if err != nil {
		t.Fatalf("解码测试用 WebP 字节失败: %v", err)
	}
	out, err := photos.ProcessImage(webp1x1)
	if err != nil {
		t.Fatalf("WebP 应可解码并处理: %v", err)
	}
	cfg, format := decodeConfig(t, out.Primary)
	if format != "jpeg" || cfg.Width != 1 || cfg.Height != 1 {
		t.Errorf("WebP 输出 = %s %dx%d，期望 jpeg 1x1", format, cfg.Width, cfg.Height)
	}
}

func TestProcessImage_Invalid(t *testing.T) {
	for name, data := range map[string][]byte{
		"空数据":    nil,
		"随机文本":   []byte("this is not an image"),
		"截断 PNG": {0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0x00},
	} {
		if _, err := photos.ProcessImage(data); !errors.Is(err, photos.ErrInvalidImage) {
			t.Errorf("%s: 期望 ErrInvalidImage，实际 %v", name, err)
		}
	}
}

func TestManager_SaveResolveRemove(t *testing.T) {
	dir := t.TempDir()
	m := photos.NewManager(dir)
	src := jpegBytes(t, solidImage(120, 90, color.RGBA{90, 150, 220, 255}))
	rel, err := m.SaveItemPhoto(42, src)
	if err != nil {
		t.Fatalf("保存照片失败: %v", err)
	}
	if !strings.HasPrefix(rel, "uploads/items/42/") || !strings.HasSuffix(rel, ".jpg") ||
		strings.HasSuffix(rel, ".thumb.jpg") || filepath.IsAbs(rel) {
		t.Errorf("保存后的相对路径不符: %q", rel)
	}
	primaryFull, err := m.FilePath(rel)
	if err != nil {
		t.Fatalf("解析主图路径失败: %v", err)
	}
	thumbFull, err := m.ThumbnailFilePath(rel)
	if err != nil {
		t.Fatalf("解析缩略图路径失败: %v", err)
	}
	if thumbFull != strings.TrimSuffix(primaryFull, ".jpg")+".thumb.jpg" {
		t.Errorf("缩略图路径派生不符: %q", thumbFull)
	}
	if !strings.HasPrefix(primaryFull, dir) {
		t.Errorf("照片应位于数据目录下: %q", primaryFull)
	}
	for _, p := range []string{primaryFull, thumbFull} {
		st, err := os.Stat(p)
		if err != nil || st.Size() == 0 {
			t.Errorf("应存在非空文件 %q: st=%v err=%v", p, st, err)
		}
	}
	if err := m.RemovePhoto(rel); err != nil {
		t.Fatalf("删除照片文件失败: %v", err)
	}
	for _, p := range []string{primaryFull, thumbFull} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("删除后文件不应存在 %q: %v", p, err)
		}
	}
	if err := m.RemovePhoto(rel); err != nil {
		t.Errorf("重复清理不存在的文件应视为成功: %v", err)
	}
}

func TestManager_RejectsBadInputAndTraversal(t *testing.T) {
	dir := t.TempDir()
	m := photos.NewManager(dir)
	if _, err := m.SaveItemPhoto(1, []byte("not an image")); !errors.Is(err, photos.ErrInvalidImage) {
		t.Errorf("无效图片应返回 ErrInvalidImage，实际 %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "uploads")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("无效图片不应创建 uploads 目录/文件: %v", err)
	}
	if _, err := m.SaveItemPhoto(0, jpegBytes(t, solidImage(10, 10, color.White))); err == nil {
		t.Error("非法物品 ID 应报错")
	}
	unset := photos.NewManager("")
	if _, err := unset.SaveItemPhoto(1, jpegBytes(t, solidImage(10, 10, color.White))); err == nil {
		t.Error("未配置数据目录应报错")
	}

	for _, bad := range []string{
		"", "../ownings.db", "uploads/../ownings.db", "uploads/../../ownings.db",
		"/etc/passwd", "uploads\\..\\..\\ownings.db", "other/file.jpg", "uploads/items/../..",
	} {
		if _, err := m.FilePath(bad); err == nil {
			t.Errorf("非法路径 %q 应被拒绝", bad)
		}
	}
	p := photos.ThumbnailPath("uploads/items/1/abc.jpg")
	if p != "uploads/items/1/abc.thumb.jpg" {
		t.Errorf("ThumbnailPath = %q，期望 uploads/items/1/abc.thumb.jpg", p)
	}
}
