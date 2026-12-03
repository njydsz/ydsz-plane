// Package preference — 视图偏好持久化及命名视图管理。
//
// 提供命名视图（Named View）的完整生命周期：创建、更新、删除、设为默认，
// 支持"过滤器 + 排序 + 分组 + 列配置"的组合保存。
package preference

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/njydsz/ydsz-plane/pkg/errs"
	"github.com/njydsz/ydsz-plane/pkg/strutil"
)

// SavedViewScope 视图范围枚举。
type SavedViewScope string

const (
	ScopePersonal SavedViewScope = "personal"
	ScopeTeam     SavedViewScope = "team"
	ScopeDefault  SavedViewScope = "default"
)

// SavedView 命名视图模型。
type SavedView struct {
	ID          int64           `json:"id"`
	WorkspaceID int64           `json:"workspace_id"`
	ProjectID   int64           `json:"project_id"`
	Name        string          `json:"name"`
	Type        ViewType        `json:"type"`
	Filters     json.RawMessage `json:"filters,omitempty"`
	Columns     json.RawMessage `json:"columns,omitempty"`
	Sort        json.RawMessage `json:"sort,omitempty"`
	IsShared    bool            `json:"is_shared"`
	UserID      int64           `json:"user_id"`
	Status      string          `json:"status"`
	CreatedAt   string          `json:"created_at"`
	UpdatedAt   string          `json:"updated_at"`
}

// CreateViewInput 创建视图入参。
type CreateViewInput struct {
	Name     string          `json:"name" binding:"required,max=128"`
	Type     ViewType        `json:"type" binding:"required"`
	Filters  json.RawMessage `json:"filters"`
	Columns  json.RawMessage `json:"columns"`
	Sort     json.RawMessage `json:"sort"`
	IsShared bool            `json:"is_shared"`
}

// UpdateViewInput 更新视图入参（部分更新）。
type UpdateViewInput struct {
	Name     *string          `json:"name"`
	Type     *ViewType        `json:"type"`
	Filters  *json.RawMessage `json:"filters"`
	Columns  *json.RawMessage `json:"columns"`
	Sort     *json.RawMessage `json:"sort"`
	IsShared *bool            `json:"is_shared"`
}

// ViewService 命名视图管理服务。
type ViewService struct {
	db *pgxpool.Pool
}

// NewViewService 创建视图管理服务。
func NewViewService(db *pgxpool.Pool) *ViewService {
	return &ViewService{db: db}
}

// EnsureSchema 确保 saved_views 表存在。
// 注意：列定义必须与本文件的 CRUD SQL（view_type/filters/columns/sort/user_id/status）保持一致，
// 否则在未经 sql/ydsz-plane-init.sql 初始化的库上会出现「列不存在」的运行期错误。
func (s *ViewService) EnsureSchema(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS saved_views (
			id BIGSERIAL PRIMARY KEY,
			workspace_id BIGINT NOT NULL DEFAULT 0,
			project_id BIGINT,
			name VARCHAR(255) NOT NULL,
			view_type VARCHAR(20) NOT NULL DEFAULT 'list',
			filters JSONB NOT NULL DEFAULT '{}',
			columns JSONB NOT NULL DEFAULT '[]',
			sort JSONB NOT NULL DEFAULT '{}',
			is_shared BOOLEAN NOT NULL DEFAULT false,
			user_id BIGINT NOT NULL,
			status VARCHAR(20) NOT NULL DEFAULT 'active',
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`)
	return err
}

// Create 创建新视图。
func (s *ViewService) Create(ctx context.Context, wsID, projectID, userID int64, input *CreateViewInput) (*SavedView, error) {
	if input.Name == "" {
		return nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "name", Reason: "视图名称不能为空"})
	}
	if input.Type == "" {
		return nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "type", Reason: "必须指定视图类型"})
	}
	filters := defaultJSON(input.Filters, "{}")
	columns := defaultJSON(input.Columns, "[]")
	sort := defaultJSON(input.Sort, "{}")

	var v SavedView
	err := s.db.QueryRow(ctx, `
		INSERT INTO saved_views (workspace_id, project_id, name, view_type, filters, columns, sort, is_shared, user_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id, workspace_id, project_id, name, view_type, filters, columns, sort, is_shared, user_id, status, created_at::text, updated_at::text`,
		wsID, projectID, input.Name, string(input.Type),
		filters, columns, sort, input.IsShared, userID).
		Scan(&v.ID, &v.WorkspaceID, &v.ProjectID, &v.Name, &v.Type, &v.Filters, &v.Columns, &v.Sort,
			&v.IsShared, &v.UserID, &v.Status, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	return &v, nil
}

// Update 更新视图（仅 owner 可编辑）。
func (s *ViewService) Update(ctx context.Context, viewID, userID int64, input *UpdateViewInput) (*SavedView, error) {
	// 先查所有者
	ownerID, err := s.getOwnerID(ctx, viewID)
	if err != nil {
		return nil, err
	}
	if ownerID != userID {
		return nil, errs.ErrForbidden.WithDetails(errs.FieldDetail{Field: "view_id", Reason: "只有视图创建者可编辑"})
	}

	// 动态构建 UPDATE
	setClauses := []string{}
	args := []interface{}{viewID}
	argIdx := 2

	if input.Name != nil {
		setClauses = append(setClauses, "name = $"+strutil.FastItoa(argIdx))
		args = append(args, *input.Name)
		argIdx++
	}
	if input.Type != nil {
		setClauses = append(setClauses, "view_type = $"+strutil.FastItoa(argIdx))
		args = append(args, string(*input.Type))
		argIdx++
	}
	if input.Filters != nil {
		setClauses = append(setClauses, "filters = $"+strutil.FastItoa(argIdx))
		args = append(args, *input.Filters)
		argIdx++
	}
	if input.Columns != nil {
		setClauses = append(setClauses, "columns = $"+strutil.FastItoa(argIdx))
		args = append(args, *input.Columns)
		argIdx++
	}
	if input.Sort != nil {
		setClauses = append(setClauses, "sort = $"+strutil.FastItoa(argIdx))
		args = append(args, *input.Sort)
		argIdx++
	}
	if input.IsShared != nil {
		setClauses = append(setClauses, "is_shared = $"+strutil.FastItoa(argIdx))
		args = append(args, *input.IsShared)
		argIdx++
	}

	if len(setClauses) == 0 {
		// 无变更，直接返回现有视图
		return s.Get(ctx, viewID)
	}

	setClauses = append(setClauses, "updated_at = now()")
	query := `UPDATE saved_views SET ` + joinStrings(setClauses, ", ") + ` WHERE id = $1
		RETURNING id, workspace_id, project_id, name, view_type, filters, columns, sort, is_shared, user_id, status, created_at::text, updated_at::text`

	var v SavedView
	err = s.db.QueryRow(ctx, query, args...).
		Scan(&v.ID, &v.WorkspaceID, &v.ProjectID, &v.Name, &v.Type, &v.Filters, &v.Columns, &v.Sort,
			&v.IsShared, &v.UserID, &v.Status, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.ErrNotFound.WithDetails(errs.FieldDetail{Field: "view_id", Reason: "视图不存在"})
		}
		return nil, errs.ErrInternal.Wrap(err)
	}
	return &v, nil
}

// Delete 删除视图（仅 owner 可删除）。
func (s *ViewService) Delete(ctx context.Context, viewID, userID int64) error {
	ownerID, err := s.getOwnerID(ctx, viewID)
	if err != nil {
		return err
	}
	if ownerID != userID {
		return errs.ErrForbidden.WithDetails(errs.FieldDetail{Field: "view_id", Reason: "只有视图创建者可删除"})
	}

	tag, err := s.db.Exec(ctx, `DELETE FROM saved_views WHERE id = $1`, viewID)
	if err != nil {
		return errs.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return errs.ErrNotFound.WithDetails(errs.FieldDetail{Field: "view_id", Reason: "视图不存在"})
	}
	return nil
}

// Get 获取单个视图详情。
func (s *ViewService) Get(ctx context.Context, viewID int64) (*SavedView, error) {
	var v SavedView
	err := s.db.QueryRow(ctx, `
		SELECT id, workspace_id, project_id, name, view_type, filters, columns, sort, is_shared, user_id, status, created_at::text, updated_at::text
		FROM saved_views WHERE id = $1`, viewID).
		Scan(&v.ID, &v.WorkspaceID, &v.ProjectID, &v.Name, &v.Type, &v.Filters, &v.Columns, &v.Sort,
			&v.IsShared, &v.UserID, &v.Status, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.ErrNotFound.WithDetails(errs.FieldDetail{Field: "view_id", Reason: "视图不存在"})
		}
		return nil, errs.ErrInternal.Wrap(err)
	}
	return &v, nil
}

// List 列出项目下指定范围的视图。
// personal → 仅当前用户创建的；team → 项目内 is_shared 的；default → 管理员设定的团队默认视图。
func (s *ViewService) List(ctx context.Context, wsID, projectID, userID int64, scope SavedViewScope) ([]SavedView, error) {
	var rows pgx.Rows
	var err error

	switch scope {
	case ScopePersonal:
		rows, err = s.db.Query(ctx, `
			SELECT id, workspace_id, project_id, name, view_type, filters, columns, sort, is_shared, user_id, status, created_at::text, updated_at::text
			FROM saved_views
			WHERE workspace_id = $1 AND project_id = $2 AND user_id = $3 AND deleted = false
			ORDER BY updated_at DESC`,
			wsID, projectID, userID)
	case ScopeDefault:
		rows, err = s.db.Query(ctx, `
			SELECT id, workspace_id, project_id, name, view_type, filters, columns, sort, is_shared, user_id, status, created_at::text, updated_at::text
			FROM saved_views
			WHERE workspace_id = $1 AND project_id = $2 AND is_shared = true AND deleted = false
			ORDER BY updated_at DESC`,
			wsID, projectID)
	case ScopeTeam:
		fallthrough
	default:
		// 返回团队共享视图 + 个人视图（所有可用视图）
		rows, err = s.db.Query(ctx, `
			SELECT id, workspace_id, project_id, name, view_type, filters, columns, sort, is_shared, user_id, status, created_at::text, updated_at::text
			FROM saved_views
			WHERE workspace_id = $1 AND project_id = $2 AND (
				(user_id = $3)
				OR is_shared = true
			) AND deleted = false
			ORDER BY updated_at DESC`,
			wsID, projectID, userID)
	}
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var list []SavedView
	for rows.Next() {
		var v SavedView
		if err := rows.Scan(&v.ID, &v.WorkspaceID, &v.ProjectID, &v.Name, &v.Type, &v.Filters, &v.Columns, &v.Sort,
			&v.IsShared, &v.UserID, &v.Status, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return nil, errs.ErrInternal.Wrap(err)
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

// SetDefault 设置默认视图（管理员操作）。
func (s *ViewService) SetDefault(ctx context.Context, wsID, projectID, viewID int64) error {
	// 设置新默认视图（通过 is_shared 标记）
	tag, err := s.db.Exec(ctx, `
		UPDATE saved_views SET is_shared = true, updated_at = now()
		WHERE id = $1 AND workspace_id = $2 AND project_id = $3`,
		viewID, wsID, projectID)
	if err != nil {
		return errs.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return errs.ErrNotFound.WithDetails(errs.FieldDetail{Field: "view_id", Reason: "视图不存在"})
	}
	return nil
}

// getOwnerID 获取视图的所有者 ID。
func (s *ViewService) getOwnerID(ctx context.Context, viewID int64) (int64, error) {
	var ownerID int64
	err := s.db.QueryRow(ctx, `SELECT user_id FROM saved_views WHERE id = $1`, viewID).Scan(&ownerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, errs.ErrNotFound.WithDetails(errs.FieldDetail{Field: "view_id", Reason: "视图不存在"})
		}
		return 0, errs.ErrInternal.Wrap(err)
	}
	return ownerID, nil
}

// --- helpers ---

func joinStrings(parts []string, sep string) string {
	if len(parts) == 0 {
		return ""
	}
	r := parts[0]
	for i := 1; i < len(parts); i++ {
		r += sep + parts[i]
	}
	return r
}
