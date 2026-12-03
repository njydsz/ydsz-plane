<script setup lang="ts">
/**
 * 看板视图 — 按状态分列展示需求/任务/缺陷。
 * 支持: 列间拖拽流转 / 列内拖拽排序 / 视觉反馈 / 中值插入排序。
 */
import { computed, onMounted, onUnmounted, ref } from "vue";
import { useRoute } from "vue-router";
import { VueDraggable } from "vue-draggable-plus";

import { issueApi, type Issue, type IssuePriority } from "@/api/services/issue";
import { preferenceApi } from "@/api/services/preference";
import { workspaceApi, type Member } from "@/api/services/workspace";
import { useIssueStore } from "@/stores/issue";
import { usePeekStore } from "@/stores/peek";
import { prefs } from "@/lib/prefs";
import { toast, promiseToast } from "@/lib/toast";
import { wsClient } from "@/lib/ws-client";
import { useAuthStore } from "@/stores/auth";
import IssueCreateModal from "./IssueCreateModal.vue";
import IssueFilter from "./IssueFilter.vue";
import { AppButton, AppErrorState, AppEmptyState, InlineEdit, InlineSelectEdit, AppSkeleton } from "@/components";
import { useTranslation } from "@/composables/useTranslation";
import {
  type FilterState,
  safeParseFilters,
  filterToListParams,
} from "@/lib/filter-adapter";

const route = useRoute();
const issueStore = useIssueStore();
const peek = usePeekStore();
const authStore = useAuthStore();
const { t } = useTranslation();

const projectId = computed(() => Number(route.params.projectId));
const wsId = ref(0);
const loading = ref(true);
const error = ref("");
const showCreateModal = ref(false);

// --- 视图偏好（列宽可调 + 持久化）---
const columnWidth = ref(280);
const prefsReady = ref(false);
let savePrefsTimer: ReturnType<typeof setTimeout> | null = null;

// --- 过滤器状态（强类型 FilterState，对标 Plane 的多视图 FilterAdapter）---
const filters = ref<FilterState>({});

/** 加载当前用户的看板偏好（列宽 + 过滤条件等） */
async function loadViewPreferences() {
  try {
    const wsIdVal = Number(route.params.workspaceId);
    const pref = await preferenceApi.get(wsIdVal, projectId.value, "kanban");
    // 列宽
    if (pref?.extra && typeof pref.extra === "object") {
      const extra = pref.extra as Record<string, unknown>;
      const w = Number(extra.column_width);
      if (w >= 200 && w <= 480) {
        columnWidth.value = w;
      }
    }
    // 过滤条件（强类型安全转型）
    if (pref?.filters && typeof pref.filters === "object" && !Array.isArray(pref.filters)) {
      filters.value = safeParseFilters(pref.filters);
    }
  } catch {
    // 偏好加载失败不阻塞看板
  } finally {
    prefsReady.value = true;
  }
}

/** 防抖保存列宽到服务端（按用户 × 项目 × 看板） */
function persistColumnWidth() {
  if (!prefsReady.value || !wsId.value) return;
  if (savePrefsTimer) clearTimeout(savePrefsTimer);
  savePrefsTimer = setTimeout(async () => {
    try {
      await preferenceApi.save(wsId.value, projectId.value, "kanban", {
        extra: { column_width: columnWidth.value },
      });
    } catch {
      // 静默失败，下次继续尝试
    }
  }, 600);
}

/** 列宽拖拽调整 */
function startColumnResize(e: PointerEvent) {
  e.preventDefault();
  const startX = e.clientX;
  const startWidth = columnWidth.value;
  const onMove = (ev: PointerEvent) => {
    columnWidth.value = Math.min(480, Math.max(200, startWidth + (ev.clientX - startX)));
    persistColumnWidth();
  };
  const onUp = () => {
    persistColumnWidth();
    window.removeEventListener("pointermove", onMove);
    window.removeEventListener("pointerup", onUp);
  };
  window.addEventListener("pointermove", onMove);
  window.addEventListener("pointerup", onUp);
}

// --- 拖拽状态（VueDraggable 驱动）---
const dragIssue = ref<Issue | null>(null);
/** 正在执行 transition / reorder API 调用，阻止重复提交 */
const processingDrop = ref(false);
/** 跨列拖拽时 Source 列 ID（用于 @add 事件中的回滚） */
const dragSourceStateId = ref<number | null>(null);

async function doFetch() {
  const wsIdVal = Number(route.params.workspaceId);
  const params = filterToListParams(filters.value);
  await Promise.all([
    issueStore.fetchStates(wsIdVal, projectId.value),
    issueStore.fetchIssues(wsIdVal, projectId.value, params),
  ]);
}

async function load() {
  loading.value = true;
  error.value = "";
  try {
    const wsIdVal = Number(route.params.workspaceId);
    wsId.value = wsIdVal;

    // 建立 WebSocket 连接以实时接收看板变更事件（他人拖拽/流转时本地状态同步）
    if (!wsClient.isConnected || wsClient.currentWorkspaceId !== wsIdVal) {
      wsClient.connect(wsIdVal);
      wsClient.on("issue.updated", handleRemoteIssueUpdate);
      wsClient.onReconnect(() => { void doFetch(); });
    }

    // FilterState → ListParams 转换，仅在 API 边界使用
    const params = filterToListParams(filters.value);

    await Promise.all([
      issueStore.fetchStates(wsIdVal, projectId.value),
      issueStore.fetchIssues(wsIdVal, projectId.value, params),
    ]);
    // 过滤条件变化后清理已不在列表中的选中项
    pruneSelection();
    void loadViewPreferences();
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "加载失败";
  } finally {
    loading.value = false;
  }
}

/** 过滤条件变化（由 IssueFilter 触发） */
function onFilterChange(f: FilterState) {
  filters.value = f;
  load();
}

/** 获取某列内的需求/任务/缺陷，按 sort_order 升序 */
function issuesInState(stateId: number): Issue[] {
  return issueStore.issues
    .filter((i) => i.state_id === stateId)
    .sort((a, b) => (a.sort_order ?? 0) - (b.sort_order ?? 0));
}

// --- 拖拽事件（VueDraggable 驱动） ---

/** VueDraggable @start：记录被拖拽的 issue 与源列 */
function onDragStart(evt: { item?: HTMLElement }) {
  const id = evt.item?.dataset?.id;
  if (id) {
    const issue = issueStore.issues.find((i) => String(i.id) === id) ?? null;
    dragIssue.value = issue;
    dragSourceStateId.value = issue?.state_id ?? null;
  }
}

/** VueDraggable @end：清理拖拽状态 */
function onDragEnd() {
  dragIssue.value = null;
  dragSourceStateId.value = null;
}

/** VueDraggable @add：item 从其他列转移到本列 — 乐观移动 + transition + reorder */
async function onColumnAdd(stateId: number, evt: { newIndex?: number }) {
  const dragged = dragIssue.value;
  if (!dragged || processingDrop.value) return;
  if (dragged.state_id === stateId) return; // in-column reorder handled by @update

  const targetIdx = evt.newIndex ?? 0;
  const targetName = issueStore.states.find((s) => s.id === stateId)?.name ?? "";

  // 快照：失败时回滚到流转前的本地状态
  const snapshot: Issue = { ...dragged };

  processingDrop.value = true;
  try {
    // 乐观更新：先把卡片移动到目标列，立即给出视觉反馈
    const optIdx = issueStore.issues.findIndex((i) => i.id === dragged.id);
    if (optIdx >= 0) {
      issueStore.issues[optIdx] = { ...issueStore.issues[optIdx], state_id: stateId };
    }

    // 状态流转
    const updatedIssue = await promiseToast(
      issueApi.transition(wsId.value, projectId.value, dragged.id, stateId),
      {
        loading: "正在流转...",
        success: () => `已流转至「${targetName}」`,
        error: (err) => err instanceof Error ? err.message : "流转失败",
      },
    );

    // 列内排序 — 中值插入
    const columnIssues = issuesInState(stateId).filter((i) => i.id !== dragged.id);
    const insertIdx = Math.min(targetIdx, columnIssues.length);
    const prevIssue = insertIdx > 0 ? columnIssues[insertIdx - 1] : null;
    const nextIssue = insertIdx < columnIssues.length ? columnIssues[insertIdx] : null;

    const reorderedIssue = await promiseToast(
      issueApi.reorder(
        wsId.value,
        projectId.value,
        updatedIssue.id,
        prevIssue?.sort_order ?? null,
        nextIssue?.sort_order ?? null,
        updatedIssue.version, // 乐观锁 CAS（transition 返回最新 version）
      ),
      {
        loading: "正在排序...",
        success: () => "排序已更新",
        error: (err) => {
          const msg = err instanceof Error ? err.message : "排序失败";
          if (/已被他人修改|VERSION_CONFLICT|409/.test(msg)) {
            toast.warning("该需求/任务/缺陷已被他人修改，正在刷新...");
            void doFetch();
            return "已刷新";
          }
          return msg;
        },
      },
    );

    // 乐观更新：更新 store
    const idx = issueStore.issues.findIndex((i) => i.id === reorderedIssue.id);
    if (idx >= 0) {
      issueStore.issues[idx] = { ...issueStore.issues[idx], ...reorderedIssue };
    }
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : "操作失败";
    // 回滚本地乐观更新（快照恢复流转前状态）
    const idx = issueStore.issues.findIndex((i) => i.id === dragged.id);
    if (idx >= 0) issueStore.issues[idx] = snapshot;
    toast.error(msg);
    // 后台重新拉取，确保与服务端最终一致（可能部分成功）
    void doFetch();
  } finally {
    processingDrop.value = false;
    onDragEnd();
  }
}

/** VueDraggable @update：item 在列内重排序 */
async function onColumnUpdate(stateId: number, evt: { oldIndex?: number; newIndex?: number }) {
  const newIdx = evt.newIndex ?? 0;
  if (evt.oldIndex === newIdx) return;
  const columnIssues = issuesInState(stateId);
  const moved = columnIssues[newIdx];
  if (!moved || processingDrop.value) return;

  // 计算插入位置的前后兄弟
  const prevIssue = newIdx > 0 ? columnIssues[newIdx - 1] : null;
  const nextIssue = newIdx < columnIssues.length - 1 ? columnIssues[newIdx + 1] : null;

  processingDrop.value = true;
  try {
    const updatedIssue = await promiseToast(
      issueApi.reorder(
        wsId.value,
        projectId.value,
        moved.id,
        prevIssue?.sort_order ?? null,
        nextIssue?.sort_order ?? null,
        moved.version, // 乐观锁 CAS
      ),
      {
        loading: "正在排序...",
        success: () => "排序已更新",
        error: (err) => {
          const msg = err instanceof Error ? err.message : "排序失败";
          if (/已被他人修改|VERSION_CONFLICT|409/.test(msg)) {
            toast.warning("该需求/任务/缺陷已被他人修改，正在刷新...");
            void doFetch();
            return "已刷新";
          }
          return msg;
        },
      },
    );
    const idx = issueStore.issues.findIndex((i) => i.id === updatedIssue.id);
    if (idx >= 0) {
      issueStore.issues[idx] = { ...issueStore.issues[idx], ...updatedIssue };
    }
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : "操作失败";
    toast.error(msg);
    await issueStore.fetchIssues(wsId.value, projectId.value);
  } finally {
    processingDrop.value = false;
  }
}

function openIssue(issueId: number) {
  // 单击打开 Peek 预览抽屉；抽屉内有「打开详情」按钮执行路由跳转
  // 传入当前看板可见的 issue ID 序列，支持抽屉内上一个/下一个连续预览
  const contextIds = Object.values(issueStore.issuesByState)
    .flat()
    .map((i) => i.id);
  peek.openWithContext(Number(route.params.workspaceId), projectId.value, issueId, contextIds);
}

function priorityColor(priority: string): string {
  const map: Record<string, string> = {
    urgent: "var(--danger-500)",
    high: "var(--warning-500)",
    medium: "var(--brand-500)",
    low: "var(--text-tertiary)",
  };
  return map[priority] ?? "var(--text-tertiary)";
}

/** 内联更新：更新单个字段并同步本地状态 */
async function inlineUpdate(iss: Issue, patch: Partial<Pick<Issue, "name" | "priority" | "state_id">>) {
  try {
    const updated = await issueApi.updateIssue(wsId.value, projectId.value, iss.id, {
      ...patch,
      version: iss.version,
    });
    const idx = issueStore.issues.findIndex((i) => i.id === iss.id);
    if (idx >= 0) issueStore.issues[idx] = updated;
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : "更新失败";
    toast.error(msg);
    // 回滚：重新拉取以恢复服务端真实状态
    await issueStore.fetchIssues(wsId.value, projectId.value);
  }
}

const priorityOptions = [
  { value: "urgent" as IssuePriority, label: "🔴", color: "var(--danger-500)" },
  { value: "high" as IssuePriority, label: "🟠", color: "var(--warning-500)" },
  { value: "medium" as IssuePriority, label: "🔵", color: "var(--brand-500)" },
  { value: "low" as IssuePriority, label: "⚪", color: "var(--text-tertiary)" },
  { value: "none" as IssuePriority, label: "⬜", color: "var(--text-tertiary)" },
];

// --- 多选 + 批量操作 ---
/** 选中的 issue ID 集合（跨列、跨筛选保持） */
const selectedIds = ref<Set<number>>(new Set());
/** 批量操作执行中（禁用操作按钮，阻止重复提交） */
const batchBusy = ref(false);
/** 当前打开的批量目标选择弹层 */
const batchMenu = ref<null | "state" | "priority" | "assign">(null);
/** 正在进行批量 API 调用的条目（视觉反馈） */
const pendingBatchIds = ref<Set<number>>(new Set());
/** 工作空间成员（批量指派候选，按需加载） */
const members = ref<Member[]>([]);

const hasSelection = computed(() => selectedIds.value.size > 0);

function toggleSelect(id: number) {
  const next = new Set(selectedIds.value);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  selectedIds.value = next;
}

/** 卡片点击：Ctrl/Cmd+点击切换选中，否则打开预览抽屉 */
function onCardClick(id: number, e: MouseEvent) {
  if (e.ctrlKey || e.metaKey) {
    e.preventDefault();
    toggleSelect(id);
    return;
  }
  openIssue(id);
}

/** 当前列是否已全部选中 */
function isColumnFullySelected(stateId: number): boolean {
  const ids = issuesInState(stateId);
  return ids.length > 0 && ids.every((i) => selectedIds.value.has(i.id));
}

/** 全选 / 取消全选当前列 */
function toggleSelectColumn(stateId: number) {
  const ids = issuesInState(stateId).map((i) => i.id);
  const next = new Set(selectedIds.value);
  if (isColumnFullySelected(stateId)) ids.forEach((id) => next.delete(id));
  else ids.forEach((id) => next.add(id));
  selectedIds.value = next;
}

function clearSelection() {
  selectedIds.value = new Set();
  batchMenu.value = null;
}

/** 清理已不在列表中的选中项（过滤/刷新后调用） */
function pruneSelection() {
  if (selectedIds.value.size === 0) return;
  const alive = new Set(issueStore.issues.map((i) => i.id));
  const next = new Set([...selectedIds.value].filter((id) => alive.has(id)));
  if (next.size !== selectedIds.value.size) selectedIds.value = next;
}

function toggleBatchMenu(menu: "state" | "priority" | "assign") {
  batchMenu.value = batchMenu.value === menu ? null : menu;
  if (batchMenu.value === "assign") void ensureMembers();
}

async function ensureMembers() {
  if (members.value.length > 0 || !wsId.value) return;
  try {
    members.value = await workspaceApi.listMembers(wsId.value);
  } catch {
    members.value = [];
  }
}

/** 简易并发限制：最多 limit 个任务同时执行，返回成功/失败计数 */
async function runWithLimit<T>(
  items: T[],
  limit: number,
  task: (item: T) => Promise<void>,
): Promise<{ ok: number; fail: number }> {
  let cursor = 0;
  let ok = 0;
  let fail = 0;
  const worker = async () => {
    while (cursor < items.length) {
      const item = items[cursor++];
      try {
        await task(item);
        ok++;
      } catch {
        fail++;
      }
    }
  };
  const workers = Array.from({ length: Math.max(1, Math.min(limit, items.length)) }, worker);
  await Promise.all(workers);
  return { ok, fail };
}

function markPending(id: number) {
  const next = new Set(pendingBatchIds.value);
  next.add(id);
  pendingBatchIds.value = next;
}

function unmarkPending(id: number) {
  if (!pendingBatchIds.value.has(id)) return;
  const next = new Set(pendingBatchIds.value);
  next.delete(id);
  pendingBatchIds.value = next;
}

/** 成功后移出选中集合 */
function deselect(id: number) {
  if (!selectedIds.value.has(id)) return;
  const next = new Set(selectedIds.value);
  next.delete(id);
  selectedIds.value = next;
}

function finishBatchToast(ok: number, fail: number) {
  if (fail > 0) toast.error(t("kanban.batch.doneFail", { ok, fail }));
  else toast.success(t("kanban.batch.doneOk", { ok }));
}

/** 取当前选中且仍存在于列表中的 issue */
function selectedIssues(): Issue[] {
  return [...selectedIds.value]
    .map((id) => issueStore.issues.find((i) => i.id === id))
    .filter((i): i is Issue => !!i);
}

/** 批量变更状态：乐观移动到目标列，API 成功后以服务端结果覆盖；失败回滚并保持选中 */
async function batchTransition(toStateId: number) {
  if (batchBusy.value) return;
  batchMenu.value = null;
  const targets = selectedIssues();
  // 已在目标状态的条目跳过，避免无意义的 transition 调用
  const movable = targets.filter((i) => i.state_id !== toStateId);
  const skipped = targets.length - movable.length;
  if (movable.length === 0) {
    toast.info(t("kanban.batch.skipSameState", { count: skipped }));
    return;
  }

  const snapshots = new Map<number, Issue>();
  movable.forEach((i) => snapshots.set(i.id, { ...i }));

  // 乐观更新：立即移动到目标列
  movable.forEach((iss) => {
    const idx = issueStore.issues.findIndex((x) => x.id === iss.id);
    if (idx >= 0) issueStore.issues[idx] = { ...issueStore.issues[idx], state_id: toStateId };
  });

  batchBusy.value = true;
  try {
    const { ok, fail } = await runWithLimit(movable, 4, async (iss) => {
      const snap = snapshots.get(iss.id)!;
      markPending(iss.id);
      try {
        const fresh = await issueApi.transition(wsId.value, projectId.value, iss.id, toStateId);
        const idx = issueStore.issues.findIndex((x) => x.id === iss.id);
        if (idx >= 0) issueStore.issues[idx] = { ...issueStore.issues[idx], ...fresh };
        deselect(iss.id);
      } catch (e) {
        // 回滚：恢复快照（含 version），保持选中以便重试
        const idx = issueStore.issues.findIndex((x) => x.id === iss.id);
        if (idx >= 0) issueStore.issues[idx] = snap;
        throw e;
      } finally {
        unmarkPending(iss.id);
      }
    });
    finishBatchToast(ok, fail);
    if (skipped > 0) toast.info(t("kanban.batch.skipSameState", { count: skipped }));
  } finally {
    batchBusy.value = false;
  }
}

/** 批量修改优先级：乐观更新 + updateIssue，失败回滚 */
async function batchPriority(priority: IssuePriority) {
  if (batchBusy.value) return;
  batchMenu.value = null;
  const targets = selectedIssues();
  if (targets.length === 0) return;

  const snapshots = new Map<number, Issue>();
  targets.forEach((i) => snapshots.set(i.id, { ...i }));

  targets.forEach((iss) => {
    const idx = issueStore.issues.findIndex((x) => x.id === iss.id);
    if (idx >= 0) issueStore.issues[idx] = { ...issueStore.issues[idx], priority };
  });

  batchBusy.value = true;
  try {
    const { ok, fail } = await runWithLimit(targets, 4, async (iss) => {
      const snap = snapshots.get(iss.id)!;
      markPending(iss.id);
      try {
        const fresh = await issueApi.updateIssue(wsId.value, projectId.value, iss.id, {
          priority,
          version: snap.version,
        });
        const idx = issueStore.issues.findIndex((x) => x.id === iss.id);
        if (idx >= 0) issueStore.issues[idx] = { ...issueStore.issues[idx], ...fresh };
        deselect(iss.id);
      } catch (e) {
        const idx = issueStore.issues.findIndex((x) => x.id === iss.id);
        if (idx >= 0) issueStore.issues[idx] = snap;
        throw e;
      } finally {
        unmarkPending(iss.id);
      }
    });
    finishBatchToast(ok, fail);
  } finally {
    batchBusy.value = false;
  }
}

/** 批量指派（userId 为 null 表示清空指派）：乐观更新 + updateIssue，失败回滚 */
async function batchAssign(userId: number | null) {
  if (batchBusy.value) return;
  batchMenu.value = null;
  const targets = selectedIssues();
  if (targets.length === 0) return;
  const nextAssignees = userId == null ? [] : [userId];

  const snapshots = new Map<number, Issue>();
  targets.forEach((i) => snapshots.set(i.id, { ...i }));

  targets.forEach((iss) => {
    const idx = issueStore.issues.findIndex((x) => x.id === iss.id);
    if (idx >= 0) issueStore.issues[idx] = { ...issueStore.issues[idx], assignees: [...nextAssignees] };
  });

  batchBusy.value = true;
  try {
    const { ok, fail } = await runWithLimit(targets, 4, async (iss) => {
      const snap = snapshots.get(iss.id)!;
      markPending(iss.id);
      try {
        const fresh = await issueApi.updateIssue(wsId.value, projectId.value, iss.id, {
          assignees: [...nextAssignees],
          version: snap.version,
        });
        const idx = issueStore.issues.findIndex((x) => x.id === iss.id);
        if (idx >= 0) issueStore.issues[idx] = { ...issueStore.issues[idx], ...fresh };
        deselect(iss.id);
      } catch (e) {
        const idx = issueStore.issues.findIndex((x) => x.id === iss.id);
        if (idx >= 0) issueStore.issues[idx] = snap;
        throw e;
      } finally {
        unmarkPending(iss.id);
      }
    });
    finishBatchToast(ok, fail);
  } finally {
    batchBusy.value = false;
  }
}

/** 批量删除：window.confirm 二次确认；乐观移除，失败按原位插回 */
async function batchDelete() {
  if (batchBusy.value) return;
  batchMenu.value = null;
  const ids = [...selectedIds.value];
  if (ids.length === 0) return;
  if (!window.confirm(t("kanban.batch.deleteConfirm", { count: ids.length }))) return;

  const snapshots = new Map<number, { index: number; issue: Issue }>();
  ids.forEach((id) => {
    const index = issueStore.issues.findIndex((i) => i.id === id);
    if (index >= 0) snapshots.set(id, { index, issue: { ...issueStore.issues[index] } });
  });
  if (snapshots.size === 0) return;

  // 乐观更新：先从列表移除
  issueStore.issues = issueStore.issues.filter((i) => !snapshots.has(i.id));

  batchBusy.value = true;
  try {
    const { ok, fail } = await runWithLimit(ids, 4, async (id) => {
      const snap = snapshots.get(id);
      if (!snap) return;
      markPending(id);
      try {
        await issueApi.deleteIssue(wsId.value, projectId.value, id);
        deselect(id);
      } catch (e) {
        // 回滚：插回原位置附近（列内按 sort_order 排序，位置自动纠正），保持选中
        issueStore.issues.splice(Math.min(snap.index, issueStore.issues.length), 0, snap.issue);
        throw e;
      } finally {
        unmarkPending(id);
      }
    });
    finishBatchToast(ok, fail);
  } finally {
    batchBusy.value = false;
  }
}

onMounted(() => {
  prefs.setLastView(projectId.value, "board");
  load();
});

onUnmounted(() => {
  wsClient.off("issue.updated", handleRemoteIssueUpdate);
});

/** 远端 WebSocket 事件处理：他人更新本需求/任务/缺陷时合并最新状态 */
function handleRemoteIssueUpdate(data: { project_id?: number; issue_id?: number; workspace_id?: number; actor_id?: number; new_version?: number }) {
  if (!data || data.project_id !== projectId.value || !data.issue_id) return;
  // 自己触发的事件已经在本地乐观更新，跳过
  if (data.actor_id && data.actor_id === authStore.user?.id) return;
  const idx = issueStore.issues.findIndex((i) => i.id === data.issue_id);
  if (idx < 0) return;
  // 远端有新版本（或 -1 标记表示不确定）时拉取详情覆盖本地
  const localVer = issueStore.issues[idx].version ?? 0;
  if (!data.new_version || data.new_version === -1 || data.new_version > localVer) {
    void issueApi.getIssue(wsId.value, projectId.value, data.issue_id).then((fresh) => {
      const i = issueStore.issues.findIndex((x) => x.id === data.issue_id);
      if (i >= 0) issueStore.issues[i] = { ...issueStore.issues[i], ...fresh };
    }).catch(() => { /* 静默失败 */ });
  }
}
</script>

<template>
  <div class="kanban">
    <header class="kanban__header">
      <div>
        <h1>{{ t('view.kanban.title') }}</h1>
        <p class="hint">{{ t('view.kanban.hint') }}</p>
      </div>
      <div class="header-right">
        <div class="view-switcher">
          <router-link
            :to="`/${route.params.workspaceId}/projects/${projectId}/board`"
            class="view-tab is-active"
          >
            {{ t('view.header.kanban') }}
          </router-link>
          <router-link
            :to="`/${route.params.workspaceId}/projects/${projectId}/list`"
            class="view-tab"
          >
            {{ t('view.header.list') }}
          </router-link>
        </div>
        <AppButton @click="showCreateModal = true">{{ t('view.kanban.createBtn') }}</AppButton>
      </div>
    </header>

    <!-- 过滤器（使用 FilterAdapter，view_type="kanban"） -->
    <IssueFilter
      v-if="prefsReady"
      :project-id="projectId"
      :workspace-id="Number(route.params.workspaceId)"
      view-type="kanban"
      @filter-change="onFilterChange"
    />

    <!-- 批量操作条（有选中时显示）；弹层打开时用透明遮罩承接外部点击关闭 -->
    <div v-if="batchMenu" class="kanban__batch-overlay" @click="batchMenu = null"></div>
    <div v-if="hasSelection" class="kanban__batch-bar">
      <span class="kanban__batch-count">{{ t('kanban.selection.count', { count: selectedIds.size }) }}</span>
      <div class="kanban__batch-actions" role="toolbar" :aria-label="t('kanban.batch.title')">
        <div class="kanban__batch-menu">
          <AppButton size="sm" variant="secondary" :disabled="batchBusy" @click="toggleBatchMenu('state')">
            {{ t('kanban.batch.transition') }}
          </AppButton>
          <div v-if="batchMenu === 'state'" class="kanban__batch-popover" role="menu" :aria-label="t('kanban.batch.transition')">
            <button
              v-for="s in issueStore.states"
              :key="s.id"
              type="button"
              class="kanban__batch-option"
              role="menuitem"
              @click="batchTransition(s.id)"
            >
              <span class="kanban__batch-dot" :style="{ background: s.color }"></span>{{ s.name }}
            </button>
          </div>
        </div>

        <div class="kanban__batch-menu">
          <AppButton size="sm" variant="secondary" :disabled="batchBusy" @click="toggleBatchMenu('priority')">
            {{ t('kanban.batch.priority') }}
          </AppButton>
          <div v-if="batchMenu === 'priority'" class="kanban__batch-popover" role="menu" :aria-label="t('kanban.batch.priority')">
            <button
              v-for="opt in priorityOptions"
              :key="opt.value"
              type="button"
              class="kanban__batch-option"
              role="menuitem"
              @click="batchPriority(opt.value)"
            >
              <span :style="{ color: opt.color }">{{ opt.label }}</span>
              {{ t(`issue.priorityLabel.${opt.value}`) }}
            </button>
          </div>
        </div>

        <div class="kanban__batch-menu">
          <AppButton size="sm" variant="secondary" :disabled="batchBusy" @click="toggleBatchMenu('assign')">
            {{ t('kanban.batch.assign') }}
          </AppButton>
          <div v-if="batchMenu === 'assign'" class="kanban__batch-popover" role="menu" :aria-label="t('kanban.batch.assign')">
            <button
              v-for="m in members"
              :key="m.id"
              type="button"
              class="kanban__batch-option"
              role="menuitem"
              @click="batchAssign(m.id)"
            >
              {{ m.display_name }}
            </button>
            <button
              type="button"
              class="kanban__batch-option kanban__batch-option--danger"
              role="menuitem"
              @click="batchAssign(null)"
            >
              {{ t('kanban.batch.clearAssign') }}
            </button>
            <p v-if="members.length === 0" class="kanban__batch-empty">{{ t('kanban.batch.noMembers') }}</p>
          </div>
        </div>

        <AppButton size="sm" variant="danger" :disabled="batchBusy" @click="batchDelete">
          {{ t('kanban.batch.delete') }}
        </AppButton>
        <AppButton size="sm" variant="ghost" :disabled="batchBusy" @click="clearSelection">
          {{ t('kanban.selection.clear') }}
        </AppButton>
      </div>
      <span v-if="batchBusy" class="kanban__batch-progress">{{ t('kanban.batch.processing') }}</span>
    </div>

    <AppSkeleton v-if="loading" variant="board" :cols="issueStore.states.length || 4" />
    <AppErrorState v-else-if="error" :message="error" @retry="load" />
    <AppEmptyState v-else-if="issueStore.issues.length === 0" icon="📋" :title="t('common.noData')" :description="t('view.kanban.createBtn')">
      <AppButton @click="showCreateModal = true">{{ t('view.kanban.createBtn') }}</AppButton>
    </AppEmptyState>

    <div v-else class="kanban__board" :style="{ '--column-width': columnWidth + 'px' }">
      <div
        v-for="state in issueStore.states"
        :key="state.id"
        class="kanban__column"
      >
        <div class="kanban__column-header" :style="{ borderTopColor: state.color }">
          <div class="kanban__column-title">
            <button
              type="button"
              class="kanban__column-check"
              :class="{ 'is-checked': isColumnFullySelected(state.id) }"
              :title="t('kanban.selection.selectAll')"
              :aria-pressed="isColumnFullySelected(state.id)"
              @click="toggleSelectColumn(state.id)"
            >
              {{ t('kanban.selection.selectAll') }}
            </button>
            <span class="kanban__column-name">{{ state.name }}</span>
            <span class="kanban__column-count">{{ issuesInState(state.id).length }}</span>
          </div>
          <span
            class="kanban__col-resize"
            :title="t('view.kanban.columnWidthHint')"
            @pointerdown="startColumnResize"
          >⋮</span>
        </div>

        <VueDraggable
          class="kanban__cards"
          :model-value="issuesInState(state.id)"
          group="kanban-board"
          :animation="150"
          ghost-class="kanban-ghost"
          chosen-class="issue-card--chosen"
          drag-class="issue-card--dragging"
          :data-state-id="state.id"
          :sort="true"
          :disabled="processingDrop"
          @start="onDragStart"
          @end="onDragEnd"
          @add="onColumnAdd(state.id, $event)"
          @update="onColumnUpdate(state.id, $event)"
        >
          <div
            v-for="iss in issuesInState(state.id)"
            :key="iss.id"
            class="issue-card"
            :class="{
              'issue-card--selected': selectedIds.has(iss.id),
              'issue-card--pending': pendingBatchIds.has(iss.id),
            }"
            :data-id="iss.id"
            @click="onCardClick(iss.id, $event)"
          >
            <div class="issue-card__header">
              <div class="issue-card__header-left">
                <input
                  type="checkbox"
                  class="issue-card__check"
                  :checked="selectedIds.has(iss.id)"
                  :aria-label="t('kanban.selection.select')"
                  @click.stop
                  @change="toggleSelect(iss.id)"
                />
                <span class="issue-card__identifier" :style="{ color: priorityColor(iss.priority) }">
                  {{ iss.identifier }}
                </span>
              </div>
              <InlineSelectEdit
                class="issue-card__priority-edit"
                :model-value="iss.priority"
                :options="priorityOptions"
                :placeholder="t('issue.priority')"
                align="right"
                @submit="(v) => inlineUpdate(iss, { priority: v as IssuePriority })"
              />
            </div>
            <div class="issue-card__name" @click.stop>
              <InlineEdit
                :model-value="iss.name"
                trigger="dblclick"
                :placeholder="t('view.placeholder.doubleClick')"
                @submit="(v) => inlineUpdate(iss, { name: v })"
              />
            </div>
            <div class="issue-card__meta">
              <span class="issue-card__type-badge" :class="`type-${iss.type_code}`">
                {{ ({ epic: "史诗", requirement: "需求", task: "任务", defect: "缺陷" } as Record<string, string>)[iss.type_code] }}
              </span>
              <span v-if="iss.severity" class="issue-card__severity">S{{ iss.severity }}</span>
              <span v-if="iss.point != null" class="issue-card__point">{{ iss.point }}pt</span>
            </div>
            <div class="issue-card__footer">
              <div class="issue-card__assignees">
                <span v-for="uid in iss.assignees.slice(0, 3)" :key="uid" class="avatar-placeholder">
                  U{{ uid }}
                </span>
                <span v-if="iss.assignees.length > 3" class="avatar-more">
                  +{{ iss.assignees.length - 3 }}
                </span>
              </div>
              <div v-if="iss.progress > 0 && iss.progress < 100" class="issue-card__progress">
                <div class="progress-bar" :style="{ width: iss.progress + '%' }"></div>
              </div>
            </div>
          </div>

          <template #footer>
            <div v-if="issuesInState(state.id).length === 0" class="kanban__empty">
              <p>{{ t('view.kanban.dropHere') }}</p>
            </div>
          </template>
        </VueDraggable>
      </div>
    </div>

    <IssueCreateModal
      :workspace-id="wsId"
      :project-id="projectId"
      :visible="showCreateModal"
      @close="showCreateModal = false"
      @created="load"
    />
  </div>
</template>

<style scoped>
.kanban__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  margin-bottom: 16px;
}
.kanban__header h1 {
  font-size: 20px;
  margin: 0 0 4px;
}
.hint { color: var(--text-tertiary); font-size: 13px; margin: 0; }

.header-right {
  display: flex;
  align-items: center;
  gap: 12px;
}

.view-switcher {
  display: flex;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  overflow: hidden;
}

.view-tab {
  padding: 5px 12px;
  font-size: 12px;
  font-weight: 500;
  color: var(--text-tertiary);
  text-decoration: none;
  background: var(--surface-2);
  transition: background 0.1s;
}

.view-tab + .view-tab {
  border-left: 1px solid var(--border-default);
}

.view-tab:hover {
  background: var(--surface-3);
  color: var(--text-primary);
}

.view-tab.is-active {
  background: var(--brand-500);
  color: var(--text-on-brand);
}

.loading, .error {
  text-align: center;
  padding: 48px 0;
  color: var(--text-tertiary);
}
.error { color: var(--danger-500); }

.kanban__board {
  display: flex;
  gap: 16px;
  overflow-x: auto;
  padding-bottom: 16px;
  min-height: 400px;
}

.kanban__column {
  flex: 0 0 var(--column-width, 280px);
  background: var(--surface-2);
  border-radius: var(--radius-md);
  display: flex;
  flex-direction: column;
  max-height: calc(100vh - 220px);
  transition: background 0.15s, box-shadow 0.15s;
}

/* 跨列拖拽 - 目标列高亮 */
.kanban__column--over {
  background: var(--brand-50);
  box-shadow: inset 0 0 0 2px var(--brand-400);
  transition: background 0.15s ease, box-shadow 0.15s ease;
}

/* 列内排序 - 轻微高亮 */
.kanban__column--reorder {
  box-shadow: inset 0 0 0 1px var(--brand-300);
  transition: background 0.15s ease, box-shadow 0.15s ease;
}

.kanban__column-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 14px;
  border-top: 3px solid;
  border-bottom: 1px solid var(--border-subtle);
  flex-shrink: 0;
}

.kanban__column-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
}

.kanban__column-count {
  font-size: 12px;
  color: var(--text-tertiary);
  padding: 1px 8px;
  border-radius: 10px;
  background: var(--surface-3);
}

/* 列宽拖拽把手 */
.kanban__col-resize {
  margin-left: 6px;
  padding: 0 4px;
  color: var(--text-tertiary);
  font-size: 12px;
  letter-spacing: 1px;
  cursor: ew-resize;
  border-radius: var(--radius-sm);
  user-select: none;
  transition: background 0.15s, color 0.15s;
}
.kanban__col-resize:hover {
  background: var(--surface-3);
  color: var(--brand-500);
}

.kanban__cards {
  flex: 1;
  overflow-y: auto;
  padding: 8px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.kanban__empty {
  text-align: center;
  color: var(--text-tertiary);
  font-size: 12px;
  padding: 24px 0;
}

.kanban__drop-empty {
  text-align: center;
  color: var(--brand-500);
  font-size: 13px;
  font-weight: 500;
  padding: 24px 8px;
  border: 2px dashed var(--brand-300);
  border-radius: var(--radius-sm);
}

.issue-card {
  padding: 12px;
  background: var(--surface-1);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  cursor: grab;
  transition: box-shadow 0.15s, opacity 0.15s, transform 0.15s;
  margin-bottom: 2px;
  position: relative;
}
.issue-card:hover {
  box-shadow: var(--shadow-card);
}
.issue-card:active {
  cursor: grabbing;
}

/* 正在拖拽的卡片 */
.issue-card--dragging {
  opacity: 0.4;
  transform: scale(0.97);
}

/* 被选中拖拽的卡片（原始元素保留在原位的样式） */
.issue-card--chosen {
  opacity: 0.8;
}

/* 插入指示线 — 插入到某张卡片上方 */
.drop-above::before {
  content: "";
  position: absolute;
  top: -3px;
  left: 8px;
  right: 8px;
  height: 3px;
  background: var(--brand-500);
  border-radius: 2px;
  z-index: 1;
  box-shadow: 0 0 6px var(--brand-400);
}

/* 插入指示线 — 追加到列表末尾（最后一张卡片下方） */
.drop-below::after {
  content: "";
  position: absolute;
  bottom: -3px;
  left: 8px;
  right: 8px;
  height: 3px;
  background: var(--brand-500);
  border-radius: 2px;
  z-index: 1;
  box-shadow: 0 0 6px var(--brand-400);
}

/* 拖拽幽灵卡片（setDragImage 使用，全局样式因 element 挂在 body 下） */
:global(.kanban-ghost) {
  position: fixed;
  top: -1000px;
  left: -1000px;
  padding: 6px 12px;
  font-size: 12px;
  font-weight: 500;
  color: var(--txt-primary);
  background: var(--bg-surface-1);
  border: 1px solid var(--border-accent-strong);
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-popover);
  white-space: nowrap;
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  pointer-events: none;
}

.issue-card__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
}

.issue-card__identifier {
  font-size: 11px;
  font-weight: 600;
  font-family: var(--font-mono);
}

.issue-card__priority {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  display: none;
}

.issue-card__name {
  font-size: 13px;
  color: var(--text-primary);
  font-weight: 500;
  line-height: 1.4;
  margin-bottom: 8px;
}

.issue-card__name :deep(.inline-edit) {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.issue-card__priority-edit {
  font-size: 11px;
  color: var(--text-tertiary);
}

.issue-card__meta {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  margin-bottom: 8px;
}

.issue-card__type-badge {
  font-size: 10px;
  padding: 1px 6px;
  border-radius: 3px;
  background: var(--surface-3);
  color: var(--text-secondary);
  font-weight: 500;
}
.issue-card__type-badge.type-defect { background: var(--danger-50); color: var(--danger-600); }
.issue-card__type-badge.type-requirement { background: var(--brand-50); color: var(--brand-600); }
.issue-card__type-badge.type-task { background: var(--success-50); color: var(--success-600); }

.issue-card__severity, .issue-card__point {
  font-size: 10px;
  color: var(--text-tertiary);
  font-family: var(--font-mono);
}

.issue-card__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.issue-card__assignees {
  display: flex;
  align-items: center;
}

.avatar-placeholder {
  width: 22px;
  height: 22px;
  border-radius: 50%;
  background: var(--brand-100);
  color: var(--brand-600);
  font-size: 9px;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
  border: 2px solid var(--surface-1);
  margin-left: -4px;
}
.avatar-placeholder:first-child { margin-left: 0; }

.avatar-more {
  width: 22px;
  height: 22px;
  border-radius: 50%;
  background: var(--surface-3);
  color: var(--text-tertiary);
  font-size: 9px;
  display: flex;
  align-items: center;
  justify-content: center;
  border: 2px solid var(--surface-1);
  margin-left: -4px;
}

.issue-card__progress {
  width: 40px;
  height: 4px;
  background: var(--surface-3);
  border-radius: 2px;
  overflow: hidden;
}
.progress-bar {
  height: 100%;
  background: var(--success-500);
  transition: width 0.3s;
}

/* ===== 多选 + 批量操作 ===== */
.kanban__batch-overlay {
  position: fixed;
  inset: 0;
  z-index: 19;
}
.kanban__batch-bar {
  position: sticky;
  top: 0;
  z-index: 20;
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  padding: 8px 12px;
  margin-bottom: 12px;
  background: var(--surface-1);
  border: 1px solid var(--brand-300);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-card);
}
.kanban__batch-count {
  font-size: 13px;
  font-weight: 600;
  color: var(--brand-600);
}
.kanban__batch-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.kanban__batch-progress {
  font-size: 12px;
  color: var(--text-tertiary);
}
.kanban__batch-menu {
  position: relative;
}
.kanban__batch-popover {
  position: absolute;
  top: calc(100% + 4px);
  left: 0;
  z-index: 21;
  min-width: 176px;
  max-height: 260px;
  overflow-y: auto;
  padding: 4px;
  background: var(--surface-1);
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-popover);
}
.kanban__batch-option {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 7px 10px;
  font-family: inherit;
  font-size: 13px;
  color: var(--text-primary);
  background: none;
  border: none;
  border-radius: var(--radius-sm);
  text-align: left;
  cursor: pointer;
}
.kanban__batch-option:hover {
  background: var(--surface-3);
}
.kanban__batch-option--danger {
  color: var(--danger-600);
}
.kanban__batch-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}
.kanban__batch-empty {
  margin: 0;
  padding: 6px 10px;
  font-size: 12px;
  color: var(--text-tertiary);
}

/* 列头「全选本列」 */
.kanban__column-title {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.kanban__column-check {
  flex-shrink: 0;
  padding: 1px 6px;
  font-family: inherit;
  font-size: 11px;
  color: var(--text-tertiary);
  background: transparent;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  cursor: pointer;
}
.kanban__column-check:hover {
  color: var(--brand-600);
  border-color: var(--brand-400);
}
.kanban__column-check.is-checked {
  color: var(--text-on-brand);
  background: var(--brand-500);
  border-color: var(--brand-500);
}

/* 卡片多选 */
.issue-card__header-left {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.issue-card__check {
  flex-shrink: 0;
  width: 15px;
  height: 15px;
  cursor: pointer;
  accent-color: var(--brand-500);
}
.issue-card--selected {
  border-color: var(--brand-500);
  box-shadow: 0 0 0 1px var(--brand-500), var(--shadow-card);
}
.issue-card--pending {
  opacity: 0.55;
}

/* ===== S13 P1: 移动端响应式 ===== */
@media (max-width: 768px) {
  .kanban__header {
    flex-wrap: wrap;
    gap: 8px;
    padding: 12px 0;
  }
  .kanban__header-left,
  .kanban__header-right {
    width: 100%;
    flex-wrap: wrap;
  }
  .kanban__header .search-input,
  .kanban__header .filter-bar {
    width: 100%;
    min-width: 0;
  }
  .kanban__board {
    padding: 8px;
    gap: 8px;
    -webkit-overflow-scrolling: touch;
    scroll-snap-type: x mandatory;
  }
  .kanban__column {
    scroll-snap-align: start;
    min-width: 75vw;
    max-width: 85vw;
  }
  .kanban__column-header {
    font-size: 14px;
    padding: 8px;
  }
  .kanban__column-title {
    flex-wrap: wrap;
    row-gap: 2px;
  }
  .kanban__column-check {
    font-size: 10px;
  }
  .column-card {
    min-height: 48px;
    padding: 10px 8px;
  }
  /* 触控友好 */
  .kanban__header button,
  .kanban__column-header button {
    min-width: 44px;
    min-height: 44px;
  }
}

</style>
