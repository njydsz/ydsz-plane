// Package governance — HTTP handlers。
package governance

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/njydsz/ydsz-plane/internal/interfaces/middleware"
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

// Register 注册路由（工作空间级）。
func (h *Handler) Register(r *gin.RouterGroup) {
	g := r.Group("/governance")
	g.GET("/catalog", h.GetCatalog)
	g.GET("/states", h.ListStates)
	g.POST("/states", h.CreateState)
	g.GET("/labels", h.ListLabels)
	g.POST("/labels", h.CreateLabel)
	g.GET("/types", h.ListTypes)
	g.POST("/types", h.CreateType)
	g.GET("/bindings/:project_id", h.GetBinding)
	g.PUT("/bindings/:project_id", h.UpsertBinding)
	g.POST("/check", h.CheckConstraints)
}

// --- helpers ---

func intParam(c *gin.Context, key string) int64 {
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

func (h *Handler) fail(c *gin.Context, err error) {
	switch err {
	case ErrNotFound, ErrBindingNotFound:
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	default:
		if ec, ok := err.(interface{ HTTPStatus() int }); ok {
			c.JSON(ec.HTTPStatus(), gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}

// GetCatalog godoc
//
//	@Summary		治理目录
//	@Tags			governance
//	@Produce		json
//	@Success		200	{object}	Catalog
//	@Router			/governance/catalog [get]
func (h *Handler) GetCatalog(c *gin.Context) {
	catalog, err := h.d.Svc.GetCatalog(c.Request.Context(), c.GetInt64(middleware.CtxWorkspaceID))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, catalog)
}

// ListStates godoc
//
//	@Summary		状态目录
//	@Tags			governance
//	@Produce		json
//	@Success		200	{object}	map[string]any
//	@Router			/governance/states [get]
func (h *Handler) ListStates(c *gin.Context) {
	items, err := h.d.Svc.ListStates(c.Request.Context(), c.GetInt64(middleware.CtxWorkspaceID))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// CreateState godoc
//
//	@Summary		创建状态
//	@Tags			governance
//	@Accept			json
//	@Produce		json
//	@Success		201	{object}	State
//	@Router			/governance/states [post]
func (h *Handler) CreateState(c *gin.Context) {
	var body struct {
		Name      string `json:"name"`
		Group     string `json:"group"`
		Color     string `json:"color"`
		SortOrder int    `json:"sort_order"`
		Required  bool   `json:"is_required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	st, err := h.d.Svc.CreateState(c.Request.Context(), c.GetInt64(middleware.CtxWorkspaceID),
		body.Name, body.Group, body.Color, body.SortOrder, body.Required, c.GetInt64(middleware.CtxUserID))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, st)
}

// ListLabels godoc
//
//	@Summary		标签目录
//	@Tags			governance
//	@Produce		json
//	@Success		200	{object}	map[string]any
//	@Router			/governance/labels [get]
func (h *Handler) ListLabels(c *gin.Context) {
	items, err := h.d.Svc.ListLabels(c.Request.Context(), c.GetInt64(middleware.CtxWorkspaceID))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// CreateLabel godoc
//
//	@Summary		创建标签
//	@Tags			governance
//	@Accept			json
//	@Produce		json
//	@Success		201	{object}	Label
//	@Router			/governance/labels [post]
func (h *Handler) CreateLabel(c *gin.Context) {
	var body struct {
		Name        string `json:"name"`
		Color       string `json:"color"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	l, err := h.d.Svc.CreateLabel(c.Request.Context(), c.GetInt64(middleware.CtxWorkspaceID),
		body.Name, body.Color, body.Description, c.GetInt64(middleware.CtxUserID))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, l)
}

// ListTypes godoc
//
//	@Summary		工作项类型目录
//	@Tags			governance
//	@Produce		json
//	@Success		200	{object}	map[string]any
//	@Router			/governance/types [get]
func (h *Handler) ListTypes(c *gin.Context) {
	items, err := h.d.Svc.ListTypes(c.Request.Context(), c.GetInt64(middleware.CtxWorkspaceID))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// CreateType godoc
//
//	@Summary		创建工作项类型
//	@Tags			governance
//	@Accept			json
//	@Produce		json
//	@Success		201	{object}	WorkItemType
//	@Router			/governance/types [post]
func (h *Handler) CreateType(c *gin.Context) {
	var body struct {
		Name        string `json:"name"`
		Code        string `json:"code"`
		Color       string `json:"color"`
		Icon        string `json:"icon"`
		Description string `json:"description"`
		Level       int    `json:"level"`
		Required    bool   `json:"is_required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	t, err := h.d.Svc.CreateType(c.Request.Context(), c.GetInt64(middleware.CtxWorkspaceID),
		body.Name, body.Code, body.Color, body.Icon, body.Description, body.Level, body.Required, c.GetInt64(middleware.CtxUserID))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, t)
}

// GetBinding godoc
//
//	@Summary		项目绑定
//	@Tags			governance
//	@Produce		json
//	@Success		200	{object}	ProjectBinding
//	@Router			/governance/bindings/{project_id} [get]
func (h *Handler) GetBinding(c *gin.Context) {
	b, err := h.d.Svc.GetBinding(c.Request.Context(), c.GetInt64(middleware.CtxWorkspaceID), intParam(c, "project_id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, b)
}

// UpsertBinding godoc
//
//	@Summary		更新项目绑定
//	@Tags			governance
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	ProjectBinding
//	@Router			/governance/bindings/{project_id} [put]
func (h *Handler) UpsertBinding(c *gin.Context) {
	var body struct {
		Mode      string   `json:"mode"`
		StateIDs  []int64  `json:"state_ids"`
		LabelIDs  []int64  `json:"label_ids"`
		TypeCodes []string `json:"type_codes"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	b, err := h.d.Svc.UpsertBinding(c.Request.Context(), c.GetInt64(middleware.CtxWorkspaceID), intParam(c, "project_id"),
		BindingMode(body.Mode), body.StateIDs, body.LabelIDs, body.TypeCodes, c.GetInt64(middleware.CtxUserID))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, b)
}

// CheckConstraints godoc
//
//	@Summary		约束校验
//	@Tags			governance
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	ConstraintCheck
//	@Router			/governance/check [post]
func (h *Handler) CheckConstraints(c *gin.Context) {
	var body struct {
		ProjectID int64  `json:"project_id"`
		StateName string `json:"state_name"`
		TypeCode  string `json:"type_code"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	result, err := h.d.Svc.CheckConstraints(c.Request.Context(), c.GetInt64(middleware.CtxWorkspaceID), body.ProjectID, body.StateName, body.TypeCode)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
