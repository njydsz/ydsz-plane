<script setup lang="ts">
/**
 * RelationPanel — 需求/任务/缺陷关联关系面板。
 *
 * 展示当前需求/任务/缺陷的关联/被关联列表，支持新增关联与删除。
 */
import { computed, onMounted, ref } from "vue";

import { issueApi, type IssueRelation } from "@/api/services/issue";
import { useTranslation } from "@/composables/useTranslation";
import { AppButton, AppLoadingState, AppErrorState, DynamicIcon } from "@/components";

const props = defineProps<{
  workspaceId: number;
  projectId: number;
  issueId: number;
}>();

const { t } = useTranslation();

const relations = ref<IssueRelation[]>([]);
const loading = ref(false);
const showForm = ref(false);
const targetIssueId = ref<number | null>(null);
const relationType = ref("relates_to");
const loadError = ref("");
const error = ref("");
const submitting = ref(false);

/** 关联类型标签 */
function relationLabel(type: string): string {
  const map: Record<string, string> = {
    duplicate: t("view.relationPanel.typeDuplicate"),
    relates_to: t("view.relationPanel.typeRelatesTo"),
    blocked_by: t("view.relationPanel.typeBlockedBy"),
    start_before: t("view.relationPanel.typeStartBefore"),
    finish_before: t("view.relationPanel.typeFinishBefore"),
    implemented_by: t("view.relationPanel.typeImplementedBy"),
  };
  return map[type] ?? type;
}

const typeOptions = computed(() =>
  Object.entries({
    duplicate: t("view.relationPanel.typeDuplicate"),
    relates_to: t("view.relationPanel.typeRelatesTo"),
    blocked_by: t("view.relationPanel.typeBlockedBy"),
    start_before: t("view.relationPanel.typeStartBefore"),
    finish_before: t("view.relationPanel.typeFinishBefore"),
    implemented_by: t("view.relationPanel.typeImplementedBy"),
  }).map(([value, label]) => ({ value, label })),
);

async function load() {
  loading.value = true;
  loadError.value = "";
  try {
    const res = await issueApi.listRelations(props.workspaceId, props.projectId, props.issueId);
    relations.value = res.results;
  } catch (e: unknown) {
    loadError.value = e instanceof Error ? e.message : t("view.relationPanel.loadFailed");
  } finally {
    loading.value = false;
  }
}

async function createRel() {
  if (!targetIssueId.value || submitting.value) return;
  submitting.value = true;
  error.value = "";
  try {
    await issueApi.createRelation(props.workspaceId, props.projectId, props.issueId, {
      target_issue_id: targetIssueId.value,
      relation_type: relationType.value,
    });
    showForm.value = false;
    targetIssueId.value = null;
    await load();
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t("view.relationPanel.createFailed");
  } finally {
    submitting.value = false;
  }
}

async function removeRel(relationId: number) {
  try {
    await issueApi.deleteRelation(props.workspaceId, props.projectId, props.issueId, relationId);
    await load();
  } catch {
    // 静默失败
  }
}

onMounted(() => {
  load();
});
</script>

<template>
  <div class="relation-panel">
    <h3>{{ t('view.relationPanel.title') }}</h3>

    <AppButton v-if="!showForm" size="sm" class="btn--outline" @click="showForm = true">
      <DynamicIcon name="Plus" :size="14" /> {{ t('view.relationPanel.add') }}
    </AppButton>

    <!-- 添加关联表单 -->
    <div v-if="showForm" class="relation-form">
      <div v-if="error" class="form-error">{{ error }}</div>
      <div class="relation-form__row">
        <input
          v-model.number="targetIssueId"
          type="number"
          class="relation-input"
          :placeholder="t('view.relationPanel.targetPlaceholder')"
          min="1"
        />
        <select v-model="relationType" class="relation-select">
          <option v-for="opt in typeOptions" :key="opt.value" :value="opt.value">
            {{ opt.label }}
          </option>
        </select>
      </div>
      <div class="relation-form__actions">
        <AppButton size="sm" variant="secondary" :disabled="submitting" @click="showForm = false">{{ t('common.cancel') }}</AppButton>
        <AppButton size="sm" :loading="submitting" :disabled="!targetIssueId || submitting" @click="createRel">
          {{ submitting ? t('view.relationPanel.submitting') : t('common.confirm') }}
        </AppButton>
      </div>
    </div>

    <!-- 关联列表 -->
    <AppLoadingState v-if="loading" :text="t('view.relationPanel.loading')" />
    <AppErrorState
      v-else-if="loadError"
      :message="loadError"
      @retry="load"
    />
    <div v-else-if="relations.length > 0" class="relation-list">
      <div v-for="rel in relations" :key="rel.id" class="relation-item">
        <div class="relation-item__info">
          <span class="relation-item__type">{{ relationLabel(rel.relation_type) }}</span>
          <span class="relation-item__target">
            #{{ rel.source_issue_id === props.issueId ? rel.target_issue_id : rel.source_issue_id }}
          </span>
        </div>
        <button class="relation-item__remove" :title="t('view.relationPanel.remove')" @click="removeRel(rel.id)"><DynamicIcon name="X" :size="14" /></button>
      </div>
    </div>
    <div v-else-if="!showForm" class="text-muted">{{ t('view.relationPanel.empty') }}</div>
  </div>
</template>

<style scoped>
h3 {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-primary);
  margin: 0 0 12px;
}

.text-muted {
  color: var(--text-tertiary);
  font-size: 13px;
  margin-top: 8px;
}

.form-error {
  color: var(--danger-500);
  font-size: 12px;
  margin-bottom: 8px;
}

/* 虚线 outline 风格（添加关联入口），AppButton 无对应 variant，保留辅助类 */
.btn--outline {
  border: 1px dashed var(--border-strong) !important;
  background: none !important;
  color: var(--text-tertiary) !important;
  font-size: 12px;
  width: 100%;
  text-align: center;
}

.btn--outline:hover {
  border-color: var(--brand-500) !important;
  color: var(--brand-500) !important;
}

/* Form */
.relation-form {
  padding: 12px;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  background: var(--surface-2);
  margin-top: 8px;
}

.relation-form__row {
  display: flex;
  gap: 8px;
  margin-bottom: 8px;
}

.relation-input,
.relation-select {
  padding: 5px 8px;
  font-size: 12px;
  font-family: inherit;
  color: var(--text-primary);
  background: var(--surface-1);
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  outline: none;
}

.relation-input { flex: 1; }
.relation-select { flex: 1; cursor: pointer; }

.relation-input:focus,
.relation-select:focus {
  border-color: var(--brand-500);
}

.relation-form__actions {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
}

/* List */
.relation-list {
  margin-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.relation-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 6px 8px;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--surface-2);
}

.relation-item__info {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
}

.relation-item__type {
  color: var(--text-secondary);
  font-weight: 500;
}

.relation-item__target {
  font-family: var(--font-mono);
  color: var(--brand-500);
  font-weight: 500;
}

.relation-item__remove {
  border: none;
  background: none;
  color: var(--text-tertiary);
  cursor: pointer;
  font-size: 12px;
  font-family: inherit;
}

.relation-item__remove:hover {
  color: var(--danger-500);
}
</style>
