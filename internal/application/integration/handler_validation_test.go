// Package integration — Handler 输入校验单元测试。
//
// 覆盖「在触达 DB / 网络之前失败」的路径：非法路径 ID、请求体绑定失败、
// provider / 凭证不合法。这些路径使用 nil pool 的 Service 即可完成，
// 不需要 PostgreSQL。
package integration

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newIntegrationRouter(svc *Service) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewHandler(&HandlerDeps{Svc: svc}).Register(r.Group("/"))
	return r
}

// TestHandler_InvalidIDRejected 验证非法路径 ID 返回 422（不触达 DB）。
func TestHandler_InvalidIDRejected(t *testing.T) {
	svc := NewService(nil, nil)
	r := newIntegrationRouter(svc)

	cases := []struct {
		name string
		req  *http.Request
	}{
		{"get non-numeric", httptest.NewRequest(http.MethodGet, "/integrations/abc", nil)},
		{"get zero", httptest.NewRequest(http.MethodGet, "/integrations/0", nil)},
		{"get negative", httptest.NewRequest(http.MethodGet, "/integrations/-1", nil)},
		{"patch non-numeric", httptest.NewRequest(http.MethodPatch, "/integrations/abc", strings.NewReader(`{"name":"x"}`))},
		{"delete non-numeric", httptest.NewRequest(http.MethodDelete, "/integrations/xyz", nil)},
		{"test non-numeric", httptest.NewRequest(http.MethodPost, "/integrations/xyz/test", nil)},
		{"sync non-numeric", httptest.NewRequest(http.MethodPost, "/integrations/xyz/sync", nil)},
		{"events non-numeric", httptest.NewRequest(http.MethodGet, "/integrations/xyz/events", nil)},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, c.req)
			if w.Code != http.StatusUnprocessableEntity {
				t.Errorf("status = %d, want 422; body=%s", w.Code, w.Body.String())
			}
		})
	}
}

// TestHandler_CreateInvalidBody 验证请求体缺失必填字段 / 非法 JSON 返回 422。
func TestHandler_CreateInvalidBody(t *testing.T) {
	svc := NewService(nil, nil)
	r := newIntegrationRouter(svc)

	cases := []struct {
		name string
		body string
	}{
		{"malformed json", "not-json"},
		{"empty object", `{}`},
		{"missing credentials", `{"provider":"github"}`},
		{"null credentials", `{"provider":"github","credentials":null}`},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/integrations", strings.NewReader(c.body))
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(w, req)
			if w.Code != http.StatusUnprocessableEntity {
				t.Errorf("status = %d, want 422; body=%s", w.Code, w.Body.String())
			}
		})
	}
}

// TestHandler_CreateInvalidProviderOrCredentials 验证 service 层校验同样映射为 422。
func TestHandler_CreateInvalidProviderOrCredentials(t *testing.T) {
	svc := NewService(nil, nil)
	r := newIntegrationRouter(svc)

	cases := []struct {
		name string
		body string
	}{
		{"unsupported provider", `{"provider":"notion","credentials":{"token":"x"}}`},
		{"empty credentials", `{"provider":"github","credentials":{}}`},
		{"missing token", `{"provider":"github","credentials":{"foo":"bar"}}`},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/integrations", strings.NewReader(c.body))
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(w, req)
			if w.Code != http.StatusUnprocessableEntity {
				t.Errorf("status = %d, want 422; body=%s", w.Code, w.Body.String())
			}
		})
	}
}

// TestIDParam 直接验证路径参数解析规则。
func TestIDParam(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		param string
		want  int64
		err   bool
	}{
		{"1", 1, false},
		{"9223372036854775807", 9223372036854775807, false},
		{"0", 0, true},
		{"-3", 0, true},
		{"abc", 0, true},
		{"", 0, true},
		{"1.5", 0, true},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(w)
		ctx.Params = gin.Params{{Key: "id", Value: c.param}}
		got, err := idParam(ctx, "id")
		if c.err {
			if err == nil {
				t.Errorf("idParam(%q) should fail", c.param)
			}
			continue
		}
		if err != nil {
			t.Errorf("idParam(%q) unexpected error: %v", c.param, err)
			continue
		}
		if got != c.want {
			t.Errorf("idParam(%q) = %d, want %d", c.param, got, c.want)
		}
	}
}

// TestIntQuery 验证 query 整数解析的回退语义。
func TestIntQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		raw  string
		def  int
		want int
	}{
		{"", 50, 50},
		{"limit=10", 50, 10},
		{"limit=0", 50, 50},    // 非正数回退默认
		{"limit=-1", 50, 50},   // 负数回退默认
		{"limit=abc", 50, 50},  // 非法回退默认
		{"limit=1.5", 50, 50},  // 小数回退默认
		{"limit=100", 50, 100}, // 大值原样返回（上限在 service 层钳制）
		{"other=7", 50, 50},    // 缺少目标参数回退默认
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(w)
		target := "/"
		if c.raw != "" {
			target = "/?" + c.raw
		}
		ctx.Request = httptest.NewRequest(http.MethodGet, target, nil)
		if got := intQuery(ctx, "limit", c.def); got != c.want {
			t.Errorf("intQuery(raw=%q, def=%d) = %d, want %d", c.raw, c.def, got, c.want)
		}
	}
}
