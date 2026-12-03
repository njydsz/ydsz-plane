// Package webhook — Dispatcher / SSRF 纯逻辑单元测试。
//
// 覆盖：IP 黑名单判定、目标 URL 校验（离线用例）、字符串截断、min、
// 投递 ID 生成、重试退避序列（含钳制边界）、RetryTask 序列化、
// DeliveryPayload JSON 形状、secret 不下发前端、deliverOne 的 SSRF 前置拦截。
package webhook

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/njydsz/ydsz-plane/internal/infrastructure/mq"
)

// --- isBlockedIP ---

func TestIsBlockedIP(t *testing.T) {
	t.Parallel()

	cases := []struct {
		ip      string
		blocked bool
	}{
		{"127.0.0.1", true},             // loopback v4
		{"127.1.2.3", true},             // loopback 网段
		{"::1", true},                   // loopback v6
		{"10.0.0.1", true},              // private
		{"172.16.0.1", true},            // private
		{"172.31.255.255", true},        // private 上界
		{"192.168.1.1", true},           // private
		{"169.254.1.1", true},           // link-local unicast
		{"169.254.169.254", true},       // cloud metadata
		{"224.0.0.1", true},             // link-local multicast
		{"0.0.0.0", true},               // unspecified v4
		{"::", true},                    // unspecified v6
		{"8.8.8.8", false},              // public
		{"1.1.1.1", false},              // public
		{"2001:4860:4860::8888", false}, // public v6
	}
	for _, c := range cases {
		ip := net.ParseIP(c.ip)
		if ip == nil {
			t.Fatalf("test IP %q failed to parse", c.ip)
		}
		if got := isBlockedIP(ip); got != c.blocked {
			t.Errorf("isBlockedIP(%s) = %v, want %v", c.ip, got, c.blocked)
		}
	}
}

// --- ValidateTargetURL（离线用例） ---

func TestValidateTargetURL_Offline(t *testing.T) {
	t.Parallel()

	errCases := []struct {
		name string
		url  string
	}{
		{"empty", ""},
		{"malformed", "://bad-url"},
		{"missing host", "http://"},
		{"ftp scheme", "ftp://example.com/hook"},
		{"file scheme", "file:///etc/passwd"},
		{"gopher scheme", "gopher://example.com"},
		{"loopback v4", "http://127.0.0.1:8080/hook"},
		{"loopback v6", "http://[::1]/hook"},
		{"private v4", "http://10.1.2.3/hook"},
		{"cloud metadata", "https://169.254.169.254/latest/meta-data"},
		{"unspecified", "http://0.0.0.0/hook"},
	}
	for _, c := range errCases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if err := ValidateTargetURL(c.url); err == nil {
				t.Errorf("ValidateTargetURL(%q) should fail", c.url)
			}
		})
	}

	// 公网 IP 字面量无需 DNS，可离线验证放行路径。
	okCases := []string{
		"http://8.8.8.8/hook",
		"https://1.1.1.1/hook?x=1",
	}
	for _, u := range okCases {
		if err := ValidateTargetURL(u); err != nil {
			t.Errorf("ValidateTargetURL(%q) should pass, got %v", u, err)
		}
	}
}

// --- 小工具 ---

func TestTruncate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"short", 10, "short"},
		{"exactly10!", 10, "exactly10!"},
		{"abcdefghijk", 5, "abcde..."},
		{"", 3, ""},
	}
	for _, c := range cases {
		if got := truncate(c.in, c.n); got != c.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

func TestMin(t *testing.T) {
	t.Parallel()

	cases := []struct {
		a, b, want int
	}{
		{1, 2, 1},
		{2, 1, 1},
		{3, 3, 3},
		{-1, 0, -1},
	}
	for _, c := range cases {
		if got := min(c.a, c.b); got != c.want {
			t.Errorf("min(%d,%d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// --- 投递 ID ---

func TestGenerateDeliveryID(t *testing.T) {
	t.Parallel()

	seen := make(map[string]bool, 256)
	for i := 0; i < 256; i++ {
		id := generateDeliveryID()
		if len(id) != 32 {
			t.Fatalf("delivery id length = %d, want 32 (16 bytes hex)", len(id))
		}
		if _, err := hex.DecodeString(id); err != nil {
			t.Fatalf("delivery id not hex: %v", err)
		}
		if seen[id] {
			t.Fatalf("duplicate delivery id: %s", id)
		}
		seen[id] = true
	}
}

// --- 重试退避 ---

func TestRetryBackoffs_Config(t *testing.T) {
	t.Parallel()

	if len(RetryBackoffs) != MaxRetries {
		t.Errorf("len(RetryBackoffs) = %d, want MaxRetries=%d", len(RetryBackoffs), MaxRetries)
	}
	for i := 1; i < len(RetryBackoffs); i++ {
		if RetryBackoffs[i] <= RetryBackoffs[i-1] {
			t.Errorf("RetryBackoffs not strictly increasing: %v", RetryBackoffs)
		}
	}
}

func TestRetryDelay(t *testing.T) {
	t.Parallel()

	cases := map[int]time.Duration{
		0:   RetryBackoffs[0],                    // attempt<=0 按首次处理
		1:   RetryBackoffs[0],                    // 第 1 次
		2:   RetryBackoffs[1],                    // 第 2 次
		3:   RetryBackoffs[2],                    // 第 3 次
		4:   RetryBackoffs[len(RetryBackoffs)-1], // 超出级数 → 钳制到最后
		100: RetryBackoffs[len(RetryBackoffs)-1],
	}
	for attempt, want := range cases {
		if got := retryDelay(attempt); got != want {
			t.Errorf("retryDelay(%d) = %v, want %v", attempt, got, want)
		}
	}
}

// --- 序列化不变量 ---

func TestRetryTask_JSONRoundTrip(t *testing.T) {
	t.Parallel()

	task := RetryTask{
		WebhookID: 7,
		Envelope: mq.EventEnvelope{
			EventID:       100,
			EventType:     EventIssueCreated,
			WorkspaceID:   3,
			AggregateType: "issue",
			AggregateID:   100,
			Payload:       json.RawMessage(`{"id":100}`),
			OccurredAt:    time.Unix(1700000000, 0).UTC(),
		},
		Attempt: 2,
	}
	b, err := json.Marshal(task)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var back RetryTask
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if back.WebhookID != task.WebhookID || back.Attempt != task.Attempt ||
		back.Envelope.EventType != task.Envelope.EventType ||
		back.Envelope.AggregateID != task.Envelope.AggregateID ||
		!back.Envelope.OccurredAt.Equal(task.Envelope.OccurredAt) {
		t.Errorf("round-trip mismatch: %+v vs %+v", back, task)
	}
}

// TestWebhookSecretNotSerialized 是安全回归测试：签名密钥不得出现在 API JSON 中。
func TestWebhookSecretNotSerialized(t *testing.T) {
	t.Parallel()

	w := Webhook{
		ID:          1,
		WorkspaceID: 2,
		Name:        "ci-hook",
		TargetURL:   "https://8.8.8.8/hook",
		Secret:      "super-secret-signing-key",
		Events:      []string{EventIssueCreated},
		IsActive:    true,
	}
	b, err := json.Marshal(w)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(b), "super-secret-signing-key") {
		t.Fatal("serialized webhook leaked signing secret")
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, ok := m["secret"]; ok {
		t.Error("JSON must not contain a 'secret' field")
	}
	if _, ok := m["url"]; !ok {
		t.Error("JSON should expose target URL as 'url'")
	}
}

func TestDeliveryPayload_JSONShape(t *testing.T) {
	t.Parallel()

	p := DeliveryPayload{
		Event:      EventIssueCreated,
		Workspace:  "acme",
		Data:       json.RawMessage(`{"id":1}`),
		OccurredAt: time.Unix(1700000000, 0).UTC(),
	}
	b, _ := json.Marshal(p)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if m["event"] != EventIssueCreated || m["workspace"] != "acme" {
		t.Errorf("payload missing core fields: %s", b)
	}
	if _, ok := m["project"]; ok {
		t.Error("empty project should be omitted (omitempty)")
	}
	if _, ok := m["actor"]; ok {
		t.Error("nil actor should be omitted (omitempty)")
	}
	if _, ok := m["actor_name"]; ok {
		t.Error("empty actor_name should be omitted (omitempty)")
	}

	// 设置 project 后应出现。
	p.Project = "proj-x"
	b, _ = json.Marshal(p)
	m = map[string]any{}
	_ = json.Unmarshal(b, &m)
	if m["project"] != "proj-x" {
		t.Errorf("project should be serialized when set, got %s", b)
	}
}

// --- Consumer 空值保护 ---

func TestConsumer_NilDispatcher(t *testing.T) {
	t.Parallel()

	c := NewConsumer(nil, nil)
	if err := c.HandleEvent(context.Background(), mq.EventEnvelope{EventType: EventIssueCreated}); err != nil {
		t.Errorf("HandleEvent with nil dispatcher should be a no-op, got %v", err)
	}
	if err := c.HandleRetryTask(context.Background(), mq.Task{}); err != nil {
		t.Errorf("HandleRetryTask with nil dispatcher should be a no-op, got %v", err)
	}
}

// TestDeliverOne_SSRFGateBeforeServiceAccess 验证 SSRF 校验先于任何 svc/DB 调用。
//
// Dispatcher 以 nil Service 构造；若校验顺序被破坏，此处会 panic 而非返回错误。
func TestDeliverOne_SSRFGateBeforeServiceAccess(t *testing.T) {
	d := &Dispatcher{} // svc / client / log 均为 nil
	env := mq.EventEnvelope{
		EventID:     1,
		EventType:   EventIssueCreated,
		WorkspaceID: 1,
		OccurredAt:  time.Now(),
	}

	blocked := []string{
		"http://127.0.0.1:8080/hook",
		"http://10.0.0.9/hook",
		"https://169.254.169.254/latest/meta-data",
		"file:///etc/passwd",
		"ftp://example.com/hook",
	}
	for _, u := range blocked {
		w := &Webhook{ID: 1, WorkspaceID: 1, TargetURL: u}
		if err := d.deliverOne(context.Background(), w, env, 1); err == nil {
			t.Errorf("deliverOne should reject target URL %q before touching services", u)
		}
	}
}
