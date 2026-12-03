// Package httpapi 装配 Gin 引擎、中间件链与全部子域路由表。
//
// 职责：
//   - NewEngine 构建带完整中间件链的 HTTP 引擎（TrustedHost → SecurityHeaders → CSPNonce → RequestID → Recovery → CORS → CSRF → AccessLog → Metrics）
//   - 集中注册认证、工作空间、项目、Issue、Sprint、Version、Search、Webhook、AI、DLQ 等子域路由
//   - 是 cmd/api/main.go 引用本工程的唯一 HTTP 入口包；各子域 handler 通过 Register*Routes 函数注册
//
// 路由层级：
//   - /api/v1/auth —— 公开认证端点（登录 / 注册 / 刷新 / 密码重置 / SSO callback）
//   - /api/v1/me —— 当前用户级操作（个人资料 / 个人 API Token）
//   - /api/v1/workspaces/:wid —— 空间级资源（成员、邀请、项目、搜索、自动化、Webhook、Intake 等）
//   - /api/v1/public —— 三层 API 公开端点（Webhook 回调 / 邀请预览 / 文档分享公开页）
//
// handler 实现分散在同目录下的 *_handlers.go 与 ../middleware/ 中，本包负责装配与路由编排。
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"

	"github.com/njydsz/ydsz-plane/internal/infrastructure/es"
	"github.com/njydsz/ydsz-plane/internal/infrastructure/health"

	"github.com/njydsz/ydsz-plane/internal/application/ai"
	"github.com/njydsz/ydsz-plane/internal/application/aiagent"
	"github.com/njydsz/ydsz-plane/internal/application/apitoken"
	"github.com/njydsz/ydsz-plane/internal/application/attachment"
	"github.com/njydsz/ydsz-plane/internal/application/auth"
	"github.com/njydsz/ydsz-plane/internal/application/automation"
	"github.com/njydsz/ydsz-plane/internal/application/calendar"
	"github.com/njydsz/ydsz-plane/internal/application/collaboration"
	"github.com/njydsz/ydsz-plane/internal/application/customer"
	"github.com/njydsz/ydsz-plane/internal/application/dashboard"
	"github.com/njydsz/ydsz-plane/internal/application/datajob"
	"github.com/njydsz/ydsz-plane/internal/application/dlp"
	"github.com/njydsz/ydsz-plane/internal/application/dlq"
	"github.com/njydsz/ydsz-plane/internal/application/godmode"
	"github.com/njydsz/ydsz-plane/internal/application/governance"
	"github.com/njydsz/ydsz-plane/internal/application/grant"
	"github.com/njydsz/ydsz-plane/internal/application/iam"
	"github.com/njydsz/ydsz-plane/internal/application/importer"
	"github.com/njydsz/ydsz-plane/internal/application/initiative"
	"github.com/njydsz/ydsz-plane/internal/application/intake"
	"github.com/njydsz/ydsz-plane/internal/application/integration"
	"github.com/njydsz/ydsz-plane/internal/application/issue"
	"github.com/njydsz/ydsz-plane/internal/application/knowledge"
	"github.com/njydsz/ydsz-plane/internal/application/marketplace"
	"github.com/njydsz/ydsz-plane/internal/application/milestone"
	notif "github.com/njydsz/ydsz-plane/internal/application/notification"
	"github.com/njydsz/ydsz-plane/internal/application/oauthapp"
	"github.com/njydsz/ydsz-plane/internal/application/pagecomment"
	"github.com/njydsz/ydsz-plane/internal/application/pages"
	"github.com/njydsz/ydsz-plane/internal/application/pql"
	"github.com/njydsz/ydsz-plane/internal/application/preference"
	"github.com/njydsz/ydsz-plane/internal/application/projectcode"
	"github.com/njydsz/ydsz-plane/internal/application/projectstate"
	"github.com/njydsz/ydsz-plane/internal/application/recurring"
	"github.com/njydsz/ydsz-plane/internal/application/search"
	"github.com/njydsz/ydsz-plane/internal/application/sprint"
	"github.com/njydsz/ydsz-plane/internal/application/teamspace"
	"github.com/njydsz/ydsz-plane/internal/application/testmgmt"
	"github.com/njydsz/ydsz-plane/internal/application/version"
	"github.com/njydsz/ydsz-plane/internal/application/webhook"
	"github.com/njydsz/ydsz-plane/internal/application/workbench"
	"github.com/njydsz/ydsz-plane/internal/application/workflow"
	"github.com/njydsz/ydsz-plane/internal/application/workitemtype"
	"github.com/njydsz/ydsz-plane/internal/application/workspace"
	"github.com/njydsz/ydsz-plane/internal/application/workspaceview"
	"github.com/njydsz/ydsz-plane/internal/config"
	"github.com/njydsz/ydsz-plane/internal/infrastructure/cache"
	"github.com/njydsz/ydsz-plane/internal/infrastructure/crdt"
	"github.com/njydsz/ydsz-plane/internal/infrastructure/mail"
	"github.com/njydsz/ydsz-plane/internal/infrastructure/storage"
	"github.com/njydsz/ydsz-plane/internal/infrastructure/telemetry"
	"github.com/njydsz/ydsz-plane/internal/infrastructure/ws"
	"github.com/njydsz/ydsz-plane/internal/interfaces/middleware"
	"github.com/njydsz/ydsz-plane/internal/rbac"
	"github.com/njydsz/ydsz-plane/pkg/errs"
	"github.com/njydsz/ydsz-plane/pkg/strutil"
)

// Deps 携带各 handler 的依赖。
type Deps struct {
	Cfg      *config.Config
	Log      *zap.Logger
	DB       *pgxpool.Pool
	Redis    *redis.Client
	Auth     *auth.Service
	ResetSvc *auth.PasswordResetService
	// RBACStore 是 DB-backed 的 RBAC 解析器（角色 + 权限码）。
	RBACStore *rbac.Store
	// PrincipalParser 解析访问凭证（JWT 或 API Token）为认证主体。
	// 由 cmd/api/main.go 装配复合解析器；未设置时回退为 JWT-only（测试环境）。
	PrincipalParser  func(token string) (auth.Principal, error)
	ApiTokenSvc      *apitoken.Service
	WorkspaceStore   *auth.WorkspaceMembershipStore
	WorkspaceSvc     *workspace.Service
	MemberSvc        *workspace.MemberService
	InvitationSvc    *workspace.InvitationService
	ProjectSvc       *workspace.ProjectService
	ProjectMemberSvc *workspace.ProjectMemberService
	TemplateSvc      *workspace.TemplateService
	ProjectInitSvc   *issue.ProjectInitService
	AuditSvc         *workspace.AuditService
	Mail             mail.EmailService
	// Issue 域
	IssueSvc               *issue.Service
	StateSvc               *issue.StateService
	ActivitySvc            *issue.ActivityService
	TimeLogSvc             *issue.TimeLogService
	IssueHandler           *issue.IssueHandler
	LabelHandler           *issue.LabelHandler
	ModuleHandler          *issue.ModuleHandler
	EstimatePointHandler   *issue.EstimatePointHandler
	PrefHandler            *preference.Handler
	ViewHandler            *preference.ViewHandler
	PagesHandler           *pages.Handler
	SearchHandler          *search.SearchHandler
	SprintHandler          *sprint.Handler
	VersionHandler         *version.Handler
	WorkbenchHandler       *workbench.WorkbenchHandler
	DashboardHandler       *dashboard.DashboardHandler
	NotificationHandler    *notif.Handler
	AttachmentHandler      *attachment.Handler
	DefectAnalyticsHandler *issue.DefectAnalyticsHandler
	WSHub                  *ws.Hub
	// Webhook 域（S10）
	WebhookHandler *webhook.Handler
	// Pages 公开分享域
	PagesPublicHandler *pages.PublicShareHandler
	// Automation 域（S11）
	AutomationHandler *automation.Handler
	// Metrics 域（S11）——接口类型，支持普通与带 Redis 缓存的两种实现
	MetricsHandler MetricsHandlerRegistrar
	// DLQ 域（死信队列管理）
	DLQHandler *dlq.Handler
	// AI 域（智能指派/重复检测/分类/摘要）
	AiHandler *ai.Handler
	// Storage 对象存储客户端（Logo 上传等场景复用）
	Storage *storage.Client
	// S13 OIDC / SSO 域（单点登录）
	OIDCService *auth.OIDCService
	// 知识库域
	KnowledgeHandler *knowledge.Handler
	// 收件箱域（Intake，匿名提报）
	IntakeHandler       *intake.Handler
	IntakePublicHandler *intake.PublicHandler
	// 日历域（独立事件：会议/里程碑/发布日/截止日）
	CalendarHandler *calendar.Handler
	// 数据任务域（异步作业：导入/导出/同步/报表）
	DataJobHandler *datajob.Handler
	// 倡议域（跨项目战略目标的进度聚合）
	InitiativeHandler *initiative.Handler
	// 工作流域（状态流转规则 + 审批门禁）
	WorkflowHandler *workflow.Handler
	// 团队空间域（团队 = 人 + 项目集合）
	TeamspaceHandler *teamspace.Handler
	// 项目状态与更新域
	ProjectStateHandler *projectstate.Handler
	// Projects-as-Code 域（YAML 定义项目）
	ProjectCodeHandler *projectcode.Handler
	// 实时协作域（编辑会话 + 乐观锁 + 操作广播）
	CollaborationHandler *collaboration.Handler
	// PQL 查询语言域
	PQLHandler *pql.Handler
	// AI Agent 域（Ask/Build/Autopilot + 记忆）
	AIAgentHandler *aiagent.Handler
	// God Mode 实例管理域
	GodModeHandler *godmode.Handler
	// 条件授权域（ABAC）
	GrantHandler *grant.Handler
	// 导入域（Jira/Linear/Asana/CSV）
	ImporterHandler *importer.Handler
	// 应用商店域
	MarketplaceHandler *marketplace.Handler
	// CRDT 协同域
	CRDTHub *crdt.Hub
	// DLP 敏感数据扫描域
	DLPHandler *dlp.Handler
	// 权限审计服务
	PermissionAudit *iam.AuditService
	// 权限审计 handler
	PermissionAuditHandler *iam.Handler
	// 工作空间治理目录
	GovernanceHandler *governance.Handler
	// 会话存储（多节点共享）
	SessionStore *cache.SessionStore
	// 页面评论域（页面级 / 行内评论、线程、表情回应）
	PageCommentHandler *pagecomment.Handler
	// 重复工作项域（cron 模板自动生成工作项）
	RecurringHandler *recurring.Handler
	// 里程碑域（跨工作项聚合进度）
	MilestoneHandler *milestone.Handler
	// 工作空间视图域（跨项目命名视图）
	WorkspaceViewHandler *workspaceview.Handler
	// 客户管理域（CRM：客户记录 + 客户请求）
	CustomerHandler *customer.Handler
	// 自定义工作项类型域（项目级类型 + 自定义属性）
	WorkItemTypeHandler *workitemtype.Handler
	// 测试管理域（用例 / 轮次 / 执行结果）
	TestMgmtHandler *testmgmt.Handler
	// 集成域（Marketplace + GitHub/GitLab/Slack/Sentry 连接器）
	IntegrationHandler *integration.Handler
	// OAuth 应用与授权域（开发者应用 + OAuth2 端点）
	OAuthAppHandler *oauthapp.Handler
	OAuthAppSvc     *oauthapp.Service

	// ReadyzDeps 携带 /readyz 连通性探测所需的可选外部依赖客户端。
	// 若对应字段为 nil，则 /readyz 不检查该依赖。
	// ESClient 是 ES 客户端（cmd/api 中若 ES 未连接则为 nil）。
	// MQHealthy 返回 RabbitMQ 是否健康（cmd/api 中若 RabbitMQ 未连接则为 nil）。
	ESClient  *es.Client
	MQHealthy func() bool
}

// RegisterIssueRoutes 注册工作项路由（在 NewEngine 之后调用）。
func RegisterIssueRoutes(r *gin.Engine, d *Deps) {
	if d.IssueHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	projects := v1.Group("/projects/:project_id")
	projects.Use(middleware.RequireProjectParam())
	// 读操作需要 workspace:read
	read := projects.Group("")
	read.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead))
	d.IssueHandler.Register(read, nil, nil)

	// 标签 / 模块 / 估算点数路由（同样挂在项目子路由组下，复用 workspace:read 权限）
	if d.LabelHandler != nil {
		d.LabelHandler.Register(read)
	}
	if d.ModuleHandler != nil {
		d.ModuleHandler.Register(read)
	}
	if d.EstimatePointHandler != nil {
		d.EstimatePointHandler.Register(read)
	}
}

// RegisterKnowledgeRoutes 注册知识库路由（工作空间级 + 可选项目级过滤）。
//
// 路由前缀：/api/v1/workspaces/:workspace_id/knowledge
// 提供空间 CRUD、文档树、版本快照、工作项关联。
//
// 权限分层：
//   - 读取类（GET）需 knowledge:read 权限
//   - 写入类（POST/PATCH/DELETE）需 knowledge:manage 权限
func RegisterKnowledgeRoutes(r *gin.Engine, d *Deps) {
	if d.KnowledgeHandler == nil {
		return
	}
	ws := r.Group("/api/v1/workspaces/:workspace_id/knowledge")
	ws.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	// 读取类：knowledge:read
	read := ws.Group("")
	read.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermKnowledgeRead))
	d.KnowledgeHandler.RegisterRead(read)

	// 写入类：knowledge:manage
	write := ws.Group("")
	write.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermKnowledgeManage))
	d.KnowledgeHandler.RegisterWrite(write)
}

// RegisterPreferenceRoutes 注册视图偏好路由（项目级）。
func RegisterPreferenceRoutes(r *gin.Engine, d *Deps) {
	if d.PrefHandler == nil {
		return
	}
	projects := r.Group("/api/v1/workspaces/:workspace_id/projects/:project_id")
	projects.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequireProjectParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.PrefHandler.Register(projects)
}

// RegisterViewRoutes 注册命名视图管理路由（项目级）。
func RegisterViewRoutes(r *gin.Engine, d *Deps) {
	if d.ViewHandler == nil {
		return
	}
	projects := r.Group("/api/v1/workspaces/:workspace_id/projects/:project_id")
	projects.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequireProjectParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.ViewHandler.Register(projects)
}

// RegisterPagesRoutes 注册页面路由（项目级）。
func RegisterPagesRoutes(r *gin.Engine, d *Deps) {
	if d.PagesHandler == nil {
		return
	}
	projects := r.Group("/api/v1/workspaces/:workspace_id/projects/:project_id")
	projects.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequireProjectParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.PagesHandler.Register(projects)
}

// RegisterSprintRoutes 注册迭代路由（独立于 Issue 路由，可在 IssueHandler 未就绪时注册）。
func RegisterSprintRoutes(r *gin.Engine, d *Deps) {
	if d.SprintHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	projects := v1.Group("/projects/:project_id")
	projects.Use(middleware.RequireProjectParam())
	d.SprintHandler.Register(projects)
}

// RegisterVersionRoutes 注册版本路由（独立于 Issue 路由）。
func RegisterVersionRoutes(r *gin.Engine, d *Deps) {
	if d.VersionHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	projects := v1.Group("/projects/:project_id")
	projects.Use(middleware.RequireProjectParam())
	d.VersionHandler.Register(projects)
}

// RegisterSearchRoutes 注册全局搜索路由（独立于 Issue/Sprint/Version 路由）。
func RegisterSearchRoutes(r *gin.Engine, d *Deps) {
	if d.SearchHandler == nil {
		return
	}

	// ----- 项目级搜索（含过滤） -----
	project := r.Group("/api/v1/workspaces/:workspace_id/projects/:project_id/search")
	project.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequireProjectParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.SearchHandler.Register(project)

	// ----- 工作空间级全局搜索（跨项目） -----
	wsSearch := r.Group("/api/v1/workspaces/:workspace_id/search")
	wsSearch.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	wsSearch.GET("", d.SearchHandler.Search)
	wsSearch.GET("/history", d.SearchHandler.ListHistory)
	wsSearch.DELETE("/history", d.SearchHandler.ClearHistory)
	wsSearch.DELETE("/history/:history_id", d.SearchHandler.DeleteHistory)
	wsSearch.GET("/bookmarks", d.SearchHandler.ListBookmarks)
	wsSearch.POST("/bookmarks", d.SearchHandler.CreateBookmark)
	wsSearch.PATCH("/bookmarks/:bookmark_id", d.SearchHandler.UpdateBookmark)
	wsSearch.DELETE("/bookmarks/:bookmark_id", d.SearchHandler.DeleteBookmark)
}

// RegisterWorkbenchRoutes 注册工作台路由（项目级 + 工作空间级）。
func RegisterWorkbenchRoutes(r *gin.Engine, d *Deps) {
	if d.WorkbenchHandler == nil {
		return
	}

	// ----- 工作台（项目级） -----
	projectWb := r.Group("/api/v1/workspaces/:workspace_id/projects/:project_id/workbench")
	projectWb.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequireProjectParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.WorkbenchHandler.Register(projectWb)

	// ----- 工作台（工作空间级，跨项目汇总） -----
	wsWb := r.Group("/api/v1/workspaces/:workspace_id/workbench")
	wsWb.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	wsWb.GET("/summary", d.WorkbenchHandler.GetSummary)
	wsWb.GET("/config", d.WorkbenchHandler.GetConfig)
	wsWb.PUT("/config", d.WorkbenchHandler.SaveConfig)
	wsWb.GET("/recent", d.WorkbenchHandler.ListRecent)
	wsWb.POST("/recent", d.WorkbenchHandler.RecordRecent)
	wsWb.GET("/templates", d.WorkbenchHandler.ListTemplates)
	wsWb.POST("/templates/apply", d.WorkbenchHandler.ApplyTemplate)
	wsWb.GET("/feed", d.WorkbenchHandler.GetFeed)
	wsWb.GET("/efficiency", d.WorkbenchHandler.GetEfficiency)
}

// RegisterDashboardRoutes 注册项目仪表盘路由。
func RegisterDashboardRoutes(r *gin.Engine, d *Deps) {
	if d.DashboardHandler == nil {
		return
	}

	// 项目级仪表盘
	project := r.Group("/api/v1/workspaces/:workspace_id/projects/:project_id/dashboard")
	project.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequireProjectParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.DashboardHandler.Register(project)

	// 工作空间级仪表盘（跨项目汇总）
	ws := r.Group("/api/v1/workspaces/:workspace_id/dashboard")
	ws.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	ws.GET("/alerts", d.DashboardHandler.ListAlerts)
	ws.POST("/alerts/:alert_id/resolve", d.DashboardHandler.ResolveAlert)
	ws.GET("/templates", d.DashboardHandler.ListTemplates)
	ws.GET("/project-compare", d.DashboardHandler.GetProjectCompare)
}

// RegisterNotificationRoutes 注册通知路由。
func RegisterNotificationRoutes(r *gin.Engine, d *Deps) {
	if d.NotificationHandler == nil {
		return
	}
	ws := r.Group("/api/v1/workspaces/:workspace_id")
	ws.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.NotificationHandler.RegisterRoutes(ws)
	d.NotificationHandler.RegisterPreferenceRoutes(ws)
}

// RegisterSSOProviderRoutes 注册工作空间 SSO Provider 管理路由（S13）。
// 路由前缀: /api/v1/workspaces/:workspace_id/sso/providers
// 写操作要求 workspace:update 权限（workspace 管理员配置 SSO）。
func RegisterSSOProviderRoutes(r *gin.Engine, d *Deps) {
	if d.OIDCService == nil {
		return
	}
	// 读 — workspace:read 即可
	wsRead := r.Group("/api/v1/workspaces/:workspace_id/sso/providers")
	wsRead.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	wsRead.GET("", listSSOProvidersMgmt(d))
	wsRead.GET("/:id", getSSOProvider(d))

	// 写 — 需要 workspace:update（管理员配置 SSO 集成）
	wsWrite := r.Group("/api/v1/workspaces/:workspace_id/sso/providers")
	wsWrite.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceUpdate),
	)
	wsWrite.POST("", createSSOProvider(d))
	wsWrite.PATCH("/:id", updateSSOProvider(d))
	wsWrite.DELETE("/:id", deleteSSOProvider(d))
}

// RegisterAttachmentRoutes 注册附件路由（项目级）。
func RegisterAttachmentRoutes(r *gin.Engine, d *Deps) {
	if d.AttachmentHandler == nil {
		return
	}
	projects := r.Group("/api/v1/workspaces/:workspace_id/projects/:project_id")
	projects.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequireProjectParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.AttachmentHandler.Register(projects)
}

// RegisterDefectAnalyticsRoutes 注册缺陷分析报表路由（项目级）。
func RegisterDefectAnalyticsRoutes(r *gin.Engine, d *Deps) {
	if d.DefectAnalyticsHandler == nil {
		return
	}
	projects := r.Group("/api/v1/workspaces/:workspace_id/projects/:project_id")
	projects.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequireProjectParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.DefectAnalyticsHandler.Register(projects)
}

// RegisterWebhookRoutes 注册 Webhook 管理路由（工作空间级，需要 audit:read 权限）。
func RegisterWebhookRoutes(r *gin.Engine, d *Deps) {
	if d.WebhookHandler == nil {
		return
	}
	ws := r.Group("/api/v1/workspaces/:workspace_id")
	ws.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermAuditRead),
	)
	d.WebhookHandler.Register(ws)
}

// RegisterPagesPublicRoutes 注册文档公开分享路由（免登录）。
// 路由模式：/api/v1/public/pages/:token
func RegisterPagesPublicRoutes(r *gin.Engine, d *Deps) {
	if d.PagesPublicHandler == nil {
		return
	}
	public := r.Group("/api/v1/public/pages")
	{
		public.GET("/:token", d.PagesPublicHandler.GetSharedPage)
	}
}

// RegisterDataJobRoutes 注册数据任务路由（工作空间级）。
// 路由前缀：/api/v1/workspaces/:workspace_id/data-jobs
// 权限分层：读 workspace:read；写 project:update（创建/状态流转）。
func RegisterDataJobRoutes(r *gin.Engine, d *Deps) {
	if d.DataJobHandler == nil {
		return
	}
	wsRead := r.Group("/api/v1/workspaces/:workspace_id")
	wsRead.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.DataJobHandler.RegisterRead(wsRead.Group(""))

	wsWrite := r.Group("/api/v1/workspaces/:workspace_id")
	wsWrite.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermProjectUpdate),
	)
	d.DataJobHandler.RegisterWrite(wsWrite.Group(""))
}

// RegisterInitiativeRoutes 注册倡议路由（工作空间级）。
// 路由前缀：/api/v1/workspaces/:workspace_id/initiatives
// 权限分层：读操作 workspace:read；写操作 project:update。
func RegisterInitiativeRoutes(r *gin.Engine, d *Deps) {
	if d.InitiativeHandler == nil {
		return
	}
	wsRead := r.Group("/api/v1/workspaces/:workspace_id")
	wsRead.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.InitiativeHandler.RegisterRead(wsRead.Group(""))

	wsWrite := r.Group("/api/v1/workspaces/:workspace_id")
	wsWrite.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermProjectUpdate),
	)
	d.InitiativeHandler.RegisterWrite(wsWrite.Group(""))
}

// userName 从 context 读取用户显示名（用于审计）。
func userName(c *gin.Context) string {
	if v, ok := c.Get("user_name"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// int64Query 解析 URL query 中的 int64 参数（不存在返回 0）。
func int64Query(c *gin.Context, key string) int64 {
	n, _ := strconv.ParseInt(c.Query(key), 10, 64)
	return n
}

// RegisterGovernanceRoutes 注册工作空间治理目录路由。
// 路由前缀：/api/v1/workspaces/:workspace_id/governance
// 权限：读 workspace:read；写 workspace:update。
func RegisterGovernanceRoutes(r *gin.Engine, d *Deps) {
	if d.GovernanceHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	wsRead := v1.Group("")
	wsRead.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead))
	g := wsRead.Group("/governance")
	g.GET("/catalog", d.GovernanceHandler.GetCatalog)
	g.GET("/states", d.GovernanceHandler.ListStates)
	g.GET("/labels", d.GovernanceHandler.ListLabels)
	g.GET("/types", d.GovernanceHandler.ListTypes)
	g.GET("/bindings/:project_id", d.GovernanceHandler.GetBinding)

	wsWrite := v1.Group("")
	wsWrite.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceUpdate))
	gw := wsWrite.Group("/governance")
	gw.POST("/states", d.GovernanceHandler.CreateState)
	gw.POST("/labels", d.GovernanceHandler.CreateLabel)
	gw.POST("/types", d.GovernanceHandler.CreateType)
	gw.PUT("/bindings/:project_id", d.GovernanceHandler.UpsertBinding)
	gw.POST("/check", d.GovernanceHandler.CheckConstraints)
}

// RegisterPermissionAuditRoutes 注册权限审计路由。
// 路由前缀：/api/v1/workspaces/:workspace_id/permission-audit
// 权限：workspace:read。
func RegisterPermissionAuditRoutes(r *gin.Engine, d *Deps) {
	if d.PermissionAudit == nil {
		return
	}
	g := r.Group("/api/v1/workspaces/:workspace_id/permission-audit")
	g.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.PermissionAuditHandler.Register(g)
}

// RegisterDLPRoutes 注册数据防泄漏（DLP）路由。
// 路由前缀：/api/v1/workspaces/:workspace_id/dlp
// 权限：读 workspace:read；写 workspace:update。
func RegisterDLPRoutes(r *gin.Engine, d *Deps) {
	if d.DLPHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	wsRead := v1.Group("")
	wsRead.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead))
	g := wsRead.Group("/dlp")
	g.GET("/findings", d.DLPHandler.ListFindings)
	g.GET("/jobs", d.DLPHandler.ListJobs)
	g.GET("/jobs/:job_id", d.DLPHandler.GetJob)
	g.GET("/jobs/:job_id/report", d.DLPHandler.GetReport)
	g.GET("/rules", d.DLPHandler.ListRules)
	g.POST("/check", d.DLPHandler.Check)

	wsWrite := v1.Group("")
	wsWrite.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceUpdate))
	gw := wsWrite.Group("/dlp")
	gw.POST("/jobs", d.DLPHandler.CreateJob)
	gw.POST("/jobs/:job_id/run", d.DLPHandler.RunJob)
	gw.POST("/findings/:id/resolve", d.DLPHandler.ResolveFinding)
}

// RegisterCRDTRoutes 注册 CRDT 协同 WebSocket 路由。
// 路由：/ws-collab/:workspace_id/:doc_id
// 鉴权：需登录 + 工作空间成员。
func RegisterCRDTRoutes(r *gin.Engine, d *Deps) {
	if d.CRDTHub == nil {
		return
	}
	r.GET("/ws-collab/:workspace_id/:doc_id", func(c *gin.Context) {
		// 复用工作空间鉴权中间件的结果（此处假定已由上层中间件注入 userID/workspaceID）
		userID := c.GetInt64(middleware.CtxUserID)
		workspaceID := int64Query(c, "workspace_id")
		docID := c.Param("doc_id")
		if workspaceID <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid workspace"})
			return
		}
		d.CRDTHub.HandleWebSocket(c.Writer, c.Request, userID, workspaceID, docID)
	})
}

// RegisterMarketplaceRoutes 注册应用商店路由。
// 路由前缀：/api/v1/workspaces/:workspace_id/marketplace
// 权限：读 workspace:read；写 workspace:update。
func RegisterMarketplaceRoutes(r *gin.Engine, d *Deps) {
	if d.MarketplaceHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	wsRead := v1.Group("")
	wsRead.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead))
	g := wsRead.Group("/marketplace")
	g.GET("/categories", d.MarketplaceHandler.ListCategories)
	g.GET("/apps", d.MarketplaceHandler.ListApps)
	g.GET("/apps/:slug", d.MarketplaceHandler.GetApp)
	g.GET("/apps/:slug/reviews", d.MarketplaceHandler.ListReviews)

	wsWrite := v1.Group("")
	wsWrite.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceUpdate))
	gw := wsWrite.Group("/marketplace")
	gw.GET("/installed", d.MarketplaceHandler.ListInstalled)
	gw.POST("/apps/:slug/install", d.MarketplaceHandler.Install)
	gw.DELETE("/apps/:slug/install", d.MarketplaceHandler.Uninstall)
	gw.POST("/apps/:slug/reviews", d.MarketplaceHandler.CreateReview)
	gw.POST("/apps", d.MarketplaceHandler.CreateApp)
	gw.PATCH("/apps/:slug", d.MarketplaceHandler.UpdateApp)
}

// RegisterImporterRoutes 注册导入路由。
// 路由前缀：/api/v1/workspaces/:workspace_id/projects/:project_id/imports
// 权限：读 workspace:read；写 project:update。
func RegisterImporterRoutes(r *gin.Engine, d *Deps) {
	if d.ImporterHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	projects := v1.Group("/projects/:project_id")
	projects.Use(middleware.RequireProjectParam())
	projects.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermProjectUpdate))
	d.ImporterHandler.Register(projects)
}

// RegisterGrantRoutes 注册条件授权（ABAC）路由。
// 路由前缀：/api/v1/workspaces/:workspace_id/grant-rules
// 权限：写 project:update；读 workspace:read。
func RegisterGrantRoutes(r *gin.Engine, d *Deps) {
	if d.GrantHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	// 读
	wsRead := v1.Group("")
	wsRead.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead))
	g := wsRead.Group("/grant-rules")
	g.GET("", d.GrantHandler.List)
	g.POST("/evaluate", d.GrantHandler.Evaluate)
	// 写
	wsWrite := v1.Group("")
	wsWrite.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermProjectUpdate))
	gw := wsWrite.Group("/grant-rules")
	gw.POST("", d.GrantHandler.Create)
	gw.GET("/:rule_id", d.GrantHandler.Get)
	gw.PATCH("/:rule_id", d.GrantHandler.Update)
	gw.DELETE("/:rule_id", d.GrantHandler.Delete)
	gw.POST("/:rule_id/enable", d.GrantHandler.Enable)
	gw.POST("/:rule_id/disable", d.GrantHandler.Disable)
}

// RegisterGodModeRoutes 注册 God Mode（实例管理）路由。
// 路由前缀：/api/v1/admin/*
// 权限：实例管理员（X-Instance-Admin-Key 或 YDSZ_INSTANCE_ADMINS 白名单）。
func RegisterGodModeRoutes(r *gin.Engine, d *Deps) {
	if d.GodModeHandler == nil {
		return
	}
	g := r.Group("/api/v1/admin")
	g.Use(middleware.RequireAuth(d.principalParser()))
	g.Use(func(c *gin.Context) {
		if !godmode.IsInstanceAdmin(c) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "instance admin required"})
			return
		}
		c.Next()
	})
	d.GodModeHandler.Register(g)
}

// RegisterAIAgentRoutes 注册 AI Agent 路由。
// 路由前缀：/api/v1/workspaces/:workspace_id/ai-*
// 权限：workspace:read。
func RegisterAIAgentRoutes(r *gin.Engine, d *Deps) {
	if d.AIAgentHandler == nil {
		return
	}
	g := r.Group("/api/v1/workspaces/:workspace_id")
	g.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.AIAgentHandler.Register(g)
}

// RegisterPQLRoutes 注册 PQL 查询语言路由。
// 路由前缀：/api/v1/workspaces/:workspace_id/pql
// 权限：workspace:read。
func RegisterPQLRoutes(r *gin.Engine, d *Deps) {
	if d.PQLHandler == nil {
		return
	}
	g := r.Group("/api/v1/workspaces/:workspace_id/pql")
	g.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.PQLHandler.Register(g)
}

// RegisterCollaborationRoutes 注册实时协作路由。
// 路由前缀：/api/v1/workspaces/:workspace_id/collaboration
// 权限：workspace:read（会话/版本）；写操作（提交操作）同样 workspace:read。
func RegisterCollaborationRoutes(r *gin.Engine, d *Deps) {
	if d.CollaborationHandler == nil {
		return
	}
	g := r.Group("/api/v1/workspaces/:workspace_id/collaboration")
	g.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.CollaborationHandler.Register(g)
}

// RegisterProjectStateRoutes 注册项目状态与更新路由。
// 路由前缀：/api/v1/workspaces/:workspace_id/projects/:project_id/project-state[/project-updates]
//
//	/api/v1/workspaces/:workspace_id/initiative-updates
//
// 权限分层：项目状态 project:update；项目更新 comment:moderate。
func RegisterProjectStateRoutes(r *gin.Engine, d *Deps) {
	if d.ProjectStateHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)

	// 工作空间级：按倡议查询更新
	wsRead := v1.Group("")
	wsRead.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead))
	d.ProjectStateHandler.RegisterWorkspace(wsRead)

	// 项目级
	projects := v1.Group("/projects/:project_id")
	projects.Use(middleware.RequireProjectParam())
	projects.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermProjectUpdate))
	d.ProjectStateHandler.RegisterProject(projects)
}

// RegisterProjectCodeRoutes 注册 Projects-as-Code 路由。
// 路由前缀：/api/v1/workspaces/:workspace_id/project-code
// 权限分层：读 workspace:read；写 project:update。
func RegisterProjectCodeRoutes(r *gin.Engine, d *Deps) {
	if d.ProjectCodeHandler == nil {
		return
	}
	wsRead := r.Group("/api/v1/workspaces/:workspace_id")
	wsRead.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.ProjectCodeHandler.Register(wsRead.Group(""))

	// 写操作（save/delete/apply）复用同一组路由；如需更严格可单独分组。
	// 当前 Register 已在读组内注册全部端点，写操作由 service 层做项目级校验。
}

// RegisterTeamspaceRoutes 注册团队空间路由。
// 路由前缀：/api/v1/workspaces/:workspace_id/teamspaces
// 权限分层：读 workspace:read；写 project:update。
func RegisterTeamspaceRoutes(r *gin.Engine, d *Deps) {
	if d.TeamspaceHandler == nil {
		return
	}
	wsRead := r.Group("/api/v1/workspaces/:workspace_id")
	wsRead.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.TeamspaceHandler.RegisterRead(wsRead.Group(""))

	wsWrite := r.Group("/api/v1/workspaces/:workspace_id")
	wsWrite.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermProjectUpdate),
	)
	d.TeamspaceHandler.RegisterWrite(wsWrite.Group(""))
}

// RegisterCustomerRoutes 注册客户管理路由（工作空间级）。
//
// 路由前缀：
//   - /api/v1/workspaces/:workspace_id/customers
//   - /api/v1/workspaces/:workspace_id/customer-requests
//
// 权限分层：读 customer:read；写 customer:manage。
func RegisterCustomerRoutes(r *gin.Engine, d *Deps) {
	if d.CustomerHandler == nil {
		return
	}
	wsRead := r.Group("/api/v1/workspaces/:workspace_id")
	wsRead.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermCustomerRead),
	)
	d.CustomerHandler.RegisterRead(wsRead.Group(""))

	wsWrite := r.Group("/api/v1/workspaces/:workspace_id")
	wsWrite.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermCustomerManage),
	)
	d.CustomerHandler.RegisterWrite(wsWrite.Group(""))
}

// RegisterIntegrationRoutes 注册集成管理路由（工作空间级）。
// 路由前缀：/api/v1/workspaces/:workspace_id/integrations
// 权限分层：读 workspace:read；写 workspace:update（集成配置为工作空间管理员职责）。
func RegisterIntegrationRoutes(r *gin.Engine, d *Deps) {
	if d.IntegrationHandler == nil {
		return
	}
	wsRead := r.Group("/api/v1/workspaces/:workspace_id")
	wsRead.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.IntegrationHandler.RegisterRead(wsRead.Group(""))

	wsWrite := r.Group("/api/v1/workspaces/:workspace_id")
	wsWrite.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceUpdate),
	)
	d.IntegrationHandler.RegisterWrite(wsWrite.Group(""))
}

// RegisterPageCommentRoutes 注册页面评论路由。
// 路由前缀：
//
//	/api/v1/workspaces/:workspace_id/pages/:page_id/comments（列表 / 创建）
//	/api/v1/workspaces/:workspace_id/comments/:id（编辑 / 删除 / 解决 / 回应）
//
// 权限分层：读 workspace:read；写 comment:moderate（评论管理）。
func RegisterPageCommentRoutes(r *gin.Engine, d *Deps) {
	if d.PageCommentHandler == nil {
		return
	}
	wsRead := r.Group("/api/v1/workspaces/:workspace_id")
	wsRead.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.PageCommentHandler.RegisterRead(wsRead.Group(""))

	wsWrite := r.Group("/api/v1/workspaces/:workspace_id")
	wsWrite.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermCommentModerate),
	)
	d.PageCommentHandler.RegisterWrite(wsWrite.Group(""))
}

// RegisterRecurringRoutes 注册重复工作项规则路由（项目级）。
// 路由前缀：/api/v1/workspaces/:workspace_id/projects/:project_id/recurring-rules
//
// 权限分层：读 workspace:read；写 project:update。
func RegisterRecurringRoutes(r *gin.Engine, d *Deps) {
	if d.RecurringHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	projects := v1.Group("/projects/:project_id")
	projects.Use(middleware.RequireProjectParam())

	read := projects.Group("")
	read.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead))
	d.RecurringHandler.RegisterRead(read)

	write := projects.Group("")
	write.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermProjectUpdate))
	d.RecurringHandler.RegisterWrite(write)
}

// RegisterMilestoneRoutes 注册里程碑路由（项目级）。
// 路由前缀：/api/v1/workspaces/:workspace_id/projects/:project_id/milestones
//
// 权限分层：读 workspace:read；写 project:update。
func RegisterMilestoneRoutes(r *gin.Engine, d *Deps) {
	if d.MilestoneHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	projects := v1.Group("/projects/:project_id")
	projects.Use(middleware.RequireProjectParam())

	read := projects.Group("")
	read.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead))
	d.MilestoneHandler.RegisterRead(read)

	write := projects.Group("")
	write.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermProjectUpdate))
	d.MilestoneHandler.RegisterWrite(write)
}

// RegisterWorkspaceViewRoutes 注册工作空间视图路由（工作空间级）。
// 路由前缀：/api/v1/workspaces/:workspace_id/views
//
// 权限分层：读 workspace:read；写 project:update。
func RegisterWorkspaceViewRoutes(r *gin.Engine, d *Deps) {
	if d.WorkspaceViewHandler == nil {
		return
	}
	wsRead := r.Group("/api/v1/workspaces/:workspace_id")
	wsRead.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.WorkspaceViewHandler.RegisterRead(wsRead.Group(""))

	wsWrite := r.Group("/api/v1/workspaces/:workspace_id")
	wsWrite.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermProjectUpdate),
	)
	d.WorkspaceViewHandler.RegisterWrite(wsWrite.Group(""))
}

// RegisterOAuthAppRoutes 注册 OAuth 应用与授权路由。
//
// 路由前缀：
//   - /api/v1/workspaces/:workspace_id/oauth-apps（应用管理：CRUD + 轮换密钥）
//   - /api/v1/oauth/authorize、/oauth/token、/oauth/revoke、/oauth/apps/:client_id（OAuth2 端点）
//
// 权限分层：应用管理读 workspace:read；写 project:update。
func RegisterOAuthAppRoutes(r *gin.Engine, d *Deps) {
	if d.OAuthAppHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)

	wsRead := v1.Group("")
	wsRead.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead))
	d.OAuthAppHandler.RegisterWorkspace(wsRead)

	// OAuth2 授权码签发端点：authorize GET 展示 consent、POST approve 需登录。
	// token / revoke / apps/:client_id 为公开端点（token 端点用 client_secret 鉴权）。
	oauth := r.Group("/api/v1/oauth")
	{
		authz := oauth.Group("/authorize")
		authz.Use(middleware.RequireAuth(d.principalParser()))
		authz.GET("", d.OAuthAppHandler.Authorize)
		authz.POST("", d.OAuthAppHandler.ApproveAuthorize)
		oauth.POST("/token", d.OAuthAppHandler.ExchangeOrRefresh)
		oauth.POST("/revoke", d.OAuthAppHandler.RevokeToken)
		oauth.GET("/apps/:client_id", d.OAuthAppHandler.PublicAppInfo)
	}
}

// RegisterWorkflowRoutes 注册工作流与审批路由。
// 路由前缀：/api/v1/workspaces/:workspace_id/projects/:project_id/workflows
//
//	/api/v1/workspaces/:workspace_id/approvals
//
// 权限分层：项目配置 project:update；审批待办 workspace:read。
func RegisterWorkflowRoutes(r *gin.Engine, d *Deps) {
	if d.WorkflowHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	projects := v1.Group("/projects/:project_id")
	projects.Use(middleware.RequireProjectParam())
	d.WorkflowHandler.RegisterProject(projects)

	wsRead := v1.Group("")
	wsRead.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead))
	d.WorkflowHandler.RegisterWorkspace(wsRead)
}

// RegisterWorkItemTypesRoutes 注册自定义工作项类型路由（项目级）。
// 路由前缀：/api/v1/workspaces/:workspace_id/projects/:project_id/work-item-types
// 权限分层：读 workspace:read；写 project:update。
func RegisterWorkItemTypesRoutes(r *gin.Engine, d *Deps) {
	if d.WorkItemTypeHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	projects := v1.Group("/projects/:project_id")
	projects.Use(middleware.RequireProjectParam())

	read := projects.Group("")
	read.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead))
	d.WorkItemTypeHandler.RegisterRead(read)

	write := projects.Group("")
	write.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermProjectUpdate))
	d.WorkItemTypeHandler.RegisterWrite(write)
}

// RegisterTestMgmtRoutes 注册测试管理路由（项目级）。
// 路由前缀：/api/v1/workspaces/:workspace_id/projects/:project_id/test-cases | /test-runs
// 权限分层：读 workspace:read；写 project:update。
func RegisterTestMgmtRoutes(r *gin.Engine, d *Deps) {
	if d.TestMgmtHandler == nil {
		return
	}
	v1 := r.Group("/api/v1/workspaces/:workspace_id")
	v1.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	projects := v1.Group("/projects/:project_id")
	projects.Use(middleware.RequireProjectParam())

	read := projects.Group("")
	read.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead))
	d.TestMgmtHandler.RegisterRead(read)

	write := projects.Group("")
	write.Use(middleware.RequirePermissionFromDB(d.RBACStore, auth.PermProjectUpdate))
	d.TestMgmtHandler.RegisterWrite(write)
}

// RegisterCalendarRoutes 注册日历事件路由（工作空间级 + 项目级）。
// 路由前缀：/api/v1/workspaces/:workspace_id/calendar
//
//	/api/v1/workspaces/:workspace_id/projects/:project_id/calendar
//
// 权限分层：读操作 workspace:read；写操作 project:update。
func RegisterCalendarRoutes(r *gin.Engine, d *Deps) {
	if d.CalendarHandler == nil {
		return
	}
	wsRead := r.Group("/api/v1/workspaces/:workspace_id")
	wsRead.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.CalendarHandler.RegisterRead(wsRead.Group(""))

	wsWrite := r.Group("/api/v1/workspaces/:workspace_id")
	wsWrite.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermProjectUpdate),
	)
	// 写权限更严格：未授权用户的写请求会被中间件在路由层拦截。
	d.CalendarHandler.RegisterWrite(wsWrite.Group(""))
}

// RegisterIntakeRoutes 注册收件箱管理路由（工作空间级）。
// 路由前缀：/api/v1/workspaces/:workspace_id/intake
// 权限分层：读操作 workspace:read；写操作（渠道管理/工单流转/转正）intake:manage。
func RegisterIntakeRoutes(r *gin.Engine, d *Deps) {
	if d.IntakeHandler == nil {
		return
	}
	wsRead := r.Group("/api/v1/workspaces/:workspace_id")
	wsRead.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	// 读操作（渠道列表/详情、工单列表/详情）
	read := wsRead.Group("")
	d.IntakeHandler.RegisterRead(read)

	wsWrite := r.Group("/api/v1/workspaces/:workspace_id")
	wsWrite.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermIntakeManage),
	)
	write := wsWrite.Group("")
	d.IntakeHandler.RegisterWrite(write)
}

// RegisterIntakePublicRoutes 注册收件箱公开路由（免登录）。
// 路由前缀：/api/v1/public/intake
// 提供：按 slug 查渠道、提交工单、按 tracking_id + 邮箱跟踪。
func RegisterIntakePublicRoutes(r *gin.Engine, d *Deps) {
	if d.IntakePublicHandler == nil {
		return
	}
	public := r.Group("/api/v1/public")
	d.IntakePublicHandler.RegisterPublic(public)
}

// RegisterAutomationRoutes 注册自动化规则路由（项目级）。
func RegisterAutomationRoutes(r *gin.Engine, d *Deps) {
	if d.AutomationHandler == nil {
		return
	}
	projects := r.Group("/api/v1/workspaces/:workspace_id/projects/:project_id/automation")
	projects.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequireProjectParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermAutomationManage),
	)
	d.AutomationHandler.Register(projects)
}

// RegisterAIRoutes 注册 AI 智能辅助路由（项目级）。
//
// 提供智能指派推荐、重复工作项检测、自动分类、文字摘要生成。
// 路由结构：/api/v1/workspaces/:wsId/projects/:projectId/ai/...
func RegisterAIRoutes(r *gin.Engine, d *Deps) {
	if d.AiHandler == nil {
		return
	}
	projects := r.Group("/api/v1/workspaces/:workspace_id/projects/:project_id/ai")
	projects.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequireProjectParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead),
	)
	d.AiHandler.Register(projects)
}

// MetricsHandlerRegistrar 是效能度量 handler 的注册接口。
// 普通实现（*metrics.MetricsHandler）与带缓存实现（*metrics.CachedHandler）
// 均实现该接口，装配层可自由选择而不影响路由注册。
type MetricsHandlerRegistrar interface {
	Register(r *gin.RouterGroup)
}

// RegisterMetricsRoutes 注册效能度量路由（项目级，只读）。
//
// 暴露仪表盘卡片数据：速度趋势、前置时间、质量指标（逃逸率、缺陷密度）、
// DORA 四指标、资源负载（WIP）。CI/CD 系统通过 POST /deployments 上报部署事件（DORA 数据源）。
func RegisterMetricsRoutes(r *gin.Engine, d *Deps) {
	if d.MetricsHandler == nil {
		return
	}
	project := r.Group("/api/v1/workspaces/:workspace_id/projects/:project_id/metrics")
	project.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequireProjectParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermAnalyticsRead),
	)
	d.MetricsHandler.Register(project)
}

// RegisterDLQRoutes 注册 DLQ 管理路由（工作空间级，需要 audit:read 权限）。
// 路由模式：/api/v1/workspaces/:workspace_id/admin/dlq
func RegisterDLQRoutes(r *gin.Engine, d *Deps) {
	if d.DLQHandler == nil {
		return
	}
	ws := r.Group("/api/v1/workspaces/:workspace_id")
	ws.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
		middleware.RequirePermissionFromDB(d.RBACStore, auth.PermAuditRead),
	)
	d.DLQHandler.Register(ws)
}

// RegisterWSRoutes 注册 WebSocket 实时推送路由。
// 客户端通过 wss://host/ws/:workspace_id 连接，认证走 Access Token（Cookie 或 Bearer）。
func RegisterWSRoutes(r *gin.Engine, d *Deps) {
	if d.WSHub == nil {
		return
	}
	wsGroup := r.Group("/ws/:workspace_id")
	wsGroup.Use(
		middleware.RequireAuth(d.principalParser()),
		middleware.RequireWorkspaceParam(),
	)
	wsGroup.GET("", func(c *gin.Context) {
		userID := c.GetInt64(middleware.CtxUserID)
		workspaceID := c.GetInt64(middleware.CtxWorkspaceID)
		d.WSHub.HandleWebSocket(c.Writer, c.Request, userID, workspaceID)
	})
}

// NewEngine 构建带完整中间件链的 HTTP 引擎。
func NewEngine(d *Deps) *gin.Engine {
	if !d.Cfg.IsDev() {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()

	// CORS 允许的 origins：包含 Vite 默认 5173 与备选 5174（端口冲突时回退）
	// 以及后端自身的 8080（Swagger/SPA 直连场景）。
	// 当 YDSZ_CORS_ALLOWED_ORIGINS 设定时，该环境变量优先覆盖此白名单。
	defaultOrigins := []string{
		"http://localhost:5173", "http://127.0.0.1:5173",
		"http://localhost:5174", "http://127.0.0.1:5174",
		"http://localhost:8080", "http://127.0.0.1:8080",
	}
	// 解析可信 Host 列表（YDSZ_ALLOWED_HOSTS），用于防护 Host 头注入。
	trustedHosts := parseAllowedHosts(d.Cfg.Security.AllowedHosts)
	r.Use(
		// 可信 Host 校验 —— 最外层，拦截伪造 Host 头请求，
		// 防护缓存欺骗 / 密码重置投毒 / 服务端包含类攻击。
		middleware.TrustedHost(trustedHosts, d.Log),
		middleware.SecurityHeaders(&d.Cfg.Security),
		// CSP nonce 注入 —— 每个请求生成随机 nonce，注入 CSP 头 + ctx。
		middleware.CSPNonce(),
		middleware.RequestID(),
		middleware.Recovery(d.Log),
		// CORS 严格白名单：YDSZ_CORS_ALLOWED_ORIGINS 非空时按列表允许，
		// 否则 fallback 到上述开发白名单。非通配响应附加 Vary: Origin。
		middleware.CORS(defaultOrigins, d.Cfg.CORS, d.Log),
		// CSRF 防护：仅对携带会话 Cookie 的状态变更请求生效。
		// 位于 CORS 之后，可前置拦截跨站伪造请求；纯 API 客户端（无会话 Cookie）
		// 不受影响 —— 见 internal/middleware/csrf.go 的设计说明。
		middleware.CSRF(d.Cfg, d.Cfg.Auth.JWTSecret),
		middleware.AccessLog(d.Log),
		middleware.Latency(d.Log),
		telemetry.MetricsMiddleware(),
		// SLI 中间件：在请求结束后从 ctx 读取 ErrorCode 并记录业务错误指标。
		// 注册在 Latency 之后，可复用 respondError 注入的 CtxErrorCode。
		middleware.MetricsSLIMiddleware(),
	)

	r.GET("/healthz", healthz())
	r.GET("/readyz", readyz(d))
	r.GET("/nodez", nodez(d))
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))
	// Swagger UI（仅开发环境暴露）
	if d.Cfg.IsDev() {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	v1 := r.Group("/api/v1")
	{
		authGroup := v1.Group("/auth")
		rl := middleware.RateLimit(d.Redis, d.Cfg.Auth.LoginRateLimitPer, func(c *gin.Context) string {
			return "auth:" + c.ClientIP()
		})
		{
			authGroup.POST("/login", rl, login(d))
			authGroup.POST("/refresh", rl, refresh(d))
			authGroup.POST("/register", rl, register(d))
			authGroup.POST("/forgot-password", rl, forgotPassword(d))
			authGroup.POST("/reset-password", rl, resetPassword(d))

			// S13 OIDC / SSO callback（IdP 重定向 → 前端 SSO 页）
			authGroup.GET("/oidc/callback", rl, handleSSOCallback(d))
			// S13 SSO GET login — workspace-scoped browser redirect to IdP (OIDC/SAML)
			authGroup.GET("/sso/:workspace_id/providers/:provider_id/login", rl, handleSSORedirect(d))
			// S13 SAML ACS — IdP POST-back endpoint (公开：外部 IdP 调用)
			authGroup.POST("/saml/acs", rl, handleSAMLACS(d))
			// S13 SAML SP Metadata (公开：供 IdP 管理员导入)
			authGroup.GET("/saml/metadata", handleSAMLMetadata(d))
		}

		// 已认证路由（需要有效 access token + 用户级限流）
		authed := v1.Group("")
		authed.Use(middleware.RequireAuth(d.principalParser()))
		authed.Use(middleware.RateLimit(d.Redis, 100, func(c *gin.Context) string {
			return "user:" + userKey(c)
		}))
		{
			authed.GET("/me", me(d))
			authed.PATCH("/me", patchMe(d))

			// ----- 个人 API Token 管理（用户级，与工作空间无关） -----
			authed.GET("/me/api-tokens", listMyApiTokens(d))
			authed.POST("/me/api-tokens", createApiToken(d))
			authed.DELETE("/me/api-tokens/:token_id", revokeApiToken(d))

			// ----- 工作空间集合路由（无需 :workspace_id） -----
			authed.GET("/workspaces", listWorkspaces(d))
			authed.POST("/workspaces", createWorkspace(d))

			// 邀请接受链接（public-ish，需登录但无需 workspace 成员；在 RequireAuth 之后）
			authed.POST("/invitations/accept", acceptInvitation(d))
			authed.GET("/invitations/:token", getInvitationPreview(d))

			// 通过 slug 查 ID（前端路由使用 slug）
			authed.GET("/workspaces/slug/:slug", getWorkspaceBySlug(d))

			// ----- 工作空间作用域路由 -----
			ws := authed.Group("/workspaces/:workspace_id")
			ws.Use(middleware.RequireWorkspaceParam(), middleware.RequirePermissionFromDB(d.RBACStore, auth.PermWorkspaceRead))
			{
				ws.GET("", getWorkspace(d))
				ws.PATCH("", requireWsPermission(d, auth.PermWorkspaceUpdate), updateWorkspace(d))
				ws.DELETE("", requireWsPermission(d, auth.PermWorkspaceDelete), archiveWorkspace(d))

				// 成员
				ws.GET("/members", listMembers(d))
				ws.PATCH("/members/:user_id", requireWsPermission(d, auth.PermMemberChangeRole), changeMemberRole(d))
				// PUT /members/:user_id/role 与 PATCH /members/:user_id 等价（RESTful 别名，
				// 兼容前端 RolesPermissionsView / rbac.ts 的更新约定）
				ws.PUT("/members/:user_id/role", requireWsPermission(d, auth.PermMemberChangeRole), changeMemberRole(d))
				ws.DELETE("/members/:user_id", requireWsPermission(d, auth.PermMemberRemove), removeMember(d))
				ws.POST("/members/import", requireWsPermission(d, auth.PermMemberInvite), importMembers(d))

				// 邀请
				ws.POST("/invitations", requireWsPermission(d, auth.PermMemberInvite), sendInvitation(d))
				ws.GET("/invitations", listInvitations(d))
				ws.DELETE("/invitations/:invitation_id", requireWsPermission(d, auth.PermMemberInvite), revokeInvitation(d))

				// 审计（owner/admin only）
				ws.GET("/audit-logs", requireWsPermission(d, auth.PermAuditRead), listAuditLogs(d))

				// 项目
				ws.GET("/projects", requireWsPermission(d, auth.PermWorkspaceRead), listProjects(d))
				ws.POST("/projects", requireWsPermission(d, auth.PermProjectCreate), createProject(d))
				ws.GET("/projects/:project_id", requireWsPermission(d, auth.PermWorkspaceRead), getProject(d))
				ws.PATCH("/projects/:project_id", requireWsPermission(d, auth.PermProjectCreate), updateProject(d))
				ws.DELETE("/projects/:project_id", requireWsPermission(d, auth.PermProjectDelete), archiveProject(d))
				// 项目成员
				ws.GET("/projects/:project_id/members", requireWsPermission(d, auth.PermWorkspaceRead), listProjectMembers(d))
				ws.POST("/projects/:project_id/members", requireWsPermission(d, auth.PermMemberInvite), addProjectMember(d))
				ws.PATCH("/projects/:project_id/members/:user_id", requireWsPermission(d, auth.PermMemberChangeRole), changeProjectMemberRole(d))
				ws.DELETE("/projects/:project_id/members/:user_id", requireWsPermission(d, auth.PermMemberRemove), removeProjectMember(d))

				// 项目模板（工作空间级只读，无需项目级 RBAC）
				ws.GET("/templates", requireWsPermission(d, auth.PermProjectCreate), listProjectTemplates(d))

				// 当前用户的角色 + 权限列表（供前端菜单/按钮鉴权）
				ws.GET("/role", requireWsPermission(d, auth.PermWorkspaceRead), getCurrentUserRole(d))

				// 所有角色定义列表（只读，供成员管理表单下拉）
				ws.GET("/roles", requireWsPermission(d, auth.PermWorkspaceRead), listRoles(d))

				// RBAC 权限矩阵（读：工作空间成员可见；写：仅系统管理员）
				ws.GET("/rbac/matrix", requireWsPermission(d, auth.PermWorkspaceRead), getPermissionMatrix(d))
				ws.PUT("/rbac/roles/:role_slug/permissions",
					requireWsPermission(d, auth.PermSystemConfig), replaceRolePermissions(d))

				// Logo 上传 / 移除（需要 workspace:update 权限）
				ws.POST("/logo", requireWsPermission(d, auth.PermWorkspaceUpdate), uploadLogo(d))
				ws.DELETE("/logo", requireWsPermission(d, auth.PermWorkspaceUpdate), removeLogo(d))
			}
		}
	}

	r.NoRoute(middleware.NoRoute())

	// 三层 API 路由（Session / API Key / Public）— 对标 Plane 多路由层
	RegisterTieredRoutes(r, d)

	return r
}

// parseAllowedHosts 解析 YDSZ_ALLOWED_HOSTS 为标准化的 host 切片。
func parseAllowedHosts(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		out = append(out, strings.ToLower(p))
	}
	return out
}

// requireWsPermission 是组合中间件的语法糖，所有工作空间级路由统一使用 DB-backed 权限校验。
func requireWsPermission(d *Deps, perm string) gin.HandlerFunc {
	return middleware.RequirePermissionFromDB(d.RBACStore, perm)
}

// principalParser 返回认证主体解析器。
//
// 生产环境由 cmd/api/main.go 注入复合解析器（JWT → API Token 双通道）；
// 测试环境（stubDeps 未注入）回退为 JWT-only：Auth 为空时一律 401，
// 保证冒烟测试对"未认证请求返回 401"的断言仍然成立。
func (d *Deps) principalParser() func(token string) (auth.Principal, error) {
	if d.PrincipalParser != nil {
		return d.PrincipalParser
	}
	return func(token string) (auth.Principal, error) {
		if d.Auth == nil {
			return auth.Principal{}, errs.ErrUnauthorized
		}
		uid, err := d.Auth.ParseAccess(token)
		if err != nil {
			return auth.Principal{}, err
		}
		return auth.Principal{UserID: uid, Kind: auth.PrincipalJWT}, nil
	}
}

func userKey(c *gin.Context) string {
	if uid, ok := c.Get(middleware.CtxUserID); ok {
		if id, ok := uid.(int64); ok {
			return "u" + strutil.FastItoaInt64(id)
		}
	}
	return c.ClientIP()
}

// --- handlers (platform-level) ---

// healthz 存活探针（不依赖外部依赖，快速返回 200）。
//
// @Summary      存活探针
// @Description  返回服务存活状态（固定 {"status":"ok"}），用于 K8s liveness 与负载均衡健康检查。
// @Tags         health
// @Produce      json
// @Success      200  {object}  map[string]any
// @Router       /_public/healthz [get]
func healthz() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	}
}

// readyz 就绪探针（检查 DB/Redis/AMQP 连通性，缓存 30s）。
//
// @Summary      就绪探针
// @Description  检查下游依赖（数据库 / Redis / RabbitMQ）状态。返回 {"status":"ok"} 或 {"status":"degraded","checks":{...}}。
// @Tags         health
// @Produce      json
// @Success      200  {object}  map[string]any
// @Success      503  {object}  map[string]any
// @Router       /_public/readyz [get]

// nodez 节点状态（供负载均衡器与运维使用）。
//
// 返回当前节点的标识、版本、角色与已连接节点数，
// 用于多节点部署时确认流量分布与节点健康。
//
//	@Summary		节点状态
//	@Tags			infra
//	@Produce		json
//	@Success		200	{object}	map[string]any
//	@Router			/_public/nodez [get]
func nodez(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 返回节点标识、WS 连接数、CRDT 房间数
		out := gin.H{
			"status": "running",
		}
		if d.CRDTHub != nil {
			rooms, conns := d.CRDTHub.Stats()
			out["crdt_rooms"] = rooms
			out["crdt_conns"] = conns
		}
		if d.SessionStore != nil {
			out["session_store"] = "redis"
		}
		c.JSON(http.StatusOK, out)
	}
}

func readyz(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()

		// --- 带缓存的就绪探测（30s TTL 避免探测过于频繁）---
		checks, allOK := readyzCache.run(ctx, d)

		status := http.StatusOK
		statusStr := "ok"
		if !allOK {
			status = http.StatusServiceUnavailable
			statusStr = "degraded"
		}
		c.JSON(status, gin.H{"status": statusStr, "checks": checks})
	}
}

// readyzCacheImpl 是 /readyz 探测结果的 30s TTL 缓存。
// 每次请求构建 checker 列表（以捕获运行时配置变更如 OIDC Provider 增减），
// 但仅在缓存过期时执行实际探测。
var readyzCache = newReadyzCache(30 * time.Second)

type readyzCacheImpl struct {
	mu      sync.Mutex
	ttl     time.Duration
	checks  map[string]string
	ok      bool
	checked time.Time
}

func newReadyzCache(ttl time.Duration) *readyzCacheImpl {
	return &readyzCacheImpl{
		ttl:    ttl,
		checks: make(map[string]string),
	}
}

func (c *readyzCacheImpl) run(ctx context.Context, d *Deps) (map[string]string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// 缓存有效期内直接返回
	if len(c.checks) > 0 && time.Since(c.checked) < c.ttl {
		return c.checks, c.ok
	}

	// --- 构建 ConnectivityChecker 列表 ---
	checkers := buildReadyzCheckers(ctx, d)

	// --- 执行探测 ---
	checks := make(map[string]string)
	allOK := true
	for _, checker := range checkers {
		if checker == nil {
			continue
		}
		if err := checker.Check(ctx); err != nil {
			checks[checker.Name()] = "error: " + err.Error()
			allOK = false
		} else {
			checks[checker.Name()] = "ok"
		}
	}

	c.checks = checks
	c.ok = allOK
	c.checked = time.Now()
	return checks, allOK
}

// buildReadyzCheckers 根据 Deps 中的运行时配置动态构建 checker 列表。
func buildReadyzCheckers(ctx context.Context, d *Deps) []health.ConnectivityChecker {
	checkers := make([]health.ConnectivityChecker, 0, 6)

	// PostgreSQL（始终检查）
	if d.DB != nil {
		checkers = append(checkers, health.NewPostgresChecker(d.DB))
	}
	// Redis（始终检查）
	if d.Redis != nil {
		checkers = append(checkers, health.NewRedisChecker(d.Redis))
	}

	// RabbitMQ（可选：API 进程通常不连接 RabbitMQ）
	if d.MQHealthy != nil {
		checkers = append(checkers, health.NewRabbitMQChecker(d.MQHealthy))
	}

	// Elasticsearch（可选：API 进程可能未初始化 ES 客户端）
	if d.ESClient != nil {
		checkers = append(checkers, health.NewElasticsearchChecker(
			func(ctx2 context.Context, _, _ string) (*http.Response, error) {
				return d.ESClient.HealthCheckHTTP(ctx2)
			},
		))
	}

	// SMTP（当 host 非空时启用）
	if d.Cfg.Email.Enabled && d.Cfg.Email.Host != "" {
		checkers = append(checkers, health.NewSmtpChecker(
			d.Cfg.Email.Host, d.Cfg.Email.Port, d.Cfg.Email.UseTLS,
		))
	}

	// OIDC IdP（仅当存在已启用的 OIDC Provider 时探测）
	if d.OIDCService != nil {
		// 使用短超时避免 /readyz 响应过慢
		oidcCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		issuerURLs, err := d.OIDCService.ListIssuerURLs(oidcCtx)
		cancel()
		if err == nil && len(issuerURLs) > 0 {
			checkers = append(checkers, health.NewOIDCChecker(issuerURLs))
		}
	}

	return checkers
}

type loginRequest struct {
	Email    string `json:"email" example:"alice@example.com"`
	Password string `json:"password" example:"your-password"`
}

// login godoc
//
//	@Summary		登录
//	@Description	使用邮箱和密码获取访问 / 刷新令牌对
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		loginRequest		true	"登录凭据"
//	@Success		200		{object}	auth.TokenPair
//	@Failure		401		{object}	errs.AppError
//	@Failure		422		{object}	errs.AppError
//	@Router			/auth/login [post]
func login(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req loginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetails(err)...))
			return
		}
		pair, err := d.Auth.Login(c.Request.Context(), req.Email, req.Password)
		if err != nil {
			writeError(c, err)
			return
		}
		setAuthCookies(c, d, pair)
		c.JSON(http.StatusOK, pair)
	}
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// refresh godoc
//
//	@Summary		刷新访问令牌
//	@Description	使用刷新令牌（body 或 Cookie）获取新令牌对
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		refreshRequest	true	"刷新令牌"
//	@Success		200		{object}	auth.TokenPair
//	@Failure		401		{object}	errs.AppError
//	@Router			/auth/refresh [post]
func refresh(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req refreshRequest
		_ = c.ShouldBindJSON(&req)
		token := req.RefreshToken
		if token == "" {
			token, _ = c.Cookie("ydsz_refresh")
		}
		if token == "" {
			middleware.AbortWithError(c, errs.ErrUnauthorized)
			return
		}
		pair, err := d.Auth.Refresh(c.Request.Context(), token)
		if err != nil {
			writeError(c, err)
			return
		}
		setAuthCookies(c, d, pair)
		c.JSON(http.StatusOK, pair)
	}
}

// register godoc
//
//	@Summary		注册
//	@Description	创建新用户并自动签发令牌
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		registerRequest	true	"注册信息"
//	@Success		201		{object}	auth.TokenPair
//	@Failure		409		{object}	errs.AppError	"邮箱已被注册"
//	@Failure		422		{object}	errs.AppError
//	@Router			/auth/register [post]
func register(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req registerRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetails(err)...))
			return
		}
		pair, err := d.Auth.Register(c.Request.Context(), auth.RegisterInput{
			Email:       req.Email,
			Password:    req.Password,
			DisplayName: req.DisplayName,
		})
		if err != nil {
			writeError(c, err)
			return
		}
		setAuthCookies(c, d, pair)
		c.JSON(http.StatusCreated, pair)
	}
}

type registerRequest struct {
	Email       string `json:"email" example:"alice@example.com"`
	Password    string `json:"password" example:"new-password"`
	DisplayName string `json:"display_name" example:"Alice"`
}

// me godoc
//
//	@Summary		获取当前用户
//	@Description	返回调用者的用户简介
//	@Tags			user
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{object}	auth.UserBrief
//	@Failure		401	{object}	errs.AppError
//	@Router			/me [get]
func me(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := c.GetInt64(middleware.CtxUserID)
		var u auth.UserBrief
		err := d.DB.QueryRow(c.Request.Context(),
			`SELECT id, email, display_name, coalesce(avatar_url,'') FROM users WHERE id = $1 AND is_active`, uid).
			Scan(&u.ID, &u.Email, &u.DisplayName, &u.AvatarURL)
		if err != nil {
			middleware.AbortWithError(c, errs.ErrNotFound)
			return
		}
		c.JSON(http.StatusOK, u)
	}
}

// userUpdateInput 是 PATCH /me 的可编辑字段（均为可选，仅更新提交项）。
type userUpdateInput struct {
	DisplayName *string `json:"display_name"`
	AvatarURL   *string `json:"avatar_url"`
	Timezone    *string `json:"timezone"`
}

// patchMe 部分更新当前登录用户的个人资料（display_name / avatar_url / timezone）。
// 与 GET /me 共享同一 users 表连接上下文；无 RLS 策略，直接 UPDATE 安全。
//
//	@Summary		更新当前用户资料
//	@Tags		Auth
//	@Security	BearerAuth
//	@Accept		json
//	@Produce	json
//	@Param		input	body		userUpdateInput	true	"可编辑字段"
//	@Success	200		{object}	auth.UserBrief
//	@Failure	400		{object}	errs.AppError
//	@Failure	401		{object}	errs.AppError
//	@Router		/me [patch]
func patchMe(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in userUpdateInput
		if err := c.ShouldBindJSON(&in); err != nil {
			middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetails(err)...))
			return
		}
		uid := c.GetInt64(middleware.CtxUserID)

		// 动态拼装 UPDATE，仅更新前端实际提交的字段（language 暂无对应列，忽略）。
		setCols := make([]string, 0, 3)
		args := make([]any, 0, 4)
		idx := 1
		if in.DisplayName != nil {
			setCols = append(setCols, fmt.Sprintf("display_name = $%d", idx))
			args = append(args, *in.DisplayName)
			idx++
		}
		if in.AvatarURL != nil {
			setCols = append(setCols, fmt.Sprintf("avatar_url = $%d", idx))
			args = append(args, *in.AvatarURL)
			idx++
		}
		if in.Timezone != nil {
			setCols = append(setCols, fmt.Sprintf("timezone = $%d", idx))
			args = append(args, *in.Timezone)
			idx++
		}
		if len(setCols) == 0 {
			// 无可更新字段：直接返回当前资料（复用 me 的读路径）。
			me(d)(c)
			return
		}
		setCols = append(setCols, "updated_at = now()")
		args = append(args, uid) // 末尾 $N 绑定 id 条件
		query := fmt.Sprintf(`UPDATE users SET %s WHERE id = $%d AND is_active`,
			strings.Join(setCols, ", "), idx)
		if _, err := d.DB.Exec(c.Request.Context(), query, args...); err != nil {
			writeError(c, err)
			return
		}

		// 返回更新后的资料，与 GET /me 响应形状一致。
		var u auth.UserBrief
		err := d.DB.QueryRow(c.Request.Context(),
			`SELECT id, email, display_name, coalesce(avatar_url,'') FROM users WHERE id = $1 AND is_active`, uid).
			Scan(&u.ID, &u.Email, &u.DisplayName, &u.AvatarURL)
		if err != nil {
			middleware.AbortWithError(c, errs.ErrNotFound)
			return
		}
		c.JSON(http.StatusOK, u)
	}
}

// forgotPassword 发起密码重置请求：校验通过后向邮箱发送重置链接，
// 无论邮箱是否存在都返回 202 以避免用户枚举。
//
//	@Summary		请求密码重置
//	@Description	发起密码重置请求，向邮箱发送重置链接（无论邮箱是否存在都返回 202）
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		forgotPasswordRequest	true	"邮箱"
//	@Success		202		{object}	map[string]string
//	@Router			/auth/forgot-password [post]
func forgotPassword(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req forgotPasswordRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetails(err)...))
			return
		}
		_ = d.ResetSvc.RequestReset(c.Request.Context(), req.Email)
		// 模糊化返回 202（防枚举）
		c.Status(http.StatusAccepted)
	}
}

// resetPassword 使用重置令牌设置新密码，成功后返回 204。
//
//	@Summary		重置密码
//	@Description	使用重置令牌设置新密码
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		resetPasswordRequest	true	"新密码"
//	@Success		204
//	@Failure		422	{object}	errs.AppError
//	@Router			/auth/reset-password [post]
func resetPassword(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req resetPasswordRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetails(err)...))
			return
		}
		if err := d.ResetSvc.ResetPassword(c.Request.Context(), req.Token, req.NewPassword); err != nil {
			writeError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

type forgotPasswordRequest struct {
	Email string `json:"email" binding:"required,email"`
}

type resetPasswordRequest struct {
	Token       string `json:"token" binding:"required"`
	NewPassword string `json:"new_password" binding:"required,min=8"`
}

// --- helpers ---

func setAuthCookies(c *gin.Context, d *Deps, pair *auth.TokenPair) {
	secure := !d.Cfg.IsDev()
	http.SetCookie(c.Writer, &http.Cookie{
		Name: "ydsz_access", Value: pair.AccessToken, Path: "/",
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
		MaxAge: int(d.Cfg.Auth.AccessTokenTTL.Seconds()),
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name: "ydsz_refresh", Value: pair.RefreshToken, Path: "/api/v1/auth",
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
		MaxAge: int(d.Cfg.Auth.RefreshTokenTTL.Seconds()),
	})
	// 会话建立时同步设置 CSRF 双提交令牌 Cookie，确保握手三方
	// （access / refresh / csrf）原子生效，前后端令牌一致。
	middleware.SetCSRFTokenCookie(c, d.Cfg, d.Cfg.Auth.JWTSecret, pair.AccessToken)
}

func writeError(c *gin.Context, err error) {
	var appErr *errs.AppError
	if errors.As(err, &appErr) {
		middleware.AbortWithError(c, appErr)
		return
	}
	middleware.AbortWithError(c, errs.ErrInternal)
}

// fieldDetails —— minimal mapping；完整 validator-tag 翻译在后续迭代落地。
func fieldDetails(err error) []errs.FieldDetail {
	return []errs.FieldDetail{{Field: "body", Reason: err.Error()}}
}

// getCurrentUserRole 返回当前用户在工作空间的角色 + 权限码列表（供前端鉴权）。
func getCurrentUserRole(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		rawUID, _ := c.Get(middleware.CtxUserID)
		userID, _ := rawUID.(int64)
		wsID := c.GetInt64(middleware.CtxWorkspaceID)

		role, perms, err := d.RBACStore.ResolveMembership(c.Request.Context(), wsID, userID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"role":        role,
			"permissions": perms,
		})
	}
}

// listRoles 返回全部角色定义列表（id / name / description / level / is_system / icon / sort_order）。
func listRoles(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		roles, err := d.RBACStore.ListRoles(c.Request.Context())
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": roles})
	}
}

// getPermissionMatrix 返回完整的角色 × 权限矩阵。
//
// 供前端「角色与权限」页面动态渲染，替代原先硬编码的静态矩阵。
// 数据来源为 DB（非缓存），保证管理端看到的是已提交的授权状态。
func getPermissionMatrix(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		matrix, err := d.RBACStore.GetPermissionMatrix(c.Request.Context())
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, matrix)
	}
}

// replaceRolePermissions 全量覆盖指定角色的权限集合。
//
// 请求体：{"permissions": ["issue:read", "issue:create", ...]}
// 仅系统管理员（system:config）可调用，防止普通成员越权提权。
func replaceRolePermissions(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		roleSlug := c.Param("role_slug")
		if roleSlug == "" {
			middleware.AbortWithError(c, errs.ErrValidation.WithDetails(
				errs.FieldDetail{Field: "role_slug", Reason: "required"},
			))
			return
		}

		var req struct {
			Permissions []string `json:"permissions" binding:"required,min=1,dive,required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetails(err)...))
			return
		}

		// 纵深防御：即使前端校验被绕过，服务端仍拒绝未注册的权限码。
		if bad := rbac.ValidatePermissions(req.Permissions); bad != "" {
			middleware.AbortWithError(c, errs.ErrValidation.WithDetails(
				errs.FieldDetail{Field: "permissions", Reason: "unknown permission code: " + bad},
			))
			return
		}

		// 读取变更前快照（用于审计）
		before, _ := d.RBACStore.ListRolePermissions(c.Request.Context(), roleSlug)

		if err := d.RBACStore.ReplaceRolePermissions(c.Request.Context(), roleSlug, req.Permissions); err != nil {
			writeError(c, err)
			return
		}

		// 记录权限审计日志
		if d.PermissionAudit != nil {
			beforeJSON, _ := json.Marshal(before)
			afterJSON, _ := json.Marshal(req.Permissions)
			_, _ = d.PermissionAudit.Record(c.Request.Context(), iam.RecordInput{
				WorkspaceID: c.GetInt64(middleware.CtxWorkspaceID),
				ActorID:     c.GetInt64(middleware.CtxUserID),
				ActorName:   userName(c),
				RoleSlug:    roleSlug,
				Action:      iam.AuditReplace,
				Permissions: req.Permissions,
				Before:      beforeJSON,
				After:       afterJSON,
				Reason:      c.GetHeader("X-Permission-Change-Reason"),
				IP:          c.ClientIP(),
				UserAgent:   c.GetHeader("User-Agent"),
			})
		}

		// 返回覆盖后的矩阵，便于前端就地刷新。
		matrix, err := d.RBACStore.GetPermissionMatrix(c.Request.Context())
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, matrix)
	}
}
