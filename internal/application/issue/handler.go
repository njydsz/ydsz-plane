// Package issue — Issue HTTP handlers（REST API）。
//
// 提供工作项域的全部 HTTP 端点：CRUD、状态流转、评论、关联、工时、评审、依赖、模块、标签、模板与导入。
// 路由通过 RegisterIssueRoutes / RegisterDefectAnalyticsRoutes 注册到 Gin 引擎。
package issue

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/njydsz/ydsz-plane/internal/application/auth"
	"github.com/njydsz/ydsz-plane/internal/application/dto"
	notif "github.com/njydsz/ydsz-plane/internal/application/notification"
	"github.com/njydsz/ydsz-plane/internal/infrastructure/ws"
	"github.com/njydsz/ydsz-plane/internal/interfaces/middleware"
	"github.com/njydsz/ydsz-plane/pkg/errs"
	"github.com/njydsz/ydsz-plane/pkg/timeutil"
)

// HandlerDeps handler 依赖。
type HandlerDeps struct {
	IssueSvc       *Service
	StateSvc       *StateService
	ActivitySvc    *ActivityService
	TimeLogSvc     *TimeLogService
	RelationSvc    *RelationService
	CommentSvc     *CommentService
	ProjectInit    *ProjectInitService
	ContentTplSvc  *ContentTemplateService
	WorkspaceStore *auth.WorkspaceMembershipStore
	// 通知与实时推送（可为 nil，未配置时静默跳过）
	NotificationSvc *notif.Service
	WSHub           *ws.Hub
	// Redis客户端，用于通知去重
	Redis *redis.Client
	// UserNameQuery 按用户 ID 查展示名（用于通知 actor 文案；nil 时回退 "用户"）
	UserNameQuery func(ctx context.Context, userID int64) string
	// ImportSvc 工作项批量导入服务
	ImportSvc *ImportService
}

// IssueHandler Gin handler 集合。
type IssueHandler struct {
	d *HandlerDeps
}

// NewIssueHandler 构造 handler。
func NewIssueHandler(d *HandlerDeps) *IssueHandler {
	return &IssueHandler{d: d}
}

// Register 注册 Issue 路由。
func (h *IssueHandler) Register(r *gin.RouterGroup, wsMiddleware []gin.HandlerFunc, projectMiddleware []gin.HandlerFunc) {
	// 在当前项目子路由组下注册状态/工作项路由
	// wsMiddleware / projectMiddleware 已在父路由组应用（auth / parse params / rbac）
	_ = wsMiddleware
	_ = projectMiddleware

	// 集合
	r.GET("/states", h.listStates)
	r.POST("/states", h.createState)
	r.PATCH("/states/:state_id", h.updateState)
	r.DELETE("/states/:state_id", h.deleteState)
	// 流转规则
	r.GET("/state-transitions", h.listTransitions)
	r.POST("/state-transitions", h.addTransition)
	r.DELETE("/state-transitions/:transition_id", h.removeTransition)
	r.GET("/issues", h.listIssues)
	r.POST("/issues", h.createIssue)
	r.POST("/issues/import", h.importIssues)
	r.POST("/issues/import/preview", h.previewImport)
	r.POST("/issues/batch", h.batchIssues)
	r.GET("/issues/export", h.exportIssues)
	r.GET("/issues/trash", h.listTrash)

	// 单资源
	issue := r.Group("/issues/:issue_id")
	{
		issue.GET("", h.getIssue)
		issue.PATCH("", h.updateIssue)
		issue.DELETE("", h.deleteIssue)
		issue.POST("/restore", h.restoreIssue)
		issue.DELETE("/permanent", h.hardDeleteIssue)
		issue.POST("/transition", h.transition)
		issue.GET("/activities", h.listActivities)
		issue.GET("/time-logs", h.listTimeLogs)
		issue.POST("/time-logs", h.createTimeLog)
		issue.PATCH("/time-logs/:log_id", h.updateTimeLog)
		issue.DELETE("/time-logs/:log_id", h.deleteTimeLog)
		issue.GET("/relations", h.listRelations)
		issue.POST("/relations", h.createRelation)
		issue.DELETE("/relations/:relation_id", h.deleteRelation)
		// 关注（watchers 订阅）
		issue.POST("/watch", h.watchIssue)
		issue.DELETE("/watch", h.unwatchIssue)
		// 看板排序（预留，S4 完善）
		issue.PATCH("/reorder", h.reorderIssue)
		// 评论
		issue.GET("/comments", h.listComments)
		issue.POST("/comments", h.createComment)
		issue.PATCH("/comments/:comment_id", h.updateComment)
		issue.DELETE("/comments/:comment_id", h.deleteComment)
		// 需求评审工作流
		issue.GET("/reviews", h.listReviews)
		issue.POST("/review", h.submitReview)
		issue.POST("/review/decision", h.decideReview)
		// 任务依赖（FS/SS/FF/SF）
		issue.GET("/dependencies", h.listDependencies)
		issue.POST("/dependencies", h.createDependency)
		issue.DELETE("/dependencies/:dep_id", h.deleteDependency)
	}

	// 项目级依赖列表（甘特图渲染用）
	r.GET("/issue-dependencies", h.listProjectDependencies)
	// 工时热力图（成员 × 日期）
	r.GET("/workload-heatmap", h.getWorkloadHeatmap)
	// 工时汇总报表（按成员 / 按工作项）
	r.GET("/time-logs/summary", h.getTimeLogSummary)
	// 内容模板（需求/任务/缺陷模板库）
	r.GET("/content-templates", h.listContentTemplates)
	r.POST("/content-templates", h.createContentTemplate)
	r.PATCH("/content-templates/:template_id", h.updateContentTemplate)
	r.DELETE("/content-templates/:template_id", h.deleteContentTemplate)
}

// --- State handlers ---

// listStates 列出项目状态。
//
//	@Summary		列出状态
//	@Tags			issue
//	@Produce		json
//	@Success		200	{object}	map[string]any
//	@Router			/states [get]
func (h *IssueHandler) listStates(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)

	states, err := h.d.StateSvc.GetProjectStates(c.Request.Context(), wsID, projectID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"results": states})
}

// --- State CRUD handlers ---

// createStateRequest 创建状态请求。
type createStateRequest struct {
	Name            string   `json:"name" binding:"required"`
	Group           string   `json:"group"`
	Color           string   `json:"color"`
	Sequence        float64  `json:"sequence"`
	IsDefault       bool     `json:"is_default"`
	ApplicableTypes []string `json:"applicable_types"`
}

func (h *IssueHandler) createState(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)
	userID := c.GetInt64(middleware.CtxUserID)

	var req createStateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	st, err := h.d.StateSvc.CreateState(c.Request.Context(), CreateStateInput{
		WorkspaceID:     wsID,
		ProjectID:       projectID,
		Name:            req.Name,
		Group:           StateGroup(req.Group),
		Color:           req.Color,
		Sequence:        req.Sequence,
		IsDefault:       req.IsDefault,
		ApplicableTypes: req.ApplicableTypes,
		CreatedBy:       userID,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, st)
}

// updateStateRequest 更新状态请求（所有字段可选）。
type updateStateRequest struct {
	Name            *string  `json:"name,omitempty"`
	Group           *string  `json:"group,omitempty"`
	Color           *string  `json:"color,omitempty"`
	Sequence        *float64 `json:"sequence,omitempty"`
	IsDefault       *bool    `json:"is_default,omitempty"`
	ApplicableTypes []string `json:"applicable_types,omitempty"`
}

// updateState 更新状态。
//
//	@Summary		更新状态
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Param			state_id	path		int					true	"状态 ID"
//	@Success		200			{object}	State
//	@Router			/states/{state_id} [patch]
func (h *IssueHandler) updateState(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	userID := c.GetInt64(middleware.CtxUserID)

	stateID, err := strconv.ParseInt(c.Param("state_id"), 10, 64)
	if err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "state_id", Reason: "无效的 ID"}))
		return
	}

	var req updateStateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	var groupPtr *StateGroup
	if req.Group != nil {
		g := StateGroup(*req.Group)
		groupPtr = &g
	}

	st, err := h.d.StateSvc.UpdateState(c.Request.Context(), UpdateStateInput{
		WorkspaceID:     wsID,
		StateID:         stateID,
		Name:            req.Name,
		Group:           groupPtr,
		Color:           req.Color,
		Sequence:        req.Sequence,
		IsDefault:       req.IsDefault,
		ApplicableTypes: req.ApplicableTypes,
		UpdatedBy:       userID,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, st)
}

// deleteState 删除状态。
//
//	@Summary		删除状态
//	@Tags			issue
//	@Param			state_id	path	int	true	"状态 ID"
//	@Success		204
//	@Router			/states/{state_id} [delete]
func (h *IssueHandler) deleteState(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)

	stateID, err := strconv.ParseInt(c.Param("state_id"), 10, 64)
	if err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "state_id", Reason: "无效的 ID"}))
		return
	}

	if err := h.d.StateSvc.DeleteState(c.Request.Context(), wsID, stateID); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// --- Transition CRUD handlers ---

// listTransitions 列出状态流转规则。
//
//	@Summary		列出流转规则
//	@Tags			issue
//	@Produce		json
//	@Success		200	{object}	map[string]any
//	@Router			/state-transitions [get]
func (h *IssueHandler) listTransitions(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)

	rules, err := h.d.StateSvc.ListTransitions(c.Request.Context(), wsID, projectID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"results": rules})
}

// addTransitionRequest 添加流转规则请求。
type addTransitionRequest struct {
	FromStateID    int64    `json:"from_state_id" binding:"required"`
	ToStateID      int64    `json:"to_state_id" binding:"required"`
	TypeCode       string   `json:"type_code"`
	RequiredFields []string `json:"required_fields"`
}

// addTransition 添加状态流转规则。
//
//	@Summary		添加流转规则
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Router			/state-transitions [post]
func (h *IssueHandler) addTransition(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)
	userID := c.GetInt64(middleware.CtxUserID)

	var req addTransitionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	rule, err := h.d.StateSvc.AddTransition(c.Request.Context(), AddTransitionInput{
		WorkspaceID:    wsID,
		ProjectID:      projectID,
		FromStateID:    req.FromStateID,
		ToStateID:      req.ToStateID,
		TypeCode:       req.TypeCode,
		RequiredFields: req.RequiredFields,
		CreatedBy:      userID,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, rule)
}

// --- Task dependency handlers ---

// createDependencyRequest 创建依赖请求。
type createDependencyRequest struct {
	DependsOnID    int64  `json:"depends_on_id" binding:"required"`
	DependencyType string `json:"dependency_type" binding:"required"`
	LagDays        int    `json:"lag_days"`
}

// listDependencies 列出工作项依赖。
//
//	@Summary		列出工作项依赖
//	@Tags			issue
//	@Produce		json
//	@Param			issue_id	path	int	true	"工作项 ID"
//	@Success		200			{object}	map[string]any
//	@Router			/issues/{issue_id}/dependencies [get]
func (h *IssueHandler) listDependencies(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)
	issueID, err := strconv.ParseInt(c.Param("issue_id"), 10, 64)
	if err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "issue_id", Reason: "无效的 ID"}))
		return
	}

	deps, err := h.d.IssueSvc.ListDependencies(c.Request.Context(), wsID, projectID, issueID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"results": deps})
}

// createDependency 创建任务依赖。
//
//	@Summary		创建任务依赖
//	@Description	在工作项之间创建 FS/SS/FF/SF 依赖关系
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Param			issue_id	path		int						true	"工作项 ID"
//	@Success		201			{object}	IssueDependency
//	@Router			/issues/{issue_id}/dependencies [post]
func (h *IssueHandler) createDependency(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)
	issueID, err := strconv.ParseInt(c.Param("issue_id"), 10, 64)
	if err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "issue_id", Reason: "无效的 ID"}))
		return
	}
	userID := c.GetInt64(middleware.CtxUserID)

	var req createDependencyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	dep, err := h.d.IssueSvc.CreateDependency(c.Request.Context(), CreateDependencyInput{
		WorkspaceID:    wsID,
		ProjectID:      projectID,
		IssueID:        issueID,
		DependsOnID:    req.DependsOnID,
		DependencyType: req.DependencyType,
		LagDays:        req.LagDays,
		CreatedBy:      userID,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, dep)
}

// deleteDependency 删除任务依赖。
//
//	@Summary		删除任务依赖
//	@Tags			issue
//	@Param			dep_id	path	int	true	"依赖 ID"
//	@Success		204
//	@Router			/issues/{issue_id}/dependencies/{dep_id} [delete]
func (h *IssueHandler) deleteDependency(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	depID, err := strconv.ParseInt(c.Param("dep_id"), 10, 64)
	if err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "dep_id", Reason: "无效的 ID"}))
		return
	}

	if err := h.d.IssueSvc.DeleteDependency(c.Request.Context(), wsID, depID); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// listProjectDependencies 列出项目级依赖列表（甘特图渲染用）。
//
//	@Summary		项目依赖列表
//	@Tags			issue
//	@Produce		json
//	@Success		200	{object}	map[string]any
//	@Router			/issue-dependencies [get]
func (h *IssueHandler) listProjectDependencies(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)

	deps, err := h.d.IssueSvc.ListProjectDependencies(c.Request.Context(), wsID, projectID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"results": deps})
}

// getWorkloadHeatmap 获取项目工时热力图数据（成员 × 日期）。
//
//	@Summary		工时热力图
//	@Description	获取项目工时热力图数据（成员 × 日期）
//	@Tags			issue
//	@Produce		json
//	@Param			date_from	query	string	false	"起始日期 (YYYY-MM-DD)"
//	@Param			date_to		query	string	false	"结束日期 (YYYY-MM-DD)"
//	@Success		200			{object}	interface{}
//	@Router			/workload-heatmap [get]
func (h *IssueHandler) getWorkloadHeatmap(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)

	// 默认最近 30 天
	dateFrom := c.Query("date_from")
	dateTo := c.Query("date_to")
	if dateFrom == "" || dateTo == "" {
		now := time.Now()
		dateTo = now.Format("2006-01-02")
		dateFrom = now.AddDate(0, 0, -29).Format("2006-01-02")
	}

	data, err := h.d.TimeLogSvc.GetWorkloadHeatmap(c.Request.Context(), wsID, projectID, dateFrom, dateTo)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, data)
}

// getTimeLogSummary 工时汇总报表（按成员或工作项）。
//
//	@Summary		工时汇总
//	@Description	按成员或工作项汇总指定日期范围内的工时
//	@Tags			issue
//	@Produce		json
//	@Param			start		query	string	false	"起始日期 (YYYY-MM-DD，默认近 30 天)"
//	@Param			end			query	string	false	"结束日期 (YYYY-MM-DD)"
//	@Param			group_by	query	string	false	"汇总维度：member | work_item（默认 member）"
//	@Param			project_id	query	int	false	"项目 ID（可选，须与路径一致）"
//	@Success		200		{object}TimeLogSummary
//	@Router			/time-logs/summary [get]
func (h *IssueHandler) getTimeLogSummary(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)

	// 可选 project_id 覆盖：提供时必须与路径参数一致，避免越权查询其他项目。
	if v := c.Query("project_id"); v != "" {
		pid, err := strconv.ParseInt(v, 10, 64)
		if err != nil || pid != projectID {
			middleware.AbortWithError(c, errs.ErrValidation.WithDetails(errs.FieldDetail{
				Field: "project_id", Reason: "无效的 project_id",
			}))
			return
		}
	}

	groupBy, err := ParseTimeLogSummaryGroupBy(c.Query("group_by"))
	if err != nil {
		writeErr(c, err)
		return
	}

	start, end, err := ParseSummaryDateRange(c.Query("start"), c.Query("end"))
	if err != nil {
		writeErr(c, err)
		return
	}

	data, err := h.d.TimeLogSvc.GetSummary(c.Request.Context(), wsID, projectID, start, end, groupBy)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, data)
}

// removeTransition 删除状态流转规则。
//
//	@Summary		删除流转规则
//	@Tags			issue
//	@Param			transition_id	path	int	true	"流转规则 ID"
//	@Success		204
//	@Router			/state-transitions/{transition_id} [delete]
func (h *IssueHandler) removeTransition(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)

	transitionID, err := strconv.ParseInt(c.Param("transition_id"), 10, 64)
	if err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "transition_id", Reason: "无效的 ID"}))
		return
	}

	if err := h.d.StateSvc.RemoveTransition(c.Request.Context(), wsID, transitionID); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// --- Issue handlers ---

// createIssue 创建工作项（REST handler，Swagger 注解见下）。
//
//	@Summary		创建工作项
//	@Description	在工作空间中创建需求/任务/缺陷
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Success		201		{object}	Issue
//	@Failure		422		{object}	errs.AppError
//	@Router			/issues [post]
func (h *IssueHandler) createIssue(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)
	userID := c.GetInt64(middleware.CtxUserID)

	var req createIssueRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	var severityPtr *int
	if req.Severity != nil {
		severityPtr = req.Severity
	}
	var foundPhasePtr *string
	if req.FoundPhase != nil {
		foundPhasePtr = req.FoundPhase
	}
	var categoryPtr *string
	if req.Category != nil {
		categoryPtr = req.Category
	}
	var sourcePtr *string
	if req.Source != nil {
		sourcePtr = req.Source
	}
	var pointPtr *int
	if req.Point != nil {
		pointPtr = req.Point
	}
	var parentIDPtr *int64
	if req.ParentID != nil {
		parentIDPtr = req.ParentID
	}

	iss, err := h.d.IssueSvc.Create(c.Request.Context(), CreateIssueInput{
		WorkspaceID:     wsID,
		ProjectID:       projectID,
		TypeCode:        IssueTypeCode(req.Type),
		Name:            req.Name,
		DescriptionHTML: req.DescriptionHTML,
		StateID:         req.StateID,
		Priority:        defaultPriority(req.Priority),
		ParentID:        parentIDPtr,
		Severity:        severityPtr,
		FoundPhase:      foundPhasePtr,
		ReproduceSteps:  req.ReproduceSteps,
		Category:        categoryPtr,
		Source:          sourcePtr,
		Assignees:       req.Assignees,
		Labels:          req.Labels,
		Modules:         req.Modules,
		Point:           pointPtr,
		IsDraft:         req.IsDraft,
		CreatedBy:       userID,
	})
	if err != nil {
		writeErr(c, err)
		return
	}

	// 通知被指派者 + 广播工作项创建
	h.notifyIssueCreated(c.Request.Context(), wsID, req.Assignees, userID,
		h.actorName(c, userID), iss.Name, iss.ID)
	h.broadcastIssueUpdated(c.Request.Context(), wsID, projectID, iss.ID, userID, int64(iss.Version))

	c.JSON(http.StatusCreated, iss)
}

// batchIssues 批量操作工作项（流转/指派/优先级/删除）。
//
// 预留 X-Idempotency-Key 幂等键头部：当前仅做日志记录，
// 未来基于 Redis 实现幂等去重时可复用同一 key。
//
//	@Summary		批量操作工作项
//	@Description	支持批量流转、指派、变更优先级、删除。返回统一 BatchResponse 结构。
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Param			X-Idempotency-Key	header		string	false	"幂等键（当前仅记录日志，不做强制校验）"
//	@Success		200					{object}	dto.BatchResponse
//	@Failure		422					{object}	errs.AppError
//	@Router			/issues/batch [post]
func (h *IssueHandler) batchIssues(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)
	userID := c.GetInt64(middleware.CtxUserID)

	// 预留 X-Idempotency-Key：记录日志，暂不强校验
	if idempotencyKey := c.GetHeader("X-Idempotency-Key"); idempotencyKey != "" {
		fmt.Printf("[batch] idempotency_key=%s project_id=%d\n", idempotencyKey, projectID)
	}

	var req batchIssuesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	if len(req.IssueIDs) == 0 {
		middleware.AbortWithError(c, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "issue_ids", Reason: "至少选择一个工作项"}))
		return
	}
	if len(req.IssueIDs) > 100 {
		middleware.AbortWithError(c, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "issue_ids", Reason: "单次批量操作不超过100项"}))
		return
	}

	result, err := h.d.IssueSvc.BatchUpdate(c.Request.Context(), wsID, projectID, userID, BatchUpdateInput{
		IDs:        req.IssueIDs,
		ToStateID:  req.ToStateID,
		AssigneeID: req.AssigneeID,
		Priority:   req.Priority,
		Delete:     req.Delete,
	})
	if err != nil {
		writeErr(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewBatchSuccess(result.Succeeded))
}

// getIssue 获取工作项详情（REST handler，Swagger 注解见下）。
//
//	@Summary		获取工作项详情
//	@Tags			issue
//	@Produce		json
//	@Success		200	{object}	Issue
//	@Failure		404	{object}	errs.AppError
//	@Router			/issues/{issue_id} [get]
func (h *IssueHandler) getIssue(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	issueID := int64Param(c, "issue_id")

	iss, err := h.d.IssueSvc.GetByID(c.Request.Context(), wsID, issueID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, iss)
}

// updateIssue 更新工作项（REST handler，Swagger 注解见下）。
//
//	@Summary		更新工作项
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	Issue
//	@Failure		409	{object}	errs.AppError	"版本冲突"
//	@Router			/issues/{issue_id} [patch]
func (h *IssueHandler) updateIssue(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)
	issueID := int64Param(c, "issue_id")
	userID := c.GetInt64(middleware.CtxUserID)

	var req updateIssueRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	in := UpdateIssueInput{Version: req.Version}
	if req.Name != nil {
		in.Name = req.Name
	}
	if req.DescriptionHTML != nil {
		in.DescriptionHTML = req.DescriptionHTML
	}
	if req.Priority != nil {
		p := IssuePriority(*req.Priority)
		in.Priority = &p
	}
	if req.ParentID != nil {
		in.ParentID = req.ParentID
	}
	if req.Severity != nil {
		in.Severity = req.Severity
	}
	if req.FoundPhase != nil {
		in.FoundPhase = req.FoundPhase
	}
	if req.RootCauseCategory != nil {
		in.RootCauseCategory = req.RootCauseCategory
	}
	if req.Category != nil {
		in.Category = req.Category
	}
	in.Assignees = req.Assignees
	in.Labels = req.Labels
	in.Modules = req.Modules
	if req.Source != nil {
		in.Source = req.Source
	}
	if req.FoundVersionID != nil {
		in.FoundVersionID = req.FoundVersionID
	}
	if req.FixVersionID != nil {
		in.FixVersionID = req.FixVersionID
	}
	if req.ReleaseVersionID != nil {
		in.ReleaseVersionID = req.ReleaseVersionID
	}
	if req.VerifierID != nil {
		in.VerifierID = req.VerifierID
	}
	if req.ReproduceSteps != nil {
		in.ReproduceSteps = req.ReproduceSteps
	}
	if req.TypeCode != nil {
		tc := IssueTypeCode(*req.TypeCode)
		in.TypeCode = &tc
	}
	if req.Point != nil {
		in.Point = req.Point
	}
	if req.TargetDate != nil {
		if *req.TargetDate != "" {
			t, err := time.Parse("2006-01-02", *req.TargetDate)
			if err != nil {
				middleware.AbortWithError(c, errs.ErrValidation.WithDetails(errs.FieldDetail{
					Field: "target_date", Reason: "日期格式无效",
				}))
				return
			}
			in.TargetDate = &t
		} else {
			empty := time.Time{}
			in.TargetDate = &empty
		}
	}
	if req.Progress != nil {
		in.Progress = req.Progress
	}
	if req.DelayReason != nil {
		in.DelayReason = req.DelayReason
	}

	iss, err := h.d.IssueSvc.Update(c.Request.Context(), wsID, issueID, in)
	if err != nil {
		writeErr(c, err)
		return
	}
	// 广播 + 仅核心事件通知关注者
	h.broadcastIssueUpdated(c.Request.Context(), wsID, projectID, iss.ID, userID, int64(iss.Version))
	c.JSON(http.StatusOK, iss)
}

// deleteIssue 删除（归档）工作项（REST handler，Swagger 注解见下）。
//
//	@Summary		删除工作项（归档）
//	@Tags			issue
//	@Success		204
//	@Router			/issues/{issue_id} [delete]
func (h *IssueHandler) deleteIssue(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	issueID := int64Param(c, "issue_id")

	if err := h.d.IssueSvc.SoftDelete(c.Request.Context(), wsID, issueID); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// restoreIssue 从回收站恢复工作项（REST handler）。
//
//	@Summary		恢复工作项
//	@Tags			issue
//	@Success		204
//	@Router			/issues/{issue_id}/restore [post]
func (h *IssueHandler) restoreIssue(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	issueID := int64Param(c, "issue_id")

	if err := h.d.IssueSvc.Restore(c.Request.Context(), wsID, issueID); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// hardDeleteIssue 彻底删除工作项（不可恢复）。
//
//	@Summary		彻底删除工作项
//	@Tags			issue
//	@Success		204
//	@Router			/issues/{issue_id}/permanent [delete]
func (h *IssueHandler) hardDeleteIssue(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	issueID := int64Param(c, "issue_id")
	ctx := c.Request.Context()

	// 由于工作项分布在 requirement/task/defect 三表中，需要逐表尝试物理删除
	totalTag := int64(0)
	for _, table := range []string{"task", "requirement", "defect"} {
		tag, err := h.d.IssueSvc.db.Exec(ctx,
			`DELETE FROM `+table+` WHERE id = $1 AND workspace_id = $2 AND deleted = true`,
			issueID, wsID)
		if err != nil {
			writeErr(c, errs.ErrInternal.Wrap(err))
			return
		}
		totalTag += tag.RowsAffected()
	}
	if totalTag == 0 {
		writeErr(c, errs.ErrNotFound)
		return
	}
	c.Status(http.StatusNoContent)
}

// listTrash 列出工作空间内已删除的工作项（回收站）。
//
//	@Summary		回收站列表
//	@Tags			issue
//	@Produce		json
//	@Success		200	{array}	Issue
//	@Router			/issues/trash [get]
func (h *IssueHandler) listTrash(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)

	rows, err := h.d.IssueSvc.db.Query(c.Request.Context(), `
		SELECT i.id, i.project_id, i.sequence_id, i.type_code, i.name,
		       i.state_id, i.priority, i.deleted
		FROM (SELECT id, public_id AS identifier, workspace_id, project_id, sequence_id, 'requirement'::text AS type_code, parent_id, depth, name, description_json, description_html, description_stripped, state_id, priority, NULL::smallint AS severity, NULL::text AS found_phase, NULL::text AS root_cause_category, NULL::bigint AS verifier_id, NULL::jsonb AS environment, NULL::jsonb AS reproduce_steps, NULL::text AS category, NULL::numeric AS actual_effort, NULL::numeric AS remaining_effort, NULL::text AS delay_reason, source, point, sprint_id, progress, start_date, target_date, completed_at, is_draft, sort_order, version, version_id, NULL::bigint AS found_version_id, NULL::bigint AS fix_version_id, created_by, created_at, updated_at, deleted FROM requirement WHERE deleted = false UNION ALL SELECT id, public_id AS identifier, workspace_id, project_id, sequence_id, 'task'::text, parent_id, depth, name, description_json, description_html, description_stripped, state_id, priority, NULL::smallint, NULL::text, NULL::text, NULL::bigint, NULL::jsonb, NULL::jsonb, category, actual_effort, remaining_effort, delay_reason, NULL::text, point, sprint_id, progress, start_date, target_date, completed_at, is_draft, sort_order, version, version_id, NULL::bigint AS found_version_id, NULL::bigint AS fix_version_id, created_by, created_at, updated_at, deleted FROM task WHERE deleted = false UNION ALL SELECT id, public_id AS identifier, workspace_id, project_id, sequence_id, 'defect'::text, parent_id, depth, name, description_json, description_html, description_stripped, state_id, priority, severity, found_phase, root_cause_category, verifier_id, environment, reproduce_steps, NULL::text, NULL::numeric, NULL::numeric, NULL::text, NULL::text, point, sprint_id, progress, start_date, target_date, completed_at, is_draft, sort_order, version, version_id, found_version_id, fix_version_id, created_by, created_at, updated_at, deleted FROM defect WHERE deleted = false) AS i
		WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.deleted = true
		ORDER BY i.deleted DESC
		LIMIT 200`, wsID, projectID)
	if err != nil {
		writeErr(c, errs.ErrInternal.Wrap(err))
		return
	}
	defer rows.Close()

	type TrashItem struct {
		ID         int64      `json:"id"`
		ProjectID  int64      `json:"project_id"`
		SequenceID int64      `json:"sequence_id"`
		TypeCode   string     `json:"type_code"`
		Name       string     `json:"name"`
		StateID    int64      `json:"state_id"`
		Priority   string     `json:"priority"`
		DeletedAt  *time.Time `json:"deleted_at"`
	}

	var items []TrashItem
	for rows.Next() {
		var it TrashItem
		if err := rows.Scan(&it.ID, &it.ProjectID, &it.SequenceID, &it.TypeCode,
			&it.Name, &it.StateID, &it.Priority, &it.DeletedAt); err != nil {
			writeErr(c, errs.ErrInternal.Wrap(err))
			return
		}
		items = append(items, it)
	}
	if items == nil {
		items = []TrashItem{}
	}
	c.JSON(http.StatusOK, items)
}

// transition 流转工作项状态（REST handler，Swagger 注解见下）。
//
//	@Summary		流转状态
//	@Description	将工作项流转到目标状态
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	Issue
//	@Failure		422	{object}	errs.AppError	"非法流转"
//	@Router			/issues/{issue_id}/transition [post]
func (h *IssueHandler) transition(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)
	issueID := int64Param(c, "issue_id")
	userID := c.GetInt64(middleware.CtxUserID)

	var req struct {
		ToStateID int64 `json:"to_state_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	iss, err := h.d.IssueSvc.Transition(c.Request.Context(), wsID, projectID, issueID, req.ToStateID, userID)
	if err != nil {
		writeErr(c, err)
		return
	}
	// 广播状态变更（看板实时刷新）
	h.broadcastIssueUpdated(c.Request.Context(), wsID, projectID, iss.ID, userID, int64(iss.Version))
	// 通知关注者，传递核心事件类型issue.status_changed，触发通知
	h.notifyIssueWatchers(c.Request.Context(), wsID, iss.ID, userID, "issue.status_changed", h.actorName(c, userID), iss.Name, "工作项状态已变更")
	c.JSON(http.StatusOK, iss)
}

// reorderIssue 看板拖拽排序（中值插入策略）。
//
//	@Summary		看板排序
//	@Description	在看板视图拖拽工作项到新位置
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Success		200		{object}	Issue
//	@Router			/issues/{issue_id}/reorder [patch]
func (h *IssueHandler) reorderIssue(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	issueID := int64Param(c, "issue_id")

	var req reorderIssueRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	iss, err := h.d.IssueSvc.Reorder(c.Request.Context(), wsID, issueID, ReorderInput(req))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, iss)
}

// listIssues 列出工作项（REST handler，Swagger 注解见下）。
//
// 支持稀疏字段集（?fields=summary,state,assignee）对标 Jira fields=  / Linear GraphQL nodes{}；
// 支持 RFC3339 时间范围参数（created_after/updated_before），与现有 start_date_from/target_date_to 共存。
//
//	@Summary		列出工作项
//	@Description	跨类型列表，支持稀疏字段集（fields）和 RFC3339 时间范围筛选。
//	@Tags			issue
//	@Produce		json
//	@Param			state_id		query		int		false	"状态 ID"
//	@Param			group			query		string	false	"状态分组 (backlog|started|completed|cancelled)"
//	@Param			type			query		string	false	"类型 (epic|requirement|task|defect)"
//	@Param			priority		query		string	false	"优先级"
//	@Param			parent_id		query		int		false	"父级 ID"
//	@Param			search			query		string	false	"名称搜索"
//	@Param			assignee_id		query		int		false	"指派人 ID"
//	@Param			label_id		query		int		false	"标签 ID"
//	@Param			module_id		query		int		false	"模块 ID"
//	@Param			sprint_id		query		int		false	"迭代 ID"
//	@Param			start_date_from	query		string	false	"开始日期起 (ISO date)"
//	@Param			target_date_to	query		string	false	"截止日期止 (ISO date)"
//	@Param			severity_from	query		int		false	"最低严重级别"
//	@Param			created_after	query		string	false	"创建时间下限 (RFC3339, e.g. 2025-01-01T00:00:00Z)"
//	@Param			updated_before	query		string	false	"更新时间上限 (RFC3339, e.g. 2025-06-30T23:59:59Z)"
//	@Param			fields			query		string	false	"稀疏字段集，逗号分隔 (e.g. id,name,state,priority)。不传返回完整字段。"
//	@Param			sort			query		string	false	"排序字段 (-updated_at, priority, target_date, created_at)"
//	@Param			limit			query		int		false	"每页数量 (default 50, max 100)"
//	@Param			offset			query		int		false	"偏移量"
//	@Success		200				{object}	map[string]any
//	@Failure		400				{object}	errs.AppError	"时间参数格式错误"
//	@Router			/issues [get]
func (h *IssueHandler) listIssues(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)

	opts := ListIssuesOptions{
		WorkspaceID: wsID,
		ProjectID:   projectID,
		Limit:       intQuery(c, "limit", 50),
		Offset:      intQuery(c, "offset", 0),
		Search:      c.Query("search"),
		SortBy:      sortField(c.Query("sort")),
		SortDesc:    strings.HasPrefix(c.Query("sort"), "-"),
	}

	if v := c.Query("state_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			opts.StateID = &id
		}
	}
	if v := c.Query("group"); v != "" {
		g := StateGroup(v)
		opts.Group = &g
	}
	if v := c.Query("type"); v != "" {
		t := IssueTypeCode(v)
		opts.TypeCode = &t
	}
	if v := c.Query("priority"); v != "" {
		p := IssuePriority(v)
		opts.Priority = &p
	}
	if v := c.Query("parent_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			opts.ParentID = &id
		}
	}
	if v := c.Query("assignee_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			opts.AssigneeID = &id
		}
	}
	if v := c.Query("label_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			opts.LabelID = &id
		}
	}
	if v := c.Query("module_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			opts.ModuleID = &id
		}
	}
	if v := c.Query("sprint_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			opts.SprintID = &id
		}
	}

	// 兼容旧 ISO date 参数 + 返回格式校验错误
	if v := c.Query("start_date_from"); v != "" {
		if _, err := timeutil.ParseTime(v); err != nil {
			middleware.AbortWithError(c, errs.ErrValidation.WithDetails(errs.FieldDetail{
				Field: "start_date_from", Reason: "时间格式不符合 RFC3339 或 YYYY-MM-DD",
			}))
			return
		}
		opts.StartDateFrom = &v
	}
	if v := c.Query("target_date_to"); v != "" {
		if _, err := timeutil.ParseTime(v); err != nil {
			middleware.AbortWithError(c, errs.ErrValidation.WithDetails(errs.FieldDetail{
				Field: "target_date_to", Reason: "时间格式不符合 RFC3339 或 YYYY-MM-DD",
			}))
			return
		}
		opts.TargetDateTo = &v
	}

	if v := c.Query("severity_from"); v != "" {
		if sv, err := strconv.Atoi(v); err == nil {
			opts.SeverityFrom = &sv
		}
	}

	// RFC3339 时间范围参数：created_after / updated_before
	if v := c.Query("created_after"); v != "" {
		t, err := timeutil.ParseTime(v)
		if err != nil {
			middleware.AbortWithError(c, errs.ErrValidation.WithDetails(errs.FieldDetail{
				Field: "created_after", Reason: "时间格式不符合 RFC3339 或 YYYY-MM-DD",
			}))
			return
		}
		opts.CreatedAfter = &t
	}
	if v := c.Query("updated_before"); v != "" {
		t, err := timeutil.ParseTime(v)
		if err != nil {
			middleware.AbortWithError(c, errs.ErrValidation.WithDetails(errs.FieldDetail{
				Field: "updated_before", Reason: "时间格式不符合 RFC3339 或 YYYY-MM-DD",
			}))
			return
		}
		opts.UpdatedBefore = &t
	}

	// 稀疏字段集（对标 Jira fields= / Linear GraphQL nodes{}）
	if v := c.Query("fields"); v != "" {
		opts.Fields = parseFields(v)
	}

	issues, total, err := h.d.IssueSvc.List(c.Request.Context(), opts)
	if err != nil {
		writeErr(c, err)
		return
	}

	// 有 fields 裁剪需求时做浅层过滤；否则完整返回（不传 fields 行为不变）
	results := filterIssueFields(issues, opts.Fields)

	c.JSON(http.StatusOK, gin.H{"results": results, "total": total, "limit": opts.Limit, "offset": opts.Offset})
}

// parseFields 解析逗号分隔的字段集。
func parseFields(v string) []string {
	var out []string
	for _, f := range strings.Split(v, ",") {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// filterIssueFields 根据 fields 裁剪每个 Issue 的返回字段。
//
// 实现策略（浅层裁剪，对标 Jira ?fields=）：
//  1. 将 Issue struct marshal 为 map[string]any；
//  2. 仅保留 fields 中指定的 key；
//  3. fields 为空时原样返回（不传 fields 行为不变）。
//
// 注意：不根据 DB Select 字段裁剪（SQL 已全量 SELECT），
// 属于轻量级 handler 层裁剪，适合非极端性能敏感场景。
func filterIssueFields(issues []Issue, fields []string) []any {
	if len(fields) == 0 {
		// 默认行为不变：返回完整 Issue 结构体
		out := make([]any, len(issues))
		for i := range issues {
			out[i] = issues[i]
		}
		return out
	}

	fieldSet := make(map[string]struct{}, len(fields))
	for _, f := range fields {
		fieldSet[f] = struct{}{}
	}

	out := make([]any, len(issues))
	for i, iss := range issues {
		// 先序列化为 map 再做字段裁剪
		var m map[string]any
		b, _ := json.Marshal(iss)
		_ = json.Unmarshal(b, &m)
		for k := range m {
			if _, ok := fieldSet[k]; !ok {
				delete(m, k)
			}
		}
		out[i] = m
	}
	return out
}

// exportIssues 导出工作项为 CSV 或 xlsx 文件。
//
// 查询参数：
//   - format: csv（默认）| xlsx — 导出格式
//   - type / state_id / search: 过滤条件（同列表接口）
//
// exportIssues 导出工作项列表。
//
//	@Summary		导出工作项
//	@Description	导出工作项列表为 CSV 格式
//	@Tags			issue
//	@Produce		text/csv
//	@Param			state_id		query	int		false	"状态 ID"
//	@Param			type			query	string	false	"类型"
//	@Param			priority		query	string	false	"优先级"
//	@Param			assignee_id		query	int		false	"指派人 ID"
//	@Success		200				{string}	string
//	@Router			/issues/export [get]
func (h *IssueHandler) exportIssues(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)

	opts := ListIssuesOptions{
		WorkspaceID: wsID,
		ProjectID:   projectID,
		Limit:       5000, // 导出上限
		Offset:      0,
		Search:      c.Query("search"),
	}
	if v := c.Query("type"); v != "" {
		t := IssueTypeCode(v)
		opts.TypeCode = &t
	}
	if v := c.Query("state_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			opts.StateID = &id
		}
	}

	issues, _, err := h.d.IssueSvc.List(c.Request.Context(), opts)
	if err != nil {
		writeErr(c, err)
		return
	}

	format := c.Query("format")
	if format == "xlsx" {
		writeXLSX(c, issues)
		return
	}

	// 默认 CSV 格式（含 UTF-8 BOM 兼容 Excel）
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition",
		fmt.Sprintf("attachment; filename=issues-export-%s.csv", time.Now().Format("20060102")))
	// BOM for Excel
	_, _ = c.Writer.Write([]byte{0xEF, 0xBB, 0xBF})

	w := csv.NewWriter(c.Writer)
	_ = w.Write([]string{"编号", "类型", "名称", "状态", "优先级", "严重级别", "点数", "指派人", "创建时间", "更新时间"})

	for _, iss := range issues {
		assignees := ""
		if len(iss.Assignees) > 0 {
			assignees = strings.Trim(strings.Join(strings.Fields(fmt.Sprint(iss.Assignees)), ","), "[]")
		}
		severity := ""
		if iss.Severity != nil {
			severity = fmt.Sprintf("S%d", *iss.Severity)
		}
		stateName := ""
		if iss.State != nil {
			stateName = iss.State.Name
		}
		_ = w.Write([]string{
			iss.Identifier,
			string(iss.TypeCode),
			iss.Name,
			stateName,
			string(iss.Priority),
			severity,
			fmt.Sprintf("%d", func() int {
				if iss.Point != nil {
					return *iss.Point
				}
				return 0
			}()),
			assignees,
			iss.CreatedAt.Format("2006-01-02 15:04"),
			iss.UpdatedAt.Format("2006-01-02 15:04"),
		})
	}
	w.Flush()
}

// importIssues 从 CSV / XLSX 文件批量导入工作项（支持列映射 / 增量同步）。
//
// multipart/form-data:
//   - file: CSV 或 XLSX 文件（必填）
//   - mappings: JSON 数组字符串（可选），格式 [{ "column_name": "名称", "field": "name" }, ...]
//   - incremental: "true"/"false"（可选，默认 false），按 external_id 增量更新
//
// 目标字段白名单: name, description, priority, severity, found_phase,
// root_cause_category, category, point, state_name, module_names,
// label_names, assignee_emails, external_id, source, found_version,
// fix_version, parent_identifier。
//
//	@Summary		导入工作项
//	@Description	上传 CSV/XLSX 文件批量创建或增量更新工作项（支持列映射）
//	@Tags			issue
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			file			formData	file	true	"CSV 或 XLSX 文件"
//	@Param			mappings		formData	string	false	"字段映射 JSON（可选）"
//	@Param			incremental		formData	string	false	"增量导入 (true/false)"
//	@Success		200				{object}	ImportResult
//	@Failure		422				{object}	errs.AppError
//	@Router			/issues/import [post]
//
// importIssues 批量导入工作项。
//
//	@Summary		导入工作项
//	@Description	上传 CSV/xlsx 文件批量导入工作项
//	@Tags			issue
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			file	formData	file	true	"CSV 或 xlsx 文件"
//	@Success		200		{object}	map[string]any
//	@Router			/issues/import [post]
func (h *IssueHandler) importIssues(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)
	userID := c.GetInt64(middleware.CtxUserID)

	if h.d.ImportSvc == nil {
		writeErr(c, errs.ErrNotImplemented.WithDetails(
			errs.FieldDetail{Field: "service", Reason: "导入服务未启用"},
		))
		return
	}

	file, err := c.FormFile("file")
	if err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(
			errs.FieldDetail{Field: "file", Reason: "请上传 CSV 或 XLSX 文件"},
		))
		return
	}

	filename := strings.ToLower(file.Filename)
	isCSV := strings.HasSuffix(filename, ".csv")
	isXLSX := strings.HasSuffix(filename, ".xlsx")
	if !isCSV && !isXLSX {
		writeErr(c, errs.ErrValidation.WithDetails(
			errs.FieldDetail{Field: "file", Reason: "仅支持 CSV (.csv) 或 Excel (.xlsx) 格式"},
		))
		return
	}

	f, err := file.Open()
	if err != nil {
		writeErr(c, errs.ErrInternal.Wrap(err))
		return
	}
	defer f.Close()

	// 解析字段映射
	opts := ImportOptions{}
	if mappingStr := c.PostForm("mappings"); mappingStr != "" {
		var mappings []ImportColumnMapping
		if err := json.Unmarshal([]byte(mappingStr), &mappings); err != nil {
			writeErr(c, errs.ErrValidation.WithDetails(
				errs.FieldDetail{Field: "mappings", Reason: "字段映射 JSON 解析失败: " + err.Error()},
			))
			return
		}
		opts.Mappings = mappings
	}
	if incStr := c.PostForm("incremental"); strings.EqualFold(incStr, "true") || incStr == "1" {
		opts.Incremental = true
	}

	// 文件读取：CSV 直接读；XLSX 走 xlsxReader stub
	var reader io.Reader = f
	if isXLSX {
		csvReader, xerr := xlsxToCSVReader(f)
		if xerr != nil {
			writeErr(c, xerr)
			return
		}
		reader = csvReader
	}

	result := h.d.ImportSvc.Import(c.Request.Context(), wsID, projectID, userID, reader, opts)
	c.JSON(http.StatusOK, result)
}

// previewImport 预览导入文件（CSV / XLSX）的 header 与前几行，供前端配置字段映射。
// 前端在本地无法解析二进制 XLSX，因此统一走后端预览端点。
//
//	@Summary		预览导入文件表头
//	@Description	上传 CSV/XLSX 文件，返回表头与前 3 行预览
//	@Tags			issue
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			file	formData	file	true	"CSV 或 XLSX 文件"
//	@Success		200		{object}	map[string]any
//	@Router			/issues/import/preview [post]
//
// previewImport 预览工作项导入（不实际写入）。
//
//	@Summary		预览导入
//	@Description	上传 CSV/xlsx 文件预览导入结果（不实际写入）
//	@Tags			issue
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			file	formData	file	true	"CSV 或 xlsx 文件"
//	@Success		200		{object}	map[string]any
//	@Router			/issues/import/preview [post]
func (h *IssueHandler) previewImport(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(
			errs.FieldDetail{Field: "file", Reason: "请上传 CSV 或 XLSX 文件"},
		))
		return
	}
	f, err := file.Open()
	if err != nil {
		writeErr(c, errs.ErrInternal.Wrap(err))
		return
	}
	defer f.Close()

	filename := strings.ToLower(file.Filename)
	var reader io.Reader = f
	if strings.HasSuffix(filename, ".xlsx") {
		cr, xerr := xlsxToCSVReader(f)
		if xerr != nil {
			writeErr(c, xerr)
			return
		}
		reader = cr
	} else if !strings.HasSuffix(filename, ".csv") {
		writeErr(c, errs.ErrValidation.WithDetails(
			errs.FieldDetail{Field: "file", Reason: "仅支持 CSV (.csv) 或 Excel (.xlsx) 格式"},
		))
		return
	}

	csvReader := csv.NewReader(reader)
	csvReader.FieldsPerRecord = -1
	headerRow, err := csvReader.Read()
	if err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(
			errs.FieldDetail{Field: "file", Reason: "无法读取表头: " + err.Error()},
		))
		return
	}
	var preview [][]string
	for i := 0; i < 3; i++ {
		rec, err := csvReader.Read()
		if err != nil {
			break
		}
		preview = append(preview, rec)
	}
	c.JSON(http.StatusOK, gin.H{"headers": headerRow, "preview_rows": preview})
}

// --- import handler end ---

// xlsxTemplate 是 OOXML 最小化模板，用于纯标准库生成 .xlsx。
// 参考 ECMA-376 第 4 版 SpreadsheetML 规范。
const xlsxTemplate = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<cols>
  <col min="1" max="1" width="14" customWidth="1"/>
  <col min="2" max="2" width="10" customWidth="1"/>
  <col min="3" max="3" width="40" customWidth="1"/>
  <col min="4" max="4" width="12" customWidth="1"/>
  <col min="5" max="5" width="10" customWidth="1"/>
  <col min="6" max="6" width="10" customWidth="1"/>
  <col min="7" max="7" width="8" customWidth="1"/>
  <col min="8" max="8" width="16" customWidth="1"/>
  <col min="9" max="9" width="18" customWidth="1"/>
  <col min="10" max="10" width="18" customWidth="1"/>
</cols>
<sheetData>%s</sheetData></worksheet>`

// xlsxRow 是一行单元格 XML 片段。
const xlsxRow = `<row>%s</row>`

// xlsxCell 是一个单元格 XML 片段（内联字符串）。
const xlsxCell = `<c t="inlineStr"><is><t>%s</t></is></c>`

// writeXLSX 使用纯 Go 标准库生成 .xlsx 文件并写入响应体。
//
// .xlsx 本质是 ZIP 归档，内含固定的 XML 文件集合。
// 此处生成最小有效 xlsx（含 [Content_Types].xml / _rels/.rels / xl/workbook.xml / xl/worksheets/sheet1.xml）。
func writeXLSX(c *gin.Context, issues []Issue) {
	filename := fmt.Sprintf("issues-export-%s.xlsx", time.Now().Format("20060102"))
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	zw := zip.NewWriter(c.Writer)
	defer zw.Close()

	// 辅助函数：向 ZIP 中添加一个文件
	addZIPFile := func(name string, content string) {
		w, err := zw.CreateHeader(&zip.FileHeader{
			Name:   name,
			Method: zip.Deflate,
		})
		if err != nil {
			return
		}
		fmt.Fprint(w, content)
	}

	// [Content_Types].xml — 声明部件内容类型
	addZIPFile("[Content_Types].xml",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`+
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`+
			`<Default Extension="xml" ContentType="application/xml"/>`+
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`+
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`+
			`</Types>`)

	// _rels/.rels — 包级关系
	addZIPFile("_rels/.rels",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>`+
			`</Relationships>`)

	// xl/workbook.xml — 工作簿定义
	addZIPFile("xl/workbook.xml",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`+
			`<sheets><sheet name="工作项" sheetId="1" r:id="rId1"/></sheets>`+
			`</workbook>`)

	// xl/_rels/workbook.xml.rels
	addZIPFile("xl/_rels/workbook.xml.rels",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>`+
			`</Relationships>`)

	// 构建表头行
	headerCells := buildXLSXRow([]string{
		"编号", "类型", "名称", "状态", "优先级", "严重级别", "点数", "指派人", "创建时间", "更新时间",
	})

	// 构建数据行
	var dataRows strings.Builder
	for _, iss := range issues {
		assignees := ""
		if len(iss.Assignees) > 0 {
			assignees = strings.Trim(strings.Join(strings.Fields(fmt.Sprint(iss.Assignees)), ","), "[]")
		}
		severity := ""
		if iss.Severity != nil {
			severity = fmt.Sprintf("S%d", *iss.Severity)
		}
		stateName := ""
		if iss.State != nil {
			stateName = iss.State.Name
		}
		row := buildXLSXRow([]string{
			iss.Identifier,
			string(iss.TypeCode),
			iss.Name,
			stateName,
			string(iss.Priority),
			severity,
			fmt.Sprintf("%d", func() int {
				if iss.Point != nil {
					return *iss.Point
				}
				return 0
			}()),
			assignees,
			iss.CreatedAt.Format("2006-01-02 15:04"),
			iss.UpdatedAt.Format("2006-01-02 15:04"),
		})
		dataRows.WriteString(row)
	}

	// xl/worksheets/sheet1.xml — 数据表
	sheetXML := fmt.Sprintf(xlsxTemplate, headerCells+dataRows.String())
	addZIPFile("xl/worksheets/sheet1.xml",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+sheetXML)
}

// buildXLSXRow 构建一行 xlsx 单元格 XML。
// 所有值作为内联字符串（t="inlineStr"）写入，避免数字/日期类型歧义。
func buildXLSXRow(vals []string) string {
	var cells strings.Builder
	for _, v := range vals {
		// XML 转义：& < > " '
		escaped := xmlEscape(v)
		cells.WriteString(fmt.Sprintf(xlsxCell, escaped))
	}
	return fmt.Sprintf(xlsxRow, cells.String())
}

// xmlEscape 转义 XML 特殊字符。
func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	s = strings.ReplaceAll(s, "'", "&apos;")
	return s
}

// --- Activity handlers ---

// listActivities 列出工作项活动记录。
//
//	@Summary		活动记录
//	@Tags			issue
//	@Produce		json
//	@Param			issue_id	path	int	true	"工作项 ID"
//	@Success		200			{object}	map[string]any
//	@Router			/issues/{issue_id}/activities [get]
func (h *IssueHandler) listActivities(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	issueID := int64Param(c, "issue_id")
	limit := intQuery(c, "limit", 50)
	offset := intQuery(c, "offset", 0)

	activities, total, err := h.d.ActivitySvc.ListByIssue(c.Request.Context(), wsID, issueID, limit, offset)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"results": activities, "total": total})
}

// --- Time log handlers ---

// listTimeLogs 列出工时记录。
//
//	@Summary		工时记录列表
//	@Tags			issue
//	@Produce		json
//	@Param			issue_id	path	int	true	"工作项 ID"
//	@Success		200			{object}	map[string]any
//	@Router			/issues/{issue_id}/time-logs [get]
func (h *IssueHandler) listTimeLogs(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	issueID := int64Param(c, "issue_id")
	limit := intQuery(c, "limit", 50)
	offset := intQuery(c, "offset", 0)

	logs, total, err := h.d.TimeLogSvc.ListByIssue(c.Request.Context(), wsID, issueID, limit, offset)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"results": logs, "total": total})
}

// createTimeLog 创建工时记录。
//
//	@Summary		记录工时
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Param			issue_id	path	int	true	"工作项 ID"
//	@Success		201		{object}	TimeLog
//	@Router			/issues/{issue_id}/time-logs [post]
func (h *IssueHandler) createTimeLog(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)
	issueID := int64Param(c, "issue_id")
	userID := c.GetInt64(middleware.CtxUserID)

	var req struct {
		SpentDate       string `json:"spent_date" binding:"required"`
		DurationMinutes int    `json:"duration_minutes" binding:"required,min=1,max=1440"`
		Description     string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	tl, err := h.d.TimeLogSvc.Create(c.Request.Context(), CreateTimeLogInput{
		WorkspaceID:     wsID,
		ProjectID:       projectID,
		IssueID:         issueID,
		UserID:          userID,
		SpentDate:       parseDate(req.SpentDate),
		DurationMinutes: req.DurationMinutes,
		Description:     req.Description,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, tl)
}

// updateTimeLog 更新工时记录。
//
//	@Summary		更新工时记录
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Param			issue_id	path	int	true	"工作项 ID"
//	@Param			log_id		path	int	true	"工时记录 ID"
//	@Success		200			{object}	TimeLog
//	@Router			/issues/{issue_id}/time-logs/{log_id} [patch]
func (h *IssueHandler) updateTimeLog(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	logID := int64Param(c, "log_id")

	var req struct {
		SpentDate       string `json:"spent_date" binding:"required"`
		DurationMinutes int    `json:"duration_minutes" binding:"required,min=1,max=1440"`
		Description     string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	tl, err := h.d.TimeLogSvc.Update(c.Request.Context(), wsID, logID,
		req.DurationMinutes, req.Description, parseDate(req.SpentDate))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, tl)
}

// deleteTimeLog 删除工时记录。
//
//	@Summary		删除工时记录
//	@Tags			issue
//	@Param			issue_id	path	int	true	"工作项 ID"
//	@Param			log_id		path	int	true	"工时记录 ID"
//	@Success		204
//	@Router			/issues/{issue_id}/time-logs/{log_id} [delete]
func (h *IssueHandler) deleteTimeLog(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	logID := int64Param(c, "log_id")

	if err := h.d.TimeLogSvc.Delete(c.Request.Context(), wsID, logID); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// --- request/response types ---

type createIssueRequest struct {
	Type            string         `json:"type" binding:"required,oneof=epic requirement task defect"`
	Name            string         `json:"name" binding:"required,max=500"`
	DescriptionHTML string         `json:"description_html"`
	StateID         int64          `json:"state_id"`
	Priority        string         `json:"priority" binding:"omitempty,oneof=urgent high medium low none"`
	ParentID        *int64         `json:"parent_id"`
	Severity        *int           `json:"severity"`
	FoundPhase      *string        `json:"found_phase"`
	ReproduceSteps  map[string]any `json:"reproduce_steps"`
	Category        *string        `json:"category"`
	Source          *string        `json:"source"`
	Assignees       []int64        `json:"assignees"`
	Labels          []int64        `json:"labels"`
	Modules         []int64        `json:"modules"`
	Point           *int           `json:"point"`
	IsDraft         bool           `json:"is_draft"`
}

type updateIssueRequest struct {
	Name              *string        `json:"name"`
	DescriptionHTML   *string        `json:"description_html"`
	Priority          *string        `json:"priority"`
	TypeCode          *string        `json:"type_code"`
	ParentID          *int64         `json:"parent_id"`
	Severity          *int           `json:"severity"`
	FoundPhase        *string        `json:"found_phase"`
	RootCauseCategory *string        `json:"root_cause_category"`
	Category          *string        `json:"category"`
	Assignees         []int64        `json:"assignees"`
	Labels            []int64        `json:"labels"`
	Modules           []int64        `json:"modules"`
	Source            *string        `json:"source"`
	Point             *int           `json:"point"`
	TargetDate        *string        `json:"target_date"`
	Progress          *int           `json:"progress"`
	DelayReason       *string        `json:"delay_reason"`
	Version           int            `json:"version" binding:"required"`
	FoundVersionID    *int64         `json:"found_version_id"`
	FixVersionID      *int64         `json:"fix_version_id"`
	ReleaseVersionID  *int64         `json:"release_version_id"`
	VerifierID        *int64         `json:"verifier_id,omitempty"`
	ReproduceSteps    map[string]any `json:"reproduce_steps,omitempty"`
}

type reorderIssueRequest struct {
	PrevSortOrder *float64 `json:"prev_sort_order"`
	NextSortOrder *float64 `json:"next_sort_order"`
	Version       *int     `json:"version"`
}

type batchIssuesRequest struct {
	IssueIDs   []int64 `json:"issue_ids" binding:"required,min=1,max=100"`
	ToStateID  *int64  `json:"to_state_id"`
	AssigneeID *int64  `json:"assignee_id"`
	Priority   *string `json:"priority"`
	Delete     bool    `json:"delete"`
}

// --- Content Template handlers ---

// listContentTemplates 列出内容模板（按类型筛选）。
// listContentTemplates 列出内容模板。
//
//	@Summary		列出内容模板
//	@Tags			issue
//	@Produce		json
//	@Success		200	{object}	map[string]any
//	@Router			/content-templates [get]
func (h *IssueHandler) listContentTemplates(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)

	templateType := c.Query("template_type")
	filter := ListTemplatesFilter{
		WorkspaceID:  wsID,
		TemplateType: templateType,
	}

	templates, err := h.d.ContentTplSvc.List(c.Request.Context(), filter)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"results": templates})
}

// createContentTemplateRequest 创建模板请求。
type createContentTemplateRequest struct {
	Name         string         `json:"name" binding:"required"`
	TemplateType string         `json:"template_type" binding:"required,oneof=requirement task defect"`
	ContentJSON  map[string]any `json:"content_json" binding:"required"`
	ContentHTML  string         `json:"content_html"`
	IsDefault    bool           `json:"is_default"`
}

// createContentTemplate 创建内容模板。
//
//	@Summary		创建内容模板
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Success		201	{object}	ContentTemplate
//	@Router			/content-templates [post]
func (h *IssueHandler) createContentTemplate(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	userID := c.GetInt64(middleware.CtxUserID)

	var req createContentTemplateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	tpl, err := h.d.ContentTplSvc.Create(c.Request.Context(), CreateTemplateInput{
		WorkspaceID:  wsID,
		Name:         req.Name,
		TemplateType: req.TemplateType,
		ContentJSON:  req.ContentJSON,
		ContentHTML:  req.ContentHTML,
		IsDefault:    req.IsDefault,
		CreatedBy:    userID,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, tpl)
}

// updateContentTemplateRequest 更新模板请求。
type updateContentTemplateRequest struct {
	Name        *string        `json:"name,omitempty"`
	ContentJSON map[string]any `json:"content_json,omitempty"`
	ContentHTML *string        `json:"content_html,omitempty"`
	IsDefault   *bool          `json:"is_default,omitempty"`
}

// updateContentTemplate 更新内容模板。
//
//	@Summary		更新内容模板
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Param			template_id	path		int		true	"模板 ID"
//	@Success		200			{object}	ContentTemplate
//	@Router			/content-templates/{template_id} [patch]
func (h *IssueHandler) updateContentTemplate(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	templateID := int64Param(c, "template_id")

	var req updateContentTemplateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeErr(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	tpl, err := h.d.ContentTplSvc.Update(c.Request.Context(), UpdateTemplateInput{
		ID:          templateID,
		WorkspaceID: wsID,
		Name:        req.Name,
		ContentJSON: req.ContentJSON,
		ContentHTML: req.ContentHTML,
		IsDefault:   req.IsDefault,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, tpl)
}

// deleteContentTemplate 删除内容模板。
//
//	@Summary		删除内容模板
//	@Tags			issue
//	@Param			template_id	path	int	true	"模板 ID"
//	@Success		204
//	@Router			/content-templates/{template_id} [delete]
func (h *IssueHandler) deleteContentTemplate(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	templateID := int64Param(c, "template_id")

	if err := h.d.ContentTplSvc.Delete(c.Request.Context(), wsID, templateID); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// --- helpers ---

func int64Param(c *gin.Context, key string) int64 {
	v, _ := strconv.ParseInt(c.Param(key), 10, 64)
	return v
}

func intQuery(c *gin.Context, key string, def int) int {
	v, err := strconv.Atoi(c.Query(key))
	if err != nil {
		return def
	}
	return v
}

func sortField(s string) string {
	if strings.HasPrefix(s, "-") {
		return s[1:]
	}
	return s
}

func parseDate(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func fieldDetail(err error) errs.FieldDetail {
	return errs.FieldDetail{Field: "body", Reason: err.Error()}
}

// defaultPriority 请求未指定优先级时默认 'none'，满足数据库 CHECK 约束。
func defaultPriority(p string) IssuePriority {
	if p == "" {
		return PriorityNone
	}
	return IssuePriority(p)
}

func writeErr(c *gin.Context, err error) {
	var appErr *errs.AppError
	if errs.As(err, &appErr) {
		middleware.AbortWithError(c, appErr)
		return
	}
	middleware.AbortWithError(c, errs.ErrInternal)
}

// --- Relation handlers ---

// listRelations 列出工作项关联关系。
//
//	@Summary		列出关联关系
//	@Tags			issue
//	@Produce		json
//	@Param			issue_id	path	int	true	"工作项 ID"
//	@Success		200			{object}	map[string]any
//	@Router			/issues/{issue_id}/relations [get]
func (h *IssueHandler) listRelations(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	issueID := int64Param(c, "issue_id")

	rels, err := h.d.RelationSvc.ListRelations(c.Request.Context(), wsID, issueID)
	if err != nil {
		writeErr(c, err)
		return
	}
	if rels == nil {
		rels = []IssueRelation{}
	}
	c.JSON(http.StatusOK, gin.H{"results": rels})
}

// createRelation 创建关联关系。
//
//	@Summary		创建关联
//	@Description	在工作项之间创建关联关系（blocks/duplicates/relates_to）
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Param			issue_id	path	int	true	"工作项 ID"
//	@Success		201			{object}	IssueRelation
//	@Router			/issues/{issue_id}/relations [post]
func (h *IssueHandler) createRelation(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)
	issueID := int64Param(c, "issue_id")
	userID := c.GetInt64(middleware.CtxUserID)

	var req struct {
		TargetIssueID int64  `json:"target_issue_id" binding:"required"`
		RelationType  string `json:"relation_type" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	rel, err := h.d.RelationSvc.CreateRelation(c.Request.Context(), CreateRelationInput{
		WorkspaceID:   wsID,
		ProjectID:     projectID,
		SourceIssueID: issueID,
		TargetIssueID: req.TargetIssueID,
		RelationType:  req.RelationType,
		CreatedBy:     userID,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, rel)
}

// deleteRelation 删除关联关系。
//
//	@Summary		删除关联
//	@Tags			issue
//	@Param			issue_id	path	int	true	"工作项 ID"
//	@Param			relation_id	path	int	true	"关联 ID"
//	@Success		204
//	@Router			/issues/{issue_id}/relations/{relation_id} [delete]
func (h *IssueHandler) deleteRelation(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	relationID := int64Param(c, "relation_id")

	if err := h.d.RelationSvc.DeleteRelation(c.Request.Context(), wsID, relationID); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// --- Comment handlers ---

// listComments 列出工作项评论。
//
//	@Summary		列出评论
//	@Tags			issue
//	@Produce		json
//	@Param			issue_id	path	int		true	"工作项 ID"
//	@Param			limit		query	int		false	"每页数"
//	@Param			offset		query	int		false	"偏移"
//	@Success		200			{object}	map[string]any
//	@Router			/issues/{issue_id}/comments [get]
func (h *IssueHandler) listComments(c *gin.Context) {
	issueID := int64Param(c, "issue_id")

	comments, err := h.d.CommentSvc.ListByIssue(c.Request.Context(), issueID)
	if err != nil {
		writeErr(c, err)
		return
	}
	if comments == nil {
		comments = []Comment{}
	}
	c.JSON(http.StatusOK, gin.H{"results": comments})
}

// createComment 创建评论。
//
//	@Summary		添加评论
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Param			issue_id	path	int						true	"工作项 ID"
//	@Success		201			{object}	Comment
//	@Router			/issues/{issue_id}/comments [post]
func (h *IssueHandler) createComment(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	projectID := c.GetInt64(middleware.CtxProjectID)
	issueID := int64Param(c, "issue_id")
	userID := c.GetInt64(middleware.CtxUserID)

	var req struct {
		ContentJSON     string  `json:"content_json"`
		ContentHTML     string  `json:"content_html"`
		ContentStripped string  `json:"content_stripped"`
		Mentions        []int64 `json:"mentions"`
		ParentID        *int64  `json:"parent_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	// XSS 防御：服务端二次净化 HTML（客户端 ProseMirror 渲染不可信）
	htmlSanitized := SanitizeHTML(req.ContentHTML)
	strippedSafe := StripHTML(req.ContentStripped)

	comment, err := h.d.CommentSvc.CreateWithEvent(c.Request.Context(), CreateCommentInput{
		IssueID:         issueID,
		WorkspaceID:     wsID,
		ProjectID:       projectID,
		ContentJSON:     []byte(req.ContentJSON),
		ContentHTML:     htmlSanitized,
		ContentStripped: strippedSafe,
		CreatedBy:       userID,
		Mentions:        req.Mentions,
		ParentID:        req.ParentID,
	})
	if err != nil {
		writeErr(c, err)
		return
	}

	// 通知被 @ 提及的用户 + 广播评论事件
	h.notifyCommentCreated(c.Request.Context(), wsID, issueID, req.Mentions, userID,
		comment.CreatorName, h.issueTitle(c, wsID, issueID))
	// 通知关注者（有人评论了我关注的工作项）
	h.notifyIssueWatchers(c.Request.Context(), wsID, issueID, userID, "issue.commented",
		comment.CreatorName, h.issueTitle(c, wsID, issueID), "你关注的工作项有新评论")
	h.broadcastIssueUpdated(c.Request.Context(), wsID, projectID, issueID, userID, -1)

	c.JSON(http.StatusCreated, comment)
}

// updateComment 更新评论。
//
//	@Summary		更新评论
//	@Tags			issue
//	@Accept			json
//	@Produce		json
//	@Param			issue_id	path	int	true	"工作项 ID"
//	@Param			comment_id	path	int	true	"评论 ID"
//	@Success		200			{object}	Comment
//	@Router			/issues/{issue_id}/comments/{comment_id} [patch]
func (h *IssueHandler) updateComment(c *gin.Context) {
	commentID := int64Param(c, "comment_id")
	userID := c.GetInt64(middleware.CtxUserID)

	var req struct {
		ContentJSON     string  `json:"content_json"`
		ContentHTML     string  `json:"content_html"`
		ContentStripped string  `json:"content_stripped"`
		Mentions        []int64 `json:"mentions"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, errs.ErrValidation.WithDetails(fieldDetail(err)))
		return
	}

	// XSS 防御：服务端二次净化 HTML
	htmlSanitized := SanitizeHTML(req.ContentHTML)
	strippedSafe := StripHTML(req.ContentStripped)

	comment, err := h.d.CommentSvc.Update(c.Request.Context(), commentID, userID, UpdateCommentInput{
		ContentJSON:     []byte(req.ContentJSON),
		ContentHTML:     htmlSanitized,
		ContentStripped: strippedSafe,
		Mentions:        req.Mentions,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, comment)
}

// deleteComment 删除评论。
//
//	@Summary		删除评论
//	@Tags			issue
//	@Param			issue_id	path	int	true	"工作项 ID"
//	@Param			comment_id	path	int	true	"评论 ID"
//	@Success		204
//	@Router			/issues/{issue_id}/comments/{comment_id} [delete]
func (h *IssueHandler) deleteComment(c *gin.Context) {
	commentID := int64Param(c, "comment_id")
	userID := c.GetInt64(middleware.CtxUserID)

	if err := h.d.CommentSvc.Delete(c.Request.Context(), commentID, userID); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// --- Watch handlers ---// ============================================================

// xlsxToCSVReader 将上传的 .xlsx 文件转换为 CSV reader 供 Import 解析。
//
// 纯标准库实现（archive/zip + encoding/xml），无需引入第三方依赖：
//  1. 读取 xl/sharedStrings.xml 建立「索引 → 字符串」映射；
//  2. 读取 xl/workbook.xml + _rels 定位第一个工作表；
//  3. 解析该工作表单元格（支持共享字符串 t="s" 与内联字符串 t="inlineStr"），
//     按行输出为 CSV，交回既有的 CSV 导入管线。
//
// 覆盖 Excel / WPS / Numbers / Google Sheets 导出的常规单表结构。
func xlsxToCSVReader(src io.Reader) (io.Reader, error) {
	raw, err := io.ReadAll(src)
	if err != nil {
		return nil, errs.ErrValidation.Wrap(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, errs.ErrValidation.WithDetails(
			errs.FieldDetail{Field: "xlsx", Reason: "不是合法的 .xlsx 压缩包: " + err.Error()},
		)
	}

	shared := loadSharedStrings(zr)
	sheetPath, err := firstSheetPath(zr)
	if err != nil {
		return nil, err
	}
	sheetFile, err := zr.Open(sheetPath)
	if err != nil {
		return nil, errs.ErrValidation.Wrap(err)
	}
	defer sheetFile.Close()

	sheetXML, err := io.ReadAll(sheetFile)
	if err != nil {
		return nil, errs.ErrValidation.Wrap(err)
	}

	rows := parseSheet(sheetXML, shared)
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.WriteAll(rows); err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	return &buf, nil
}

// loadSharedStrings 解析 xl/sharedStrings.xml（若存在），返回索引→字符串。
func loadSharedStrings(zr *zip.Reader) []string {
	for _, f := range zr.File {
		if strings.EqualFold(f.Name, "xl/sharedStrings.xml") {
			rc, err := f.Open()
			if err != nil {
				return nil
			}
			data, _ := io.ReadAll(rc)
			rc.Close()
			return parseSharedStrings(data)
		}
	}
	return nil
}

// parseSharedStrings 解析 <sst><si>…</si></sst>。
// 一个 <si> 可能含多个 <t>（含富文本 <r><t>），需拼接。
func parseSharedStrings(data []byte) []string {
	var out []string
	dec := xml.NewDecoder(bytes.NewReader(data))
	var buf strings.Builder
	inSI, inT := false, false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "si":
				inSI = true
				buf.Reset()
			case "t":
				inT = true
			}
		case xml.CharData:
			if inSI && inT {
				buf.Write(el)
			}
		case xml.EndElement:
			switch el.Name.Local {
			case "si":
				out = append(out, buf.String())
				inSI = false
				buf.Reset()
			case "t":
				inT = false
			}
		}
	}
	return out
}

// firstSheetPath 通过 workbook.xml 与 _rels 找到第一个工作表的实际路径。
func firstSheetPath(zr *zip.Reader) (string, error) {
	var wbData []byte
	for _, f := range zr.File {
		if strings.EqualFold(f.Name, "xl/workbook.xml") {
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			wbData, _ = io.ReadAll(rc)
			rc.Close()
			break
		}
	}
	if wbData == nil {
		// 退化：直接找 worksheets/sheet1.xml
		for _, f := range zr.File {
			if strings.EqualFold(f.Name, "xl/worksheets/sheet1.xml") {
				return f.Name, nil
			}
		}
		return "", errs.ErrValidation.WithDetails(
			errs.FieldDetail{Field: "xlsx", Reason: "找不到 workbook.xml 或工作表"},
		)
	}

	// 解析 <sheet name="..." r:id="rIdN"/> 与 <Relationships><Relationship Id="rIdN" Target="worksheets/sheet1.xml"/>
	type rel struct {
		ID, Target string
	}
	ridToTarget := map[string]string{}
	dec := xml.NewDecoder(bytes.NewReader(wbData))
	inRels := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok {
			if se.Name.Local == "Relationships" {
				inRels = true
				continue
			}
			if inRels && se.Name.Local == "Relationship" {
				var id, target string
				for _, a := range se.Attr {
					switch a.Name.Local {
					case "Id":
						id = a.Value
					case "Target":
						target = a.Value
					}
				}
				if id != "" {
					ridToTarget[id] = target
				}
			}
			if se.Name.Local == "sheet" {
				var rid string
				for _, a := range se.Attr {
					if a.Name.Space != "" && strings.Contains(strings.ToLower(a.Name.Space), "relationships") && a.Name.Local == "id" {
						rid = a.Value
					}
					if a.Name.Local == "id" && rid == "" {
						// 部分导出使用默认命名空间下的 r:id
						rid = a.Value
					}
				}
				if t, ok := ridToTarget[rid]; ok {
					if strings.HasPrefix(t, "/") {
						return strings.TrimPrefix(t, "/"), nil
					}
					return "xl/" + t, nil
				}
			}
		}
	}
	// 退化：取第一个 worksheets/sheetN.xml
	for _, f := range zr.File {
		if strings.HasPrefix(strings.ToLower(f.Name), "xl/worksheets/sheet") && strings.HasSuffix(strings.ToLower(f.Name), ".xml") {
			return f.Name, nil
		}
	}
	return "", errs.ErrValidation.WithDetails(
		errs.FieldDetail{Field: "xlsx", Reason: "无法定位工作表"},
	)
}

// parseSheet 解析工作表 XML，返回二维字符串（行×单元格）。
// 支持：共享字符串 t="s"（<v> 为索引）、内联字符串 t="inlineStr"（<is><t>）、
// 普通数值/文本（<v> 字面量）。
func parseSheet(data []byte, shared []string) [][]string {
	var rows [][]string
	dec := xml.NewDecoder(bytes.NewReader(data))
	var curRow []string
	expectCol := 0 // 期望的下一列索引（1-based），用于补齐空列
	inRow, inV, inIs, inT := false, false, false, false
	var cellType, cellRef string
	var sb strings.Builder

	flushCell := func() {
		// 根据 cellRef 计算列索引，补齐中间空列
		col := colIndex(cellRef)
		for expectCol < col-1 {
			curRow = append(curRow, "")
			expectCol++
		}
		curRow = append(curRow, sb.String())
		expectCol = col
		sb.Reset()
	}

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "row":
				if inRow {
					rows = append(rows, curRow)
				}
				inRow = true
				curRow = nil
				expectCol = 0
			case "c":
				cellType = ""
				cellRef = ""
				for _, a := range el.Attr {
					switch a.Name.Local {
					case "r":
						cellRef = a.Value
					case "t":
						cellType = a.Value
					}
				}
			case "v":
				inV = true
				sb.Reset()
			case "is":
				inIs = true
			case "t":
				inT = true
				if !inIs {
					sb.Reset()
				}
			}
		case xml.CharData:
			if inV {
				text := string(el)
				if cellType == "s" {
					if idx, e := strconv.Atoi(strings.TrimSpace(text)); e == nil && idx >= 0 && idx < len(shared) {
						sb.WriteString(shared[idx])
					}
				} else {
					sb.WriteString(text)
				}
			} else if inIs && inT {
				sb.Write(el)
			}
		case xml.EndElement:
			switch el.Name.Local {
			case "c":
				flushCell()
				inV, inIs, inT = false, false, false
				cellType = ""
			case "v":
				inV = false
			case "t":
				inT = false
			case "is":
				inIs = false
			case "row":
				// 行结束：把当前行写入（若 inRow 为真且 curRow 非空或空行也保留）
				rows = append(rows, curRow)
				inRow = false
				curRow = nil
				expectCol = 0
			}
		}
	}
	if inRow && curRow != nil {
		rows = append(rows, curRow)
	}
	return rows
}

// colIndex 将单元格引用（如 "AB12"）解析为 1-based 列号。
func colIndex(ref string) int {
	i := 0
	for i < len(ref) && (ref[i] < 'A' || ref[i] > 'Z') {
		i++
	}
	letters := ref[i:]
	n := 0
	for _, ch := range letters {
		if ch < 'A' || ch > 'Z' {
			break
		}
		n = n*26 + int(ch-'A'+1)
	}
	if n == 0 {
		return 1
	}
	return n
}

// watchIssue 关注工作项（订阅通知）。
//
//	@Summary		关注工作项
//	@Tags			issue
//	@Param			issue_id	path	int	true	"工作项 ID"
//	@Success		204
//	@Router			/issues/{issue_id}/watch [post]
func (h *IssueHandler) watchIssue(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	issueID := int64Param(c, "issue_id")
	userID := c.GetInt64(middleware.CtxUserID)

	if err := h.d.IssueSvc.Watch(c.Request.Context(), wsID, issueID, userID); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// unwatchIssue 取消关注工作项。
//
//	@Summary		取消关注
//	@Tags			issue
//	@Param			issue_id	path	int	true	"工作项 ID"
//	@Success		204
//	@Router			/issues/{issue_id}/watch [delete]
func (h *IssueHandler) unwatchIssue(c *gin.Context) {
	wsID := c.GetInt64(middleware.CtxWorkspaceID)
	issueID := int64Param(c, "issue_id")
	userID := c.GetInt64(middleware.CtxUserID)

	if err := h.d.IssueSvc.Unwatch(c.Request.Context(), wsID, issueID, userID); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
