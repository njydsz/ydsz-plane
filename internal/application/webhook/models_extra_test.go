// Package webhook — 签名与模型补充单元测试。
//
// 在既有 dispatcher_test.go 基础上补充：错误密钥 / 错误时间戳 / 篡改 body、
// 十六进制签名比较、事件目录格式、secret 生成器格式。
package webhook

import (
	"encoding/hex"
	"regexp"
	"strings"
	"testing"
)

func TestVerifySignature_RejectsWrongInputs(t *testing.T) {
	t.Parallel()

	secret := "whsec_secret"
	ts := int64(1722988800)
	body := []byte(`{"event":"issue.created","id":42}`)

	if VerifySignature("other-secret", ts, body, SignatureHeader(secret, ts, body)[7:]) {
		t.Error("wrong secret should not verify")
	}
	if VerifySignature(secret, ts+1, body, ComputeSignature(secret, ts, body)) {
		t.Error("wrong timestamp should not verify")
	}
	if VerifySignature(secret, ts, []byte(`{"id":43}`), ComputeSignature(secret, ts, body)) {
		t.Error("tampered body should not verify")
	}
}

func TestComputeSignature_ChangesWithInputs(t *testing.T) {
	t.Parallel()

	secret := "k"
	base := ComputeSignature(secret, 1, []byte("a"))
	if base == ComputeSignature(secret, 2, []byte("a")) {
		t.Error("signature should change with timestamp")
	}
	if base == ComputeSignature(secret, 1, []byte("b")) {
		t.Error("signature should change with body")
	}
	if base == ComputeSignature("k2", 1, []byte("a")) {
		t.Error("signature should change with secret")
	}
}

// TestVerifySignature_LowercaseHexOnly 验证签名必须为小写 hex（与 ComputeSignature 输出一致）。
func TestVerifySignature_LowercaseHexOnly(t *testing.T) {
	t.Parallel()

	secret := "whsec_secret"
	ts := int64(1722988800)
	body := []byte(`{}`)
	sig := ComputeSignature(secret, ts, body)

	if !VerifySignature(secret, ts, body, sig) {
		t.Fatal("canonical signature should verify")
	}
	upper := strings.ToUpper(sig)
	if VerifySignature(secret, ts, body, upper) {
		t.Error("uppercase hex signature should not verify (hex is case-sensitive here)")
	}
}

func TestAllEvents_FormatAndCoverage(t *testing.T) {
	t.Parallel()

	events := AllEvents()
	pattern := regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
	for _, e := range events {
		if !pattern.MatchString(e) {
			t.Errorf("event %q does not match '<aggregate>.<action>' format", e)
		}
	}
	// 至少覆盖四个聚合域。
	aggregates := map[string]bool{}
	for _, e := range events {
		aggregates[strings.SplitN(e, ".", 2)[0]] = true
	}
	for _, want := range []string{"issue", "project", "sprint", "user"} {
		if !aggregates[want] {
			t.Errorf("no events for aggregate %q", want)
		}
	}
}

func TestGenerateSecret(t *testing.T) {
	t.Parallel()

	seen := make(map[string]bool, 64)
	for i := 0; i < 64; i++ {
		s := generateSecret()
		if len(s) != 64 { // 32 字节 hex
			t.Fatalf("secret length = %d, want 64", len(s))
		}
		if _, err := hex.DecodeString(s); err != nil {
			t.Fatalf("secret not hex: %v", err)
		}
		if seen[s] {
			t.Fatalf("duplicate secret generated: %s", s)
		}
		seen[s] = true
	}
}
