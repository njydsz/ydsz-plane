// Package integration — 连接器共享 HTTP 工具与请求形状单元测试。
//
// 用 httptest.Server 验证：
//   - doJSON 的请求方法 / 头 / body / 响应解析 / 错误归一化；
//   - GitHub / Slack / GitLab / Sentry / Jira 连接器的端点、鉴权头与查询参数。
//
// GitHub 与 Slack 的 API 基址在代码中硬编码，测试通过替换包级 httpClient
// 的 Transport 将请求重写到本地 httptest.Server（不改动生产代码）。
package integration

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// rewriteTransport 将请求的目标 scheme/host 重写到 test server，其余保持不变。
type rewriteTransport struct {
	scheme string
	host   string
}

func (t rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	u := *req.URL
	u.Scheme = t.scheme
	u.Host = t.host
	clone.URL = &u
	clone.Host = t.host
	return http.DefaultTransport.RoundTrip(clone)
}

// withHTTPRewrite 临时把包级 httpClient 指向目标 test server，测试结束后还原。
//
// 使用该 helper 的测试不可并行（会修改包级变量）。
func withHTTPRewrite(t *testing.T, target string) {
	t.Helper()
	u, err := url.Parse(target)
	if err != nil {
		t.Fatalf("parse target %q: %v", target, err)
	}
	old := httpClient
	httpClient = &http.Client{
		Timeout:   15 * time.Second,
		Transport: rewriteTransport{scheme: u.Scheme, host: u.Host},
	}
	t.Cleanup(func() { httpClient = old })
}

// --- doJSON ---

// TestDoJSON_RequestShape 验证 GET/POST 请求构造与响应解析。
func TestDoJSON_RequestShape(t *testing.T) {
	var gotMethod, gotPath, gotAccept, gotContentType, gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAccept = r.Header.Get("Accept")
		gotContentType = r.Header.Get("Content-Type")
		gotAuth = r.Header.Get("X-Api-Key")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"n":3}`)
	}))
	defer srv.Close()

	var out struct {
		OK bool `json:"ok"`
		N  int  `json:"n"`
	}
	err := doJSON(context.Background(), http.MethodPost, srv.URL+"/hook",
		map[string]string{"X-Api-Key": "key-1"},
		map[string]any{"channel": "general", "text": "hi"},
		&out)
	if err != nil {
		t.Fatalf("doJSON: %v", err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotPath != "/hook" {
		t.Errorf("path = %q, want /hook", gotPath)
	}
	if gotAccept != "application/json" {
		t.Errorf("Accept = %q, want application/json", gotAccept)
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", gotContentType)
	}
	if gotAuth != "key-1" {
		t.Errorf("X-Api-Key = %q, want key-1", gotAuth)
	}
	if !strings.Contains(gotBody, `"channel":"general"`) || !strings.Contains(gotBody, `"text":"hi"`) {
		t.Errorf("request body = %q, want channel/text fields", gotBody)
	}
	if !out.OK || out.N != 3 {
		t.Errorf("response not parsed: %+v", out)
	}
}

// TestDoJSON_NoBodyOmitsContentType 验证无 body 时不设置 Content-Type。
func TestDoJSON_NoBodyOmitsContentType(t *testing.T) {
	var gotContentType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotContentType = r.Header.Get("Content-Type")
		_, _ = io.WriteString(w, `{}`)
	}))
	defer srv.Close()

	if err := doJSON(context.Background(), http.MethodGet, srv.URL, nil, nil, nil); err != nil {
		t.Fatalf("doJSON: %v", err)
	}
	if gotContentType != "" {
		t.Errorf("Content-Type = %q, want empty for bodyless request", gotContentType)
	}
}

// TestDoJSON_ErrorStatus 验证非 2xx 归一化为 *apiError。
func TestDoJSON_ErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"message":"Bad credentials"}`)
	}))
	defer srv.Close()

	err := doJSON(context.Background(), http.MethodGet, srv.URL, nil, nil, nil)
	if err == nil {
		t.Fatal("expected error for non-2xx status")
	}
	apiErr, ok := err.(*apiError)
	if !ok {
		t.Fatalf("error type = %T, want *apiError", err)
	}
	if apiErr.StatusCode != http.StatusUnauthorized {
		t.Errorf("StatusCode = %d, want 401", apiErr.StatusCode)
	}
	if !strings.Contains(apiErr.Message, "Bad credentials") {
		t.Errorf("Message = %q, want to contain response body", apiErr.Message)
	}
	if !strings.Contains(err.Error(), "HTTP 401") {
		t.Errorf("Error() = %q, want to include HTTP status", err.Error())
	}
}

// TestDoJSON_EmptyErrorBodyFallsBackToStatusText 验证空错误体回退到状态文本。
func TestDoJSON_EmptyErrorBodyFallsBackToStatusText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	err := doJSON(context.Background(), http.MethodGet, srv.URL, nil, nil, nil)
	apiErr, ok := err.(*apiError)
	if !ok {
		t.Fatalf("error type = %T, want *apiError", err)
	}
	if apiErr.Message != http.StatusText(http.StatusInternalServerError) {
		t.Errorf("Message = %q, want %q", apiErr.Message, http.StatusText(http.StatusInternalServerError))
	}
}

// TestNewAPIError_TruncatesLongBody 验证错误消息截断到 500 字节。
func TestNewAPIError_TruncatesLongBody(t *testing.T) {
	long := strings.Repeat("x", 600)
	e := newAPIError("github", 400, long)
	if len(e.Message) != 500 {
		t.Errorf("message length = %d, want 500", len(e.Message))
	}
	if e.Provider != "github" || e.StatusCode != 400 {
		t.Errorf("unexpected apiError fields: %+v", e)
	}
}

// TestDoJSON_InvalidResponseJSON 验证 200 但响应非 JSON 时返回错误。
func TestDoJSON_InvalidResponseJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `<html>not json</html>`)
	}))
	defer srv.Close()

	var out map[string]any
	err := doJSON(context.Background(), http.MethodGet, srv.URL, nil, nil, &out)
	if err == nil {
		t.Fatal("expected unmarshal error")
	}
	if !strings.Contains(err.Error(), "unmarshal") {
		t.Errorf("error = %v, want unmarshal failure", err)
	}
}

// --- GitHub ---

// TestGitHubTestConnection_RequestShape 验证 GET /user 与鉴权头。
func TestGitHubTestConnection_RequestShape(t *testing.T) {
	var gotMethod, gotPath, gotAuth, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotUA = r.Header.Get("User-Agent")
		_, _ = io.WriteString(w, `{"login":"octocat"}`)
	}))
	defer srv.Close()
	withHTTPRewrite(t, srv.URL)

	c := &GitHubConnector{}
	if err := c.TestConnection(map[string]string{"token": "ghp_test"}); err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
	if gotMethod != http.MethodGet || gotPath != "/user" {
		t.Errorf("request = %s %s, want GET /user", gotMethod, gotPath)
	}
	if gotAuth != "Bearer ghp_test" {
		t.Errorf("Authorization = %q, want Bearer ghp_test", gotAuth)
	}
	if gotUA != "ydsz-plane" {
		t.Errorf("User-Agent = %q, want ydsz-plane", gotUA)
	}
}

// TestGitHubTestConnection_APIError 验证 401 被包装为可读错误。
func TestGitHubTestConnection_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"message":"Bad credentials"}`)
	}))
	defer srv.Close()
	withHTTPRewrite(t, srv.URL)

	c := &GitHubConnector{}
	err := c.TestConnection(map[string]string{"token": "bad"})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "Bad credentials") {
		t.Errorf("error = %v, want to mention Bad credentials", err)
	}
}

// TestGitHubSyncWorkItems_RequestShapeAndCounts 验证 issues 端点、查询参数与计数。
func TestGitHubSyncWorkItems_RequestShapeAndCounts(t *testing.T) {
	var gotPath, gotState, gotPerPage string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotState = r.URL.Query().Get("state")
		gotPerPage = r.URL.Query().Get("per_page")
		_, _ = io.WriteString(w, `[
			{"number":7,"title":"Bug","body":"desc","state":"open","html_url":"https://x/7",
			 "user":{"login":"alice"},"labels":[{"name":"bug"}],"assignees":[{"login":"bob"}],
			 "created_at":"2024-01-02T03:04:05Z","updated_at":"2024-01-03T00:00:00Z"}
		]`)
	}))
	defer srv.Close()
	withHTTPRewrite(t, srv.URL)

	c := &GitHubConnector{}
	res, err := c.SyncWorkItems(context.Background(),
		map[string]string{"token": "ghp_test"},
		map[string]string{"repo": "owner/repo"})
	if err != nil {
		t.Fatalf("SyncWorkItems: %v", err)
	}
	if gotPath != "/repos/owner/repo/issues" {
		t.Errorf("path = %q, want /repos/owner/repo/issues", gotPath)
	}
	if gotState != "open" {
		t.Errorf("default state = %q, want open", gotState)
	}
	if gotPerPage != "100" {
		t.Errorf("per_page = %q, want 100", gotPerPage)
	}
	if res.Provider != "github" || res.ItemsFetched != 1 || res.ItemsImported != 1 {
		t.Errorf("unexpected result: %+v", res)
	}
	if !strings.Contains(res.Message, "owner/repo") || !strings.Contains(res.Message, "1") {
		t.Errorf("message = %q, want summary mentioning repo and count", res.Message)
	}
	if res.FetchedAt.IsZero() {
		t.Error("FetchedAt should be set")
	}
}

// --- Slack ---

// TestSlackTestConnection_RequestShape 验证 auth.test 端点与 bot token。
func TestSlackTestConnection_RequestShape(t *testing.T) {
	var gotMethod, gotPath, gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()
	withHTTPRewrite(t, srv.URL)

	c := &SlackConnector{}
	if err := c.TestConnection(map[string]string{"bot_token": "xoxb-test"}); err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/api/auth.test" {
		t.Errorf("request = %s %s, want POST /api/auth.test", gotMethod, gotPath)
	}
	if gotAuth != "Bearer xoxb-test" {
		t.Errorf("Authorization = %q, want Bearer xoxb-test", gotAuth)
	}
	if strings.TrimSpace(gotBody) != "{}" {
		t.Errorf("body = %q, want {}", gotBody)
	}
}

// TestSlackTestConnection_OKFalse 验证 Slack 业务错误。
func TestSlackTestConnection_OKFalse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"ok":false,"error":"invalid_auth"}`)
	}))
	defer srv.Close()
	withHTTPRewrite(t, srv.URL)

	c := &SlackConnector{}
	err := c.TestConnection(map[string]string{"bot_token": "xoxb-bad"})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "invalid_auth") {
		t.Errorf("error = %v, want to mention invalid_auth", err)
	}
}

// TestSlackNotify_RequestShape 验证 chat.postMessage 负载与鉴权。
func TestSlackNotify_RequestShape(t *testing.T) {
	var gotPath, gotAuth string
	var payload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&payload)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()
	withHTTPRewrite(t, srv.URL)

	c := &SlackConnector{}
	if err := c.Notify(map[string]string{"bot_token": "xoxb-test"},
		map[string]string{"channel": "#general"}, "hello"); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if gotPath != "/api/chat.postMessage" {
		t.Errorf("path = %q, want /api/chat.postMessage", gotPath)
	}
	if gotAuth != "Bearer xoxb-test" {
		t.Errorf("Authorization = %q, want Bearer xoxb-test", gotAuth)
	}
	if payload["channel"] != "#general" || payload["text"] != "hello" {
		t.Errorf("payload = %+v, want channel/text", payload)
	}
}

// --- GitLab / Sentry / Jira（base_url 可指向本地 server） ---

// TestGitLabTestConnection_RequestShape 验证 PRIVATE-TOKEN 头与 /api/v4/user。
func TestGitLabTestConnection_RequestShape(t *testing.T) {
	var gotPath, gotToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotToken = r.Header.Get("PRIVATE-TOKEN")
		_, _ = io.WriteString(w, `{"username":"gl-user"}`)
	}))
	defer srv.Close()

	c := &GitLabConnector{}
	err := c.TestConnection(map[string]string{"token": "glpat-x", "base_url": srv.URL})
	if err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
	if gotPath != "/api/v4/user" {
		t.Errorf("path = %q, want /api/v4/user", gotPath)
	}
	if gotToken != "glpat-x" {
		t.Errorf("PRIVATE-TOKEN = %q, want glpat-x", gotToken)
	}
}

// TestGitLabBaseURL 验证默认与自定义 base URL 拼接。
func TestGitLabBaseURL(t *testing.T) {
	t.Parallel()

	c := &GitLabConnector{}
	if got := c.baseURL(nil); got != "https://gitlab.com/api/v4" {
		t.Errorf("default baseURL = %q", got)
	}
	if got := c.baseURL(map[string]string{"base_url": "https://gl.example.com/"}); got != "https://gl.example.com/api/v4" {
		t.Errorf("custom baseURL = %q", got)
	}
}

// TestSentryTestConnectionAndListProjects 验证 /projects/ 端点、鉴权与项目解析。
func TestSentryTestConnectionAndListProjects(t *testing.T) {
	var gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_, _ = io.WriteString(w, `[{"slug":"web"},{"slug":"api"}]`)
	}))
	defer srv.Close()

	c := &SentryConnector{}
	creds := map[string]string{"token": "sntrys_x", "base_url": srv.URL}
	if err := c.TestConnection(creds); err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
	if gotPath != "/projects/" {
		t.Errorf("path = %q, want /projects/", gotPath)
	}
	if gotAuth != "Bearer sntrys_x" {
		t.Errorf("Authorization = %q, want Bearer sntrys_x", gotAuth)
	}

	projects, err := c.ListProjects(creds)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 2 || projects[0] != "web" || projects[1] != "api" {
		t.Errorf("projects = %v, want [web api]", projects)
	}
}

// TestSentryBaseURL 验证默认与自定义 base URL。
func TestSentryBaseURL(t *testing.T) {
	t.Parallel()

	c := &SentryConnector{}
	if got := c.baseURL(nil); got != "https://sentry.io/api/0" {
		t.Errorf("default baseURL = %q", got)
	}
	if got := c.baseURL(map[string]string{"base_url": "https://sentry.example.com/"}); got != "https://sentry.example.com" {
		t.Errorf("custom baseURL = %q", got)
	}
}

// TestJiraTestConnection_RequestShape 验证 /rest/api/3/myself 与 Bearer 头。
func TestJiraTestConnection_RequestShape(t *testing.T) {
	var gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_, _ = io.WriteString(w, `{"accountId":"acc-1"}`)
	}))
	defer srv.Close()

	c := &JiraConnector{}
	err := c.TestConnection(map[string]string{"token": "jira-t", "base_url": srv.URL + "/"})
	if err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
	if gotPath != "/rest/api/3/myself" {
		t.Errorf("path = %q, want /rest/api/3/myself", gotPath)
	}
	if gotAuth != "Bearer jira-t" {
		t.Errorf("Authorization = %q, want Bearer jira-t", gotAuth)
	}
}

// --- 纯 helper ---

// TestLabelNames 验证 label 名称提取与 nil 语义。
func TestLabelNames(t *testing.T) {
	t.Parallel()

	if got := labelNames(nil); got != nil {
		t.Errorf("labelNames(nil) = %v, want nil", got)
	}
	if got := labelNames([]githubLabel{}); got != nil {
		t.Errorf("labelNames(empty) = %v, want nil", got)
	}
	got := labelNames([]githubLabel{{Name: "bug"}, {Name: "p1"}})
	if len(got) != 2 || got[0] != "bug" || got[1] != "p1" {
		t.Errorf("labelNames = %v, want [bug p1]", got)
	}
}

// TestUserLogins 验证作者登录名提取与 nil 语义。
func TestUserLogins(t *testing.T) {
	t.Parallel()

	if got := userLogins(nil); got != nil {
		t.Errorf("userLogins(nil) = %v, want nil", got)
	}
	got := userLogins([]githubUser{{Login: "alice"}, {Login: "bob"}})
	if len(got) != 2 || got[0] != "alice" || got[1] != "bob" {
		t.Errorf("userLogins = %v, want [alice bob]", got)
	}
}

// TestParseRFC3339 验证时间解析与失败回退零值。
func TestParseRFC3339(t *testing.T) {
	t.Parallel()

	if got := parseRFC3339(""); !got.IsZero() {
		t.Errorf("parseRFC3339(\"\") = %v, want zero", got)
	}
	if got := parseRFC3339("not-a-time"); !got.IsZero() {
		t.Errorf("parseRFC3339(invalid) = %v, want zero", got)
	}
	got := parseRFC3339("2024-01-02T03:04:05Z")
	if got.IsZero() || got.Year() != 2024 || got.Month() != 1 || got.Day() != 2 {
		t.Errorf("parseRFC3339(valid) = %v, want 2024-01-02", got)
	}
}

// TestRequireFields_FirstMissing 验证返回第一个缺失字段且顺序稳定。
func TestRequireFields_FirstMissing(t *testing.T) {
	t.Parallel()

	err := requireFields("github", map[string]string{}, "token", "secret")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "token") {
		t.Errorf("error should report first missing field %q: %v", "token", err)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Errorf("error should stop at first missing field: %v", err)
	}
}
