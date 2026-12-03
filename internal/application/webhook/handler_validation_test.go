// Package webhook — Handler 输入校验单元测试。
//
// 覆盖「在触达 Service / DB 之前失败」的路径：请求体绑定失败、必填字段缺失。
// HandlerDeps 使用零值（nil Service），仅用于验证 binding 层，不触发 panic。
package webhook

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/njydsz/ydsz-plane/pkg/errs"
)

func newWebhookRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewHandler(&HandlerDeps{}).Register(r.Group("/"))
	return r
}

func TestWebhookHandler_CreateInvalidBody(t *testing.T) {
	r := newWebhookRouter()

	cases := []struct {
		name string
		body string
	}{
		{"malformed json", "not-json"},
		{"empty object", `{}`},
		{"missing target_url", `{"name":"hook"}`},
		{"missing name", `{"target_url":"https://8.8.8.8/hook"}`},
		{"wrong field type", `{"name":123,"target_url":"https://8.8.8.8/hook"}`},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/webhooks", strings.NewReader(c.body))
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(w, req)
			if w.Code != http.StatusUnprocessableEntity {
				t.Errorf("status = %d, want 422; body=%s", w.Code, w.Body.String())
			}
		})
	}
}

// TestPingError_MapsToValidation 验证测试投递失败的错误码与文案。
func TestPingError_MapsToValidation(t *testing.T) {
	t.Parallel()

	appErr := pingError(errors.New("boom"))
	var got *errs.AppError
	if !errs.As(appErr, &got) {
		t.Fatalf("pingError should return *errs.AppError, got %T", appErr)
	}
	if got.Code != "WEBHOOK.TEST_FAILED" {
		t.Errorf("code = %q, want WEBHOOK.TEST_FAILED", got.Code)
	}
	if got.HTTP != http.StatusUnprocessableEntity {
		t.Errorf("HTTP = %d, want 422", got.HTTP)
	}
	if !strings.Contains(got.Message, "boom") {
		t.Errorf("message = %q, want to wrap cause", got.Message)
	}
}

// TestRespondError_AppError 验证 AppError 按自身 HTTP 状态写回。
func TestRespondError_AppError(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)

	respondError(c, errs.Validation("X.CODE", "bad"))
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422; body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "X.CODE") {
		t.Errorf("body should carry error code, got %s", w.Body.String())
	}
}

// TestRespondError_Generic 验证非 AppError 统一降级为 500，避免泄露内部细节。
func TestRespondError_Generic(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)

	respondError(c, errors.New("internal detail must not leak"))
	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500; body=%s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "internal detail") {
		t.Errorf("generic error body leaked internal detail: %s", w.Body.String())
	}
}

func TestWebhookHandler_UpdateInvalidBody(t *testing.T) {
	r := newWebhookRouter()

	cases := []struct {
		name string
		body string
	}{
		{"malformed json", "{"},
		{"wrong field type", `{"is_active":"yes"}`},
		{"wrong events type", `{"events":"issue.created"}`},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPatch, "/webhooks/1", strings.NewReader(c.body))
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(w, req)
			if w.Code != http.StatusUnprocessableEntity {
				t.Errorf("status = %d, want 422; body=%s", w.Code, w.Body.String())
			}
		})
	}
}
