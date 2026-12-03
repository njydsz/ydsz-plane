-- V26.12.01__test_management.sql — 测试管理 MVP（Test Cases / Test Runs）
--
-- 项目级测试管理：
--   - test_cases          ：测试用例（步骤以 JSONB 数组存储）
--   - test_runs           ：测试执行轮次（draft/running/completed）
--   - test_run_results    ：轮次下每个用例的执行结果（run_id + case_id 唯一）

-- ---------------------------------------------------------------------------
-- test_cases
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS test_cases (
    id           BIGINT       PRIMARY KEY,
    project_id   BIGINT       NOT NULL,
    title        VARCHAR(300) NOT NULL,
    description  TEXT         NOT NULL DEFAULT '',
    precondition TEXT         NOT NULL DEFAULT '',
    steps        JSONB        NOT NULL DEFAULT '[]',   -- JSON 数组字符串
    priority     VARCHAR(20)  NOT NULL DEFAULT 'medium',
    sort_order   INTEGER      NOT NULL DEFAULT 0,
    created_by   BIGINT       NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ,
    CONSTRAINT chk_test_case_priority CHECK (priority IN ('low', 'medium', 'high', 'urgent'))
);

CREATE INDEX IF NOT EXISTS idx_test_cases_project ON test_cases (project_id)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_test_cases_project_sort ON test_cases (project_id, sort_order)
    WHERE deleted_at IS NULL;

-- ---------------------------------------------------------------------------
-- test_runs
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS test_runs (
    id           BIGINT       PRIMARY KEY,
    project_id   BIGINT       NOT NULL,
    title        VARCHAR(300) NOT NULL,
    status       VARCHAR(20)  NOT NULL DEFAULT 'draft', -- draft/running/completed
    started_at   TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_by   BIGINT       NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ,
    CONSTRAINT chk_test_run_status CHECK (status IN ('draft', 'running', 'completed'))
);

CREATE INDEX IF NOT EXISTS idx_test_runs_project ON test_runs (project_id)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_test_runs_project_status ON test_runs (project_id, status)
    WHERE deleted_at IS NULL;

-- ---------------------------------------------------------------------------
-- test_run_results
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS test_run_results (
    id              BIGINT       PRIMARY KEY,
    run_id          BIGINT       NOT NULL,
    case_id         BIGINT       NOT NULL,
    status          VARCHAR(20)  NOT NULL DEFAULT 'pending', -- pending/pass/fail/skip/blocked
    comment         TEXT         NOT NULL DEFAULT '',
    defect_issue_id BIGINT,
    executed_by     BIGINT       NOT NULL DEFAULT 0,
    executed_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    -- 同一轮次下同一用例仅一行（PUT 结果走 upsert）
    CONSTRAINT uq_test_run_result UNIQUE (run_id, case_id),
    CONSTRAINT chk_test_run_result_status CHECK (status IN ('pending', 'pass', 'fail', 'skip', 'blocked'))
);

CREATE INDEX IF NOT EXISTS idx_test_run_results_run ON test_run_results (run_id);
CREATE INDEX IF NOT EXISTS idx_test_run_results_case ON test_run_results (case_id);

COMMENT ON TABLE test_cases IS '项目级测试用例';
COMMENT ON TABLE test_runs IS '测试执行轮次';
COMMENT ON TABLE test_run_results IS '测试轮次内的用例执行结果（run_id + case_id 唯一）';
