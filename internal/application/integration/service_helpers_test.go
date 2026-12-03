// Package integration — Service 纯逻辑与 helper 单元测试。
//
// 覆盖：Provider 枚举校验、config 序列化/解析、nullIfEmpty、
// connector 注册表、ListProviders 元数据一致性、凭证加解密降级（nil cipher）、
// genID 基本性质。
//
// 仅触及在调用 DB / 网络之前返回的代码路径，故可传 nil pool。
package integration

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// stubConnector 是可记录调用的 IntegrationConnector 测试替身。
type stubConnector struct {
	provider string
}

func (s *stubConnector) Provider() string                            { return s.provider }
func (s *stubConnector) ValidateCredentials(map[string]string) error { return nil }
func (s *stubConnector) TestConnection(map[string]string) error      { return nil }
func (s *stubConnector) SyncWorkItems(context.Context, map[string]string, map[string]string) (SyncResult, error) {
	return SyncResult{}, nil
}

// TestProviderIsValid 校验 provider 白名单。
func TestProviderIsValid(t *testing.T) {
	t.Parallel()

	valid := []Provider{ProviderGitHub, ProviderGitLab, ProviderSlack, ProviderSentry, ProviderJira}
	for _, p := range valid {
		if !p.IsValid() {
			t.Errorf("Provider(%q).IsValid() = false, want true", p)
		}
	}
	invalid := []Provider{"", "github ", "GITHUB", "notion", "google"}
	for _, p := range invalid {
		if p.IsValid() {
			t.Errorf("Provider(%q).IsValid() = true, want false", p)
		}
	}
}

// TestMarshalConfig 验证配置序列化行为（空 map → 空串，非空 → JSON）。
func TestMarshalConfig(t *testing.T) {
	t.Parallel()

	if got := marshalConfig(nil); got != "" {
		t.Errorf("marshalConfig(nil) = %q, want empty", got)
	}
	if got := marshalConfig(map[string]string{}); got != "" {
		t.Errorf("marshalConfig(empty) = %q, want empty", got)
	}

	in := map[string]string{"repo": "owner/repo", "channel": "#general"}
	got := marshalConfig(in)
	var back map[string]string
	if err := json.Unmarshal([]byte(got), &back); err != nil {
		t.Fatalf("marshalConfig output is not valid JSON: %v (%q)", err, got)
	}
	if back["repo"] != "owner/repo" || back["channel"] != "#general" {
		t.Errorf("marshalConfig round-trip mismatch: %+v", back)
	}
}

// TestParseConfig 验证配置解析行为（空串 → 空 map；非法 JSON 不 panic）。
func TestParseConfig(t *testing.T) {
	t.Parallel()

	if got := parseConfig(""); got == nil || len(got) != 0 {
		t.Errorf("parseConfig(\"\") = %#v, want empty non-nil map", got)
	}
	got := parseConfig(`{"repo":"o/r","n":"1"}`)
	if got["repo"] != "o/r" || got["n"] != "1" {
		t.Errorf("parseConfig valid JSON mismatch: %+v", got)
	}
	// 非法 JSON 应回退为空 map，而不是 panic。
	if bad := parseConfig("not-json"); bad == nil || len(bad) != 0 {
		t.Errorf("parseConfig(invalid) = %#v, want empty non-nil map", bad)
	}
}

// TestNullIfEmpty 验证空串归一化为 NULL。
func TestNullIfEmpty(t *testing.T) {
	t.Parallel()

	if v := nullIfEmpty(""); v != nil {
		t.Errorf("nullIfEmpty(\"\") = %#v, want nil", v)
	}
	if v := nullIfEmpty("   \t "); v != nil {
		t.Errorf("nullIfEmpty(whitespace) = %#v, want nil", v)
	}
	if v := nullIfEmpty("x"); v != "x" {
		t.Errorf("nullIfEmpty(\"x\") = %#v, want \"x\"", v)
	}
}

// TestServiceConnectorRegistry 验证注册、查找、去空格、覆盖与 nil 安全。
func TestServiceConnectorRegistry(t *testing.T) {
	t.Parallel()

	s := NewService(nil, nil)
	for _, p := range []string{"github", "gitlab", "slack", "sentry", "jira"} {
		if s.Connector(p) == nil {
			t.Errorf("connector %q not registered", p)
		}
	}
	if s.Connector("notion") != nil {
		t.Error("unknown provider should return nil")
	}
	// 前后空白应被裁剪。
	if s.Connector("  github  ") == nil {
		t.Error("Connector should trim whitespace")
	}

	// 后注册同名 provider 覆盖先注册的。
	fake := &stubConnector{provider: "github"}
	s.RegisterConnector(fake)
	if s.Connector("github") != fake {
		t.Error("RegisterConnector should override existing provider")
	}
	// nil 不应 panic。
	s.RegisterConnector(nil)
	if s.Connector("github") != fake {
		t.Error("RegisterConnector(nil) should be a no-op")
	}
}

// TestListProviders 验证 provider 元数据完整且与注册表一致。
func TestListProviders(t *testing.T) {
	t.Parallel()

	s := NewService(nil, nil)
	providers := s.ListProviders()
	if len(providers) == 0 {
		t.Fatal("ListProviders returned empty slice")
	}

	seen := map[string]bool{}
	for _, p := range providers {
		if seen[p.Provider] {
			t.Errorf("duplicate provider metadata: %q", p.Provider)
		}
		seen[p.Provider] = true
		if !Provider(p.Provider).IsValid() {
			t.Errorf("provider metadata for unknown provider %q", p.Provider)
		}
		if s.Connector(p.Provider) == nil {
			t.Errorf("metadata %q has no registered connector", p.Provider)
		}
		if strings.TrimSpace(p.Name) == "" {
			t.Errorf("provider %q has empty display name", p.Provider)
		}
		if len(p.Fields) == 0 {
			t.Errorf("provider %q exposes no credential fields", p.Provider)
		}
		keys := map[string]bool{}
		for _, f := range p.Fields {
			if f.Key == "" {
				t.Errorf("provider %q has field with empty key", p.Provider)
			}
			if keys[f.Key] {
				t.Errorf("provider %q has duplicate field key %q", p.Provider, f.Key)
			}
			keys[f.Key] = true
		}
	}

	// 能力标记抽查：GitHub 支持同步，Slack 支持通知。
	byProvider := map[string]ProviderMeta{}
	for _, p := range providers {
		byProvider[p.Provider] = p
	}
	if !byProvider[string(ProviderGitHub)].SupportsSync {
		t.Error("GitHub should support sync")
	}
	if !byProvider[string(ProviderSlack)].SupportsNotify {
		t.Error("Slack should support notify")
	}
}

// TestEncryptDecryptCredentials_NilCipher 验证未配置密钥时的明文降级路径。
func TestEncryptDecryptCredentials_NilCipher(t *testing.T) {
	t.Parallel()

	s := NewService(nil, nil)
	in := map[string]string{"token": "plain-token"}

	enc, err := s.encryptCredentials(1, in)
	if err != nil {
		t.Fatalf("encryptCredentials: %v", err)
	}
	// 降级路径以明文 JSON 存储。
	var raw map[string]string
	if err := json.Unmarshal([]byte(enc), &raw); err != nil {
		t.Fatalf("nil-cipher output should be plain JSON: %v", err)
	}
	got, err := s.decryptCredentials(1, enc)
	if err != nil {
		t.Fatalf("decryptCredentials: %v", err)
	}
	if got["token"] != "plain-token" {
		t.Errorf("round-trip token = %q, want %q", got["token"], "plain-token")
	}
}

// TestEncryptDecryptCredentials_WithCipher 验证真实加密下的往返与工作空间隔离。
func TestEncryptDecryptCredentials_WithCipher(t *testing.T) {
	t.Parallel()

	cipher, err := NewCredentialCipherFromKey(testKey32(0x99))
	if err != nil {
		t.Fatalf("NewCredentialCipherFromKey: %v", err)
	}
	s := NewService(nil, cipher)

	enc, err := s.encryptCredentials(7, map[string]string{"token": "s3cr3t"})
	if err != nil {
		t.Fatalf("encryptCredentials: %v", err)
	}
	if strings.Contains(enc, "s3cr3t") {
		t.Error("ciphertext should not contain the plaintext secret")
	}
	got, err := s.decryptCredentials(7, enc)
	if err != nil {
		t.Fatalf("decryptCredentials: %v", err)
	}
	if got["token"] != "s3cr3t" {
		t.Errorf("round-trip token = %q, want %q", got["token"], "s3cr3t")
	}
	// 不同 workspace 派生密钥不同，无法互解。
	if _, err := s.decryptCredentials(8, enc); err == nil {
		t.Error("cross-workspace decrypt should fail")
	}
}

// TestDecryptCredentials_EdgeCases 验证空串与非法 JSON 的处理。
func TestDecryptCredentials_EdgeCases(t *testing.T) {
	t.Parallel()

	s := NewService(nil, nil)

	got, err := s.decryptCredentials(1, "")
	if err != nil {
		t.Errorf("decryptCredentials(\"\") error: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Errorf("decryptCredentials(\"\") = %#v, want empty non-nil map", got)
	}

	if _, err := s.decryptCredentials(1, "not-json"); err == nil {
		t.Error("decryptCredentials with invalid JSON should fail")
	}
}

// TestGenID 验证应用层 ID 的基本性质：正数、唯一、高位为毫秒时间戳。
func TestGenID(t *testing.T) {
	t.Parallel()

	before := time.Now().UnixMilli()
	seen := make(map[int64]bool, 1000)
	for i := 0; i < 1000; i++ {
		id := genID()
		if id <= 0 {
			t.Fatalf("genID() = %d, want positive", id)
		}
		if seen[id] {
			t.Fatalf("genID() produced duplicate %d", id)
		}
		seen[id] = true
	}
	after := time.Now().UnixMilli()

	// 高 42 位为毫秒时间戳。
	id := genID()
	ts := id >> 22
	if ts < before-5000 || ts > after+5000 {
		t.Errorf("genID timestamp bits = %d, want within [%d,%d]", ts, before, after)
	}
}
