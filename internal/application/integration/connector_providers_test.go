// Package integration — 各连接器凭证校验与前置错误路径单元测试。
//
// 覆盖不触网 / 不触库的提前返回路径：必填字段缺失、未实现的 SyncWorkItems、
// config 必填项缺失、Notify 入参校验。
package integration

import (
	"context"
	"strings"
	"testing"
)

func TestSlackConnector_ValidateCredentials(t *testing.T) {
	t.Parallel()

	c := &SlackConnector{}
	if err := c.ValidateCredentials(map[string]string{"bot_token": "xoxb-ok"}); err != nil {
		t.Errorf("valid bot_token should pass: %v", err)
	}
	for _, creds := range []map[string]string{{}, {"bot_token": ""}, {"bot_token": "   "}} {
		if err := c.ValidateCredentials(creds); err == nil {
			t.Errorf("ValidateCredentials(%v) should fail", creds)
		}
	}
}

func TestSentryConnector_ValidateCredentials(t *testing.T) {
	t.Parallel()

	c := &SentryConnector{}
	if err := c.ValidateCredentials(map[string]string{"token": "sntrys_ok"}); err != nil {
		t.Errorf("valid token should pass: %v", err)
	}
	if err := c.ValidateCredentials(map[string]string{}); err == nil {
		t.Error("missing token should fail")
	}
	if err := c.ValidateCredentials(map[string]string{"base_url": "https://sentry.io"}); err == nil {
		t.Error("token-only required; base_url without token should fail")
	}
}

// TestJiraConnector_BaseURLWhitespace 验证 base_url 为空白时同样判缺失。
func TestJiraConnector_BaseURLWhitespace(t *testing.T) {
	t.Parallel()

	c := &JiraConnector{}
	err := c.ValidateCredentials(map[string]string{"token": "t", "base_url": "   "})
	if err == nil {
		t.Fatal("whitespace base_url should fail")
	}
	if !strings.Contains(err.Error(), "base_url") {
		t.Errorf("error should mention base_url: %v", err)
	}
}

// TestGitHubSyncWorkItems_PreValidation 验证网络调用前的配置 / 凭证校验。
func TestGitHubSyncWorkItems_PreValidation(t *testing.T) {
	t.Parallel()

	c := &GitHubConnector{}
	ctx := context.Background()

	if _, err := c.SyncWorkItems(ctx, map[string]string{}, map[string]string{"repo": "o/r"}); err == nil {
		t.Error("missing token should fail before any request")
	}
	_, err := c.SyncWorkItems(ctx, map[string]string{"token": "ghp_x"}, map[string]string{})
	if err == nil {
		t.Fatal("missing repo should fail")
	}
	if !strings.Contains(err.Error(), "repo") {
		t.Errorf("error should mention repo: %v", err)
	}
}

// TestSyncWorkItems_NotImplemented 验证预留 provider 的显式未实现错误。
func TestSyncWorkItems_NotImplemented(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	creds := map[string]string{"token": "t"}
	config := map[string]string{}

	cases := []struct {
		name string
		conn IntegrationConnector
	}{
		{"gitlab", &GitLabConnector{}},
		{"jira", &JiraConnector{}},
		{"sentry", &SentryConnector{}},
		{"slack", &SlackConnector{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := tc.conn.SyncWorkItems(ctx, creds, config)
			if err == nil {
				t.Fatalf("%s SyncWorkItems should report not implemented", tc.name)
			}
			if !strings.Contains(err.Error(), "not yet implemented") {
				t.Errorf("error = %v, want not-implemented message", err)
			}
		})
	}
}

// TestSlackNotify_PreValidation 验证 Notify 在发请求前的参数校验。
func TestSlackNotify_PreValidation(t *testing.T) {
	t.Parallel()

	c := &SlackConnector{}
	creds := map[string]string{"bot_token": "xoxb-x"}

	if err := c.Notify(creds, map[string]string{}, "hi"); err == nil {
		t.Error("missing channel should fail")
	}
	if err := c.Notify(creds, map[string]string{"channel": "#g"}, "   "); err == nil {
		t.Error("empty text should fail")
	}
}

// TestConnectorProviderIdentifiers 验证 Provider() 返回值与枚举一致。
func TestConnectorProviderIdentifiers(t *testing.T) {
	t.Parallel()

	cases := map[IntegrationConnector]string{
		&GitHubConnector{}: string(ProviderGitHub),
		&GitLabConnector{}: string(ProviderGitLab),
		&SlackConnector{}:  string(ProviderSlack),
		&SentryConnector{}: string(ProviderSentry),
		&JiraConnector{}:   string(ProviderJira),
	}
	for conn, want := range cases {
		if got := conn.Provider(); got != want {
			t.Errorf("Provider() = %q, want %q", got, want)
		}
	}
}
