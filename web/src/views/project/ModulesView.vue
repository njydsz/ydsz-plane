<script setup lang="ts">
/**
 * ModulesView — 模块管理页（独立路由入口，区别于 ProjectSettings 子页）。
 *
 * 功能：
 *  - 列表卡片展示项目模块（名称 / 描述 / 负责人 / 关联需求/任务/缺陷数）
 *  - 新建 / 编辑弹窗（ModuleFormModal）
 *  - 删除二次确认（AppModal style overlay）
 *  - 软删除归档（status → archived）
 *
 * 注意：模块 schema 中不含 target_version_id，PRD 提到的"目标版本"列暂缺。
 */
import { computed, onMounted, ref } from "vue";

import { moduleApi, type CreateModuleInput, type Module, type UpdateModuleInput } from "@/api/services/module";
import { workspaceApi, type Member } from "@/api/services/workspace";
import { AppButton, AppCard, AppEmptyState, AppErrorState, AppLoadingState, AppPageContainer, DynamicIcon } from "@/components";
import { useTranslation } from "@/composables/useTranslation";
import { toast } from "@/lib/toast";

import ModuleFormModal from "./ModuleFormModal.vue";

// ---- route props ----
const { t } = useTranslation();
const props = defineProps<{
  workspaceId: number;
  projectId: number;
}>();

// ---- 数据 ----
const modules = ref<Module[]>([]);
const members = ref<Member[]>([]);
const loading = ref(true);
const error = ref("");

function memberName(id: number | undefined): string {
  if (!id) return "—";
  const m = members.value.find((x) => x.id === id);
  return m?.display_name ?? `ID:${id}`;
}

// ---- 加载 ----
async function loadAll() {
  loading.value = true;
  error.value = "";
  try {
    const [mods, mems] = await Promise.all([
      moduleApi.list(props.workspaceId, props.projectId),
      workspaceApi.listMembers(props.workspaceId),
    ]);
    modules.value = mods;
    members.value = mems;
  } catch (e: any) {
    error.value = e?.message ?? t("module.list.loadFailed");
  } finally {
    loading.value = false;
  }
}

onMounted(loadAll);

// ---- 弹窗 ----
const showForm = ref(false);
const editingModule = ref<Module | null>(null);

function openCreate() {
  editingModule.value = null;
  showForm.value = true;
}

function openEdit(mod: Module) {
  editingModule.value = mod;
  showForm.value = true;
}

async function handleSubmit(payload: CreateModuleInput | UpdateModuleInput) {
  try {
    if (editingModule.value) {
      await moduleApi.update(props.workspaceId, props.projectId, editingModule.value.id, payload);
      toast.success(t("module.list.updateSuccess"));
    } else {
      await moduleApi.create(props.workspaceId, props.projectId, payload as CreateModuleInput);
      toast.success(t("module.list.createSuccess"));
    }
    showForm.value = false;
    await loadAll();
  } catch (e: any) {
    toast.error(e?.message ?? t("module.list.saveFailed"));
  }
}

// ---- 删除确认 ----
const deleteTarget = ref<Module | null>(null);
const deleting = ref(false);

function askDelete(mod: Module) {
  deleteTarget.value = mod;
}

async function confirmDelete() {
  if (!deleteTarget.value) return;
  deleting.value = true;
  try {
    await moduleApi.remove(props.workspaceId, props.projectId, deleteTarget.value.id);
    toast.success(t("module.list.deleteSuccess"));
    deleteTarget.value = null;
    await loadAll();
  } catch (e: any) {
    toast.error(e?.message ?? t("module.list.deleteFailed"));
  } finally {
    deleting.value = false;
  }
}

// ---- 归档（软删除） ----
const archivingId = ref<number | null>(null);

async function toggleArchive(mod: Module) {
  archivingId.value = mod.id;
  try {
    const newStatus = mod.status === "archived" ? "active" : "archived";
    await moduleApi.update(props.workspaceId, props.projectId, mod.id, { status: newStatus });
    toast.success(newStatus === "archived" ? t("module.list.archiveSuccess") : t("module.list.restoreSuccess"));
    await loadAll();
  } catch (e: any) {
    toast.error(e?.message ?? t("common.failed"));
  } finally {
    archivingId.value = null;
  }
}

// ---- 需求/任务/缺陷计数（后端 issue_count 字段；缺失时显示 —） ----
const activeCount = computed(() => modules.value.filter((m) => m.status !== "archived").length);
</script>

<template>
  
  <AppPageContainer max="960px">
    <div class="modules-view">
    <!-- 顶部标题 + 操作栏 -->
    <header class="modules-view__header">
      <div>
        <h1 class="modules-view__title">{{ t('module.list.title') }}</h1>
        <p class="modules-view__subtitle">
          {{ t('module.list.subtitle', { total: modules.length, active: activeCount }) }}
        </p>
      </div>
      <AppButton variant="primary" size="sm" @click="openCreate">
        <DynamicIcon name="Plus" :size="14" /> {{ t('module.list.newModule') }}
      </AppButton>
    </header>

    <!-- 加载态 -->
    <AppLoadingState v-if="loading" />

    <!-- 错误态 -->
    <AppErrorState
      v-else-if="error"
      :message="error"
      @retry="loadAll"
    />

    <!-- 表格卡片 -->
    <AppCard v-else padding="none" class="table-card">
      <!-- 空态 -->
      <AppEmptyState
        v-if="modules.length === 0"
        scenario="modules"
        :cta-text="t('module.list.firstModuleCta')"
        class="table-card__empty"
        @cta-click="openCreate"
      />

      <!-- 表格 -->
      <div v-else class="table-wrap">
        <table class="module-table">
          <thead>
            <tr>
              <th class="col--name">{{ t('module.list.nameCol') }}</th>
              <th class="col--desc">{{ t('common.description') }}</th>
              <th class="col--lead">{{ t('module.list.leadCol') }}</th>
              <th class="col--count">{{ t('module.list.issueCountCol') }}</th>
              <th class="col--status">{{ t('common.status') }}</th>
              <th class="col--actions">{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="mod in modules"
              :key="mod.id"
              :class="{ 'row--archived': mod.status === 'archived' }"
            >
              <!-- 名称 -->
              <td class="cell--name">
                <span class="module-name">{{ mod.name }}</span>
              </td>

              <!-- 描述 -->
              <td class="cell--desc">
                <span :title="mod.description || ''">
                  {{ mod.description || "—" }}
                </span>
              </td>

              <!-- 负责人 -->
              <td class="cell--lead">
                <span class="lead-badge">
                  <span class="lead-avatar">{{ memberName(mod.lead_id).charAt(0) }}</span>
                  {{ memberName(mod.lead_id) }}
                </span>
              </td>

              <!-- 关联需求/任务/缺陷数 -->
              <td class="cell--count">
                {{ mod.issue_count ?? "—" }}
              </td>

              <!-- 状态 -->
              <td class="cell--status">
                <span
                  class="status-tag"
                  :class="mod.status === 'archived' ? 'status--archived' : 'status--active'"
                >
                  {{ mod.status === "archived" ? t('module.list.archivedStatus') : t('module.list.activeStatus') }}
                </span>
              </td>

              <!-- 操作 -->
              <td class="cell--actions">
                <button
                  class="op-btn"
                  :title="t('common.edit')"
                  @click="openEdit(mod)"
                >
                  {{ t('common.edit') }}
                </button>
                <button
                  class="op-btn"
                  :disabled="archivingId === mod.id"
                  :title="mod.status === 'archived' ? t('module.list.restore') : t('module.list.archive')"
                  @click="toggleArchive(mod)"
                >
                  {{ archivingId === mod.id ? t('module.list.processing') : (mod.status === "archived" ? t('module.list.restore') : t('module.list.archive')) }}
                </button>
                <button
                  class="op-btn op-btn--danger"
                  :title="t('common.delete')"
                  @click="askDelete(mod)"
                >
                  {{ t('common.delete') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </AppCard>

    <!-- 新建/编辑弹窗 -->
    <ModuleFormModal
      :visible="showForm"
      :module="editingModule"
      :members="members"
      @close="showForm = false"
      @submit="handleSubmit"
    />

    <!-- 删除确认弹窗 -->
    <Teleport to="body">
      <div
        v-if="deleteTarget"
        class="confirm-overlay"
        @click.self="deleteTarget = null"
      >
        <div
          class="confirm-dialog"
          role="alertdialog"
          aria-modal="true"
          aria-labelledby="delete-confirm-title"
          aria-describedby="delete-confirm-desc"
        >
          <header class="confirm-dialog__header">
            <h2 id="delete-confirm-title" class="confirm-dialog__title">{{ t('module.list.deleteTitle') }}</h2>
            <button
              class="confirm-dialog__close"
              :aria-label="t('common.close')"
              @click="deleteTarget = null"
            >
              <DynamicIcon name="X" :size="18" />
            </button>
          </header>
          <div class="confirm-dialog__body">
            <p id="delete-confirm-desc" class="confirm-dialog__text">
              {{ t('module.list.deleteConfirm', { name: deleteTarget.name }) }}
            </p>
          </div>
          <footer class="confirm-dialog__footer">
            <AppButton
              type="button"
              variant="secondary"
              @click="deleteTarget = null"
            >
              {{ t('common.cancel') }}
            </AppButton>
            <AppButton
              type="button"
              variant="danger"
              :loading="deleting"
              :disabled="deleting"
              @click="confirmDelete"
            >
              {{ deleting ? t('module.list.deleting') : t('module.list.confirmDeleteBtn') }}
            </AppButton>
          </footer>
        </div>
      </div>
    </Teleport>
  
    </div>
  </AppPageContainer>
</template>

<style scoped>
.modules-view {
  
}

/* ---------- header ---------- */
.modules-view__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 20px;
  flex-wrap: wrap;
}

.modules-view__title {
  margin: 0;
  font-size: 20px;
  font-weight: 600;
}

.modules-view__subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--text-tertiary);
}

/* ---------- card ---------- */
.table-card {
  overflow: hidden;
}

.table-card__empty {
  padding: 60px 24px;
}

/* ---------- table ---------- */
.table-wrap {
  overflow-x: auto;
}

.module-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.module-table th {
  text-align: left;
  padding: 10px 16px;
  color: var(--text-tertiary);
  font-weight: 500;
  border-bottom: 1px solid var(--border-subtle);
  white-space: nowrap;
  background: var(--surface-1);
}

.module-table td {
  padding: 12px 16px;
  border-bottom: 1px solid var(--border-subtle);
  color: var(--text-primary);
  vertical-align: middle;
}

.module-table tbody tr:hover {
  background: var(--surface-hover);
}

.module-table tbody tr:last-child td {
  border-bottom: none;
}

.row--archived {
  opacity: 0.55;
}

/* column widths */
.col--name       { width: 18%; }
.col--desc       { width: 28%; max-width: 240px; }
.col--lead       { width: 14%; }
.col--count      { width: 12%; text-align: center; }
.col--status     { width: 10%; }
.col--actions    { width: 18%; }

.cell--count {
  text-align: center;
  font-variant-numeric: tabular-nums;
}

/* ---------- name ---------- */
.module-name {
  font-weight: 500;
}

.cell--desc {
  color: var(--text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 240px;
}

/* ---------- lead badge ---------- */
.lead-badge {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-secondary);
}

.lead-avatar {
  width: 22px;
  height: 22px;
  border-radius: 50%;
  background: var(--brand-100);
  color: var(--brand-600);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 11px;
  font-weight: 600;
  flex-shrink: 0;
}

/* ---------- status tag ---------- */
.status-tag {
  display: inline-block;
  padding: 2px 8px;
  border-radius: 10px;
  font-size: 11px;
  font-weight: 500;
  white-space: nowrap;
}

.status--active {
  background: var(--success-50);
  color: var(--success-600);
}

.status--archived {
  background: var(--text-tertiary-bg);
  color: var(--text-tertiary);
}

/* ---------- actions ---------- */
.cell--actions {
  display: flex;
  gap: 4px;
  flex-wrap: wrap;
}

.op-btn {
  padding: 4px 10px;
  font-size: 12px;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--surface-1);
  color: var(--text-secondary);
  cursor: pointer;
  transition: background 0.15s, color 0.15s;
  font-family: inherit;
}

.op-btn:hover:not(:disabled) {
  background: var(--surface-hover);
  color: var(--text-primary);
}

.op-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.op-btn--danger {
  color: var(--danger-500);
  border-color: var(--danger-200);
}

.op-btn--danger:hover:not(:disabled) {
  background: var(--danger-50);
  color: var(--danger-600);
}

/* ---------- delete confirm ---------- */
.confirm-overlay {
  position: fixed;
  inset: 0;
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(0, 0, 0, 0.4);
  backdrop-filter: blur(2px);
  animation: fadeIn 0.15s ease;
}

.confirm-dialog {
  width: calc(100% - 32px);
  max-width: 420px;
  background: var(--surface-1);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-popover);
  animation: slideUp 0.2s ease;
}

.confirm-dialog__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 20px 24px 0;
}

.confirm-dialog__title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.confirm-dialog__close {
  background: none;
  border: none;
  font-size: 22px;
  color: var(--text-tertiary);
  cursor: pointer;
  line-height: 1;
  padding: 0;
}

.confirm-dialog__close:hover {
  color: var(--text-primary);
}

.confirm-dialog__body {
  padding: 16px 24px;
}

.confirm-dialog__text {
  margin: 0;
  font-size: 14px;
  color: var(--text-primary);
  line-height: 1.6;
}

.confirm-dialog__footer {
  padding: 0 24px 20px;
  display: flex;
  gap: 8px;
  justify-content: flex-end;
}

/* ---------- animations ---------- */
@keyframes fadeIn {
  from { opacity: 0; }
  to   { opacity: 1; }
}

@keyframes slideUp {
  from { opacity: 0; transform: translateY(10px); }
  to   { opacity: 1; transform: translateY(0); }
}

/* ---------- responsive ---------- */
@media (max-width: 768px) {
  .modules-view__header {
    flex-direction: column;
  }

  .col--desc,
  .cell--desc {
    display: none;
  }
}
</style>
