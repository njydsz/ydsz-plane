/**
 * 测试管理 API — 封装 TestCase / TestRun / TestRunResult 的 REST 接口。
 *
 * 路由前缀: /api/v1/workspaces/:ws/projects/:pid
 *   - GET    /test-cases              → { items: TestCase[] }
 *   - POST   /test-cases              → TestCase
 *   - PATCH  /test-cases/:id          → TestCase
 *   - DELETE /test-cases/:id          → void
 *   - GET    /test-runs               → { items: TestRun[] }
 *   - POST   /test-runs               → { run, items }
 *   - GET    /test-runs/:id           → { run, items }
 *   - PUT    /test-runs/:id/results   → TestRunResultItem
 *   - DELETE /test-runs/:id           → void
 */
import { http } from "../client";

/* ------------------------------------------------------------------ */
/* Types                                                              */
/* ------------------------------------------------------------------ */

/** 用例优先级（与后端 testmgmt 枚举一致） */
export type TestCasePriority = "urgent" | "high" | "medium" | "low";

/** 执行结果状态 */
export type TestResultStatus = "pass" | "fail" | "skip" | "blocked" | "pending";

/** 测试用例 */
export interface TestCase {
  id: number;
  project_id: number;
  title: string;
  description: string;
  precondition: string;
  /** 步骤列表，后端以 JSON 字符串数组存储 */
  steps: string;
  priority: TestCasePriority;
  sort_order: number;
  created_by: number;
  created_at: string;
  updated_at: string;
}

/** 新建测试用例入参 */
export interface CreateTestCaseInput {
  title: string;
  description?: string;
  precondition?: string;
  /** 步骤数组（服务内序列化为后端要求的 JSON 字符串） */
  steps?: string[];
  priority?: TestCasePriority;
}

/** 更新测试用例入参 */
export interface UpdateTestCaseInput {
  title?: string;
  description?: string;
  precondition?: string;
  steps?: string[];
  priority?: TestCasePriority;
}

/** 用例列表响应 */
export interface TestCaseListResult {
  items: TestCase[];
}

/** 运行进度汇总 */
export interface TestRunSummary {
  total: number;
  pass: number;
  fail: number;
  skip: number;
  blocked: number;
  pending: number;
}

/** 测试运行 */
export interface TestRun {
  id: number;
  title: string;
  status: string;
  started_at: string | null;
  completed_at: string | null;
  created_at: string;
  summary: TestRunSummary;
}

/** 运行列表响应 */
export interface TestRunListResult {
  items: TestRun[];
}

/** 运行内的单条用例执行结果 */
export interface TestRunResultItem {
  id: number;
  case_id: number;
  status: TestResultStatus;
  comment?: string | null;
  defect_issue_id?: number | null;
  executed_by?: number | null;
  executed_at?: string | null;
  case_title: string;
  case_priority: TestCasePriority;
}

/** 运行详情响应 */
export interface TestRunDetail {
  run: TestRun;
  items: TestRunResultItem[];
}

/** 创建运行入参 */
export interface CreateTestRunInput {
  title: string;
  case_ids: number[];
}

/** 创建运行响应 */
export interface CreateTestRunResult {
  run: TestRun;
  items: TestRunResultItem[];
}

/** 更新执行结果入参 */
export interface UpdateTestResultInput {
  case_id: number;
  status: TestResultStatus;
  comment?: string;
  defect_issue_id?: number | null;
}

/* ------------------------------------------------------------------ */
/* Helpers                                                            */
/* ------------------------------------------------------------------ */

const wrap = <T>(p: Promise<{ data: T }>) => p.then((r) => r.data);

/**
 * 后端以 JSON 字符串存储 steps，这里统一把前端传入的字符串数组序列化，
 * 避免视图层各自拼接。未传 steps 时不下发该字段（后端默认 '[]'）。
 */
function serializeCasePayload(
  data: CreateTestCaseInput | UpdateTestCaseInput,
): Record<string, unknown> {
  const { steps, ...rest } = data;
  return steps !== undefined ? { ...rest, steps: JSON.stringify(steps) } : rest;
}

/* ------------------------------------------------------------------ */
/* API                                                                */
/* ------------------------------------------------------------------ */

/** 测试管理域 API */
export const testMgmtApi = {
  /* --- 测试用例 --- */

  /** 列出项目下全部测试用例 */
  listCases: (workspaceId: number | string, projectId: number | string) =>
    wrap<TestCaseListResult>(
      http.get(`/workspaces/${workspaceId}/projects/${projectId}/test-cases`),
    ),

  /** 新建测试用例 */
  createCase: (
    workspaceId: number | string,
    projectId: number | string,
    data: CreateTestCaseInput,
  ) =>
    wrap<TestCase>(
      http.post(
        `/workspaces/${workspaceId}/projects/${projectId}/test-cases`,
        serializeCasePayload(data),
      ),
    ),

  /** 更新测试用例 */
  updateCase: (
    workspaceId: number | string,
    projectId: number | string,
    id: number | string,
    data: UpdateTestCaseInput,
  ) =>
    wrap<TestCase>(
      http.patch(
        `/workspaces/${workspaceId}/projects/${projectId}/test-cases/${id}`,
        serializeCasePayload(data),
      ),
    ),

  /** 删除测试用例 */
  removeCase: (
    workspaceId: number | string,
    projectId: number | string,
    id: number | string,
  ) =>
    wrap<void>(
      http.delete(
        `/workspaces/${workspaceId}/projects/${projectId}/test-cases/${id}`,
      ),
    ),

  /* --- 测试运行 --- */

  /** 列出项目下全部测试运行 */
  listRuns: (workspaceId: number | string, projectId: number | string) =>
    wrap<TestRunListResult>(
      http.get(`/workspaces/${workspaceId}/projects/${projectId}/test-runs`),
    ),

  /** 创建测试运行（勾选用例） */
  createRun: (
    workspaceId: number | string,
    projectId: number | string,
    data: CreateTestRunInput,
  ) =>
    wrap<CreateTestRunResult>(
      http.post(
        `/workspaces/${workspaceId}/projects/${projectId}/test-runs`,
        data,
      ),
    ),

  /** 获取运行详情（含每条用例的执行结果） */
  getRun: (workspaceId: number | string, projectId: number | string, id: number | string) =>
    wrap<TestRunDetail>(
      http.get(
        `/workspaces/${workspaceId}/projects/${projectId}/test-runs/${id}`,
      ),
    ),

  /** 更新某条用例的执行结果 */
  updateRunResult: (
    workspaceId: number | string,
    projectId: number | string,
    id: number | string,
    data: UpdateTestResultInput,
  ) =>
    wrap<TestRunResultItem>(
      http.put(
        `/workspaces/${workspaceId}/projects/${projectId}/test-runs/${id}/results`,
        data,
      ),
    ),

  /** 删除测试运行 */
  removeRun: (
    workspaceId: number | string,
    projectId: number | string,
    id: number | string,
  ) =>
    wrap<void>(
      http.delete(
        `/workspaces/${workspaceId}/projects/${projectId}/test-runs/${id}`,
      ),
    ),
};
