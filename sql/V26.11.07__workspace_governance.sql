-- V26.11.07__workspace_governance.sql — 工作空间治理
--
-- 对标 Plane Enterprise 的 Workspace Governance：
-- 集中管理工作空间级别的状态、工作流、工作项类型、标签、自定义属性，
-- 并定义项目与治理目录的绑定关系。

-- ---------------------------------------------------------------------------
-- governance_states — 工作空间级状态目录
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS governance_states (
    id           BIGINT       PRIMARY KEY,
    workspace_id BIGINT       NOT NULL,
    name         VARCHAR(100) NOT NULL,
    "group"      VARCHAR(20)  NOT NULL,   -- backlog / started / completed / cancelled
    color        VARCHAR(20),
    sort_order   INTEGER      NOT NULL DEFAULT 0,
    is_required  BOOLEAN      NOT NULL DEFAULT FALSE,  -- 是否必须（约束模式）
    created_by   BIGINT,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, name),
    CONSTRAINT chk_governance_state_group CHECK ("group" IN ('backlog','started','completed','cancelled'))
);

CREATE INDEX IF NOT EXISTS idx_governance_states_workspace ON governance_states (workspace_id, sort_order);

-- ---------------------------------------------------------------------------
-- governance_labels — 工作空间级标签目录
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS governance_labels (
    id           BIGINT       PRIMARY KEY,
    workspace_id BIGINT       NOT NULL,
    name         VARCHAR(100) NOT NULL,
    color        VARCHAR(20),
    description  TEXT,
    created_by   BIGINT,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, name)
);

CREATE INDEX IF NOT EXISTS idx_governance_labels_workspace ON governance_labels (workspace_id);

-- ---------------------------------------------------------------------------
-- governance_work_item_types — 工作空间级工作项类型
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS governance_work_item_types (
    id           BIGINT       PRIMARY KEY,
    workspace_id BIGINT       NOT NULL,
    name         VARCHAR(100) NOT NULL,
    code         VARCHAR(50)  NOT NULL,
    color        VARCHAR(20),
    icon         VARCHAR(50),
    description  TEXT,
    level        INTEGER      NOT NULL DEFAULT 0,  -- 0=工作项级, 1=Epic级
    is_required  BOOLEAN      NOT NULL DEFAULT FALSE,
    created_by   BIGINT,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, code)
);

CREATE INDEX IF NOT EXISTS idx_governance_types_workspace ON governance_work_item_types (workspace_id, sort_order);

-- ---------------------------------------------------------------------------
-- governance_project_bindings — 项目与治理目录的绑定
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS governance_project_bindings (
    id           BIGINT       PRIMARY KEY,
    workspace_id BIGINT       NOT NULL,
    project_id   BIGINT       NOT NULL,
    -- 约束模式：any（任意）/ constrained（受限）/ required（必须使用目录项）
    mode         VARCHAR(20)  NOT NULL DEFAULT 'any',
    -- 绑定的目录项 ID 列表（空 = 全部）
    state_ids    BIGINT[]     NOT NULL DEFAULT '{}',
    label_ids    BIGINT[]     NOT NULL DEFAULT '{}',
    type_codes   TEXT[]       NOT NULL DEFAULT '{}',
    updated_by   BIGINT,
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, project_id),
    CONSTRAINT chk_governance_binding_mode CHECK (mode IN ('any','constrained','required'))
);

CREATE INDEX IF NOT EXISTS idx_governance_bindings_project ON governance_project_bindings (workspace_id, project_id);

COMMENT ON TABLE governance_states IS '工作空间级状态目录';
COMMENT ON TABLE governance_labels IS '工作空间级标签目录';
COMMENT ON TABLE governance_work_item_types IS '工作空间级工作项类型目录';
COMMENT ON TABLE governance_project_bindings IS '项目与治理目录的绑定关系';
