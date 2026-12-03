// Package integration — 凭证加解密（AES-256-GCM）单元测试。
//
// 覆盖：加密/解密往返、空输入、密钥长度校验、密文篡改检测、
// 非法 base64、过短密文、工作空间隔离（不同 workspace 不可互解）、
// nonce 唯一性、密钥派生确定性。
//
// 全部为纯密码学逻辑，无网络 / 无 DB。
package integration

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func testKey32(b byte) []byte {
	k := make([]byte, 32)
	for i := range k {
		k[i] = b
	}
	return k
}

// TestCredentialCipherRoundTrip 验证同一 workspace 下加密后可还原，
// 且非空明文密文不等于明文。
func TestCredentialCipherRoundTrip(t *testing.T) {
	t.Parallel()

	c, err := NewCredentialCipherFromKey(testKey32(0x11))
	if err != nil {
		t.Fatalf("NewCredentialCipherFromKey: %v", err)
	}

	cases := []string{
		`{"token":"ghp_secret","repo":"owner/repo"}`,
		"中文凭据内容",
		strings.Repeat("a", 4096),
		"special!@#$%^&*()",
	}
	for _, plain := range cases {
		enc, err := c.Encrypt(42, plain)
		if err != nil {
			t.Fatalf("Encrypt(%q): %v", plain, err)
		}
		if enc == plain {
			t.Errorf("ciphertext equals plaintext for non-empty input")
		}
		got, err := c.Decrypt(42, enc)
		if err != nil {
			t.Fatalf("Decrypt: %v", err)
		}
		if got != plain {
			t.Errorf("round-trip mismatch: got %q want %q", got, plain)
		}
	}
}

// TestCredentialCipherEmptyInput 验证空串的加解密语义（向后兼容）。
func TestCredentialCipherEmptyInput(t *testing.T) {
	t.Parallel()

	c, _ := NewCredentialCipherFromKey(testKey32(0x22))

	enc, err := c.Encrypt(1, "")
	if err != nil {
		t.Fatalf("Encrypt empty: %v", err)
	}
	if enc != "" {
		t.Errorf("Encrypt(\"\") = %q, want empty", enc)
	}
	dec, err := c.Decrypt(1, "")
	if err != nil {
		t.Fatalf("Decrypt empty: %v", err)
	}
	if dec != "" {
		t.Errorf("Decrypt(\"\") = %q, want empty", dec)
	}
}

// TestCredentialCipherInvalidKeySize 验证主密钥必须恰好 32 字节。
func TestCredentialCipherInvalidKeySize(t *testing.T) {
	t.Parallel()

	for _, n := range []int{0, 16, 24, 31, 33, 64} {
		if _, err := NewCredentialCipherFromKey(make([]byte, n)); err == nil {
			t.Errorf("key size %d should be rejected", n)
		}
	}
}

// TestNewCredentialCipher_EnvValidation 验证从环境变量读取密钥的校验路径。
func TestNewCredentialCipher_EnvValidation(t *testing.T) {
	// 未设置。
	t.Setenv("YDSZ_INTEGRATION_SECRET_KEY", "")
	if _, err := NewCredentialCipher(); err == nil {
		t.Error("missing env key should fail")
	}

	// 长度错误。
	t.Setenv("YDSZ_INTEGRATION_SECRET_KEY", strings.Repeat("k", 31))
	if _, err := NewCredentialCipher(); err == nil {
		t.Error("31-byte key should fail")
	}

	// 恰好 32 字节。
	t.Setenv("YDSZ_INTEGRATION_SECRET_KEY", strings.Repeat("k", 32))
	if _, err := NewCredentialCipher(); err != nil {
		t.Errorf("32-byte key should pass: %v", err)
	}
}

// TestCredentialCipherTampered 验证密文被篡改时 GCM 认证失败。
func TestCredentialCipherTampered(t *testing.T) {
	t.Parallel()

	c, _ := NewCredentialCipherFromKey(testKey32(0x33))
	enc, err := c.Encrypt(7, "original-data")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	raw[len(raw)-1] ^= 0xFF
	tampered := base64.StdEncoding.EncodeToString(raw)
	if _, err := c.Decrypt(7, tampered); err == nil {
		t.Error("tampered ciphertext should fail authentication")
	}
}

// TestCredentialCipherInvalidBase64 验证非法 base64 输入返回错误而非 panic。
func TestCredentialCipherInvalidBase64(t *testing.T) {
	t.Parallel()

	c, _ := NewCredentialCipherFromKey(testKey32(0x44))
	if _, err := c.Decrypt(1, "not-valid-base64!!!"); err == nil {
		t.Error("invalid base64 should fail")
	}
}

// TestCredentialCipherShortCiphertext 验证密文短于 nonce 长度时被拒绝。
func TestCredentialCipherShortCiphertext(t *testing.T) {
	t.Parallel()

	c, _ := NewCredentialCipherFromKey(testKey32(0x55))
	short := base64.StdEncoding.EncodeToString([]byte("short")) // 5 bytes < 12-byte nonce
	_, err := c.Decrypt(1, short)
	if err == nil {
		t.Fatal("short ciphertext should fail")
	}
	if !strings.Contains(err.Error(), "too short") {
		t.Errorf("error should mention too short, got %q", err.Error())
	}
}

// TestCredentialCipherWorkspaceIsolation 验证不同 workspace 的派生密钥互不通用。
func TestCredentialCipherWorkspaceIsolation(t *testing.T) {
	t.Parallel()

	c, _ := NewCredentialCipherFromKey(testKey32(0x66))
	enc, err := c.Encrypt(1, "workspace-one-secret")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if _, err := c.Decrypt(2, enc); err == nil {
		t.Error("decrypting with a different workspace should fail")
	}
	// 同一 workspace 仍可正常解密。
	got, err := c.Decrypt(1, enc)
	if err != nil || got != "workspace-one-secret" {
		t.Errorf("same-workspace decrypt failed: got %q err %v", got, err)
	}
}

// TestCredentialCipherUniqueNonce 验证相同明文两次加密产生不同密文。
func TestCredentialCipherUniqueNonce(t *testing.T) {
	t.Parallel()

	c, _ := NewCredentialCipherFromKey(testKey32(0x77))
	a, _ := c.Encrypt(1, "same-plaintext")
	b, _ := c.Encrypt(1, "same-plaintext")
	if a == b {
		t.Error("same plaintext should produce different ciphertexts (nonce uniqueness)")
	}
}

// TestDeriveKey 验证密钥派生确定且随 workspace 变化。
func TestDeriveKey(t *testing.T) {
	t.Parallel()

	c := &aesGCMCredentialCipher{masterKey: testKey32(0x88)}

	k1a := c.deriveKey(9)
	k1b := c.deriveKey(9)
	k2 := c.deriveKey(10)

	if len(k1a) != 32 {
		t.Errorf("derived key length = %d, want 32", len(k1a))
	}
	if !bytes.Equal(k1a, k1b) {
		t.Error("deriveKey should be deterministic for the same workspace")
	}
	if bytes.Equal(k1a, k2) {
		t.Error("deriveKey should differ across workspaces")
	}
}
