package pairing_test

import (
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/pairing"
)

func TestIssueAndConsumeCode(t *testing.T) {
	m := pairing.NewManager()

	code, expires, err := m.IssueCode()
	if err != nil {
		t.Fatalf("生成配对码失败: %v", err)
	}
	if code == "" {
		t.Fatal("配对码不能为空")
	}
	if !expires.After(time.Now()) {
		t.Error("过期时间应在将来")
	}

	// 首次使用成功
	if !m.ConsumeCode(code) {
		t.Error("首次使用应通过")
	}
	// 一次性：再次使用必须失败
	if m.ConsumeCode(code) {
		t.Error("配对码应一次性，重复使用必须失败")
	}
	// 无效码
	if m.ConsumeCode("不存在的码") {
		t.Error("无效码不应通过")
	}
}

func TestTokenHashing(t *testing.T) {
	token, hash, err := pairing.NewToken()
	if err != nil {
		t.Fatalf("生成令牌失败: %v", err)
	}
	if len(token) < 32 {
		t.Errorf("令牌太短: %d", len(token))
	}
	if hash == token {
		t.Error("哈希不能等于原文")
	}
	if pairing.HashToken(token) != hash {
		t.Error("同一令牌的哈希应当稳定")
	}
	// 不同令牌不能撞哈希
	token2, hash2, _ := pairing.NewToken()
	if token2 == token || hash2 == hash {
		t.Error("两次生成的令牌与哈希应不同")
	}
}

func TestQRCodes(t *testing.T) {
	d, err := pairing.QRDataURL("http://192.168.31.207:8080/#/pair?code=abc")
	if err != nil {
		t.Fatalf("生成二维码失败: %v", err)
	}
	if len(d) < 100 {
		t.Error("二维码 data URL 太短，可能生成失败")
	}
	if want := "data:image/png;base64,"; len(d) <= len(want) || d[:len(want)] != want {
		t.Errorf("data URL 前缀不对: %.30s", d)
	}
}
