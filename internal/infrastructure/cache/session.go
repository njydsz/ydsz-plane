// Package cache — 会话共享存储（多节点）。
//
// 目的：多节点部署时，让任一节点都能校验/吊销会话，
// 无需依赖特定节点（无状态 JWT 的补充）。
//
// 能力：
//   - 会话登记（节点感知）
//   - 会话吊销（登出/改密后全节点失效）
//   - JWT 黑名单（登出后立即失效）
//   - 节点心跳（负载均衡健康检查）
package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// 会话相关 Redis 键前缀。
const (
	sessionPrefix   = "session:"
	blacklistPrefix = "jwt:blacklist:"
	nodePrefix      = "node:"
	nodeTTL         = 30 * time.Second
)

// SessionStore 会话存储（基于 Redis）。
type SessionStore struct {
	client *redis.Client
}

// NewSessionStore 构造存储。
func NewSessionStore(client *redis.Client) *SessionStore {
	return &SessionStore{client: client}
}

// Register 登记会话（登录时调用）。
func (s *SessionStore) Register(ctx context.Context, userID, workspaceID int64, role, ip, userAgent, nodeID string) error {
	key := sessionPrefix + fmt.Sprintf("%d:%d", userID, workspaceID)
	fields := map[string]any{
		"user_id":      userID,
		"workspace_id": workspaceID,
		"role":         role,
		"ip":           ip,
		"user_agent":   userAgent,
		"node_id":      nodeID,
		"created_at":   time.Now().Unix(),
		"last_seen":    time.Now().Unix(),
	}
	if err := s.client.HSet(ctx, key, fields).Err(); err != nil {
		return err
	}
	return s.client.Expire(ctx, key, 7*24*time.Hour).Err()
}

// Get 读取会话。
func (s *SessionStore) Get(ctx context.Context, userID, workspaceID int64) (map[string]string, error) {
	key := sessionPrefix + fmt.Sprintf("%d:%d", userID, workspaceID)
	return s.client.HGetAll(ctx, key).Result()
}

// Touch 更新最后活跃时间。
func (s *SessionStore) Touch(ctx context.Context, userID, workspaceID int64) error {
	key := sessionPrefix + fmt.Sprintf("%d:%d", userID, workspaceID)
	return s.client.HSet(ctx, key, "last_seen", time.Now().Unix()).Err()
}

// Revoke 吊销会话（登出时调用）。
func (s *SessionStore) Revoke(ctx context.Context, userID, workspaceID int64) error {
	key := sessionPrefix + fmt.Sprintf("%d:%d", userID, workspaceID)
	return s.client.Del(ctx, key).Err()
}

// BlacklistToken 将 JWT 加入黑名单（登出/改密）。
//
// TTL 与 token 过期时间一致，自动清理。
func (s *SessionStore) BlacklistToken(ctx context.Context, tokenID string, expiresAt time.Time) error {
	ttl := time.Until(expiresAt)
	if ttl <= 0 {
		return nil
	}
	return s.client.Set(ctx, blacklistPrefix+tokenID, "1", ttl).Err()
}

// IsBlacklisted 检查 token 是否在黑名单。
func (s *SessionStore) IsBlacklisted(ctx context.Context, tokenID string) (bool, error) {
	n, err := s.client.Exists(ctx, blacklistPrefix+tokenID).Result()
	return n > 0, err
}

// Heartbeat 上报节点心跳（负载均衡健康检查用）。
func (s *SessionStore) Heartbeat(ctx context.Context, nodeID, addr string) error {
	return s.client.Set(ctx, nodePrefix+nodeID, addr, nodeTTL).Err()
}

// NodeAlive 检查节点是否存活。
func (s *SessionStore) NodeAlive(ctx context.Context, nodeID string) (bool, error) {
	n, err := s.client.Exists(ctx, nodePrefix+nodeID).Result()
	return n > 0, err
}
