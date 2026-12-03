// Package testmgmt — 测试管理域（Test Cases / Test Runs）。
//
// 项目级测试管理 MVP：
//   - 测试用例（TestCase）：标题、描述、前置条件、步骤（JSON 数组）、优先级；
//   - 测试轮次（TestRun）：一次执行，聚合若干用例的执行结果；
//   - 执行结果（TestRunResult）：轮次内每个用例的状态（pending/pass/fail/skip/blocked）。
//
// 数据表：
//   - test_cases（id 由应用层 genID 生成）
//   - test_runs（id 由应用层 genID 生成）
//   - test_run_results（id 由应用层 genID 生成，run_id + case_id 唯一）
//
// 设计要点：
//   - 全部资源为项目级，所有查询/更新均以 project_id 限定，避免跨项目访问；
//   - 用例与轮次均支持软删除（deleted_at），列表默认排除已删除；
//   - 结果状态自动汇总为 summary（total/pass/fail/skip/blocked/pending）；
//   - 当轮次下全部结果都非 pending 时，轮次自动置为 completed。
package testmgmt

import (
	"time"

	"github.com/njydsz/ydsz-plane/pkg/idgen"
)

// --- 枚举 ---

// 用例优先级。
const (
	PriorityLow    = "low"
	PriorityMedium = "medium"
	PriorityHigh   = "high"
	PriorityUrgent = "urgent"
)

// 执行结果状态。
const (
	ResultStatusPending = "pending"
	ResultStatusPass    = "pass"
	ResultStatusFail    = "fail"
	ResultStatusSkip    = "skip"
	ResultStatusBlocked = "blocked"
)

// 轮次状态。
const (
	RunStatusDraft     = "draft"
	RunStatusRunning   = "running"
	RunStatusCompleted = "completed"
)

// IsValidPriority 校验用例优先级是否合法。
func IsValidPriority(p string) bool {
	switch p {
	case PriorityLow, PriorityMedium, PriorityHigh, PriorityUrgent:
		return true
	default:
		return false
	}
}

// IsValidResultStatus 校验执行结果状态是否合法。
func IsValidResultStatus(s string) bool {
	switch s {
	case ResultStatusPending, ResultStatusPass, ResultStatusFail,
		ResultStatusSkip, ResultStatusBlocked:
		return true
	default:
		return false
	}
}

// IsValidRunStatus 校验轮次状态是否合法。
func IsValidRunStatus(s string) bool {
	switch s {
	case RunStatusDraft, RunStatusRunning, RunStatusCompleted:
		return true
	default:
		return false
	}
}

// --- 模型 ---

// TestCase 测试用例。
type TestCase struct {
	ID           int64     `json:"id"`
	ProjectID    int64     `json:"project_id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Precondition string    `json:"precondition"`
	Steps        string    `json:"steps"` // JSON 数组字符串
	Priority     string    `json:"priority"`
	SortOrder    int       `json:"sort_order"`
	CreatedBy    int64     `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// TestRun 测试执行轮次。
type TestRun struct {
	ID          int64      `json:"id"`
	ProjectID   int64      `json:"project_id"`
	Title       string     `json:"title"`
	Status      string     `json:"status"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	CreatedBy   int64      `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// RunSummary 轮次结果汇总。
type RunSummary struct {
	Total   int `json:"total"`
	Pass    int `json:"pass"`
	Fail    int `json:"fail"`
	Skip    int `json:"skip"`
	Blocked int `json:"blocked"`
	Pending int `json:"pending"`
}

// TestRunWithSummary 轮次 + 结果汇总（用于列表）。
type TestRunWithSummary struct {
	TestRun
	Summary RunSummary `json:"summary"`
}

// TestRunResult 轮次内的用例执行结果（内联用例标题/优先级）。
type TestRunResult struct {
	ID            int64      `json:"id"`
	RunID         int64      `json:"run_id"`
	CaseID        int64      `json:"case_id"`
	Status        string     `json:"status"`
	Comment       string     `json:"comment"`
	DefectIssueID *int64     `json:"defect_issue_id,omitempty"`
	ExecutedBy    int64      `json:"executed_by"`
	ExecutedAt    *time.Time `json:"executed_at,omitempty"`
	CaseTitle     string     `json:"case_title"`
	CasePriority  string     `json:"case_priority"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// --- Input Types ---

// CreateTestCaseInput 创建测试用例入参。
type CreateTestCaseInput struct {
	Title        string
	Description  string
	Precondition string
	Steps        string // JSON 数组字符串；空则落 '[]'
	Priority     string // 空则 medium
	SortOrder    int
}

// UpdateTestCaseInput 更新测试用例入参（字段为指针，nil 表示不更新）。
type UpdateTestCaseInput struct {
	Title        *string
	Description  *string
	Precondition *string
	Steps        *string
	Priority     *string
	SortOrder    *int
}

// CreateTestRunInput 创建测试轮次入参。
type CreateTestRunInput struct {
	Title   string
	CaseIDs []int64
}

// UpsertResultInput 写入/更新执行结果入参。
type UpsertResultInput struct {
	CaseID        int64
	Status        string
	Comment       string
	DefectIssueID *int64
}

// summarize 把 {status: count} 计数聚合为 RunSummary（纯函数，便于单测）。
func summarize(counts map[string]int) RunSummary {
	var s RunSummary
	for status, n := range counts {
		s.Total += n
		switch status {
		case ResultStatusPass:
			s.Pass += n
		case ResultStatusFail:
			s.Fail += n
		case ResultStatusSkip:
			s.Skip += n
		case ResultStatusBlocked:
			s.Blocked += n
		case ResultStatusPending:
			s.Pending += n
		}
	}
	return s
}

// --- ID 生成 ---

// genID 生成基于时间戳的伪随机 ID（与其它应用层包策略一致）。
//
// 结构：高 42 位为毫秒时间戳，低 22 位为密码学随机数。
// genID 生成应用层 BIGINT 主键（进程内唯一，见 pkg/idgen）。
func genID() int64 { return idgen.Next() }
