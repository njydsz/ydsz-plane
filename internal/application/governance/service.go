// Package governance — 工作空间治理目录。
//
// 对标 Plane Enterprise 的 Workspace Governance：
//   - 集中管理状态、标签、工作项类型；
//   - 项目可绑定目录项（any / constrained / required 三种模式）；
//   - 约束校验（项目只能使用目录内的状态/标签/类型）。
package governance

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/njydsz/ydsz-plane/pkg/errs"
)

// Service 治理服务。
type Service struct {
	db *pgxpool.Pool
}

// NewService 构造服务。
func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

// --- 错误 ---

var (
	// ErrNotFound 目录项不存在。
	ErrNotFound = errors.New("governance item not found")
	// ErrBindingNotFound 项目未绑定治理目录。
	ErrBindingNotFound = errors.New("project governance binding not found")
)

// State 状态目录项。
type State struct {
	ID          int64     `json:"id"`
	WorkspaceID int64     `json:"workspace_id"`
	Name        string    `json:"name"`
	Group       string    `json:"group"`
	Color       string    `json:"color,omitempty"`
	SortOrder   int       `json:"sort_order"`
	IsRequired  bool      `json:"is_required"`
	CreatedAt   time.Time `json:"created_at"`
}

// Label 标签目录项。
type Label struct {
	ID          int64     `json:"id"`
	WorkspaceID int64     `json:"workspace_id"`
	Name        string    `json:"name"`
	Color       string    `json:"color,omitempty"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// WorkItemType 工作项类型目录项。
type WorkItemType struct {
	ID          int64     `json:"id"`
	WorkspaceID int64     `json:"workspace_id"`
	Name        string    `json:"name"`
	Code        string    `json:"code"`
	Color       string    `json:"color,omitempty"`
	Icon        string    `json:"icon,omitempty"`
	Description string    `json:"description,omitempty"`
	Level       int       `json:"level"`
	IsRequired  bool      `json:"is_required"`
	CreatedAt   time.Time `json:"created_at"`
}

// BindingMode 绑定模式。
type BindingMode string

const (
	// ModeAny 任意（不约束）。
	ModeAny BindingMode = "any"
	// ModeConstrained 受限（只能使用目录内项）。
	ModeConstrained BindingMode = "constrained"
	// ModeRequired 必须（必须使用目录内项）。
	ModeRequired BindingMode = "required"
)

// ProjectBinding 项目绑定。
type ProjectBinding struct {
	ID          int64       `json:"id"`
	WorkspaceID int64       `json:"workspace_id"`
	ProjectID   int64       `json:"project_id"`
	Mode        BindingMode `json:"mode"`
	StateIDs    []int64     `json:"state_ids"`
	LabelIDs    []int64     `json:"label_ids"`
	TypeCodes   []string    `json:"type_codes"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

// Catalog 工作空间治理目录快照。
type Catalog struct {
	States []*State       `json:"states"`
	Labels []*Label       `json:"labels"`
	Types  []*WorkItemType `json:"types"`
}

// ConstraintCheck 约束校验结果。
type ConstraintCheck struct {
	Allowed    bool     `json:"allowed"`
	Violations []string `json:"violations,omitempty"`
}

// --- 状态目录 ---

// CreateState 创建状态。
func (s *Service) CreateState(ctx context.Context, wsID int64, name, group, color string, sortOrder int, required bool, createdBy int64) (*State, error) {
	if wsID <= 0 || name == "" {
		return nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "workspace_id/name", Reason: "required"})
	}
	if !isValidGroup(group) {
		return nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "group", Reason: "invalid value"})
	}
	var st State
	err := s.db.QueryRow(ctx, `
		INSERT INTO governance_states (id, workspace_id, name, "group", color, sort_order, is_required, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id, workspace_id, name, "group", COALESCE(color,''), sort_order, is_required, created_at`,
		genID(), wsID, name, group, nullIfEmpty(color), sortOrder, required, createdBy,
	).Scan(&st.ID, &st.WorkspaceID, &st.Name, &st.Group, &st.Color, &st.SortOrder, &st.IsRequired, &st.CreatedAt)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	return &st, nil
}

// ListStates 列出状态。
func (s *Service) ListStates(ctx context.Context, wsID int64) ([]*State, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, workspace_id, name, "group", COALESCE(color,''), sort_order, is_required, created_at
		FROM governance_states WHERE workspace_id = $1 ORDER BY sort_order ASC, id ASC`, wsID)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var out []*State
	for rows.Next() {
		var st State
		if err := rows.Scan(&st.ID, &st.WorkspaceID, &st.Name, &st.Group, &st.Color,
			&st.SortOrder, &st.IsRequired, &st.CreatedAt); err != nil {
			return nil, errs.ErrInternal.Wrap(err)
		}
		out = append(out, &st)
	}
	return out, rows.Err()
}

// --- 标签目录 ---

// CreateLabel 创建标签。
func (s *Service) CreateLabel(ctx context.Context, wsID int64, name, color, description string, createdBy int64) (*Label, error) {
	if wsID <= 0 || name == "" {
		return nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "workspace_id/name", Reason: "required"})
	}
	var l Label
	err := s.db.QueryRow(ctx, `
		INSERT INTO governance_labels (id, workspace_id, name, color, description, created_by)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING id, workspace_id, name, COALESCE(color,''), COALESCE(description,''), created_at`,
		genID(), wsID, name, nullIfEmpty(color), nullIfEmpty(description), createdBy,
	).Scan(&l.ID, &l.WorkspaceID, &l.Name, &l.Color, &l.Description, &l.CreatedAt)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	return &l, nil
}

// ListLabels 列出标签。
func (s *Service) ListLabels(ctx context.Context, wsID int64) ([]*Label, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, workspace_id, name, COALESCE(color,''), COALESCE(description,''), created_at
		FROM governance_labels WHERE workspace_id = $1 ORDER BY name ASC`, wsID)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var out []*Label
	for rows.Next() {
		var l Label
		if err := rows.Scan(&l.ID, &l.WorkspaceID, &l.Name, &l.Color, &l.Description, &l.CreatedAt); err != nil {
			return nil, errs.ErrInternal.Wrap(err)
		}
		out = append(out, &l)
	}
	return out, rows.Err()
}

// --- 工作项类型目录 ---

// CreateType 创建类型。
func (s *Service) CreateType(ctx context.Context, wsID int64, name, code, color, icon, description string, level int, required bool, createdBy int64) (*WorkItemType, error) {
	if wsID <= 0 || name == "" || code == "" {
		return nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "workspace_id/name/code", Reason: "required"})
	}
	var t WorkItemType
	err := s.db.QueryRow(ctx, `
		INSERT INTO governance_work_item_types
			(id, workspace_id, name, code, color, icon, description, level, is_required, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		RETURNING id, workspace_id, name, code, COALESCE(color,''), COALESCE(icon,''),
			COALESCE(description,''), level, is_required, created_at`,
		genID(), wsID, name, code, nullIfEmpty(color), nullIfEmpty(icon),
		nullIfEmpty(description), level, required, createdBy,
	).Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.Code, &t.Color, &t.Icon,
		&t.Description, &t.Level, &t.IsRequired, &t.CreatedAt)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	return &t, nil
}

// ListTypes 列出类型。
func (s *Service) ListTypes(ctx context.Context, wsID int64) ([]*WorkItemType, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, workspace_id, name, code, COALESCE(color,''), COALESCE(icon,''),
			COALESCE(description,''), level, is_required, created_at
		FROM governance_work_item_types WHERE workspace_id = $1 ORDER BY name ASC`, wsID)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var out []*WorkItemType
	for rows.Next() {
		var t WorkItemType
		if err := rows.Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.Code, &t.Color, &t.Icon,
			&t.Description, &t.Level, &t.IsRequired, &t.CreatedAt); err != nil {
			return nil, errs.ErrInternal.Wrap(err)
		}
		out = append(out, &t)
	}
	return out, rows.Err()
}

// --- 绑定 ---

// UpsertBinding 创建/更新项目绑定。
func (s *Service) UpsertBinding(ctx context.Context, wsID, projectID int64, mode BindingMode, stateIDs, labelIDs []int64, typeCodes []string, updatedBy int64) (*ProjectBinding, error) {
	if wsID <= 0 || projectID <= 0 {
		return nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "workspace_id/project_id", Reason: "required"})
	}
	if !isValidMode(mode) {
		mode = ModeAny
	}
	var b ProjectBinding
	err := s.db.QueryRow(ctx, `
		INSERT INTO governance_project_bindings
			(id, workspace_id, project_id, mode, state_ids, label_ids, type_codes, updated_by)
		VALUES ($1,$2,$3,$4,$5::bigint[],$6::bigint[],$7::text[],$8)
		ON CONFLICT (workspace_id, project_id) DO UPDATE SET
			mode = EXCLUDED.mode,
			state_ids = EXCLUDED.state_ids,
			label_ids = EXCLUDED.label_ids,
			type_codes = EXCLUDED.type_codes,
			updated_by = EXCLUDED.updated_by,
			updated_at = now()
		RETURNING id, workspace_id, project_id, mode, COALESCE(state_ids,'{}'),
			COALESCE(label_ids,'{}'), COALESCE(type_codes,'{}'), updated_at`,
		genID(), wsID, projectID, string(mode), int64Slice(stateIDs), int64Slice(labelIDs), strSlice(typeCodes), updatedBy,
	).Scan(&b.ID, &b.WorkspaceID, &b.ProjectID, &b.Mode, &b.StateIDs, &b.LabelIDs, &b.TypeCodes, &b.UpdatedAt)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	return &b, nil
}

// GetBinding 查询绑定。
func (s *Service) GetBinding(ctx context.Context, wsID, projectID int64) (*ProjectBinding, error) {
	var b ProjectBinding
	err := s.db.QueryRow(ctx, `
		SELECT id, workspace_id, project_id, mode, COALESCE(state_ids,'{}'),
			COALESCE(label_ids,'{}'), COALESCE(type_codes,'{}'), updated_at
		FROM governance_project_bindings
		WHERE workspace_id = $1 AND project_id = $2`, wsID, projectID,
	).Scan(&b.ID, &b.WorkspaceID, &b.ProjectID, &b.Mode, &b.StateIDs, &b.LabelIDs, &b.TypeCodes, &b.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrBindingNotFound
	}
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	return &b, nil
}

// GetCatalog 返回工作空间治理目录。
func (s *Service) GetCatalog(ctx context.Context, wsID int64) (*Catalog, error) {
	states, err := s.ListStates(ctx, wsID)
	if err != nil {
		return nil, err
	}
	labels, err := s.ListLabels(ctx, wsID)
	if err != nil {
		return nil, err
	}
	types, err := s.ListTypes(ctx, wsID)
	if err != nil {
		return nil, err
	}
	return &Catalog{States: states, Labels: labels, Types: types}, nil
}

// CheckConstraints 校验项目是否违反治理约束。
func (s *Service) CheckConstraints(ctx context.Context, wsID, projectID int64, stateName, typeCode string) (*ConstraintCheck, error) {
	binding, err := s.GetBinding(ctx, wsID, projectID)
	if err != nil {
		if err == ErrBindingNotFound {
			return &ConstraintCheck{Allowed: true}, nil
		}
		return nil, err
	}
	if binding.Mode == ModeAny {
		return &ConstraintCheck{Allowed: true}, nil
	}
	if len(binding.StateIDs) == 0 && len(binding.TypeCodes) == 0 {
		return &ConstraintCheck{Allowed: true}, nil
	}

	check := &ConstraintCheck{Allowed: true}

	if stateName != "" && len(binding.StateIDs) > 0 {
		states, err := s.ListStates(ctx, wsID)
		if err != nil {
			return nil, err
		}
		allowed := false
		for _, st := range states {
			for _, id := range binding.StateIDs {
				if st.ID == id && st.Name == stateName {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			check.Allowed = false
			check.Violations = append(check.Violations, "状态不在项目治理目录内: "+stateName)
		}
	}

	if typeCode != "" && len(binding.TypeCodes) > 0 {
		found := false
		for _, code := range binding.TypeCodes {
			if code == typeCode {
				found = true
				break
			}
		}
		if !found {
			check.Allowed = false
			check.Violations = append(check.Violations, "工作项类型不在项目治理目录内: "+typeCode)
		}
	}
	return check, nil
}

// --- helpers ---

func isValidGroup(g string) bool {
	switch g {
	case "backlog", "started", "completed", "cancelled":
		return true
	}
	return false
}

func isValidMode(m BindingMode) bool {
	switch m {
	case ModeAny, ModeConstrained, ModeRequired:
		return true
	}
	return false
}

func genID() int64 {
	var b [8]byte
	_, _ = rand.Read(b[:])
	randBits := int64(binary.LittleEndian.Uint64(b[:]) & 0x3FFFFF)
	return (time.Now().UnixMilli() << 22) | randBits
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func int64Slice(v []int64) any {
	if len(v) == 0 {
		return nil
	}
	return v
}

func strSlice(v []string) any {
	if len(v) == 0 {
		return nil
	}
	return v
}
