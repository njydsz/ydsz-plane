<script setup lang="ts">
/**
 * CustomerRequestsView — 客户请求管理。
 *
 * 支持：列表 + 状态/优先级/客户筛选 + 新建/编辑 + 关联工作项 + 状态流转。
 */
import { computed, onMounted, ref } from "vue";

import {
  customerApi,
  type Customer,
  type CustomerRequest,
  type RequestStatus,
  type RequestPriority,
  type RequestSource,
} from "@/api/services/customer";
import { useWorkspaceStore } from "@/stores/workspace";
import { AppBadge, AppEmptyState, AppErrorState, AppLoadingState, AppModal, AppPageContainer, DynamicIcon } from "@/components";
import { toast } from "@/lib/toast";
import { useConfirm } from "@/composables/useConfirm";
import { useTranslation } from "@/composables/useTranslation";

const confirm = useConfirm();
const { t } = useTranslation();
const wsStore = useWorkspaceStore();
const wsId = computed(() => wsStore.current?.id ?? 0);

/* ---- 数据 ---- */

const requests = ref<CustomerRequest[]>([]);
const customers = ref<Customer[]>([]);
const loading = ref(true);
const error = ref("");

const statusFilter = ref<string>("");
const priorityFilter = ref<string>("");
const customerFilter = ref<number>(0);

/* ---- 表单 ---- */

const showForm = ref(false);
const editingId = ref<number | null>(null);
const saving = ref(false);
const form = ref({
  customer_id: 0,
  title: "",
  description: "",
  status: "new" as RequestStatus,
  priority: "medium" as RequestPriority,
  source: "email" as RequestSource,
  assigned_to: 0,
});

const statusOptions = computed<Array<{ value: RequestStatus; label: string }>>(() => [
  { value: "new", label: t("view.customerRequests.statusNew") },
  { value: "acknowledged", label: t("view.customerRequests.statusAcknowledged") },
  { value: "in_progress", label: t("view.customerRequests.statusInProgress") },
  { value: "resolved", label: t("view.customerRequests.statusResolved") },
  { value: "closed", label: t("view.customerRequests.statusClosed") },
]);
const priorityOptions = computed<Array<{ value: RequestPriority; label: string }>>(() => [
  { value: "urgent", label: t("view.intake.priority.urgent") },
  { value: "high", label: t("view.intake.priority.high") },
  { value: "medium", label: t("view.intake.priority.medium") },
  { value: "low", label: t("view.intake.priority.low") },
]);
const sourceOptions = computed<Array<{ value: RequestSource; label: string }>>(() => [
  { value: "email", label: t("view.customerRequests.sourceEmail") },
  { value: "form", label: t("view.customerRequests.sourceForm") },
  { value: "in_app", label: t("view.customerRequests.sourceInApp") },
  { value: "phone", label: t("view.customerRequests.sourcePhone") },
]);

function statusLabel(s: string): string {
  return statusOptions.value.find((o) => o.value === s)?.label ?? s;
}
function statusVariant(s: string): "default" | "success" | "info" | "warning" | "brand" | "danger" {
  switch (s) {
    case "resolved":
    case "closed":
      return "success";
    case "in_progress":
      return "info";
    case "acknowledged":
      return "warning";
    default:
      return "default";
  }
}
function priorityLabel(p: string): string {
  return priorityOptions.value.find((o) => o.value === p)?.label ?? p;
}
function priorityVariant(p: string): "default" | "success" | "info" | "warning" | "brand" | "danger" {
  switch (p) {
    case "urgent":
      return "danger";
    case "high":
      return "warning";
    default:
      return "default";
  }
}
function sourceLabel(s: string): string {
  return sourceOptions.value.find((o) => o.value === s)?.label ?? s;
}

function customerName(id: number): string {
  return customers.value.find((c) => c.id === id)?.name || t("view.customerRequests.unknownCustomer", { id });
}

async function load() {
  if (!wsId.value) return;
  loading.value = true;
  error.value = "";
  try {
    const [reqRes, custRes] = await Promise.all([
      customerApi.listRequests(wsId.value, {
        customer_id: customerFilter.value || undefined,
        status: statusFilter.value || undefined,
        priority: priorityFilter.value || undefined,
      }),
      customerApi.list(wsId.value, { limit: 200 }),
    ]);
    requests.value = (reqRes as { items?: CustomerRequest[] }).items ?? [];
    customers.value = (custRes as { items?: Customer[] }).items ?? [];
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t("view.customerRequests.loadFailed");
  } finally {
    loading.value = false;
  }
}

onMounted(load);

function openCreate() {
  editingId.value = null;
  form.value = {
    customer_id: customerFilter.value || 0,
    title: "",
    description: "",
    status: "new",
    priority: "medium",
    source: "email",
    assigned_to: 0,
  };
  showForm.value = true;
}

function openEdit(r: CustomerRequest) {
  editingId.value = r.id;
  form.value = {
    customer_id: r.customer_id,
    title: r.title,
    description: r.description,
    status: r.status,
    priority: r.priority,
    source: r.source,
    assigned_to: r.assigned_to,
  };
  showForm.value = true;
}

async function save() {
  if (!form.value.title.trim()) {
    toast.error(t("view.customerRequests.titleRequired"));
    return;
  }
  if (!form.value.customer_id) {
    toast.error(t("view.customerRequests.customerRequired"));
    return;
  }
  saving.value = true;
  try {
    if (editingId.value) {
      await customerApi.updateRequest(wsId.value, editingId.value, form.value);
      toast.success(t("view.customerRequests.updated"));
    } else {
      await customerApi.createRequest(wsId.value, form.value);
      toast.success(t("view.customerRequests.created"));
    }
    showForm.value = false;
    await load();
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("view.customerRequests.saveFailed"));
  } finally {
    saving.value = false;
  }
}

async function remove(r: CustomerRequest) {
  if (!await confirm({ title: t("view.customerRequests.deleteTitle"), message: t("view.customerRequests.deleteMessage", { title: r.title }), confirmText: t("common.delete"), variant: "danger" })) return;
  try {
    await customerApi.removeRequest(wsId.value, r.id);
    toast.success(t("view.customerRequests.deleted"));
    await load();
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("view.customerRequests.deleteFailed"));
  }
}

async function linkWorkItem(r: CustomerRequest) {
  const idStr = window.prompt(t("view.customerRequests.linkPromptId"));
  if (!idStr) return;
  const type = window.prompt(t("view.customerRequests.linkPromptType"), "task") || "task";
  try {
    await customerApi.linkToWorkItem(wsId.value, r.id, Number(idStr), type);
    toast.success(t("view.customerRequests.linked"));
    await load();
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("view.customerRequests.linkFailed"));
  }
}

async function setStatus(r: CustomerRequest, status: RequestStatus) {
  try {
    await customerApi.updateRequest(wsId.value, r.id, { status });
    toast.success(t("view.customerRequests.statusUpdated"));
    await load();
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("view.customerRequests.updateFailed"));
  }
}
</script>

<template>
  
  <AppPageContainer max="1200px">
    <div class="creqs">
    <!-- 头部 -->
    <div class="creqs__header">
      <div>
        <h1 class="creqs__title">{{ t("view.customerRequests.title") }}</h1>
        <p class="creqs__subtitle">{{ t("view.customerRequests.subtitle") }}</p>
      </div>
      <button class="creqs__primary" @click="openCreate"><DynamicIcon name="Plus" :size="14" /> {{ t("view.customerRequests.createBtn") }}</button>
    </div>

    <!-- 筛选 -->
    <div class="creqs__filters">
      <select v-model="statusFilter" class="creqs__select" @change="load">
        <option value="">{{ t("view.customerRequests.allStatuses") }}</option>
        <option v-for="o in statusOptions" :key="o.value" :value="o.value">
          {{ o.label }}
        </option>
      </select>
      <select v-model="priorityFilter" class="creqs__select" @change="load">
        <option value="">{{ t("view.customerRequests.allPriorities") }}</option>
        <option v-for="o in priorityOptions" :key="o.value" :value="o.value">
          {{ o.label }}
        </option>
      </select>
      <select v-model="customerFilter" class="creqs__select" @change="load">
        <option :value="0">{{ t("view.customerRequests.allCustomers") }}</option>
        <option v-for="c in customers" :key="c.id" :value="c.id">{{ c.name }}</option>
      </select>
    </div>

    <AppLoadingState v-if="loading" />
    <AppErrorState v-else-if="error" :message="error" @retry="load" />
    <AppEmptyState
      v-else-if="!requests.length"
      :title="t('view.customerRequests.emptyTitle')"
      :description="t('view.customerRequests.emptyDesc')"
    >
      <button class="creqs__primary" @click="openCreate"><DynamicIcon name="Plus" :size="14" /> {{ t("view.customerRequests.createBtn") }}</button>
    </AppEmptyState>

    <div v-else class="creqs__list">
      <div v-for="r in requests" :key="r.id" class="creqs__card">
        <div class="creqs__card-top">
          <span class="creqs__card-title">{{ r.title }}</span>
          <span class="creqs__badges">
            <AppBadge :variant="statusVariant(r.status)">{{ statusLabel(r.status) }}</AppBadge>
            <AppBadge :variant="priorityVariant(r.priority)">
              {{ priorityLabel(r.priority) }}
            </AppBadge>
          </span>
        </div>

        <p v-if="r.description" class="creqs__desc">{{ r.description }}</p>

        <div class="creqs__card-meta">
          <span>{{ t("view.customerRequests.metaCustomer", { customer: customerName(r.customer_id) }) }}</span>
          <span>{{ t("view.customerRequests.metaSource", { source: sourceLabel(r.source) }) }}</span>
          <span v-if="r.work_item_id">{{ t("view.customerRequests.metaWorkItem", { id: r.work_item_id }) }}</span>
          <span v-else>{{ t("view.customerRequests.metaUnlinked") }}</span>
        </div>

        <div class="creqs__card-actions">
          <button class="creqs__link" @click="openEdit(r)">{{ t("view.customerRequests.editAction") }}</button>
          <button class="creqs__link" @click="linkWorkItem(r)">{{ t("view.customerRequests.linkAction") }}</button>
          <button
            v-if="r.status === 'new'"
            class="creqs__link"
            @click="setStatus(r, 'acknowledged')"
          >
            {{ t("view.customerRequests.acknowledgeAction") }}
          </button>
          <button
            v-if="r.status === 'acknowledged'"
            class="creqs__link"
            @click="setStatus(r, 'in_progress')"
          >
            {{ t("view.customerRequests.startAction") }}
          </button>
          <button
            v-if="r.status === 'in_progress'"
            class="creqs__link"
            @click="setStatus(r, 'resolved')"
          >
            {{ t("view.customerRequests.resolveAction") }}
          </button>
          <button class="creqs__link creqs__link--danger" @click="remove(r)">{{ t("view.customerRequests.deleteAction") }}</button>
        </div>
      </div>
    </div>

    <!-- 创建/编辑弹窗 -->
    <AppModal
      :visible="showForm"
      :title="editingId ? t('view.customerRequests.modalEditTitle') : t('view.customerRequests.modalCreateTitle')"
      @close="showForm = false"
    >
      <div class="creqs__form">
        <label class="creqs__label">{{ t("view.customerRequests.fieldCustomerRequired") }}</label>
        <select v-model="form.customer_id" class="creqs__input">
          <option :value="0" disabled>{{ t("view.customerRequests.selectCustomer") }}</option>
          <option v-for="c in customers" :key="c.id" :value="c.id">{{ c.name }}</option>
        </select>

        <label class="creqs__label">{{ t("view.customerRequests.fieldTitleRequired") }}</label>
        <input v-model="form.title" class="creqs__input" :placeholder="t('view.customerRequests.titlePlaceholder')" />

        <label class="creqs__label">{{ t("common.description") }}</label>
        <textarea
          v-model="form.description"
          class="creqs__textarea"
          rows="3"
          :placeholder="t('view.customerRequests.descriptionPlaceholder')"
        />

        <div class="creqs__grid">
          <div>
            <label class="creqs__label">{{ t("view.customerRequests.fieldStatus") }}</label>
            <select v-model="form.status" class="creqs__input">
              <option v-for="o in statusOptions" :key="o.value" :value="o.value">
                {{ o.label }}
              </option>
            </select>
          </div>
          <div>
            <label class="creqs__label">{{ t("view.customerRequests.fieldPriority") }}</label>
            <select v-model="form.priority" class="creqs__input">
              <option v-for="o in priorityOptions" :key="o.value" :value="o.value">
                {{ o.label }}
              </option>
            </select>
          </div>
        </div>

        <label class="creqs__label">{{ t("view.customerRequests.fieldSource") }}</label>
        <select v-model="form.source" class="creqs__input">
          <option v-for="o in sourceOptions" :key="o.value" :value="o.value">
            {{ o.label }}
          </option>
        </select>
      </div>

      <template #footer>
        <button class="creqs__ghost" @click="showForm = false">{{ t("common.cancel") }}</button>
        <button class="creqs__primary" :disabled="saving" @click="save">
          {{ saving ? t("common.saving") : t("common.save") }}
        </button>
      </template>
    </AppModal>
    </div>
  </AppPageContainer>
</template>


<style scoped>
.creqs {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 24px;
  
  
}

.creqs__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.creqs__title {
  margin: 0;
  font-size: 22px;
  font-weight: 600;
  color: var(--txt-primary);
}

.creqs__subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--txt-secondary);
}

.creqs__primary {
  padding: 8px 16px;
  font-size: 13px;
  font-weight: 500;
  color: var(--text-on-color);
  background: var(--accent);
  border: none;
  border-radius: 8px;
  cursor: pointer;
  white-space: nowrap;
}

.creqs__primary:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.creqs__ghost {
  padding: 8px 14px;
  font-size: 13px;
  color: var(--txt-secondary);
  background: none;
  border: 1px solid var(--border-subtle);
  border-radius: 8px;
  cursor: pointer;
}

.creqs__filters {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
}

.creqs__select {
  padding: 8px 10px;
  font-size: 13px;
  border: 1px solid var(--border-subtle);
  border-radius: 8px;
  background: var(--bg-surface);
  color: var(--txt-primary);
}

.creqs__list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
  gap: 16px;
}

.creqs__card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 16px;
  border: 1px solid var(--border-subtle);
  border-radius: 12px;
  background: var(--bg-surface);
}

.creqs__card-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.creqs__card-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--txt-primary);
}

.creqs__badges {
  display: flex;
  gap: 6px;
  flex-shrink: 0;
}

.creqs__desc {
  margin: 0;
  font-size: 13px;
  color: var(--txt-secondary);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.creqs__card-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  font-size: 12px;
  color: var(--txt-tertiary);
}

.creqs__card-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  padding-top: 8px;
  border-top: 1px solid var(--border-subtle);
}

.creqs__link {
  font-size: 12px;
  color: var(--txt-secondary);
  background: none;
  border: none;
  cursor: pointer;
  padding: 0;
}

.creqs__link:hover {
  color: var(--accent);
}

.creqs__link--danger:hover {
  color: var(--danger);
}

.creqs__form {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.creqs__grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.creqs__label {
  font-size: 12px;
  font-weight: 500;
  color: var(--txt-secondary);
}

.creqs__input,
.creqs__textarea {
  width: 100%;
  padding: 8px 10px;
  font-size: 13px;
  border: 1px solid var(--border-subtle);
  border-radius: 8px;
  background: var(--bg-surface);
  color: var(--txt-primary);
}
</style>
