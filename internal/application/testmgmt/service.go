// Package testmgmt — 测试管理应用服务。
//
// 职责：
//   - 测试用例（TestCase）的 CRUD（软删除）；
//   - 测试轮次（TestRun）的创建/列表/详情/重开/软删除；
//   - 执行结果（TestRunResult）的 upsert 与轮次 summary 汇总。
package testmgmt

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/njydsz/ydsz-plane/pkg/errs"
)

// dbConn 抽象 pgxpool.Pool 与 pgx.Tx 的公共方法集，便于在事务内外复用查询逻辑。
type dbConn interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// rowScanner 抽象 pgx.Row 与 pgx.Rows 的 Scan。
type rowScanner interface {
	Scan(dest ...any) error
}

// Service 测试管理应用服务。
type Service struct {
	db *pgxpool.Pool
}

// NewService 创建服务。
func NewService(db *pgxpool.Pool) *Service {
	return &Service{db: db}
}

// --- 错误 ---

var (
	// ErrTestCaseNotFound 测试用例不存在（或不属于当前项目）。
	ErrTestCaseNotFound = errors.New("test case not found")
	// ErrTestRunNotFound 测试轮次不存在（或不属于当前项目）。
	ErrTestRunNotFound = errors.New("test run not found")
	// ErrInvalidStatus 执行结果状态不在白名单内。
	ErrInvalidStatus = errors.New("invalid test result status")
)

// ---------------------------------------------------------------------------
// TestCase CRUD
// ---------------------------------------------------------------------------

// CreateTestCase 创建测试用例。
func (s *Service) CreateTestCase(ctx context.Context, projectID, userID int64, in CreateTestCaseInput) (*TestCase, error) {
	if projectID <= 0 {
		return nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "project_id", Reason: "required"})
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "title", Reason: "required"})
	}
	priority := strings.TrimSpace(in.Priority)
	if priority == "" {
		priority = PriorityMedium
	}
	if !IsValidPriority(priority) {
		return nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "priority", Reason: "invalid value"})
	}
	steps, err := normalizeSteps(in.Steps)
	if err != nil {
		return nil, err
	}

	var tc TestCase
	err = s.db.QueryRow(ctx, `
		INSERT INTO test_cases
			(id, project_id, title, description, precondition, steps, priority, sort_order, created_by)
		VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7,$8,$9)
		RETURNING id, project_id, title, COALESCE(description,''), COALESCE(precondition,''),
			COALESCE(steps::text,'[]'), priority, sort_order, created_by, created_at, updated_at`,
		genID(), projectID, title, in.Description, in.Precondition, steps, priority, in.SortOrder, nullIfZero(userID),
	).Scan(&tc.ID, &tc.ProjectID, &tc.Title, &tc.Description, &tc.Precondition, &tc.Steps,
		&tc.Priority, &tc.SortOrder, &tc.CreatedBy, &tc.CreatedAt, &tc.UpdatedAt)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	return &tc, nil
}

// GetTestCase 查询项目下的测试用例。
func (s *Service) GetTestCase(ctx context.Context, projectID, id int64) (*TestCase, error) {
	var tc TestCase
	err := s.db.QueryRow(ctx, testCaseSelect+`
		WHERE id = $1 AND project_id = $2 AND deleted_at IS NULL`, id, projectID).
		Scan(&tc.ID, &tc.ProjectID, &tc.Title, &tc.Description, &tc.Precondition, &tc.Steps,
			&tc.Priority, &tc.SortOrder, &tc.CreatedBy, &tc.CreatedAt, &tc.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTestCaseNotFound
	}
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	return &tc, nil
}

// ListTestCases 列出项目下的测试用例（默认排除已删除）。
func (s *Service) ListTestCases(ctx context.Context, projectID int64, limit, offset int) ([]*TestCase, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.db.Query(ctx, testCaseSelect+`
		WHERE project_id = $1 AND deleted_at IS NULL
		ORDER BY sort_order ASC, created_at ASC, id ASC
		LIMIT $2 OFFSET $3`, projectID, limit, offset)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*TestCase
	for rows.Next() {
		var tc TestCase
		if err := rows.Scan(&tc.ID, &tc.ProjectID, &tc.Title, &tc.Description, &tc.Precondition, &tc.Steps,
			&tc.Priority, &tc.SortOrder, &tc.CreatedBy, &tc.CreatedAt, &tc.UpdatedAt); err != nil {
			return nil, errs.ErrInternal.Wrap(err)
		}
		out = append(out, &tc)
	}
	return out, rows.Err()
}

// UpdateTestCase 更新测试用例（字段为指针，nil 表示不更新）。
func (s *Service) UpdateTestCase(ctx context.Context, projectID, id int64, in UpdateTestCaseInput) (*TestCase, error) {
	// 先确认存在且属于当前项目。
	if _, err := s.GetTestCase(ctx, projectID, id); err != nil {
		return nil, err
	}

	sets := []string{}
	args := []any{}
	add := func(expr string, val any) {
		args = append(args, val)
		sets = append(sets, expr+"$"+itoa(len(args)))
	}
	if in.Title != nil && strings.TrimSpace(*in.Title) != "" {
		add("title = ", strings.TrimSpace(*in.Title))
	}
	if in.Description != nil {
		add("description = ", *in.Description)
	}
	if in.Precondition != nil {
		add("precondition = ", *in.Precondition)
	}
	if in.Steps != nil {
		steps, err := normalizeSteps(*in.Steps)
		if err != nil {
			return nil, err
		}
		args = append(args, steps)
		sets = append(sets, "steps = $"+itoa(len(args))+"::jsonb")
	}
	if in.Priority != nil {
		p := strings.TrimSpace(*in.Priority)
		if p == "" {
			p = PriorityMedium
		}
		if !IsValidPriority(p) {
			return nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "priority", Reason: "invalid value"})
		}
		add("priority = ", p)
	}
	if in.SortOrder != nil {
		add("sort_order = ", *in.SortOrder)
	}
	if len(sets) == 0 {
		return s.GetTestCase(ctx, projectID, id)
	}

	args = append(args, id, projectID)
	query := "UPDATE test_cases SET " + joinComma(sets) + ", updated_at = now()" +
		" WHERE id = $" + itoa(len(args)-1) + " AND project_id = $" + itoa(len(args)) + " AND deleted_at IS NULL RETURNING " + testCaseReturning
	var tc TestCase
	err := s.db.QueryRow(ctx, query, args...).
		Scan(&tc.ID, &tc.ProjectID, &tc.Title, &tc.Description, &tc.Precondition, &tc.Steps,
			&tc.Priority, &tc.SortOrder, &tc.CreatedBy, &tc.CreatedAt, &tc.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTestCaseNotFound
	}
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	return &tc, nil
}

// DeleteTestCase 软删除测试用例。
func (s *Service) DeleteTestCase(ctx context.Context, projectID, id int64) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE test_cases SET deleted_at = now(), updated_at = now()
		WHERE id = $1 AND project_id = $2 AND deleted_at IS NULL`, id, projectID)
	if err != nil {
		return errs.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrTestCaseNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// TestRun
// ---------------------------------------------------------------------------

// CreateTestRun 创建测试轮次并生成初始 pending 结果。
//
// 创建后 run.status = 'running'、started_at = now()。
func (s *Service) CreateTestRun(ctx context.Context, projectID, userID int64, in CreateTestRunInput) (*TestRun, []*TestRunResult, error) {
	if projectID <= 0 {
		return nil, nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "project_id", Reason: "required"})
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "title", Reason: "required"})
	}
	caseIDs := dedupeInt64s(in.CaseIDs)
	if len(caseIDs) > 500 {
		return nil, nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "case_ids", Reason: "最多 500 个"})
	}
	// 校验用例均存在且属于当前项目。
	existing := make(map[int64]bool, len(caseIDs))
	if len(caseIDs) > 0 {
		rows, err := s.db.Query(ctx, `
			SELECT id FROM test_cases
			WHERE project_id = $1 AND deleted_at IS NULL AND id = ANY($2)`, projectID, caseIDs)
		if err != nil {
			return nil, nil, errs.ErrInternal.Wrap(err)
		}
		for rows.Next() {
			var cid int64
			if err := rows.Scan(&cid); err != nil {
				rows.Close()
				return nil, nil, errs.ErrInternal.Wrap(err)
			}
			existing[cid] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, nil, errs.ErrInternal.Wrap(err)
		}
		for _, cid := range caseIDs {
			if !existing[cid] {
				return nil, nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "case_ids", Reason: "包含不属于当前项目的用例"})
			}
		}
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, nil, errs.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var run TestRun
	var startedAt, completedAt sql.NullTime
	err = tx.QueryRow(ctx, `
		INSERT INTO test_runs (id, project_id, title, status, started_at, created_by)
		VALUES ($1,$2,$3,'running', now(), $4)
		RETURNING `+testRunReturning,
		genID(), projectID, title, nullIfZero(userID),
	).Scan(&run.ID, &run.ProjectID, &run.Title, &run.Status, &startedAt, &completedAt,
		&run.CreatedBy, &run.CreatedAt, &run.UpdatedAt)
	run.StartedAt = nullTimePtr(startedAt)
	run.CompletedAt = nullTimePtr(completedAt)
	if err != nil {
		return nil, nil, errs.ErrInternal.Wrap(err)
	}

	for _, cid := range caseIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO test_run_results (id, run_id, case_id, status, executed_by)
			VALUES ($1,$2,$3,'pending',0)`, genID(), run.ID, cid); err != nil {
			return nil, nil, errs.ErrInternal.Wrap(err)
		}
	}

	items, err := getRunResults(ctx, tx, run.ID)
	if err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, errs.ErrInternal.Wrap(err)
	}
	return &run, items, nil
}

// ListTestRuns 列出项目下的测试轮次（含 summary）。
func (s *Service) ListTestRuns(ctx context.Context, projectID int64, limit, offset int) ([]*TestRunWithSummary, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.db.Query(ctx, `
		SELECT r.id, r.project_id, r.title, r.status, r.started_at, r.completed_at,
			r.created_by, r.created_at, r.updated_at,
			COALESCE(s.total,0)::int, COALESCE(s.pass,0)::int, COALESCE(s.fail,0)::int,
			COALESCE(s.skip,0)::int, COALESCE(s.blocked,0)::int, COALESCE(s.pending,0)::int
		FROM test_runs r
		LEFT JOIN (
			SELECT run_id,
				COUNT(*) AS total,
				COUNT(*) FILTER (WHERE status = 'pass') AS pass,
				COUNT(*) FILTER (WHERE status = 'fail') AS fail,
				COUNT(*) FILTER (WHERE status = 'skip') AS skip,
				COUNT(*) FILTER (WHERE status = 'blocked') AS blocked,
				COUNT(*) FILTER (WHERE status = 'pending') AS pending
			FROM test_run_results
			GROUP BY run_id
		) s ON s.run_id = r.id
		WHERE r.project_id = $1 AND r.deleted_at IS NULL
		ORDER BY r.created_at DESC, r.id DESC
		LIMIT $2 OFFSET $3`, projectID, limit, offset)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*TestRunWithSummary
	for rows.Next() {
		var rw TestRunWithSummary
		var startedAt, completedAt sql.NullTime
		if err := rows.Scan(&rw.ID, &rw.ProjectID, &rw.Title, &rw.Status, &startedAt, &completedAt,
			&rw.CreatedBy, &rw.CreatedAt, &rw.UpdatedAt,
			&rw.Summary.Total, &rw.Summary.Pass, &rw.Summary.Fail,
			&rw.Summary.Skip, &rw.Summary.Blocked, &rw.Summary.Pending); err != nil {
			return nil, errs.ErrInternal.Wrap(err)
		}
		rw.StartedAt = nullTimePtr(startedAt)
		rw.CompletedAt = nullTimePtr(completedAt)
		out = append(out, &rw)
	}
	return out, rows.Err()
}

// GetTestRun 查询轮次详情（含内联用例标题/优先级的结果列表）。
func (s *Service) GetTestRun(ctx context.Context, projectID, id int64) (*TestRun, []*TestRunResult, error) {
	run, err := s.getRun(ctx, s.db, projectID, id)
	if err != nil {
		return nil, nil, err
	}
	items, err := getRunResults(ctx, s.db, id)
	if err != nil {
		return nil, nil, err
	}
	return run, items, nil
}

// UpsertRunResult 写入/更新执行结果（upsert）；若轮次下全部非 pending 则自动置 completed。
func (s *Service) UpsertRunResult(ctx context.Context, projectID, runID, userID int64, in UpsertResultInput) (*TestRunResult, error) {
	status := strings.TrimSpace(in.Status)
	if !IsValidResultStatus(status) {
		return nil, ErrInvalidStatus
	}
	if in.CaseID <= 0 {
		return nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "case_id", Reason: "required"})
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 轮次必须存在且属于当前项目。
	var runProjectID int64
	err = tx.QueryRow(ctx, `
		SELECT project_id FROM test_runs WHERE id = $1 AND deleted_at IS NULL`, runID).
		Scan(&runProjectID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && runProjectID != projectID) {
		return nil, ErrTestRunNotFound
	}
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}

	// 用例必须存在且属于当前项目。
	var exists int
	err = tx.QueryRow(ctx, `
		SELECT 1 FROM test_cases WHERE id = $1 AND project_id = $2 AND deleted_at IS NULL`,
		in.CaseID, projectID).Scan(&exists)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "case_id", Reason: "用例不存在或不属于当前项目"})
	}
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}

	var resultID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO test_run_results
			(id, run_id, case_id, status, comment, defect_issue_id, executed_by, executed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7, now())
		ON CONFLICT (run_id, case_id) DO UPDATE SET
			status = EXCLUDED.status,
			comment = EXCLUDED.comment,
			defect_issue_id = EXCLUDED.defect_issue_id,
			executed_by = EXCLUDED.executed_by,
			executed_at = EXCLUDED.executed_at,
			updated_at = now()
		RETURNING id`,
		genID(), runID, in.CaseID, status, in.Comment, nullIfNilInt64(in.DefectIssueID), nullIfZero(userID),
	).Scan(&resultID)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}

	// 全部结果都非 pending 时自动完成轮次。
	var total, pending int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE status = 'pending')
		FROM test_run_results WHERE run_id = $1`, runID).Scan(&total, &pending); err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	if total > 0 && pending == 0 {
		if _, err := tx.Exec(ctx, `
			UPDATE test_runs SET status = 'completed', completed_at = now(), updated_at = now()
			WHERE id = $1`, runID); err != nil {
			return nil, errs.ErrInternal.Wrap(err)
		}
	}

	result, err := getResultByID(ctx, tx, resultID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	return result, nil
}

// ReopenTestRun 重开轮次：重置全部结果为 pending，run.status = running。
func (s *Service) ReopenTestRun(ctx context.Context, projectID, id int64) (*TestRun, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var run TestRun
	var startedAt, completedAt sql.NullTime
	err = tx.QueryRow(ctx, `
		UPDATE test_runs
		SET status = 'running', started_at = now(), completed_at = NULL, updated_at = now()
		WHERE id = $1 AND project_id = $2 AND deleted_at IS NULL
		RETURNING `+testRunReturning,
		id, projectID,
	).Scan(&run.ID, &run.ProjectID, &run.Title, &run.Status, &startedAt, &completedAt,
		&run.CreatedBy, &run.CreatedAt, &run.UpdatedAt)
	run.StartedAt = nullTimePtr(startedAt)
	run.CompletedAt = nullTimePtr(completedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTestRunNotFound
	}
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE test_run_results
		SET status = 'pending', comment = '', defect_issue_id = NULL,
			executed_by = 0, executed_at = NULL, updated_at = now()
		WHERE run_id = $1`, id); err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	return &run, nil
}

// DeleteTestRun 软删除测试轮次。
func (s *Service) DeleteTestRun(ctx context.Context, projectID, id int64) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE test_runs SET deleted_at = now(), updated_at = now()
		WHERE id = $1 AND project_id = $2 AND deleted_at IS NULL`, id, projectID)
	if err != nil {
		return errs.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrTestRunNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

const testCaseSelect = `
	SELECT id, project_id, title, COALESCE(description,''), COALESCE(precondition,''),
		COALESCE(steps::text,'[]'), priority, sort_order, created_by, created_at, updated_at
	FROM test_cases`

const testCaseReturning = `id, project_id, title, COALESCE(description,''), COALESCE(precondition,''),
		COALESCE(steps::text,'[]'), priority, sort_order, created_by, created_at, updated_at`

const testRunReturning = `id, project_id, title, status, started_at, completed_at, created_by, created_at, updated_at`

// getRun 按项目查询轮次。
func (s *Service) getRun(ctx context.Context, q dbConn, projectID, id int64) (*TestRun, error) {
	var run TestRun
	var startedAt, completedAt sql.NullTime
	err := q.QueryRow(ctx, `
		SELECT id, project_id, title, status, started_at, completed_at, created_by, created_at, updated_at
		FROM test_runs WHERE id = $1 AND project_id = $2 AND deleted_at IS NULL`, id, projectID).
		Scan(&run.ID, &run.ProjectID, &run.Title, &run.Status, &startedAt, &completedAt,
			&run.CreatedBy, &run.CreatedAt, &run.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTestRunNotFound
	}
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	run.StartedAt = nullTimePtr(startedAt)
	run.CompletedAt = nullTimePtr(completedAt)
	return &run, nil
}

// getRunResults 查询轮次下的全部结果（内联用例标题/优先级）。
func getRunResults(ctx context.Context, q dbConn, runID int64) ([]*TestRunResult, error) {
	rows, err := q.Query(ctx, `
		SELECT r.id, r.run_id, r.case_id, r.status, COALESCE(r.comment,''),
			r.defect_issue_id, r.executed_by, r.executed_at,
			COALESCE(c.title,''), COALESCE(c.priority,'')
		FROM test_run_results r
		LEFT JOIN test_cases c ON c.id = r.case_id
		WHERE r.run_id = $1
		ORDER BY r.created_at ASC, r.id ASC`, runID)
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*TestRunResult
	for rows.Next() {
		var r TestRunResult
		var defectIssueID sql.NullInt64
		var executedAt sql.NullTime
		if err := rows.Scan(&r.ID, &r.RunID, &r.CaseID, &r.Status, &r.Comment,
			&defectIssueID, &r.ExecutedBy, &executedAt, &r.CaseTitle, &r.CasePriority); err != nil {
			return nil, errs.ErrInternal.Wrap(err)
		}
		r.DefectIssueID = nullInt64Ptr(defectIssueID)
		r.ExecutedAt = nullTimePtr(executedAt)
		out = append(out, &r)
	}
	return out, rows.Err()
}

// getResultByID 查询单条结果（内联用例信息）。
func getResultByID(ctx context.Context, q dbConn, id int64) (*TestRunResult, error) {
	var r TestRunResult
	var defectIssueID sql.NullInt64
	var executedAt sql.NullTime
	err := q.QueryRow(ctx, `
		SELECT r.id, r.run_id, r.case_id, r.status, COALESCE(r.comment,''),
			r.defect_issue_id, r.executed_by, r.executed_at,
			COALESCE(c.title,''), COALESCE(c.priority,'')
		FROM test_run_results r
		LEFT JOIN test_cases c ON c.id = r.case_id
		WHERE r.id = $1`, id).
		Scan(&r.ID, &r.RunID, &r.CaseID, &r.Status, &r.Comment,
			&defectIssueID, &r.ExecutedBy, &executedAt, &r.CaseTitle, &r.CasePriority)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errs.ErrInternal.WithDetails(errs.FieldDetail{Field: "result", Reason: "写入后回查失败"})
	}
	if err != nil {
		return nil, errs.ErrInternal.Wrap(err)
	}
	r.DefectIssueID = nullInt64Ptr(defectIssueID)
	r.ExecutedAt = nullTimePtr(executedAt)
	return &r, nil
}

// normalizeSteps 规范化步骤 JSON：空 → '[]'；必须是合法 JSON 数组。
func normalizeSteps(raw string) (string, error) {
	t := strings.TrimSpace(raw)
	if t == "" {
		return "[]", nil
	}
	if !json.Valid([]byte(t)) {
		return "", errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "steps", Reason: "必须为合法 JSON"})
	}
	var arr []json.RawMessage
	if err := json.Unmarshal([]byte(t), &arr); err != nil || arr == nil {
		return "", errs.ErrValidation.WithDetails(errs.FieldDetail{Field: "steps", Reason: "必须为 JSON 数组"})
	}
	return t, nil
}

func dedupeInt64s(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func nullIfZero(v int64) any {
	if v <= 0 {
		return 0
	}
	return v
}

func nullIfNilInt64(v *int64) any {
	if v == nil || *v <= 0 {
		return nil
	}
	return *v
}

func nullInt64Ptr(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}

func nullTimePtr(v sql.NullTime) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time
	return &t
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	buf := []byte{}
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	return string(buf)
}

func joinComma(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out
}
