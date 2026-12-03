// Package webhook — Service 纯逻辑单元测试。
//
// 覆盖：joinSets 拼接、Create 在触达 DB 之前的必填校验。
// 需要 PostgreSQL 的查询 / 状态机路径不在此文件覆盖（见报告说明）。
package webhook

import (
	"context"
	"testing"

	"github.com/njydsz/ydsz-plane/pkg/errs"
)

func TestJoinSets(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{}, ""},
		{[]string{"a = $1"}, "a = $1"},
		{[]string{"a = $1", "b = $2"}, "a = $1, b = $2"},
		{[]string{"a", "b", "c"}, "a, b, c"},
	}
	for _, c := range cases {
		if got := joinSets(c.in); got != c.want {
			t.Errorf("joinSets(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestService_CreateValidation 验证 Create 的必填项校验（不触达 DB）。
func TestService_CreateValidation(t *testing.T) {
	t.Parallel()

	svc := NewService(nil)
	ctx := context.Background()

	cases := []struct {
		name     string
		input    CreateInput
		wantCode string
	}{
		{
			name:     "missing name",
			input:    CreateInput{TargetURL: "https://8.8.8.8/hook", Secret: "s"},
			wantCode: "WEBHOOK.NAME_REQUIRED",
		},
		{
			name:     "missing target url",
			input:    CreateInput{Name: "hook", Secret: "s"},
			wantCode: "WEBHOOK.URL_REQUIRED",
		},
		{
			name:     "missing secret",
			input:    CreateInput{Name: "hook", TargetURL: "https://8.8.8.8/hook"},
			wantCode: "WEBHOOK.SECRET_REQUIRED",
		},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, err := svc.Create(ctx, c.input)
			var appErr *errs.AppError
			if !errs.As(err, &appErr) {
				t.Fatalf("error type = %T, want *errs.AppError (%v)", err, err)
			}
			if appErr.Code != c.wantCode {
				t.Errorf("code = %q, want %q", appErr.Code, c.wantCode)
			}
			if appErr.HTTP != 422 {
				t.Errorf("HTTP = %d, want 422", appErr.HTTP)
			}
		})
	}
}
