// Package pairing 实现局域网访问的扫码配对（需求 7.17.2，安全层级 L1）。
//
// 设计：
//   - 配对码是**短时一次性**的，只存在于内存，进程重启即失效（符合"登录码"语义）。
//   - 设备令牌是长期凭据：数据库只存 SHA256 哈希，泄露库文件也拿不到令牌。
//   - 本机（127.0.0.1）访问永远放行，对应需求 7.17.1 的 L0「仅本机模式」。
package pairing

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

// CodeTTL 是配对码的有效期。扫码是个即时动作，5 分钟足够。
const CodeTTL = 5 * time.Minute

// Manager 管理配对码与令牌的生成校验。
type Manager struct {
	mu    sync.Mutex
	codes map[string]time.Time // code → 过期时间
	now   func() time.Time
}

// NewManager 构造 Manager。
func NewManager() *Manager {
	return &Manager{codes: make(map[string]time.Time), now: time.Now}
}

// IssueCode 生成一个一次性配对码。
func (m *Manager) IssueCode() (string, time.Time, error) {
	code, err := randomString(16)
	if err != nil {
		return "", time.Time{}, err
	}
	expires := m.now().Add(CodeTTL)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.gcLocked()
	m.codes[code] = expires
	return code, expires, nil
}

// ConsumeCode 校验并作废配对码。一次性：用过立即失效。
func (m *Manager) ConsumeCode(code string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gcLocked()

	expires, ok := m.codes[code]
	if !ok {
		return false
	}
	delete(m.codes, code)
	return m.now().Before(expires)
}

// gcLocked 清理过期码，避免内存里堆积。调用方需持锁。
func (m *Manager) gcLocked() {
	now := m.now()
	for c, exp := range m.codes {
		if now.After(exp) {
			delete(m.codes, c)
		}
	}
}

// NewToken 生成设备令牌及其哈希。令牌只在配对成功时返回给手机一次。
func NewToken() (token, hash string, err error) {
	token, err = randomString(32)
	if err != nil {
		return "", "", err
	}
	return token, HashToken(token), nil
}

// HashToken 计算令牌哈希（数据库只存这个）。
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// QRDataURL 把内容渲染成 PNG 二维码并转成 data URL，前端直接放进 <img>。
//
// 用 data URL 而不是图片接口：少一个需要鉴权的路由，
// 二维码本身也不含敏感信息（只是配对码 + 地址）。
func QRDataURL(content string) (string, error) {
	png, err := qrcode.Encode(content, qrcode.Medium, 320)
	if err != nil {
		return "", fmt.Errorf("生成二维码失败: %w", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}

func randomString(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("生成随机数失败: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
