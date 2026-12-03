<script setup lang="ts">
/**
 * IssuePeekOverview — 右侧抽屉式需求/任务/缺陷预览（增强版，支持行内编辑）。
 *
 * v2 增强（参考 Plane inline edit 交互）：
 *  - 标题行内编辑（InlineEdit）
 *  - 状态行内选择（InlineSelectEdit，有颜色指示）
 *  - 优先级行内选择（InlineSelectEdit）
 *  - 描述/富文本可切换编辑态
 *  - 使用 promiseToast 提供操作反馈
 *
 * 原特性保留：
 *  - 滑入/滑出动画（translateX + backdrop fade）
 *  - ESC 关闭、点击遮罩关闭
 *  - 加载完整需求/任务/缺陷详情（描述、状态、优先级等）
 *  - 显示评论预览（最多5条）
 *  - 点击「打开详情」跳转 IssueDetailView
 */

import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useRouter } from "vue-router";

import { issueApi, type Issue, type State, type IssuePriority } from "@/api/services/issue";
import { workspaceApi } from "@/api/services/workspace";
import { usePeekStore } from "@/stores/peek";
import { useAuthStore } from "@/stores/auth";
import { useTranslation } from "@/composables/useTranslation";
import { AppButton, IssueSocialBar } from "@/components";
import RichTextEditor from "@/components/RichTextEditor.vue";
import CommentList from "@/components/CommentList.vue";
import InlineEdit from "@/components/InlineEdit.vue";
import InlineSelectEdit, { type SelectOption } from "@/components/InlineSelectEdit.vue";
import DynamicIcon from "@/components/DynamicIcon.vue";
import { promiseToast } from "@/lib/toast";

const { t } = useTranslation();
const router = useRouter();
const peek = usePeekStore();
const auth = useAuthStore();
const currentUserId = computed(() => auth.user?.id ?? 0);

// ---- 数据状态 ----
const loading = ref(true);
const error = ref("");
const issue = ref<Issue | null>(null);
const states = ref<State[]>([]);
const wsId = ref<number | null>(null);

// ---- 行内编辑态 ----
const descEditing = ref(false);

// ---- 抽屉宽度（可拖拽调整，默认 480px）----
const drawerWidth = ref(480);
const minWidth = 380;
const maxWidth = 760;
const resizing = ref(false);

function startResize(e: PointerEvent) {
  e.preventDefault();
  resizing.value = true;
  document.body.style.cursor = "ew-resize";
  document.body.style.userSelect = "none";
  const startX = e.clientX;
  const startWidth = drawerWidth.value;
  const onMove = (ev: PointerEvent) => {
    const delta = startX - ev.clientX; // 向右拖 = 变宽
    drawerWidth.value = Math.min(maxWidth, Math.max(minWidth, startWidth + delta));
  };
  const onUp = () => {
    resizing.value = false;
    document.body.style.cursor = "";
    document.body.style.userSelect = "";
    window.removeEventListener("pointermove", onMove);
    window.removeEventListener("pointerup", onUp);
  };
  window.addEventListener("pointermove", onMove);
  window.addEventListener("pointerup", onUp);
}

// ---- 连续预览导航 ----
const hasPrev = computed(() => peek.hasPrev);
const hasNext = computed(() => peek.hasNext);

function navigatePeek(dir: 1 | -1) {
  const next = peek.navigate(dir);
  if (next) {
    descEditing.value = false;
    // watch(peek.target) 会自动触发 loadIssue
  }
}

// ---- 派生 ----
const projectId = computed(() => peek.target?.projectId ?? 0);
const issueId = computed(() => peek.target?.issueId ?? 0);

const isOpen = computed(() => peek.visible);

// ---- 选项列表（供 InlineSelectEdit 使用） ----
const stateOptions = computed<SelectOption<number>[]>(() =>
  states.value
    .slice()
    .sort((a, b) => a.sequence - b.sequence)
    .map((s) => ({ value: s.id, label: s.name, color: s.color, title: `${s.group}` }))
);

const priorityOptions = computed<SelectOption<IssuePriority>[]>(() => [
  { value: "urgent", label: t("issue.priorityCritical"), color: "var(--priority-urgent)" },
  { value: "high", label: t("issue.priorityHigh"), color: "var(--priority-high)" },
  { value: "medium", label: t("issue.priorityMedium"), color: "var(--priority-medium)" },
  { value: "low", label: t("issue.priorityLow"), color: "var(--priority-low)" },
  { value: "none", label: t("peekOverview.priorityNone"), color: "var(--priority-none)" },
]);

function typeLabel(type: string): string {
  const map: Record<string, string> = {
    requirement: t("issue.typeRequirement"),
    task: t("issue.typeTask"),
    defect: t("issue.typeDefect"),
  };
  return map[type] ?? type;
}

function stateName(stateId: number): string {
  return states.value.find((s) => s.id === stateId)?.name ?? t("peekOverview.unknownState");
}

function stateColor(stateId: number): string {
  return states.value.find((s) => s.id === stateId)?.color ?? "var(--brand-200)";
}

function priorityLabel(p: string): string {
  const map: Record<string, string> = {
    urgent: t("issue.priorityCritical"),
    high: t("issue.priorityHigh"),
    medium: t("issue.priorityMedium"),
    low: t("issue.priorityLow"),
    none: t("peekOverview.priorityNone"),
  };
  return map[p] ?? p;
}

function severityText(s?: number | null): string {
  if (s == null) return "-";
  return `S${s}`;
}

// ---- 数据加载 ----
async function loadIssue() {
  if (!wsId.value || !projectId.value || !issueId.value) return;
  loading.value = true;
  error.value = "";
  try {
    const ws = await workspaceApi.get(wsId.value);
    wsId.value = ws.id;
    const [iss, st] = await Promise.all([
      issueApi.getIssue(ws.id, projectId.value, issueId.value),
      issueApi.listStates(ws.id, projectId.value),
    ]);
    issue.value = iss;
    states.value = st;
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t("peekOverview.loadFailed");
  } finally {
    loading.value = false;
  }
}

// ---- 行内编辑：提交 handler ----
async function onTitleSubmit(newTitle: string) {
  if (!issue.value) return;
  await promiseToast(
    issueApi.updateIssue(wsId.value!, projectId.value, issueId.value, {
      name: newTitle,
      version: issue.value.version,
    }),
    {
      loading: t("peekOverview.savingTitle"),
      success: () => { issue.value = { ...issue.value!, name: newTitle }; return t("peekOverview.titleUpdated"); },
      error: () => t("peekOverview.saveFailed"),
    }
  );
}

async function onStateSubmit(stateId: unknown) {
  if (!issue.value || typeof stateId !== "number") return;
  const targetState = states.value.find((s) => s.id === stateId);
  await promiseToast(
    issueApi.transition(wsId.value!, projectId.value, issueId.value, stateId),
    {
      loading: t("peekOverview.switchingState"),
      success: () => { issue.value = { ...issue.value!, state_id: stateId, version: issue.value!.version + 1 }; return t("peekOverview.movedTo", { target: targetState?.name ?? "" }); },
      error: () => t("peekOverview.stateSwitchFailed"),
    }
  );
}

async function onPrioritySubmit(priority: unknown) {
  if (!issue.value) return;
  await promiseToast(
    issueApi.updateIssue(wsId.value!, projectId.value, issueId.value, {
      priority: priority as IssuePriority,
      version: issue.value.version,
    }),
    {
      loading: t("peekOverview.updatingPriority"),
      success: () => { issue.value = { ...issue.value!, priority: priority as IssuePriority }; return t("peekOverview.priorityUpdated"); },
      error: () => t("peekOverview.priorityUpdateFailed"),
    }
  );
}

async function onDescriptionSubmit(html: string) {
  if (!issue.value) return;
  await promiseToast(
    issueApi.updateIssue(wsId.value!, projectId.value, issueId.value, {
      description_html: html,
      version: issue.value.version,
    }),
    {
      loading: t("peekOverview.savingDescription"),
      success: () => { issue.value = { ...issue.value!, description_html: html }; return t("peekOverview.descriptionSaved"); },
      error: () => t("peekOverview.descriptionSaveFailed"),
    }
  );
  descEditing.value = false;
}

function cancelDescriptionEdit() {
  descEditing.value = false;
}

// ---- 导航 ----
function openDetail() {
  router.push(`/${wsId.value}/projects/${projectId.value}/issues/${issueId.value}`);
  peek.close();
}

function close() {
  peek.close();
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === "Escape" && isOpen.value) {
    close();
    return;
  }
  // Alt+↑ / Alt+↓ 连续预览导航
  if (isOpen.value && e.altKey) {
    if (e.key === "ArrowUp") {
      e.preventDefault();
      navigatePeek(-1);
    } else if (e.key === "ArrowDown") {
      e.preventDefault();
      navigatePeek(1);
    }
  }
}

// ---- 副作用 ----
watch(
  () => peek.target,
  (t) => {
    if (t) {
      // 重置编辑态
      descEditing.value = false;
      loadIssue();
    } else {
      issue.value = null;
      states.value = [];
      error.value = "";
    }
  },
  { immediate: true },
);

onMounted(() => {
  document.addEventListener("keydown", onKeydown);
});

onUnmounted(() => {
  document.removeEventListener("keydown", onKeydown);
});
</script>

<template>
  <Teleport to="body">
    <Transition name="peek-backdrop">
      <div v-if="isOpen" class="peek-backdrop" @click="close" />
    </Transition>

    <Transition name="peek-slide">
      <aside
        v-if="isOpen"
        class="peek"
        :style="{ width: drawerWidth + 'px' }"
        role="dialog"
        :aria-label="t('peekOverview.ariaLabel')"
      >
        <!-- 宽度拖拽把手 -->
        <div
          class="peek__resize-handle"
          :class="{ 'peek__resize-handle--active': resizing }"
          :title="t('peekOverview.resizeTooltip')"
          @pointerdown="startResize"
        />

        <!-- 顶栏：连续预览导航 + 关闭 -->
        <div class="peek__topbar">
          <div class="peek__nav-group">
            <button
              class="peek__nav-btn"
              :disabled="!hasPrev"
              :title="t('peekOverview.prevTooltip')"
              @click="navigatePeek(-1)"
            >
              ↑
            </button>
            <button
              class="peek__nav-btn"
              :disabled="!hasNext"
              :title="t('peekOverview.nextTooltip')"
              @click="navigatePeek(1)"
            >
              ↓
            </button>
            <span v-if="peek.currentIndex >= 0" class="peek__position">
              {{ peek.currentIndex + 1 }}/{{ peek.contextList.length }}
            </span>
          </div>
          <button class="peek__close" :title="t('peekOverview.closeTooltip')" @click="close">
            <DynamicIcon name="X" :size="16" />
          </button>
        </div>

        <!-- 加载态 -->
        <div v-if="loading" class="peek__loading">
          <div class="peek__spinner" />
          <p>{{ t('common.loading') }}</p>
        </div>

        <!-- 错误态 -->
        <div v-else-if="error" class="peek__error">
          <p>{{ error }}</p>
          <AppButton size="sm" variant="secondary" @click="loadIssue">{{ t('common.retry') }}</AppButton>
        </div>

        <!-- 内容 -->
        <template v-else-if="issue">
          <!-- 头信息 -->
          <header class="peek__header">
            <span class="peek__identifier">{{ issue.identifier }}</span>
            <div class="peek__badges">
              <span class="peek__badge" :class="`badge-${issue.type_code}`">
                {{ typeLabel(issue.type_code) }}
              </span>
              <!-- 状态行内选择 -->
              <InlineSelectEdit
                :model-value="issue.state_id"
                :options="stateOptions"
                :placeholder="t('peekOverview.statePlaceholder')"
                @submit="onStateSubmit"
              >
                <template #trigger>
                  <span
                    class="peek__badge peek__badge--state"
                    :style="{ backgroundColor: stateColor(issue.state_id) }"
                  >
                    {{ stateName(issue.state_id) }}
                  </span>
                </template>
              </InlineSelectEdit>
            </div>
          </header>

          <!-- 标题（行内编辑） -->
          <InlineEdit
            :model-value="issue.name"
            :placeholder="t('issue.titlePlaceholder')"
            :max-length="200"
            class="peek__title"
            @submit="onTitleSubmit"
          />

          <!-- 字段摘要 -->
          <div class="peek__fields">
            <!-- 优先级（行内选择） -->
            <div class="peek__field">
              <span class="peek__field-label">{{ t('issue.priority') }}</span>
              <InlineSelectEdit
                :model-value="issue.priority"
                :options="priorityOptions"
                :placeholder="t('issue.priority')"
                @submit="onPrioritySubmit"
              >
                <template #trigger>
                  <span class="peek__field-value pri-badge" :class="`pri-${issue.priority}`">
                    {{ priorityLabel(issue.priority) }}
                  </span>
                </template>
              </InlineSelectEdit>
            </div>

            <div v-if="issue.severity" class="peek__field">
              <span class="peek__field-label">{{ t('peekOverview.severityLabel') }}</span>
              <span class="peek__field-value">{{ severityText(issue.severity) }}</span>
            </div>
            <div v-if="issue.point != null" class="peek__field">
              <span class="peek__field-label">{{ t('peekOverview.pointLabel') }}</span>
              <span class="peek__field-value">{{ issue.point }}pt</span>
            </div>
            <div v-if="issue.sprint_id" class="peek__field">
              <span class="peek__field-label">{{ t('issue.sprint') }}</span>
              <span class="peek__field-value">
                <router-link
                  :to="`/${wsId}/projects/${projectId}/sprints/${issue.sprint_id}`"
                  class="link"
                  @click.stop
                >
                  #{{ issue.sprint_id }}
                </router-link>
              </span>
            </div>
            <div class="peek__field">
              <span class="peek__field-label">{{ t('issue.assignee') }}</span>
              <span class="peek__field-value">
                <span v-if="issue.assignees?.length">
                  <span v-for="uid in issue.assignees.slice(0, 4)" :key="uid" class="peek__avatar">
                    {{ uid }}
                  </span>
                  <span v-if="issue.assignees.length > 4" class="peek__avatar peek__avatar--more">
                    +{{ issue.assignees.length - 4 }}
                  </span>
                </span>
                <span v-else class="text-muted">{{ t('peekOverview.unassigned') }}</span>
              </span>
            </div>
            <div class="peek__field">
              <span class="peek__field-label">{{ t('common.updatedAt') }}</span>
              <span class="peek__field-value">{{ new Date(issue.updated_at).toLocaleDateString("zh-CN") }}</span>
            </div>
          </div>

          <!-- 关注 -->
          <div v-if="wsId" class="peek__section peek__section--social">
            <IssueSocialBar
              :workspace-id="wsId"
              :project-id="projectId"
              :issue-id="issueId"
              :initial-watching="issue.watchers.includes(currentUserId)"
            />
          </div>

          <!-- 描述（可切换编辑态） -->
          <div class="peek__section">
            <div class="peek__section-header">
              <h4 class="peek__section-title">{{ t('common.description') }}</h4>
              <button
                v-if="!descEditing && issue.description_html"
                class="peek__edit-btn"
                :title="t('peekOverview.editDescriptionTooltip')"
                @click="descEditing = true"
              >
                {{ t('common.edit') }}
              </button>
            </div>
            <template v-if="descEditing">
              <RichTextEditor
                :content-html="issue.description_html ?? ''"
                :editable="true"
                :min-height="'160px'"
                @update:content-html="onDescriptionSubmit"
              />
              <div class="peek__edit-actions">
                <AppButton size="sm" variant="primary" @click="onDescriptionSubmit(issue.description_html ?? '')">
                  {{ t('common.save') }}
                </AppButton>
                <AppButton size="sm" variant="secondary" @click="cancelDescriptionEdit">
                  {{ t('common.cancel') }}
                </AppButton>
              </div>
            </template>
            <template v-else>
              <div v-if="issue.description_html" class="peek__desc">
                <RichTextEditor :content-html="issue.description_html" :editable="false" />
              </div>
              <p v-else class="text-muted">
                {{ t('peekOverview.noDescription') }}
                <button class="peek__add-btn" @click="descEditing = true">{{ t('peekOverview.addDescription') }}</button>
              </p>
            </template>
          </div>

          <!-- 缺陷信息 -->
          <div v-if="issue.type_code === 'defect'" class="peek__section">
            <h4 class="peek__section-title">{{ t('peekOverview.defectInfoTitle') }}</h4>
            <div class="peek__fields">
              <div v-if="issue.found_phase" class="peek__field">
                <span class="peek__field-label">{{ t('peekOverview.foundPhaseLabel') }}</span>
                <span class="peek__field-value">{{ issue.found_phase }}</span>
              </div>
              <div v-if="issue.root_cause_category" class="peek__field">
                <span class="peek__field-label">{{ t('peekOverview.rootCauseLabel') }}</span>
                <span class="peek__field-value">{{ issue.root_cause_category }}</span>
              </div>
            </div>
          </div>

          <!-- 评论预览 -->
          <div v-if="wsId" class="peek__section">
            <h4 class="peek__section-title">{{ t('pageComment.title') }}</h4>
            <CommentList
              :workspace-id="wsId"
              :project-id="projectId"
              :issue-id="issueId"
              :limit="5"
              compact
            />
          </div>

          <!-- 打开详情 -->
          <footer class="peek__footer">
            <AppButton variant="primary" size="sm" block @click="openDetail">
              {{ t('peekOverview.openDetail') }}
            </AppButton>
          </footer>
        </template>
      </aside>
    </Transition>
  </Teleport>
</template>

<style scoped>
/* ===== Backdrop ===== */
.peek-backdrop {
  position: fixed;
  inset: 0;
  background: var(--bg-backdrop, oklch(0 0 0 / 30%));
  z-index: 900;
}

.peek-backdrop-enter-active,
.peek-backdrop-leave-active {
  transition: opacity 0.25s ease;
}
.peek-backdrop-enter-from,
.peek-backdrop-leave-to {
  opacity: 0;
}

/* ===== Drawer ===== */
.peek {
  position: fixed;
  top: 0;
  right: 0;
  bottom: 0;
  width: 480px;
  max-width: 90vw;
  background: var(--bg-surface-1, var(--surface-1));
  border-left: 1px solid var(--border-subtle);
  box-shadow: var(--shadow-overlay-100);
  z-index: 1000;
  display: flex;
  flex-direction: column;
  overflow-y: auto;
  min-width: 360px;
}

/* ===== 宽度拖拽把手 ===== */
.peek__resize-handle {
  position: absolute;
  top: 0;
  left: -3px;
  bottom: 0;
  width: 6px;
  cursor: ew-resize;
  z-index: 2;
  background: transparent;
  transition: background 0.15s;
}
.peek__resize-handle:hover,
.peek__resize-handle--active {
  background: var(--brand-200);
}

/* ===== 顶栏（导航 + 关闭）===== */
.peek__topbar {
  position: sticky;
  top: 0;
  z-index: 3;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 12px 0;
  background: var(--bg-surface-1, var(--surface-1));
}

.peek__nav-group {
  display: flex;
  align-items: center;
  gap: 4px;
}

.peek__nav-btn {
  width: 28px;
  height: 28px;
  border-radius: 50%;
  border: 1px solid var(--border-subtle);
  background: var(--bg-surface-2);
  color: var(--txt-secondary);
  font-size: 13px;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: all 0.15s;
}
.peek__nav-btn:hover:not(:disabled) {
  background: var(--bg-layer-3);
  color: var(--txt-primary);
}
.peek__nav-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}

.peek__position {
  font-size: 11px;
  color: var(--txt-tertiary);
  font-variant-numeric: tabular-nums;
  margin-left: 4px;
  padding: 4px 6px;
  background: var(--bg-surface-2);
  border-radius: var(--radius-sm, 4px);
}

/* ===== 关闭按钮（置于顶栏）===== */
.peek__close {
  position: static;
}

.peek-slide-enter-active {
  transition: transform 0.3s cubic-bezier(0.16, 1, 0.3, 1);
}
.peek-slide-leave-active {
  transition: transform 0.2s ease-in;
}
.peek-slide-enter-from,
.peek-slide-leave-to {
  transform: translateX(100%);
}

/* ===== Close button（顶栏内）===== */
.peek__close {
  width: 28px;
  height: 28px;
  border-radius: 50%;
  border: 1px solid var(--border-subtle);
  background: var(--bg-surface-2, var(--surface-2));
  color: var(--txt-secondary, var(--text-secondary));
  font-size: 13px;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: background 0.15s;
  flex-shrink: 0;
}

.peek__close:hover {
  background: var(--bg-layer-3, var(--surface-3));
  color: var(--txt-primary, var(--text-primary));
}

/* ===== Loading / Error ===== */
.peek__loading,
.peek__error {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 60px 24px;
  gap: 12px;
  color: var(--txt-tertiary, var(--text-tertiary));
}

.peek__spinner {
  width: 28px;
  height: 28px;
  border: 3px solid var(--border-default);
  border-top-color: var(--brand-default, var(--brand-500));
  border-radius: 50%;
  animation: peek-spin 0.8s linear infinite;
}

@keyframes peek-spin {
  to { transform: rotate(360deg); }
}

/* ===== Header ===== */
.peek__header {
  padding: 16px 20px 8px;
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.peek__identifier {
  font-family: var(--font-mono);
  font-size: 12px;
  font-weight: 600;
  color: var(--txt-tertiary, var(--text-tertiary));
}

.peek__badges {
  display: flex;
  gap: 4px;
  flex-shrink: 0;
}

.peek__badge {
  font-size: 11px;
  padding: 2px 8px;
  border-radius: var(--radius-sm, 4px);
  font-weight: 500;
}

.peek__badge.badge-requirement {
  background: var(--brand-50);
  color: var(--brand-600);
}
.peek__badge.badge-task {
  background: var(--success-50);
  color: var(--success-600);
}
.peek__badge.badge-defect {
  background: var(--danger-50);
  color: var(--danger-600);
}
.peek__badge--state {
  color: var(--text-on-color);
  cursor: pointer;
}

/* ===== Title (inline edit) ===== */
.peek__title {
  font-size: 20px;
  font-weight: 600;
  color: var(--txt-primary, var(--text-primary));
  margin: 0 20px 16px;
  padding-right: 40px;
  line-height: 1.35;
  display: block;
}

/* ===== Fields ===== */
.peek__fields {
  padding: 0 20px 16px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  border-bottom: 1px solid var(--border-subtle);
}

.peek__field {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 13px;
}

.peek__field-label {
  color: var(--txt-tertiary, var(--text-tertiary));
  min-width: 60px;
  flex-shrink: 0;
}

.peek__field-value {
  color: var(--txt-primary, var(--text-primary));
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}

.pri-badge.pri-urgent { color: var(--priority-urgent, var(--danger-500)); font-weight: 600; }
.pri-badge.pri-high { color: var(--priority-high, var(--warning-500)); }
.pri-badge.pri-medium { color: var(--priority-medium, var(--brand-500)); }
.pri-badge.pri-low, .pri-badge.pri-none { color: var(--txt-tertiary, var(--priority-none)); }

.peek__avatar {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 50%;
  background: var(--brand-100);
  color: var(--brand-600);
  font-size: 10px;
  font-weight: 600;
  border: 2px solid var(--surface-1);
  margin-left: -4px;
}
.peek__avatar:first-child { margin-left: 0; }
.peek__avatar--more {
  background: var(--surface-3);
  color: var(--txt-secondary);
}

/* ===== Section (description) ===== */
.peek__section {
  padding: 16px 20px;
  border-bottom: 1px solid var(--border-subtle);
}

/* 社交栏区块：无标题、紧凑 */
.peek__section--social {
  padding: 12px 20px;
}

.peek__section-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 10px;
}

.peek__section-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--txt-primary, var(--text-primary));
  margin: 0;
}

.peek__edit-btn {
  font-size: 11px;
  padding: 2px 8px;
  border: 1px solid var(--border-subtle-1);
  border-radius: var(--radius-sm, 4px);
  background: transparent;
  color: var(--txt-secondary);
  cursor: pointer;
  transition: background 0.1s, border-color 0.1s;
}
.peek__edit-btn:hover {
  background: var(--bg-layer-1-hover);
  border-color: var(--border-strong);
}

.peek__desc {
  font-size: 13px;
  line-height: 1.6;
  color: var(--txt-secondary, var(--text-secondary));
}

.peek__edit-actions {
  display: flex;
  gap: 8px;
  margin-top: 12px;
  justify-content: flex-end;
}

.peek__add-btn {
  border: none;
  background: none;
  color: var(--txt-accent-primary, var(--brand-500));
  font-size: 13px;
  cursor: pointer;
  padding: 0;
  margin-left: 4px;
}
.peek__add-btn:hover {
  text-decoration: underline;
}

.text-muted {
  color: var(--txt-placeholder, var(--txt-tertiary));
  font-size: 13px;
  margin: 0;
}

.link {
  color: var(--brand-500);
  text-decoration: none;
}
.link:hover {
  text-decoration: underline;
}

/* ===== Footer ===== */
.peek__footer {
  padding: 16px 20px;
  margin-top: auto;
}

/* ===== Inline select 覆写 ===== */
:deep(.inline-select__trigger--editable:hover) {
  background: var(--bg-layer-1-hover, rgba(0, 0, 0, 0.04));
}
:deep(.inline-select__pop) {
  z-index: 1100; /* above peek backdrop */
}
</style>
