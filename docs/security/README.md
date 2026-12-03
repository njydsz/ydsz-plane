# Ydsz Plane 安全与合规专章（P1-8）

> **读者**：等保检查员、安全团队、私有化交付/运维负责人、内审。
> **定位**：集中说明 Ydsz Plane 的安全与合规能力、代码/配置证据位置、部署加固要求与等保 2.0 三级对照。
> **证据原则**：本文所有能力均对应仓库内真实存在的代码、迁移脚本或配置文件，并标注路径与端点。
> 尚未落地的能力不写入“已实现”描述，统一汇总在第 6 节「已知差距与整改建议」，避免验收误判。
>
> 关联文档：[06-权限与安全设计](../architecture/06-权限与安全设计.md)、[04-数据模型设计](../architecture/04-数据模型设计.md)、
> [13-部署运维与可靠性设计](../architecture/13-部署运维与可靠性设计.md)、[16-依赖安全治理](../architecture/16-依赖安全治理.md)。

---

## 1. 安全架构总览

Ydsz Plane 是 Go（Gin + pgx）后端 + Vue 3 前端 + Wails 桌面端的自托管项目管理平台。
安全设计采用**纵深防御**：接入层做 Host/CORS/CSRF/安全头 → 认证层做 JWT/OIDC/SAML/API Token →
授权层做三层路由 + RBAC + ABAC 条件授权 + 数据库行级安全（RLS）→ 审计层记录管理与权限变更 →
数据层提供国密算法适配与信创数据库方言。

```
                         ┌───────────────────────────────────────────────┐
  浏览器 SPA / 脚本 / IdP │  接入层（nginx 终止 TLS）                      │
                         │  TrustedHost → SecurityHeaders → CSPNonce      │
                         │  → RequestID → Recovery → CORS → CSRF         │
                         │  → AccessLog → Latency → Prometheus/SLI       │
                         └───────────────┬───────────────────────────────┘
                                         │
  三层路由：/_session/*（JWT+Cookie）  /_apikeys/*（API Key）  /_public/*（公开）
                                         │
                         ┌───────────────▼───────────────────────────────┐
                         │  认证层                                      │
                         │  JWT HS256(15m)/refresh(720h, 家族轮换)       │
                         │  OIDC(PKCE S256 + state) / SAML ACS           │
                         │  API Token ydz_*(SHA-256 落库, scope 收敛)     │
                         │  密码 bcrypt(cost 12, ≥8 位)                   │
                         └───────────────┬───────────────────────────────┘
                                         │
                         ┌───────────────▼───────────────────────────────┐
                         │  授权层                                      │
                         │  RequirePermissionFromDB(RBAC 权限点)        │
                         │  grant-rules(ABAC 条件表达式, 字段白名单)      │
                         │  PostgreSQL RLS: FORCE ROW LEVEL SECURITY    │
                         │  (tenant_id = get_tenant(), 连接池注入上下文) │
                         └───────────────┬───────────────────────────────┘
                                         │
                         ┌───────────────▼───────────────────────────────┐
                         │  审计与检测                                   │
                         │  audit_logs(管理操作) / permission_audit_logs │
                         │  (权限变更) / DLP(敏感数据扫描) / DLQ(死信)    │
                         └───────────────┬───────────────────────────────┘
                                         │
                         ┌───────────────▼───────────────────────────────┐
                         │  数据层                                      │
                         │  pkg/crypto(SM2/3/4 接口, cngm build tag)    │
                         │  persistence/dialect(达梦/人大金仓)           │
                         │  SSO client_secret AES-256-GCM 加密存储       │
                         └───────────────────────────────────────────────┘
```

### 1.1 认证体系（JWT / OIDC / SAML / API Token / 密码）

| 能力 | 实现要点 | 代码位置 |
|------|----------|----------|
| 会话 JWT | HS256 签名；`iss` 校验；access token 默认 15m、refresh 默认 720h；refresh 携带 `fid` 家族 ID | `internal/application/auth/service.go`（`issuePairWithProvider`/`sign`/`parse`）、`internal/config/config.go`（`AuthConfig`） |
| Refresh 轮换与吊销 | 每次刷新把旧家族标记 `revoked_at=rotation`；检测到已吊销家族即返回 401（重放告警）；登出按 `logout` 吊销单家族 | `internal/application/auth/service.go`（`Refresh`/`isFamilyRevoked`/`revokeFamily`/`Logout`），表 `refresh_token_families` |
| OIDC SSO | 授权码流 + PKCE（S256 challenge）+ `state` 一次性会话校验；ID Token 验签（JWKS） | `internal/application/auth/oidc.go`（`InitiateLogin`/`HandleCallback`/`exchangeCode`/`verifyIDToken`/`validateState`） |
| SAML SSO | HTTP-Redirect Binding 发起、ACS 回调、SP Metadata 暴露 | `internal/application/auth/saml.go`、`internal/interfaces/http/saml_handler.go` |
| 个人 API Token | `ydz_` 前缀，32 字节 CSPRNG + base64url（256 bit 熵）；仅创建时返回明文，落库只存 SHA-256 hash；scope 白名单 + 过期时间 + `last_used_at` | `internal/application/apitoken/token.go`、`internal/application/apitoken/service.go` |
| 密码存储与策略 | bcrypt（默认 cost 12）；注册/重置仅强制长度 ≥ 8 位（未强制复杂度/历史密码） | `internal/application/auth/service.go`（`HashPassword`/`Register`）、`internal/application/auth/password_reset.go` |
| 密码重置 | 32 字节随机 token，仅存 SHA-256；15 分钟有效；一次性使用，重置成功后作废该用户全部未用 token；不存在邮箱不泄露 | `internal/application/auth/password_reset.go` |
| SSO 密钥保护 | `sso_providers.client_secret` 使用 AES-256-GCM 加密封存，密钥来自 `YDSZ_SSO_SECRET_KEY`（必须 32 字节），启动自检 fail-fast | `internal/application/auth/secret_cipher.go`、`cmd/api/main.go` |
| 复合凭证解析 | 先尝试 JWT `ParseAccess`，失败再走 API Token 查表；统一归一为 `auth.Principal{Kind: jwt\|api_token, Scopes}` | `cmd/api/main.go`（`parsePrincipal`）、`internal/application/auth/principal.go` |

认证相关端点（`internal/interfaces/http/router.go`）：

| 方法 | 端点 | 说明 |
|------|------|------|
| POST | `/api/v1/auth/login` `/refresh` `/register` `/forgot-password` `/reset-password` | 均挂 `RateLimit`（键 `auth:<ClientIP>`） |
| GET | `/api/v1/auth/oidc/callback` | OIDC 回调 |
| GET | `/api/v1/auth/sso/:workspace_id/providers/:provider_id/login` | 浏览器直跳 IdP（OIDC/SAML 分发） |
| POST/GET | `/api/v1/auth/saml/acs`、`/api/v1/auth/saml/metadata` | SAML ACS / SP Metadata（公开） |
| GET/POST/DELETE | `/api/v1/me/api-tokens`、`/api/v1/me/api-tokens/:token_id` | 个人令牌管理 |

### 1.2 三层路由（Session / APIKey / Public）

代码位置：`internal/interfaces/http/tiered_router.go`、`internal/interfaces/middleware/middleware.go`。

| 层 | 前缀 | 鉴权策略 | 位置 |
|----|------|----------|------|
| Session | `/_session/*` | `SessionAuth`：仅接受 JWT 会话（Bearer/Cookie），非 JWT 一律 401 + 工作空间成员 + `PermWorkspaceRead` | `tiered_router.go` L31-53、`middleware.go` `SessionAuth` |
| APIKey | `/_apikeys/*` | `APIKeyAuth`：优先 `X-Api-Key`，支持 JWT 回退；随后 `RequireAPIScope(PermWorkspaceRead)` | `tiered_router.go` L56-71、`middleware.go` `APIKeyAuth`/`RequireAPIScope` |
| Public | `/_public/*` | `AnonymousSession`，无鉴权 | `tiered_router.go` L74-82 |

- 三层路由在 `NewEngine` 末尾**无条件注册**（`router.go` L1489）。
- Public 层端点：`/_public/healthz`、`/_public/readyz`、`/_public/invitations/:token`。
- API Token 在 RBAC 通过后再做一次 scope 收敛（`middleware/rbac.go` 中 `RequirePermissionFromDB`/`RequirePermission` 的 `ScopeCovers` 分支），未纳入映射的权限仅 `*` 全权限令牌放行。

### 1.3 授权：RBAC + 条件授权（ABAC）+ 行级安全（RLS）

**RBAC**
- DB 驱动的权限解析：`internal/rbac/store.go`（`ResolveMembership` / `RoleHasPermission`），中间件 `internal/interfaces/middleware/rbac.go`（`RequirePermissionFromDB`）。
- 校验通过后向 ctx 写入 `workspace_role` / `workspace_is_owner` / `workspace_permissions`。
- 权限矩阵查询/替换端点：`GET /api/v1/workspaces/:wid/rbac/matrix`、`PUT /api/v1/workspaces/:wid/rbac/roles/:role_slug/permissions`（写需 `system:config`）。

**条件授权（ABAC / grant-rules）**
- 领域包：`internal/application/grant/`（`models.go`、`eval.go`、`service.go`、`handler.go`）。
- 受限 JSON 表达式：逻辑运算 `and/or/not`，比较 `eq/ne/in/contains/gt/lt`；字段白名单 `projectId/type/stateGroup/priority/creatorId/assigneeId/labelId/workspaceId/moduleId/sprintId`；非白名单字段直接报错，字段缺失按“不匹配”保守处理。
- 端点：`GET|POST /api/v1/workspaces/:wid/grant-rules`、`POST /grant-rules/evaluate`、`GET|PATCH|DELETE /grant-rules/:rule_id`、`POST /grant-rules/:rule_id/enable|disable`。

**行级安全（RLS）**
- 迁移：`sql/V26.09.26__rls_and_extensions.sql`（批量 `ENABLE` + `FORCE ROW LEVEL SECURITY`，策略 `USING (tenant_id = get_tenant() OR tenant_id = 1)`）；`sql/V26.10.01__rls_with_check.sql` 补齐写保护 `WITH CHECK`。
- 运行时上下文注入：`internal/infrastructure/persistence/db.go` 的 `WithTenantTx` / `WithTenant` 执行 `SELECT set_tenant($1)` 与 `set_config('app.workspace_id', $1, true)`；`internal/infrastructure/persistence/repository.go` 提供 `PostgresRepo.WithTenantTx`。
- 多租户隔离与连接池协同：`SET LOCAL` 仅在事务内生效，避免池化串号。

### 1.4 审计日志

| 审计类型 | 表 / 服务 | 端点 | 不可变约束 |
|----------|-----------|------|------------|
| 管理操作审计（空间/成员/邀请/项目等） | `audit_logs` / `internal/application/workspace/audit.go` | `GET /api/v1/workspaces/:wid/audit-logs`（需 `audit:read`） | 应用层仅 `INSERT`，未提供更新/删除入口 |
| 权限变更审计（grant/revoke/replace） | `permission_audit_logs` / `internal/application/iam/audit.go`、`sql/V26.11.07__permission_audit.sql` | `GET /api/v1/workspaces/:wid/permission-audit`、`GET .../permission-audit/:id` | 应用层仅 `INSERT`；表含 `before/after/reason/ip/user_agent` |
| 令牌使用审计 | `api_tokens.last_used_at`、`permission_audit_logs` | 同上 | — |

> 注：`audit_logs` / `permission_audit_logs` 目前**没有数据库级触发器禁止 UPDATE/DELETE**（`sql/ydsz-plane-init.sql` 中无相关约束），“只增不改”由应用层保证。若等保要求强不可变，建议补 DB 触发器/只读角色，见第 6 节。

### 1.5 国密算法与信创适配

- 国密适配层：`pkg/crypto/sm.go`（`Signer`/`Hasher`/`Cipher`/`KeyGenerator` 接口、`ProviderStandard`/`ProviderGuomi`、`SetProvider`/`GetHasher`）与 `pkg/crypto/sm_cngm.go`（build tag `cngm`）。
- **现状**：`sm_cngm.go` 中 SM2/SM3/SM4 实现体为注释态骨架；`sm.go` 的 `GetHasher()` 在 `guomi` 分支仍 fallback 到 `SHA256Hasher`。仓库内未发现 `SetProvider(...)` 调用。即“接口与构建骨架已就绪，实际国密算法未启用”，详见第 6 节。
- 文档口径差异：`README.md` 与 `docs/architecture/13-部署运维与可靠性设计.md` §6 写 build tag `gmssl`，而代码实际为 `//go:build cngm`，交付时需以代码为准或统一命名。
- 信创数据库方言：`internal/infrastructure/persistence/dialect.go` 提供 `postgres` / `dameng`(DM8) / `kingbase`(KingbaseES V8) 的占位符、UPSERT（DM8 MERGE）、JSONB 提取、全文检索、数组包含等差异实现，并对 JSONB key 做白名单校验防注入。**现状**：未发现 `GetDialect`/`ParseDialectType` 在主链路被调用，方言层尚未装配到运行时 SQL 生成。
- TLS 国密：按 `docs/architecture/13-部署运维与可靠性设计.md` §6，国密 SSL 由网关层（Tengine/东方通）终结。

### 1.6 DLP 数据防泄漏

- 领域包：`internal/application/dlp/`（`detect.go` 正则+关键词检测；`service.go` 扫描任务；`handler.go` REST）。
- 覆盖类别：身份证、银行卡、手机号、邮箱、密码/密钥、API Key、地址、护照、营业执照、自定义；严重级别 critical/high/medium/low。
- 端点（`router.go` `RegisterDLPRoutes`）：`GET /dlp/findings|jobs|jobs/:job_id|jobs/:job_id/report|rules`、`POST /dlp/check|jobs|jobs/:job_id/run|findings/:id/resolve`；读需 `workspace:read`，写需 `workspace:update`。

### 1.7 DLQ 死信队列

- 领域包：`internal/application/dlq/`（`service.go`/`handler.go`/`consumer.go`）。
- 语义：worker 消费 RabbitMQ `plane.dlx` 死信，元数据落 `dlq_events`；管理端“出站重放”把事件重新插入 `domain_events`（outbox）由 worker 重发。
- 端点：`GET /api/v1/workspaces/:wid/admin/dlq`、`POST /admin/dlq/:id/retry`、`DELETE /admin/dlq/:id`、`POST /admin/dlq/cleanup`（需 `audit:read`）。

### 1.8 实时通信（WebSocket / SSE）

| 通道 | 位置 | 鉴权/防护 |
|------|------|-----------|
| 业务实时推送 | `GET /ws/:workspace_id`（`router.go` `RegisterWSRoutes`）→ `internal/infrastructure/ws/hub.go` | `RequireAuth` + 工作空间参数校验；生产强制 Origin 校验（`RequireOriginCheck = env != development`）、每用户/IP/全局连接上限、Redis PubSub 跨节点扇出 |
| CRDT 协同 | `GET /ws-collab/:workspace_id/:doc_id`（`router.go` `RegisterCRDTRoutes`）→ `internal/infrastructure/crdt/hub.go` | **当前未见鉴权中间件**，且 `CheckOrigin` 恒为 `true`，见第 6 节风险项 |
| AI 流式输出 | `internal/application/ai/sse.go`、`internal/infrastructure/llm/stream.go` | 走常规 `/api/v1` 认证路由；`text/event-stream` |

### 1.9 可观测性

- Prometheus：`GET /metrics`（`router.go` `promhttp.Handler()`）；指标定义 `internal/infrastructure/telemetry/metrics.go`、`internal/interfaces/middleware/latency.go`（`plane_http_request_duration_seconds` / `plane_http_requests_total`）、`internal/interfaces/middleware/sli.go`（`plane_api_errors_total`、`plane_api_sli_available_budget`，error_code 不含 PII）。
- OTel：`internal/infrastructure/telemetry/tracing.go`、`gin_middleware.go` 已实现 TracerProvider 与 Gin span 中间件；**当前 `NewEngine` 未装配 `TracingMiddleware`**（中间件链仅 `MetricsMiddleware`），`InitTracerProvider` 亦未见调用，见第 6 节。
- 访问日志：`middleware.AccessLog`（`internal/interfaces/middleware/middleware.go`）结构化记录 method/path/status/latency/request_id/ip；`RequestID` 支持透传上游 `X-Request-ID`。

### 1.10 接入层与部署面

- 中间件链（`router.go` `NewEngine`）：`TrustedHost → SecurityHeaders → CSPNonce → RequestID → Recovery → CORS → CSRF → AccessLog → Latency → MetricsMiddleware → MetricsSLIMiddleware`。
- 安全头（`middleware.SecurityHeaders`）：`X-Content-Type-Options: nosniff`、`X-Frame-Options: SAMEORIGIN`、`Referrer-Policy: strict-origin-when-cross-origin`、`Permissions-Policy`、`Cross-Origin-Opener/Resource-Policy`、CSP `default-src 'none'; frame-ancestors 'self'`；HSTS 由 `security.tls_enabled` 门控。
- CSRF（`middleware/csrf.go`）：双提交 Cookie（`X-CSRF-TOKEN` Cookie + `X-CSRF-Token` 头），令牌为 `HMAC-SHA256(AccessToken, JWTSecret)`，与 Access Token 绑定、随刷新轮换；仅对带 `ydsz_access` Cookie 的状态变更请求生效，WS 升级跳过。
- CORS（`middleware.CORS`）：严格白名单，`Vary: Origin`，拒绝通配符与 credentials 并存（运行期降级 + 日志）。
- Trusted Host（`middleware/trusted_host.go`）：校验 `Host`/`X-Forwarded-Host`，拦截缓存欺骗/重置投毒；空配置跳过，健康检查路径跳过。
- 反向代理与 TLS：`docs/deployments/nginx/web.conf` 提供 API/WS 反代与安全头；`docs/deployments/Dockerfile.api` 以非 root 用户 `ydsz` 运行。

---

## 2. 能力 → 代码 → 端点/配置 索引

| 能力域 | 代码/配置位置 | 端点 / 关键配置 |
|--------|----------------|------------------|
| 中间件链装配 | `internal/interfaces/http/router.go`（`NewEngine`） | 全局 |
| 认证（JWT/刷新/注册） | `internal/application/auth/service.go` | `POST /api/v1/auth/login`、`/refresh`、`/register` |
| OIDC/SAML SSO | `internal/application/auth/oidc.go`、`saml.go`；`internal/interfaces/http/oidc_handlers.go`、`saml_handler.go`、`sso_provider_handlers.go` | `GET /api/v1/auth/oidc/callback`、`GET /api/v1/auth/sso/:wid/providers/:pid/login`、`POST /api/v1/auth/saml/acs`、`GET /api/v1/auth/saml/metadata`、`GET|POST|PATCH|DELETE /api/v1/workspaces/:wid/sso/providers` |
| 密码重置 | `internal/application/auth/password_reset.go` | `POST /api/v1/auth/forgot-password`、`/reset-password` |
| SSO 密钥加密 | `internal/application/auth/secret_cipher.go` | `YDSZ_SSO_SECRET_KEY`（32 字节） |
| API Token | `internal/application/apitoken/token.go`、`service.go` | `/api/v1/me/api-tokens`（GET/POST/DELETE） |
| 三层路由 | `internal/interfaces/http/tiered_router.go` | `/_session/*`、`/_apikeys/*`、`/_public/*` |
| RBAC | `internal/rbac/store.go`、`internal/interfaces/middleware/rbac.go` | `GET /rbac/matrix`、`PUT /rbac/roles/:role_slug/permissions` |
| 条件授权 ABAC | `internal/application/grant/{models,eval,service,handler}.go` | `/api/v1/workspaces/:wid/grant-rules*` |
| RLS | `sql/V26.09.26__rls_and_extensions.sql`、`sql/V26.10.01__rls_with_check.sql`、`internal/infrastructure/persistence/db.go` | 数据库策略 + 连接池上下文 |
| 管理审计 | `internal/application/workspace/audit.go`、`sql/ydsz-plane-init.sql`（`audit_logs`） | `GET /api/v1/workspaces/:wid/audit-logs` |
| 权限审计 | `internal/application/iam/audit.go`、`handler.go`、`sql/V26.11.07__permission_audit.sql` | `GET /api/v1/workspaces/:wid/permission-audit[/:id]` |
| DLP | `internal/application/dlp/{detect,service,handler}.go` | `/api/v1/workspaces/:wid/dlp/*` |
| DLQ | `internal/application/dlq/{service,handler,consumer}.go` | `/api/v1/workspaces/:wid/admin/dlq*` |
| WebSocket | `internal/infrastructure/ws/hub.go`、`internal/infrastructure/crdt/hub.go` | `/ws/:workspace_id`、`/ws-collab/:workspace_id/:doc_id` |
| SSE | `internal/application/ai/sse.go`、`internal/infrastructure/llm/stream.go` | `/api/v1/ai/*`（流式端点） |
| 国密适配 | `pkg/crypto/sm.go`、`pkg/crypto/sm_cngm.go` | build tag `cngm` |
| 信创方言 | `internal/infrastructure/persistence/dialect.go` | 方言接口（未装配，见第 6 节） |
| 可观测性 | `internal/infrastructure/telemetry/{metrics,tracing,gin_middleware}.go`、`internal/interfaces/middleware/{latency,sli}.go` | `GET /metrics` |
| 安全头/CORS/CSRF/Host | `internal/interfaces/middleware/{middleware,csrf,trusted_host}.go`、`internal/config/config.go` | `security.allowed_hosts`、`security.tls_enabled`、`cors.allowed_origins` |
| 部署物料 | `docs/deployments/docker-compose.yml`、`Dockerfile.api`、`Dockerfile.web`、`nginx/web.conf` | Docker Compose / nginx |

---

## 3. 部署加固清单

> 环境变量统一前缀 `YDSZ_`，嵌套键经 Viper replacer 展开（详见 `internal/config/config.go` `Load` 注释与 `.env.example`）。
> 生产环境强制校验见 `internal/config/config.go` `validate()`：`YDSZ_DATABASE_URL`、`YDSZ_STORAGE_SECRET_KEY` 必填；`server.env=production` 时 `YDSZ_AUTH_JWT_SECRET` 必填且不得以 `dev-` 开头。

### 3.1 TLS 与接入

- [ ] 由边缘（nginx/网关）终止 TLS，启用 `security.tls_enabled=true` 使 API 下发 HSTS（`max-age=63072000; includeSubDomains; preload`）。
- [ ] 禁用 TLS 1.0/1.1，优先 TLS 1.2+；国密场景由 Tengine/东方通终结 SM2/SM4 证书（见 `docs/architecture/13-部署运维与可靠性设计.md` §6）。
- [ ] 配置可信 Host 白名单（`security.allowed_hosts`），否则 `TrustedHost` 不生效。
- [ ] 限制 CORS 来源（`cors.allowed_origins`）；禁止 `*` 与 `cors.allow_credentials=true` 并存（配置校验会拒绝）。

### 3.2 密钥与轮换

- [ ] `YDSZ_AUTH_JWT_SECRET`：≥32 字节强随机（`openssl rand -hex 32`）；轮换窗口内会使既有 access/refresh 失效，需规划停机或灰度。
- [ ] `YDSZ_SSO_SECRET_KEY`：必须恰好 32 字节；当前为单密钥实现（`secret_cipher.go`），文件注释提及“新旧密钥共存轮换窗口”但代码未提供双密钥/灰度解密，密钥轮换需整体替换并规划不可用窗口。
- [ ] 数据库/Redis/RabbitMQ/MinIO 口令不得使用仓库/Compose 中的开发默认值；生产通过 Vault/K8s Secret 注入。
- [ ] `make dev-secrets`（`cmd/dev_secrets`）仅用于本地，禁止写入生产。

### 3.3 密码策略与会话

- [ ] 现行密码策略为 bcrypt(cost 12) + 长度 ≥8；如需满足更强基线（复杂度、历史密码、锁定），需在 `internal/application/auth/service.go` 增加规则并补测试。
- [ ] 登录/刷新/注册/密码重置已按 IP 限流（默认 `auth.login_rate_limit_per=200`），生产建议下调至 5–10；注意 NAT 误伤。
- [ ] 会话 TTL：`auth.access_token_ttl` 默认 15m、`auth.refresh_token_ttl` 默认 720h；高风险场景缩短 refresh TTL 并依赖家族轮换/吊销。
- [ ] 定期执行 `CleanupExpiredFamilies`（清理 7 天前家族记录，`internal/application/auth/service.go`）。

### 3.4 备份与恢复

- [ ] PostgreSQL：每日全量（`pg_dump` 或物理快照）+ WAL 归档，异地保留 30 天；备份后做 `pg_restore --list` 完整性检查（`docs/architecture/13-部署运维与可靠性设计.md` §3）。
- [ ] Redis：AOF；MinIO：每日异地同步；ES：每日快照（可从 PG 重建兜底）。
- [ ] 离线环境使用 `scripts/airgap/backup.sh` 打包并生成 sha256，恢复前用 `scripts/airgap/restore-verify.sh` 校验。
- [ ] 每季度做一次“恢复到全新环境”演练并记录 RTO。

### 3.5 air-gapped / 信创注意事项

- [ ] 仓库当前**没有 Helm chart，也没有自动化镜像导入脚本**（见第 6 节）；离线交付需按 `docs/deployments/` 的 Dockerfile/Compose 手动构建与搬运镜像（`docker save` / `docker load`）。
- [ ] 镜像需覆盖 amd64/arm64 双架构，基础镜像使用 openEuler/麒麟变体（`docs/architecture/13-部署运维与可靠性设计.md` §6）。
- [ ] 达梦/人大金仓：先在目标库跑全量迁移与集成测试，再切换连接与方言。
- [ ] 国密：确认使用 `cngm` build tag 且 SM 实现真正启用（当前为骨架，见第 6 节）；TLS 国密在网关终结。
- [ ] 数据库备份/恢复脚本在离线环境需使用目标库对应的 `pg_dump`/达梦 DMRMAN 等原生工具。

---

## 4. 等保 2.0 三级对照表

> 对照 GB/T 22239-2019《信息安全技术 网络安全等级保护基本要求》三级相关控制项；“证据位置”均可在本仓库复核。

| 控制项 | 本项目实现 | 证据位置 |
|--------|------------|----------|
| 身份鉴别（双因子/口令/鉴别信息保护） | 密码 bcrypt(cost 12) + 长度 ≥8；登录/刷新限流；JWT 带 `iss` 校验；OIDC（PKCE S256 + state）/ SAML SSO；API Token 仅存 SHA-256 hash、支持 scope 与过期；预留 TOTP（未实现） | `internal/application/auth/service.go`、`oidc.go`、`saml.go`、`password_reset.go`、`internal/application/apitoken/token.go`、`internal/config/config.go` |
| 访问控制（最小授权/默认拒绝/权限分离） | 三层路由（Session/APIKey/Public）差异化凭证；`RequirePermissionFromDB` 基于 DB 权限点默认拒绝；grant-rules ABAC 条件约束（字段白名单）；RLS `FORCE ROW LEVEL SECURITY` + `tenant_id` 隔离；项目按 workspace 维度查询，跨空间资源返回 404 | `internal/interfaces/http/tiered_router.go`、`internal/interfaces/middleware/rbac.go`、`internal/application/grant/eval.go`、`sql/V26.09.26__rls_and_extensions.sql`、`sql/V26.10.01__rls_with_check.sql`、`internal/application/workspace/project.go` |
| 安全审计（审计记录/保护/留存） | `audit_logs`（管理操作）与 `permission_audit_logs`（权限变更，含 before/after/reason/ip/ua）；request_id 贯穿；访问日志与 Prometheus 指标；审计仅 INSERT | `internal/application/workspace/audit.go`、`internal/application/iam/audit.go`、`sql/V26.11.07__permission_audit.sql`、`sql/ydsz-plane-init.sql`、`internal/interfaces/middleware/middleware.go` |
| 数据完整性（传输/存储/备份） | TLS 由边缘终止 + HSTS；密码哈希；乐观锁 + 事务；备份校验（`scripts/airgap/restore-verify.sh`）；写保护 `WITH CHECK` RLS | `internal/interfaces/middleware/middleware.go`、`internal/application/auth/service.go`、`sql/V26.10.01__rls_with_check.sql`、`docs/architecture/13-部署运维与可靠性设计.md` |
| 数据保密性（存储加密/加密算法） | SSO client_secret AES-256-GCM 落库；国密 SM2/3/4 接口与 `cngm` 构建骨架（**实现未启用**）；达梦/人大金仓方言层（**未装配**）；字段级脱敏 DLP | `internal/application/auth/secret_cipher.go`、`pkg/crypto/sm.go`、`pkg/crypto/sm_cngm.go`、`internal/infrastructure/persistence/dialect.go`、`internal/application/dlp/detect.go` |
| 入侵防范（边界/恶意代码/租户隔离） | 限流、安全头、CSP nonce、CSRF 双提交、TrustedHost、WebSocket Origin 校验、RLS 多租户隔离、容器非 root 运行 | `internal/interfaces/middleware/{middleware,csrf,trusted_host}.go`、`internal/infrastructure/ws/hub.go`、`docs/deployments/Dockerfile.api` |
| 个人信息保护（可选增强） | DLP 识别身份证/银行卡/手机号等并脱敏展示；权限审计记录操作者 | `internal/application/dlp/detect.go`、`internal/application/iam/audit.go` |

---

## 5. 运维与取证速查

- 指标：`GET /metrics`（Prometheus），关键指标 `plane_http_requests_total`、`plane_http_request_duration_seconds`、`plane_api_errors_total`、`plane_api_sli_available_budget`。
- 健康：`GET /healthz`、`/readyz`、`/_public/healthz`、`/_public/readyz`。
- 审计查询：`GET /api/v1/workspaces/:wid/audit-logs`（`audit:read`）、`GET /api/v1/workspaces/:wid/permission-audit`（`workspace:read`）。
- 死信：`GET /api/v1/workspaces/:wid/admin/dlq`（`audit:read`）。
- 备份/恢复：`scripts/airgap/README.md`。
- 依赖安全：`make security-scan`（SQL 拼接门禁）、`govulncheck ./...`、CI 中 CodeQL/govulncheck（见 `.github/workflows/`）。

---

## 6. 已知差距与整改建议

以下为本专章编写过程中核实到的“文档声明 vs 代码现状”差异，建议在等保测评前完成整改或形成书面风险接受。

1. **Helm / 离线镜像导入未工具化**：仓库无 `Chart.yaml`/`values.yaml`，也无 `docker save/load` 或镜像清单导入脚本；`docs/optimization/S21-竞品借鉴与参考意义_2026-12-01.md` 亦记录“用户手册已提及离线镜像，但未工具化”。本仓库新增的 `scripts/airgap/` 仅覆盖备份/恢复校验，镜像导入仍需人工按 `docs/deployments/` 执行。
2. **OTel 未装配**：`internal/infrastructure/telemetry/tracing.go`、`gin_middleware.go` 已实现，但 `NewEngine` 未调用 `TracingMiddleware`，`cmd/api/main.go` 未见 `InitTracerProvider`。当前仅有 Prometheus 指标与 zap 日志。
3. **国密算法为骨架**：`pkg/crypto/sm_cngm.go` 的 SM2/SM3/SM4 实现体被注释；`GetHasher()` 在 `guomi` 分支仍返回 `SHA256Hasher`；全仓未见 `crypto.SetProvider(...)` 调用。若等保/信创要求实际启用 SM 算法，需补齐实现、依赖（`github.com/tjfoc/gmsm`）与运行时装配。
4. **信创方言未装配**：`internal/infrastructure/persistence/dialect.go` 提供接口，但未发现主链路调用 `GetDialect`/`ParseDialectType`，SQL 仍以 PostgreSQL 语法为主。达梦/金仓交付前需完成装配与全量回归。
5. **审计表缺少数据库级不可变约束**：`audit_logs`/`permission_audit_logs` 无禁止 UPDATE/DELETE 的触发器或只读角色授权，“只增不改”仅由应用层保证。建议增加触发器或独立只读账号。
6. **`/ws-collab/:workspace_id/:doc_id` 鉴权与 Origin 校验缺失**：`router.go` `RegisterCRDTRoutes` 直接注册在引擎上，未挂 `RequireAuth`；`internal/infrastructure/crdt/hub.go` 的 `upgrader.CheckOrigin` 恒为 `true`。存在未授权协同通道风险，建议补齐认证与 Origin 白名单。
7. **无账号级锁定**：仅登录 IP 限流（`auth.login_rate_limit_per`），未实现“连续失败 N 次锁定账号”（`docs/architecture/06-权限与安全设计.md` §2 有该描述但代码未落地）。
8. **build tag 口径不一致**：代码为 `cngm`，README/文档 13 写 `gmssl`，交付文档需统一。
9. **`docs/ops/` 目录缺失**：`docs/architecture/13-部署运维与可靠性设计.md` §7 列出部署/升级/备份 SOP 目录，但仓库中不存在 `docs/ops/`。
10. **默认开发凭据**：`docs/deployments/docker-compose.yml` 与 `.env.example` 含开发口令/连接串，生产交付必须替换并通过 Secret 注入。
11. **项目级成员白名单未纳入请求鉴权链**：`project_members` 表与 `internal/application/workspace/project_members.go` 维护 private/internal 项目成员，但路由鉴权中间件（`RequirePermissionFromDB`）仅校验工作空间级权限点，核心资源查询未见按 `project_members` 过滤。若“私有项目仅成员可见”是合规硬要求，需在资源访问层补项目成员校验或 RLS 策略。
12. **API Token 前缀常量不一致**：实际前缀为 `ydz_`（`internal/application/apitoken/token.go` `TokenPrefix`），而 `internal/interfaces/middleware/middleware.go` 的 `SessionAuth`/`APIKeyAuth` 内部守卫写死为 `reks_`。当前因两条路径最终都落到 JWT/API Token 解析而功能可用，但日志/审计若按前缀分流会误判，建议统一常量来源。
13. **SSO 密钥轮换未实现**：`secret_cipher.go` 为单密钥 AES-256-GCM，注释中“新旧密钥共存窗口 = 当前 JWT 最大有效期”的设计未落地；真实轮换需补双密钥解密与灰度迁移。

---

## 7. 变更记录

| 日期 | 变更 |
|------|------|
| 2026-12-01 | 建立安全与合规专章（P1-8），完成代码/配置证据索引、部署加固清单与等保 2.0 三级对照；标注已知差距。 |
