// Package testmgmt — 测试管理 HTTP handlers。
//
// 路由挂载于 /api/v1/workspaces/:workspace_id/projects/:project_id/test-cases
// 与 .../test-runs。
package testmgmt

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/njydsz/ydsz-plane/internal/interfaces/middleware"
	"github.com/njydsz/ydsz-plane/pkg/errs"
)

// HandlerDeps handler 依赖。
type HandlerDeps struct {
	Svc *Service
}

// Handler Gin handler 集合。
type Handler struct {
	d *HandlerDeps
}

// NewHandler 构造 handler。
func NewHandler(d *HandlerDeps) *Handler { return &Handler{d: d} }

// RegisterRead 注册只读路由（需 workspace:read）。
func (h *Handler) RegisterRead(r *gin.RouterGroup) {
	cases := r.Group("/test-cases")
	cases.GET("", h.ListTestCases)
	cases.GET("/:case_id", h.GetTestCase)

	runs := r.Group("/test-runs")
	runs.GET("", h.ListTestRuns)
	runs.GET("/:run_id", h.GetTestRun)
}

// RegisterWrite 注册写路由（需 project:update）。
func (h *Handler) RegisterWrite(r *gin.RouterGroup) {
	cases := r.Group("/test-cases")
	cases.POST("", h.CreateTestCase)
	cases.PATCH("/:case_id", h.UpdateTestCase)
	cases.DELETE("/:case_id", h.DeleteTestCase)

	runs := r.Group("/test-runs")
	runs.POST("", h.CreateTestRun)
	runs.PUT("/:run_id/results", h.UpsertRunResult)
	runs.POST("/:run_id/reopen", h.ReopenTestRun)
	runs.DELETE("/:run_id", h.DeleteTestRun)
}

// Register 注册全部路由。
func (h *Handler) Register(r *gin.RouterGroup) {
	h.RegisterRead(r)
	h.RegisterWrite(r)
}

// --- helpers ---

func (h *Handler) fail(c *gin.Context, err error) {
	var appErr *errs.AppError
	if errors.As(err, &appErr) {
		middleware.AbortWithError(c, appErr)
		return
	}
	switch {
	case errors.Is(err, ErrTestCaseNotFound), errors.Is(err, ErrTestRunNotFound):
		middleware.AbortWithError(c, errs.ErrNotFound)
	case errors.Is(err, ErrInvalidStatus):
		// 契约要求：非法结果状态返回 400。
		middleware.AbortWithError(c, errs.New(string(errs.CodeValidation), err.Error(), http.StatusBadRequest))
	default:
		middleware.AbortWithError(c, errs.ErrInternal)
	}
}

// bindError 把请求体绑定失败统一渲染为 400。
func bindError(c *gin.Context, err error) {
	middleware.AbortWithError(c, errs.New(string(errs.CodeValidation), err.Error(), http.StatusBadRequest))
}

func paramInt(c *gin.Context, key string) int64 {
	n, _ := strconv.ParseInt(c.Param(key), 10, 64)
	return n
}

func intQuery(c *gin.Context, key string, def int) int {
	if v := c.Query(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

func (h *Handler) projectID(c *gin.Context) int64 {
	return c.GetInt64(middleware.CtxProjectID)
}

func (h *Handler) userID(c *gin.Context) int64 {
	return c.GetInt64(middleware.CtxUserID)
}

// --- TestCase handlers ---

// ListTestCases godoc
//
//	@Summary		测试用例列表
//	@Tags			test-management
//	@Produce		json
//	@Success		200	{object}	map[string]any
//	@Router			/test-cases [get]
func (h *Handler) ListTestCases(c *gin.Context) {
	items, err := h.d.Svc.ListTestCases(c.Request.Context(), h.projectID(c),
		intQuery(c, "limit", 200), intQuery(c, "offset", 0))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GetTestCase godoc
//
//	@Summary		测试用例详情
//	@Tags			test-management
//	@Produce		json
//	@Success		200	{object}	TestCase
//	@Router			/test-cases/{case_id} [get]
func (h *Handler) GetTestCase(c *gin.Context) {
	tc, err := h.d.Svc.GetTestCase(c.Request.Context(), h.projectID(c), paramInt(c, "case_id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, tc)
}

// CreateTestCase godoc
//
//	@Summary		创建测试用例
//	@Tags			test-management
//	@Accept			json
//	@Produce		json
//	@Param			body	body	object{title=string,description=string,precondition=string,steps=string,priority=string,sort_order=int}	true	"用例内容"
//	@Success		201	{object}	TestCase
//	@Router			/test-cases [post]
func (h *Handler) CreateTestCase(c *gin.Context) {
	var body struct {
		Title        string `json:"title"`
		Description  string `json:"description"`
		Precondition string `json:"precondition"`
		Steps        string `json:"steps"`
		Priority     string `json:"priority"`
		SortOrder    int    `json:"sort_order"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		bindError(c, err)
		return
	}
	tc, err := h.d.Svc.CreateTestCase(c.Request.Context(), h.projectID(c), h.userID(c), CreateTestCaseInput{
		Title:        body.Title,
		Description:  body.Description,
		Precondition: body.Precondition,
		Steps:        body.Steps,
		Priority:     body.Priority,
		SortOrder:    body.SortOrder,
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, tc)
}

// UpdateTestCase godoc
//
//	@Summary		更新测试用例
//	@Tags			test-management
//	@Accept			json
//	@Produce		json
//	@Param			body	body	object{title=string,description=string,precondition=string,steps=string,priority=string,sort_order=int}	true	"可更新字段（nil 表示不更新）"
//	@Success		200	{object}	TestCase
//	@Router			/test-cases/{case_id} [patch]
func (h *Handler) UpdateTestCase(c *gin.Context) {
	var body struct {
		Title        *string `json:"title"`
		Description  *string `json:"description"`
		Precondition *string `json:"precondition"`
		Steps        *string `json:"steps"`
		Priority     *string `json:"priority"`
		SortOrder    *int    `json:"sort_order"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		bindError(c, err)
		return
	}
	tc, err := h.d.Svc.UpdateTestCase(c.Request.Context(), h.projectID(c), paramInt(c, "case_id"), UpdateTestCaseInput{
		Title:        body.Title,
		Description:  body.Description,
		Precondition: body.Precondition,
		Steps:        body.Steps,
		Priority:     body.Priority,
		SortOrder:    body.SortOrder,
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, tc)
}

// DeleteTestCase godoc
//
//	@Summary		删除测试用例（软删）
//	@Tags			test-management
//	@Produce		json
//	@Success		204
//	@Router			/test-cases/{case_id} [delete]
func (h *Handler) DeleteTestCase(c *gin.Context) {
	if err := h.d.Svc.DeleteTestCase(c.Request.Context(), h.projectID(c), paramInt(c, "case_id")); err != nil {
		h.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// --- TestRun handlers ---

// ListTestRuns godoc
//
//	@Summary		测试轮次列表（含 summary）
//	@Tags			test-management
//	@Produce		json
//	@Success		200	{object}	map[string]any
//	@Router			/test-runs [get]
func (h *Handler) ListTestRuns(c *gin.Context) {
	items, err := h.d.Svc.ListTestRuns(c.Request.Context(), h.projectID(c),
		intQuery(c, "limit", 200), intQuery(c, "offset", 0))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GetTestRun godoc
//
//	@Summary		测试轮次详情（含结果）
//	@Tags			test-management
//	@Produce		json
//	@Success		200	{object}	map[string]any
//	@Router			/test-runs/{run_id} [get]
func (h *Handler) GetTestRun(c *gin.Context) {
	run, items, err := h.d.Svc.GetTestRun(c.Request.Context(), h.projectID(c), paramInt(c, "run_id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"run": run, "items": items})
}

// CreateTestRun godoc
//
//	@Summary		创建测试轮次（生成初始 pending 结果）
//	@Tags			test-management
//	@Accept			json
//	@Produce		json
//	@Param			body	body	object{title=string,case_ids=[]int64}	true	"轮次标题与用例 ID 列表"
//	@Success		201	{object}	map[string]any
//	@Router			/test-runs [post]
func (h *Handler) CreateTestRun(c *gin.Context) {
	var body struct {
		Title   string  `json:"title"`
		CaseIDs []int64 `json:"case_ids"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		bindError(c, err)
		return
	}
	run, items, err := h.d.Svc.CreateTestRun(c.Request.Context(), h.projectID(c), h.userID(c), CreateTestRunInput{
		Title:   body.Title,
		CaseIDs: body.CaseIDs,
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"run": run, "items": items})
}

// UpsertRunResult godoc
//
//	@Summary		写入/更新执行结果（upsert，非法 status 返回 400）
//	@Tags			test-management
//	@Accept			json
//	@Produce		json
//	@Param			body	body	object{case_id=int64,status=string,comment=string,defect_issue_id=int64}	true	"执行结果"
//	@Success		200	{object}	TestRunResult
//	@Router			/test-runs/{run_id}/results [put]
func (h *Handler) UpsertRunResult(c *gin.Context) {
	var body struct {
		CaseID        int64  `json:"case_id"`
		Status        string `json:"status"`
		Comment       string `json:"comment"`
		DefectIssueID *int64 `json:"defect_issue_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		bindError(c, err)
		return
	}
	result, err := h.d.Svc.UpsertRunResult(c.Request.Context(), h.projectID(c), paramInt(c, "run_id"), h.userID(c), UpsertResultInput{
		CaseID:        body.CaseID,
		Status:        body.Status,
		Comment:       body.Comment,
		DefectIssueID: body.DefectIssueID,
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// ReopenTestRun godoc
//
//	@Summary		重开测试轮次（重置全部结果为 pending）
//	@Tags			test-management
//	@Produce		json
//	@Success		200	{object}	TestRun
//	@Router			/test-runs/{run_id}/reopen [post]
func (h *Handler) ReopenTestRun(c *gin.Context) {
	run, err := h.d.Svc.ReopenTestRun(c.Request.Context(), h.projectID(c), paramInt(c, "run_id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

// DeleteTestRun godoc
//
//	@Summary		删除测试轮次（软删）
//	@Tags			test-management
//	@Produce		json
//	@Success		204
//	@Router			/test-runs/{run_id} [delete]
func (h *Handler) DeleteTestRun(c *gin.Context) {
	if err := h.d.Svc.DeleteTestRun(c.Request.Context(), h.projectID(c), paramInt(c, "run_id")); err != nil {
		h.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
