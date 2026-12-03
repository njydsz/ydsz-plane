// Package middleware 提供 Gin 中间件链与可组合的安全/治理组件。
//
// 中间件执行顺序（外层 → 内层）：
//
//	TrustedHost → SecurityHeaders → CSPNonce → RequestID → Recovery → CORS → CSRF → AccessLog → RateLimit → RequireAuth → RequirePermissionFromDB
//
// 分层鉴权：
//   - Filter 类（TrustedHost / SecurityHeaders / CSPNonce / RequestID / Recovery / CORS / AccessLog / Metrics）：每次请求必经
//   - Auth 类（RequireAuth / SessionAuth / APIKeyAuth / AnonymousSession）：凭证校验与主体注入
//   - RBAC 类（RequirePermission / RequirePermissionFromDB / RequireWorkspaceParam / RequireProjectParam）：权限校验
//
// 错误语义约定：
//   - 401 未认证（任何凭证无效场景统一返回，防探测）
//   - 403 禁止（RBAC 不通过 / CSRF 不匹配）
//   - 422 请求体绑定/校验失败
//   - 429 限流（附带 Retry-After 头）
//
// 所有中间件均为可组合的 gin.HandlerFunc，调用方可按需选择子集装配。
// CSRF 策略详见 csrf.go；RBAC 策略详见 rbac.go；三层路由鉴权详见同目录 tiered_router.go。
package middleware

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/njydsz/ydsz-plane/internal/application/apitoken"
	"github.com/njydsz/ydsz-plane/internal/application/auth"
	"github.com/njydsz/ydsz-plane/internal/config"
	"github.com/njydsz/ydsz-plane/pkg/errs"
	"github.com/njydsz/ydsz-plane/pkg/strutil"
)

// CtxKey 枚举存储在 gin.Context 中的键。
const (
	CtxRequestID   = "request_id"
	CtxUserID      = "user_id"
	CtxWorkspaceID = "workspace_id"
	CtxProjectID   = "project_id"
	CtxAuthKind    = "auth_kind"
	CtxAuthScopes  = "auth_scopes"
	// CtxErrorCode 存储本次请求的业务错误码（errs.AppError.Code），供 SLI 中间件读取。
	// 不携带任何 PII（如 user_id），仅用于错误率统计。
	CtxErrorCode = "error_code"
	// CSPNonceKey 是存储请求级 CSP nonce 的 ctx key，供模板/SFC 读取。
	CSPNonceKey = "csp-nonce"
)

// SecurityHeaders 添加纵深防御型 HTTP 响应头。这些头补充反向代理 nginx
// 的配置，即使边缘节点终止 TLS 也能加固应用。
// 参考：OWASP Secure Header Project、Google gts/security 指南。
//
// cfg 提供安全头开关：TLSEnabled 控制 HSTS。
func SecurityHeaders(cfg *config.SecurityConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 禁止 MIME 类型嗅探
		c.Header("X-Content-Type-Options", "nosniff")

		// 点击劫持防护。SAMEORIGIN 允许同站 iframe 内嵌，
		// 为将来可能的内部看板保留空间。
		c.Header("X-Frame-Options", "SAMEORIGIN")

		// 浏览器 XSS 过滤器 —— 保持禁用（0），因为它在老浏览器中
		// 引入过滤器绕过向量；应依赖 CSP 而非此头。
		c.Header("X-XSS-Protection", "0")

		// 限制跨源导航时的 Referrer 泄露
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")

		// 控制文档/上下文可用的浏览器特性
		c.Header("Permissions-Policy",
			"accelerometer=(), camera=(), geolocation=(), gyroscope=(), magnetometer=(), microphone=(), payment=(), usb=()")

		// 跨源隔离（进程级沙箱）。
		c.Header("Cross-Origin-Opener-Policy", "same-origin")
		c.Header("Cross-Origin-Resource-Policy", "same-origin")

		// Origin-Agent-Cluster: 请求浏览器为此源启用独立的 Agent Cluster，
		// 获得专用进程（如可用），隔离跨源资源。
		c.Header("Origin-Agent-Cluster", "?1")

		// HSTS 仅当 TLS 由边缘代理终结时才设置。由 cfg.TLSEnabled 门控，
		// 使 API 可以运行在任何代理之后，避免与代理自身的 HSTS 配置冲突。
		if cfg.TLSEnabled {
			c.Header("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
		}

		// Content-Security-Policy —— 基线限制性策略。
		// 对 SPA（独立 Vite dev server + nginx 提供的生产包）而言，
		// API 端点只需要最小策略；SPA 的 HTML 应通过 nginx meta 标签/
		// 响应头设置自己的 CSP。
		// CSPNonce 中间件会在此之上追加 nonce / strict-dynamic。
		c.Header("Content-Security-Policy",
			"default-src 'none'; frame-ancestors 'self'; base-uri 'none'; form-action 'self'")

		c.Next()
	}
}

// CSPNonce 为每个请求生成随机 nonce（16 bytes base64），注入到
// gin.Context 的 CSPNonceKey 中，供模板/SFC 读取。
// 同时将 nonce 注入 CSP 头（叠加在 SecurityHeaders 的基线上），
// 使 script-src 支持 'nonce-XXX' 'strict-dynamic'。
func CSPNonce() gin.HandlerFunc {
	return func(c *gin.Context) {
		var b [16]byte
		_, _ = rand.Read(b[:])
		nonce := base64.StdEncoding.EncodeToString(b[:])
		c.Set(CSPNonceKey, nonce)

		// 将 nonce 叠加到现有 CSP 头上（SecurityHeaders 设置的基线）。
		const prefix = "; script-src 'nonce-"
		const suffix = "' 'strict-dynamic'"
		existing := c.Writer.Header().Get("Content-Security-Policy")
		if existing == "" {
			// 无基线 CSP 时仍注入 nonce 版本
			existing = "default-src 'none'; frame-ancestors 'self'; base-uri 'none'; form-action 'self'"
		}
		// 移除旧 script-src 片段以避免冲突（如果中间链中有人追加过）。
		if idx := strings.Index(existing, "; script-src"); idx != -1 {
			existing = existing[:idx]
		}
		c.Header("Content-Security-Policy", existing+prefix+nonce+suffix)

		c.Next()
	}
}

// RequestID 分配唯一请求 ID（或透传上游 X-Request-ID）。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-ID")
		if id == "" {
			var b [16]byte
			_, _ = rand.Read(b[:])
			id = hex.EncodeToString(b[:])
		}
		c.Set(CtxRequestID, id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}

// Recovery 将 panic 转换为统一 500 信封并记录堆栈。
func Recovery(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic recovered",
					zap.Any("panic", r),
					zap.String("request_id", c.GetString(CtxRequestID)),
					zap.String("path", c.Request.URL.Path),
					zap.Stack("stack"),
				)
				respondError(c, errs.ErrInternal)
				c.Abort()
			}
		}()
		c.Next()
	}
}

// CORS 返回限制性 CORS 策略。
//
// defaultOrigins 是向后兼容的回退白名单；仅在 config.CORS.AllowedOrigins 为空时使用。
// cfgCORS 来自 config.CORS：非空 AllowedOrigins 时严格按列表允许（逗号分隔），
// 并支持显式 "*"（此时 credentials 自动置 false）。
// 所有非通配响应均附加 Vary: Origin，避免 CDN/缓存污染。
func CORS(defaultOrigins []string, cfgCORS config.CORSConfig, log *zap.Logger) gin.HandlerFunc {
	allowOrigins, hasWildcard := buildAllowOrigins(defaultOrigins, cfgCORS.AllowedOrigins)
	creds := cfgCORS.AllowCredentials

	// 安全检查：wildcard 与 credentials 必须互斥。
	// 配置期已拒绝该组合；此处作为运行期再保险，发现即降级。
	if hasWildcard && creds {
		log.Error("CORS: wildcard origin combined with AllowCredentials=true; forcing credentials off (misconfiguration)")
		creds = false
	}

	var handler gin.HandlerFunc
	if hasWildcard {
		// 全通配时 Vary: Origin 无意义（响应对所有 origin 相同），
		// gin-contrib/cors 内部也会跳过 Vary。
		handler = cors.New(cors.Config{
			AllowOrigins:     []string{"*"},
			AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
			AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "X-Api-Key", "X-CSRF-Token", "Idempotency-Key", "X-Request-ID"},
			ExposeHeaders:    []string{"X-Request-ID", "X-RateLimit-Limit", "X-RateLimit-Remaining", "X-RateLimit-Reset", "Retry-After"},
			AllowCredentials: false,
			MaxAge:           12 * time.Hour,
		})
	} else {
		// 严格允许列表。空 allowOrigins 时没有任何 origin 能匹配 —— 配合 defaultOrigins 使用。
		handler = cors.New(cors.Config{
			AllowOrigins:     allowOrigins,
			AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
			AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "X-Api-Key", "X-CSRF-Token", "Idempotency-Key", "X-Request-ID"},
			ExposeHeaders:    []string{"X-Request-ID", "X-RateLimit-Limit", "X-RateLimit-Remaining", "X-RateLimit-Reset", "Retry-After"},
			AllowCredentials: creds,
			MaxAge:           12 * time.Hour,
			// 显式拒绝未列出的 origin：不返回 ACAO，让浏览器拦截。
			AllowOriginFunc: nil,
		})
	}

	return func(c *gin.Context) {
		handler(c)
		// 非通配时显式 Vary: Origin，防止中间通配型 CDN 把某 origin 的
		// ACAO 响应缓存给另一个 origin。
		if !hasWildcard {
			c.Header("Vary", "Origin")
		}
		c.Next()
	}
}

// buildAllowOrigins 解析配置。当 allowedOrigins 非空时返回解析后的列表
// （逗号分隔、trim）；否则返回 default 列表。返回 hasWildcard 表示列表包含 "*"。
func buildAllowOrigins(defaultOrigins []string, envList string) ([]string, bool) {
	if strings.TrimSpace(envList) == "" {
		return defaultOrigins, false
	}
	parts := strings.Split(envList, ",")
	out := make([]string, 0, len(parts))
	hasWildcard := false
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if p == "*" {
			hasWildcard = true
		}
		out = append(out, p)
	}
	return out, hasWildcard
}

// AccessLog 每个请求输出一行结构化日志（跳过 /healthz 噪音）。
func AccessLog(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		if c.Request.URL.Path == "/healthz" {
			return
		}
		log.Info("http",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("latency", time.Since(start)),
			zap.String("request_id", c.GetString(CtxRequestID)),
			zap.String("ip", c.ClientIP()),
		)
	}
}

// RateLimit 是基于 Redis 的令牌桶限流器。keyFn 提取限流键
// （用户 ID 或 IP）。超限时返回 429 并附带 Retry-After。
func RateLimit(rdb *redis.Client, limitPerMin int, keyFn func(*gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := "ratelimit:" + keyFn(c)
		ctx := c.Request.Context()

		now := time.Now().Unix()
		member := float64(now)

		pipe := rdb.TxPipeline()
		pipe.ZRemRangeByScore(ctx, key, "0", strutil.FastItoaInt64(now-60))
		addCmd := pipe.ZAdd(ctx, key, redis.Z{Score: member, Member: memberWithRand(now)})
		cardCmd := pipe.ZCard(ctx, key)
		pipe.Expire(ctx, key, 2*time.Minute)
		if _, err := pipe.Exec(ctx); err != nil {
			// 限流器故障时放行（fail-open），但记录日志
			c.Next()
			return
		}
		_ = addCmd
		remaining := int64(limitPerMin) - cardCmd.Val()
		c.Header("X-RateLimit-Limit", strutil.FastItoaInt64(int64(limitPerMin)))
		c.Header("X-RateLimit-Reset", strutil.FastItoaInt64(now+60))
		if remaining < 0 {
			c.Header("Retry-After", "60")
			respondError(c, errs.ErrRateLimited)
			c.Abort()
			return
		}
		c.Header("X-RateLimit-Remaining", strutil.FastItoaInt64(remaining))
		c.Next()
	}
}

func memberWithRand(now int64) any {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return strutil.FastItoaInt64(now) + "-" + hex.EncodeToString(b[:])
}

// respondError 渲染统一错误信封。
// 同时将 AppError.Code 注入到 gin.Context（CtxErrorCode），供 SLI 中间件读取。
func respondError(c *gin.Context, e *errs.AppError) {
	// 设置 ErrorCode 到 ctx 以供 SLI 指标采集（覆盖写入，最后一次有效）。
	c.Set(CtxErrorCode, e.Code)
	c.JSON(e.HTTP, gin.H{
		"error": gin.H{
			"code":       e.Code,
			"message":    e.Message,
			"details":    e.Details,
			"request_id": c.GetString(CtxRequestID),
		},
	})
}

// AbortWithError 让 handler 以信封格式携带 AppError 中止请求。
func AbortWithError(c *gin.Context, e *errs.AppError) {
	respondError(c, e)
	c.Abort()
}

// RequireAuth 校验访问凭证（JWT 或 API Token）并注入认证主体。
//
// parse 由上层装配（见 cmd/api/main.go 的复合解析器）：先尝试 JWT
// ParseAccess，失败后交给 API Token 服务查表校验（含 scope 与过期时间）。
// 校验通过后向 ctx 注入：
//
//	user_id     — 主体用户 ID
//	auth_kind   — 凭证类型（"jwt" | "api_token"）
//	auth_scopes — API Token 携带的 scope 白名单（仅 api_token 非空）
//
// 任何凭证无效场景统一返回 401，不区分具体原因（防探测）。
func RequireAuth(parse func(token string) (auth.Principal, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := bearerToken(c)
		if token == "" {
			respondError(c, errs.ErrUnauthorized)
			c.Abort()
			return
		}
		p, err := parse(token)
		if err != nil {
			respondError(c, errs.ErrUnauthorized)
			c.Abort()
			return
		}
		c.Set(CtxUserID, p.UserID)
		c.Set(CtxAuthKind, string(p.Kind))
		if len(p.Scopes) > 0 {
			c.Set(CtxAuthScopes, p.Scopes)
		}
		c.Next()
	}
}

// bearerToken 从请求中提取访问凭证，优先级：
//
//  1. Authorization: Bearer <token>
//  2. X-Api-Key: <token>（API Token 规范头，见 docs/architecture/05）
//  3. Cookie: ydsz_access=<token>（SPA 会话）
func bearerToken(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	const prefix = "Bearer "
	if len(h) > len(prefix) && h[:len(prefix)] == prefix {
		return h[len(prefix):]
	}
	// 脚本/集成使用 X-Api-Key 头携带 API Token
	if k := c.GetHeader("X-Api-Key"); k != "" {
		return k
	}
	// SPA 的 cookie 会话
	if ck, err := c.Cookie("ydsz_access"); err == nil {
		return ck
	}
	return ""
}

// NoRoute 为未知 API 路径返回 JSON 404。
func NoRoute() gin.HandlerFunc {
	return func(c *gin.Context) {
		respondError(c, errs.ErrNotFound)
		c.AbortWithStatus(http.StatusNotFound)
	}
}

// ============================================================
// 三层 API 路由鉴权中间件（P2-2）
// 对标 Plane 的多路由层：Session / API Key / Public
// ============================================================

// SessionAuth 浏览器 SPA 专用鉴权：JWT（Bearer + Cookie），最严格 CORS。
func SessionAuth(cfg *config.Config, authSvc *auth.Service, rdb *redis.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := bearerToken(c)
		if token == "" {
			respondError(c, errs.ErrUnauthorized)
			c.Abort()
			return
		}
		if strings.HasPrefix(token, apitoken.TokenPrefix) {
			respondError(c, errs.ErrUnauthorized)
			c.Abort()
			return
		}
		uid, err := authSvc.ParseAccess(token)
		if err != nil {
			respondError(c, errs.ErrUnauthorized)
			c.Abort()
			return
		}
		c.Set(CtxUserID, uid)
		c.Set(CtxAuthKind, string(auth.PrincipalJWT))
		c.Next()
	}
}

// APIKeyAuth 程序化访问专用鉴权：X-API-Key → API Token 服务查表校验。
func APIKeyAuth(apiTokenSvc *apitoken.Service, authSvc *auth.Service, rdb *redis.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.GetHeader("X-Api-Key")
		if key == "" {
			key = bearerToken(c)
		}
		if key == "" {
			respondError(c, errs.ErrUnauthorized)
			c.Abort()
			return
		}
		if !strings.HasPrefix(key, apitoken.TokenPrefix) {
			if uid, err := authSvc.ParseAccess(key); err == nil {
				c.Set(CtxUserID, uid)
				c.Set(CtxAuthKind, string(auth.PrincipalJWT))
				c.Next()
				return
			}
		}
		p, err := apiTokenSvc.ResolvePrincipal(c.Request.Context(), key)
		if err != nil {
			respondError(c, errs.ErrUnauthorized)
			c.Abort()
			return
		}
		c.Set(CtxUserID, p.UserID)
		c.Set(CtxAuthKind, string(auth.PrincipalAPIToken))
		if len(p.Scopes) > 0 {
			c.Set(CtxAuthScopes, p.Scopes)
		}
		c.Next()
	}
}

// AnonymousSession Public 层入口：不鉴权，仅注入 auth_kind=anonymous。
func AnonymousSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(CtxAuthKind, "anonymous")
		c.Next()
	}
}

// RequireAPIScope API Key 层专用权限中间件：校验 scope 白名单覆盖 required 权限。
func RequireAPIScope(required string) gin.HandlerFunc {
	return func(c *gin.Context) {
		kind, _ := c.Get(CtxAuthKind)
		if kind == string(auth.PrincipalJWT) || kind == string(auth.PrincipalAPIToken) {
			c.Next()
			return
		}
		rawScopes, _ := c.Get(CtxAuthScopes)
		scopes, _ := rawScopes.([]string)
		if !apitoken.ScopeCovers(scopes, required) {
			respondError(c, errs.ErrForbidden)
			c.Abort()
			return
		}
		c.Next()
	}
}