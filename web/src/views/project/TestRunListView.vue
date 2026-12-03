<script setup lang="ts">
/**
 * TestRunListView — 测试执行页。
 *
 * 能力：
 *  - 创建运行：勾选用例 + 运行名称
 *  - 运行列表：状态 / 进度 summary 徽标 / 时间，点击展开结果表
 *  - 结果表：每条用例的状态按钮组（pass/fail/skip/blocked/pending）、备注、生成缺陷
 *  - 生成缺陷：调用 issueApi.createIssue 创建 defect 工作项并回写 defect_issue_id
 */
import { onMounted, ref } from "vue";

import {
  testMgmtApi,
  type TestCase,
  type TestResultStatus,
  type TestRun,
  type TestRunResultItem,
  type TestRunSummary,
} from "@/api/services/testmgmt";
import { issueApi, type IssuePriority } from "@/api/services/issue";
import {
  AppBadge,
  AppButton,
  AppEmptyState,
  AppErrorState,
  AppLoadingState,
  AppModal,
  DynamicIcon,
} from "@/components";
import { useTranslation } from "@/composables/useTranslation";
import { useConfirm } from "@/composables/useConfirm";
import { formatAbsoluteDate } from "@/lib/formatTime";
import { toast } from "@/lib/toast";

const { t } = useTranslation();
const confirm = useConfirm();

const props = defineProps<{
  workspaceId: number;
  projectId: number;
}>();

/* ------------------------------------------------------------------ */
/* 常量                                                                */
/* ------------------------------------------------------------------ */

/** 优先级选项（复用 issue 域既有文案 key） */
const PRIORITY_OPTIONS: { value: string; labelKey: string }[] = [
  { value: "urgent", labelKey: "issue.priorityCritical" },
  { value: "high", labelKey: "issue.priorityHigh" },
  { value: "medium", labelKey: "issue.priorityMedium" },
  { value: "low", labelKey: "issue.priorityLow" },
];

function priorityLabel(priority: string | undefined): string {
  const hit = PRIORITY_OPTIONS.find((o) => o.value === priority);
  return hit ? t(hit.labelKey) : priority || "-";
}

/** 可执行的用例结果状态 */
const RESULT_STATUSES: { value: TestResultStatus; labelKey: string }[] = [
  { value: "pass", labelKey: "testMgmt.run.pass" },
  { value: "fail", labelKey: "testMgmt.run.fail" },
  { value: "skip", labelKey: "testMgmt.run.skip" },
  { value: "blocked", labelKey: "testMgmt.run.blocked" },
  { value: "pending", labelKey: "testMgmt.run.pending" },
];

/** 进度汇总徽标字段 */
const SUMMARY_FIELDS: {
  key: keyof TestRunSummary;
  labelKey: string;
  variant: "success" | "danger" | "info" | "warning" | "default";
}[] = [
  { key: "pass", labelKey: "testMgmt.run.pass", variant: "success" },
  { key: "fail", labelKey: "testMgmt.run.fail", variant: "danger" },
  { key: "skip", labelKey: "testMgmt.run.skip", variant: "info" },
  { key: "blocked", labelKey: "testMgmt.run.blocked", variant: "warning" },
  { key: "pending", labelKey: "testMgmt.run.pending", variant: "default" },
];

/** 徽章配色（与 AppBadge variant 对齐） */
type BadgeVariant = "default" | "brand" | "success" | "warning" | "danger" | "info";

/** 运行状态展示映射（后端 status 为开放字符串，未命中时回退原值） */
const RUN_STATUS_META: Record<string, { labelKey: string; variant: BadgeVariant }> = {
  draft: { labelKey: "testMgmt.run.statusDraft", variant: "default" },
  running: { labelKey: "testMgmt.run.statusRunning", variant: "info" },
  completed: { labelKey: "testMgmt.run.statusCompleted", variant: "success" },
};

function runStatusMeta(status: string): { label: string; variant: BadgeVariant } {
  const meta = RUN_STATUS_META[status];
  if (meta) return { label: t(meta.labelKey), variant: meta.variant };
  return { label: status, variant: "default" };
}

/* ------------------------------------------------------------------ */
/* 列表状态                                                            */
/* ------------------------------------------------------------------ */

const loading = ref(true);
const error = ref("");
const runs = ref<TestRun[]>([]);
const cases = ref<TestCase[]>([]);

async function loadRuns() {
  const res = await testMgmtApi.listRuns(props.workspaceId, props.projectId);
  runs.value = res.items ?? [];
}

/** 静默刷新运行列表（用于结果变更后同步 summary，不切换 loading） */
async function refreshRuns() {
  try {
    await loadRuns();
  } catch {
    // 静默刷新失败不打断当前交互；下次进入页面会重新拉取
  }
}

async function loadAll() {
  loading.value = true;
  error.value = "";
  try {
    const [runRes, caseRes] = await Promise.all([
      testMgmtApi.listRuns(props.workspaceId, props.projectId),
      testMgmtApi.listCases(props.workspaceId, props.projectId),
    ]);
    runs.value = runRes.items ?? [];
    cases.value = caseRes.items ?? [];
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t("testMgmt.run.loadFailed");
  } finally {
    loading.value = false;
  }
}

/* ------------------------------------------------------------------ */
/* 创建运行                                                            */
/* ------------------------------------------------------------------ */

const showCreateModal = ref(false);
const creating = ref(false);
const createTitle = ref("");
const selectedCaseIds = ref<number[]>([]);

function openCreateModal() {
  createTitle.value = "";
  selectedCaseIds.value = [];
  showCreateModal.value = true;
}

function toggleCase(id: number) {
  const idx = selectedCaseIds.value.indexOf(id);
  if (idx >= 0) selectedCaseIds.value.splice(idx, 1);
  else selectedCaseIds.value.push(id);
}

function isCaseSelected(id: number): boolean {
  return selectedCaseIds.value.includes(id);
}

async function createRun() {
  creating.value = true;
  try {
    const title =
      createTitle.value.trim() ||
      t("testMgmt.run.defaultName", { date: formatAbsoluteDate(new Date()) });
    await testMgmtApi.createRun(props.workspaceId, props.projectId, {
      title,
      case_ids: [...selectedCaseIds.value],
    });
    toast.success(t("testMgmt.run.createSuccess"));
    showCreateModal.value = false;
    await refreshRuns();
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("testMgmt.run.createFailed"));
  } finally {
    creating.value = false;
  }
}

/* ------------------------------------------------------------------ */
/* 展开 / 结果表                                                       */
/* ------------------------------------------------------------------ */

const expandedIds = ref<Set<number>>(new Set());
const detailMap = ref<Record<number, TestRunResultItem[]>>({});
const loadingDetailIds = ref<Set<number>>(new Set());

async function toggleRun(run: TestRun) {
  const next = new Set(expandedIds.value);
  if (next.has(run.id)) {
    next.delete(run.id);
  } else {
    next.add(run.id);
    if (!(run.id in detailMap.value)) {
      await loadDetail(run.id);
    }
  }
  expandedIds.value = next;
}

async function loadDetail(runId: number) {
  const loadingNext = new Set(loadingDetailIds.value);
  loadingNext.add(runId);
  loadingDetailIds.value = loadingNext;
  try {
    const res = await testMgmtApi.getRun(props.workspaceId, props.projectId, runId);
    detailMap.value = { ...detailMap.value, [runId]: res.items ?? [] };
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("testMgmt.run.loadFailed"));
    detailMap.value = { ...detailMap.value, [runId]: [] };
  } finally {
    const done = new Set(loadingDetailIds.value);
    done.delete(runId);
    loadingDetailIds.value = done;
  }
}

/** 保存结果（状态变更 / 备注变更共用），随后静默刷新列表以同步 summary */
async function persistResult(
  runId: number,
  item: TestRunResultItem,
  patch: { status?: TestResultStatus; comment?: string },
) {
  const prevStatus = item.status;
  const prevComment = item.comment;
  if (patch.status !== undefined) item.status = patch.status;
  if (patch.comment !== undefined) item.comment = patch.comment;

  try {
    const saved = await testMgmtApi.updateRunResult(
      props.workspaceId,
      props.projectId,
      runId,
      {
        case_id: item.case_id,
        status: item.status,
        comment: item.comment ?? undefined,
        defect_issue_id: item.defect_issue_id ?? null,
      },
    );
    Object.assign(item, saved);
    await refreshRuns();
  } catch (e: unknown) {
    item.status = prevStatus;
    item.comment = prevComment;
    toast.error(e instanceof Error ? e.message : t("testMgmt.run.resultSaveFailed"));
  }
}

function setStatus(runId: number, item: TestRunResultItem, status: TestResultStatus) {
  if (item.status === status) return;
  void persistResult(runId, item, { status });
}

function onCommentChange(runId: number, item: TestRunResultItem, event: Event) {
  const value = (event.target as HTMLInputElement).value;
  const next = value.trim();
  if ((item.comment ?? "") === next) return;
  void persistResult(runId, item, { comment: next });
}

/* ------------------------------------------------------------------ */
/* 生成缺陷                                                            */
/* ------------------------------------------------------------------ */

const showDefectModal = ref(false);
const savingDefect = ref(false);
const defectTarget = ref<{ runId: number; item: TestRunResultItem } | null>(null);
const defectForm = ref({ title: "", description: "" });

function openDefectModal(item: TestRunResultItem, runId: number) {
  defectTarget.value = { runId, item };
  defectForm.value = { title: item.case_title, description: "" };
  showDefectModal.value = true;
}

async function submitDefect() {
  const target = defectTarget.value;
  if (!target) return;
  if (!defectForm.value.title.trim()) {
    toast.warning(t("testMgmt.run.defectNameRequired"));
    return;
  }

  savingDefect.value = true;
  try {
    const issue = await issueApi.createIssue(props.workspaceId, props.projectId, {
      type: "defect",
      name: defectForm.value.title.trim(),
      description_html: defectForm.value.description.trim() || undefined,
      priority: asIssuePriority(target.item.case_priority),
    });

    await testMgmtApi.updateRunResult(
      props.workspaceId,
      props.projectId,
      target.runId,
      {
        case_id: target.item.case_id,
        status: target.item.status,
        comment: target.item.comment ?? undefined,
        defect_issue_id: issue.id,
      },
    );
    Object.assign(target.item, { defect_issue_id: issue.id });

    toast.success(
      t("testMgmt.run.defectCreated", { id: issue.identifier || String(issue.id) }),
    );
    showDefectModal.value = false;
    defectTarget.value = null;
    await refreshRuns();
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("testMgmt.run.defectCreateFailed"));
  } finally {
    savingDefect.value = false;
  }
}

/** 用例优先级 → issue 优先级（非法值不传，交由后端默认） */
function asIssuePriority(value: string | undefined): IssuePriority | undefined {
  const allowed: IssuePriority[] = ["urgent", "high", "medium", "low", "none"];
  return allowed.find((p) => p === value);
}

/* ------------------------------------------------------------------ */
/* 删除运行                                                            */
/* ------------------------------------------------------------------ */

async function deleteRun(run: TestRun) {
  if (
    !(await confirm({
      title: t("testMgmt.run.deleteRunTitle"),
      message: t("testMgmt.run.deleteRunConfirm", { name: run.title }),
      confirmText: t("common.delete"),
      variant: "danger",
    }))
  ) {
    return;
  }
  try {
    await testMgmtApi.removeRun(props.workspaceId, props.projectId, run.id);
    toast.success(t("testMgmt.run.deleteRunSuccess"));
    await refreshRuns();
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("testMgmt.run.loadFailed"));
  }
}

/* ------------------------------------------------------------------ */
/* 展示辅助                                                            */
/* ------------------------------------------------------------------ */

function absDate(value: string | null | undefined): string {
  return value ? formatAbsoluteDate(value) : "-";
}

onMounted(loadAll);
</script>

<template>
  <div class="mx-auto max-w-5xl space-y-6">
    <!-- 头部 -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">
          {{ t("testMgmt.run.title") }}
        </h1>
        <p class="mt-1 text-sm text-[var(--text-tertiary)]">
          {{ t("testMgmt.run.subtitle") }}
        </p>
      </div>
      <AppButton @click="openCreateModal">
        <DynamicIcon name="Plus" :size="14" /> {{ t("testMgmt.run.newRun") }}
      </AppButton>
    </div>

    <AppLoadingState v-if="loading" :text="t('common.loading')" />
    <AppErrorState
      v-else-if="error"
      :message="error"
      :retry="t('common.retry')"
      @retry="loadAll"
    />

    <template v-else>
      <AppEmptyState
        v-if="!runs.length"
        icon="▶️"
        :title="t('testMgmt.run.emptyTitle')"
        :description="t('testMgmt.run.emptyDesc')"
        :cta-text="t('testMgmt.run.newRun')"
        @cta-click="openCreateModal"
      />

      <!-- 运行列表 -->
      <div v-else class="space-y-3">
        <div
          v-for="run in runs"
          :key="run.id"
          class="overflow-hidden rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-1)]"
        >
          <!-- 运行主行 -->
          <div class="flex flex-wrap items-center gap-3 px-4 py-3">
            <button
              class="flex min-w-0 flex-1 items-center gap-2 text-left"
              :aria-expanded="expandedIds.has(run.id)"
              @click="toggleRun(run)"
            >
              <DynamicIcon
                :name="expandedIds.has(run.id) ? 'ChevronDown' : 'ChevronRight'"
                :size="16"
                class="shrink-0 text-[var(--text-tertiary)]"
              />
              <span class="truncate text-sm font-semibold">{{ run.title }}</span>
              <AppBadge :variant="runStatusMeta(run.status).variant">
                {{ runStatusMeta(run.status).label }}
              </AppBadge>
            </button>

            <!-- 进度 summary -->
            <div class="flex flex-wrap items-center gap-1.5">
              <AppBadge variant="brand">
                {{ t("testMgmt.run.total") }} {{ run.summary?.total ?? 0 }}
              </AppBadge>
              <AppBadge
                v-for="field in SUMMARY_FIELDS"
                :key="field.key"
                :variant="field.variant"
              >
                {{ t(field.labelKey) }} {{ run.summary?.[field.key] ?? 0 }}
              </AppBadge>
            </div>

            <div class="flex shrink-0 items-center gap-3 text-xs text-[var(--text-tertiary)]">
              <span :title="t('testMgmt.run.startTime')">
                {{ t("testMgmt.run.startTime") }} {{ absDate(run.started_at) }}
              </span>
              <span :title="t('testMgmt.run.completedTime')">
                {{ t("testMgmt.run.completedTime") }} {{ absDate(run.completed_at) }}
              </span>
              <AppButton size="sm" variant="ghost" @click="deleteRun(run)">
                {{ t("common.delete") }}
              </AppButton>
            </div>
          </div>

          <!-- 结果表 -->
          <div
            v-if="expandedIds.has(run.id)"
            class="border-t border-[var(--border-subtle)] px-4 py-3"
          >
            <div v-if="loadingDetailIds.has(run.id)" class="py-2 text-sm text-[var(--text-tertiary)]">
              {{ t("common.loading") }}
            </div>

            <div
              v-else-if="!detailMap[run.id] || !detailMap[run.id].length"
              class="py-2 text-sm text-[var(--text-tertiary)]"
            >
              {{ t("testMgmt.run.noResults") }}
            </div>

            <div v-else class="overflow-x-auto">
              <table class="w-full min-w-[680px] text-left text-sm">
                <thead>
                  <tr class="border-b border-[var(--border-subtle)] text-xs text-[var(--text-tertiary)]">
                    <th scope="col" class="px-3 py-2 font-medium">
                      {{ t("testMgmt.run.caseColumn") }}
                    </th>
                    <th scope="col" class="px-3 py-2 font-medium">
                      {{ t("common.status") }}
                    </th>
                    <th scope="col" class="px-3 py-2 font-medium">
                      {{ t("testMgmt.run.commentLabel") }}
                    </th>
                    <th scope="col" class="px-3 py-2 font-medium">
                      {{ t("testMgmt.run.defectColumn") }}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="item in detailMap[run.id]"
                    :key="item.id"
                    class="border-b border-[var(--border-subtle)] last:border-b-0"
                  >
                    <td class="max-w-[240px] px-3 py-2">
                      <div class="truncate font-medium" :title="item.case_title">
                        {{ item.case_title }}
                      </div>
                      <div class="mt-0.5 text-xs text-[var(--text-tertiary)]">
                        {{ priorityLabel(item.case_priority) }}
                      </div>
                    </td>
                    <td class="px-3 py-2">
                      <div class="flex flex-wrap gap-1">
                        <button
                          v-for="st in RESULT_STATUSES"
                          :key="st.value"
                          type="button"
                          class="rounded-md border px-2 py-1 text-xs transition-colors"
                          :class="
                            item.status === st.value
                              ? 'border-[var(--brand-500)] bg-[var(--brand-50)] font-medium text-[var(--brand-600)]'
                              : 'border-[var(--border-subtle)] text-[var(--text-secondary)] hover:bg-[var(--surface-2)]'
                          "
                          :aria-pressed="item.status === st.value"
                          @click="setStatus(run.id, item, st.value)"
                        >
                          {{ t(st.labelKey) }}
                        </button>
                      </div>
                    </td>
                    <td class="px-3 py-2">
                      <input
                        :value="item.comment ?? ''"
                        class="w-full min-w-[200px] rounded-md border border-[var(--border-subtle)] px-2 py-1.5 text-sm"
                        :placeholder="t('testMgmt.run.commentPlaceholder')"
                        @change="onCommentChange(run.id, item, $event)"
                      />
                    </td>
                    <td class="whitespace-nowrap px-3 py-2">
                      <router-link
                        v-if="item.defect_issue_id"
                        class="text-xs text-[var(--brand-600)] hover:underline"
                        :to="{
                          name: 'issue-detail',
                          params: {
                            workspaceId: props.workspaceId,
                            projectId: props.projectId,
                            issueId: item.defect_issue_id,
                          },
                        }"
                      >
                        #{{ item.defect_issue_id }}
                      </router-link>
                      <AppButton
                        v-else
                        size="sm"
                        variant="secondary"
                        :disabled="item.status !== 'fail'"
                        @click="openDefectModal(item, run.id)"
                      >
                        {{ t("testMgmt.run.generateDefect") }}
                      </AppButton>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </div>
    </template>

    <!-- 创建运行弹窗 -->
    <AppModal
      :visible="showCreateModal"
      :title="t('testMgmt.run.newRun')"
      width="560px"
      @close="showCreateModal = false"
    >
      <div class="space-y-4">
        <div>
          <label class="mb-1 block text-xs text-[var(--text-tertiary)]">
            {{ t("testMgmt.run.nameLabel") }}
          </label>
          <input
            v-model="createTitle"
            class="w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm"
            :placeholder="t('testMgmt.run.namePlaceholder')"
          />
        </div>

        <div>
          <div class="mb-1 flex items-center justify-between">
            <label class="text-xs text-[var(--text-tertiary)]">
              {{ t("testMgmt.run.selectCases") }}
            </label>
            <span class="text-xs text-[var(--text-tertiary)]">
              {{ t("testMgmt.run.selectedCount", { count: selectedCaseIds.length }) }}
            </span>
          </div>

          <p v-if="!cases.length" class="rounded-md border border-dashed border-[var(--border-default)] px-3 py-4 text-center text-xs text-[var(--text-tertiary)]">
            {{ t("testMgmt.run.noCasesToAdd") }}
          </p>

          <div
            v-else
            class="max-h-72 space-y-1 overflow-y-auto rounded-md border border-[var(--border-subtle)] p-2"
          >
            <label
              v-for="c in cases"
              :key="c.id"
              class="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 hover:bg-[var(--surface-2)]"
            >
              <input
                type="checkbox"
                :checked="isCaseSelected(c.id)"
                class="h-4 w-4"
                @change="toggleCase(c.id)"
              />
              <span class="min-w-0 flex-1 truncate text-sm">{{ c.title }}</span>
              <AppBadge variant="info">{{ priorityLabel(c.priority) }}</AppBadge>
            </label>
          </div>
        </div>
      </div>

      <template #footer>
        <AppButton variant="secondary" @click="showCreateModal = false">
          {{ t("common.cancel") }}
        </AppButton>
        <AppButton :loading="creating" @click="createRun">
          {{ t("testMgmt.run.createRun") }}
        </AppButton>
      </template>
    </AppModal>

    <!-- 生成缺陷弹窗 -->
    <AppModal
      :visible="showDefectModal"
      :title="t('testMgmt.run.defectTitle')"
      width="520px"
      @close="showDefectModal = false"
    >
      <div class="space-y-4">
        <div>
          <label class="mb-1 block text-xs text-[var(--text-tertiary)]">
            {{ t("testMgmt.run.defectNameLabel") }} *
          </label>
          <input
            v-model="defectForm.title"
            class="w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm"
            :placeholder="t('testMgmt.run.defectNamePlaceholder')"
          />
        </div>
        <div>
          <label class="mb-1 block text-xs text-[var(--text-tertiary)]">
            {{ t("testMgmt.run.defectDescLabel") }}
          </label>
          <textarea
            v-model="defectForm.description"
            rows="4"
            class="w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm"
            :placeholder="t('testMgmt.run.defectDescPlaceholder')"
          ></textarea>
        </div>
      </div>

      <template #footer>
        <AppButton variant="secondary" @click="showDefectModal = false">
          {{ t("common.cancel") }}
        </AppButton>
        <AppButton :loading="savingDefect" @click="submitDefect">
          {{ t("testMgmt.run.generateDefect") }}
        </AppButton>
      </template>
    </AppModal>
  </div>
</template>
