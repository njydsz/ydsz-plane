<script setup lang="ts">
/**
 * TestCaseListView — 测试用例管理页。
 *
 * 能力：
 *  - 列表展示：标题 / 优先级 / 步骤数 / 前置条件摘要 / 更新时间
 *  - 新建 / 编辑用例（标题必填；步骤用多行文本按行拆分）
 *  - 删除确认、空态
 */
import { onMounted, ref } from "vue";

import {
  testMgmtApi,
  type TestCase,
  type TestCasePriority,
} from "@/api/services/testmgmt";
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
const PRIORITY_OPTIONS: { value: TestCasePriority; labelKey: string }[] = [
  { value: "urgent", labelKey: "issue.priorityCritical" },
  { value: "high", labelKey: "issue.priorityHigh" },
  { value: "medium", labelKey: "issue.priorityMedium" },
  { value: "low", labelKey: "issue.priorityLow" },
];

function priorityLabel(priority: string | undefined): string {
  const hit = PRIORITY_OPTIONS.find((o) => o.value === priority);
  return hit ? t(hit.labelKey) : priority || t("testMgmt.case.priorityLabel");
}

/** 解析后端存储的步骤 JSON 字符串数组 */
function parseSteps(raw: string | null | undefined): string[] {
  if (!raw) return [];
  try {
    const value = JSON.parse(raw);
    if (!Array.isArray(value)) return [];
    return value.filter((item): item is string => typeof item === "string");
  } catch {
    return [];
  }
}

/** 将多行文本拆分为步骤数组（去空行、去首尾空白） */
function splitSteps(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
}

/* ------------------------------------------------------------------ */
/* 列表状态                                                            */
/* ------------------------------------------------------------------ */

const loading = ref(true);
const error = ref("");
const cases = ref<TestCase[]>([]);

async function loadCases() {
  loading.value = true;
  error.value = "";
  try {
    const res = await testMgmtApi.listCases(props.workspaceId, props.projectId);
    cases.value = res.items ?? [];
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t("testMgmt.case.loadFailed");
  } finally {
    loading.value = false;
  }
}

/* ------------------------------------------------------------------ */
/* 新建 / 编辑表单                                                     */
/* ------------------------------------------------------------------ */

interface CaseFormState {
  title: string;
  description: string;
  precondition: string;
  stepsText: string;
  priority: TestCasePriority;
}

function emptyCaseForm(): CaseFormState {
  return {
    title: "",
    description: "",
    precondition: "",
    stepsText: "",
    priority: "medium",
  };
}

const showCaseModal = ref(false);
const editingCase = ref<TestCase | null>(null);
const savingCase = ref(false);
const caseForm = ref<CaseFormState>(emptyCaseForm());

function openCreateCase() {
  editingCase.value = null;
  caseForm.value = emptyCaseForm();
  showCaseModal.value = true;
}

function openEditCase(item: TestCase) {
  editingCase.value = item;
  caseForm.value = {
    title: item.title,
    description: item.description ?? "",
    precondition: item.precondition ?? "",
    stepsText: parseSteps(item.steps).join("\n"),
    priority: item.priority ?? "medium",
  };
  showCaseModal.value = true;
}

async function saveCase() {
  if (!caseForm.value.title.trim()) {
    toast.warning(t("testMgmt.case.titleRequired"));
    return;
  }

  const payload = {
    title: caseForm.value.title.trim(),
    description: caseForm.value.description.trim() || undefined,
    precondition: caseForm.value.precondition.trim() || undefined,
    steps: splitSteps(caseForm.value.stepsText),
    priority: caseForm.value.priority,
  };

  savingCase.value = true;
  try {
    if (editingCase.value) {
      await testMgmtApi.updateCase(
        props.workspaceId,
        props.projectId,
        editingCase.value.id,
        payload,
      );
      toast.success(t("testMgmt.case.updateSuccess"));
    } else {
      await testMgmtApi.createCase(props.workspaceId, props.projectId, payload);
      toast.success(t("testMgmt.case.createSuccess"));
    }
    showCaseModal.value = false;
    editingCase.value = null;
    caseForm.value = emptyCaseForm();
    await loadCases();
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("testMgmt.case.saveFailed"));
  } finally {
    savingCase.value = false;
  }
}

/* ------------------------------------------------------------------ */
/* 删除                                                                */
/* ------------------------------------------------------------------ */

async function deleteCase(item: TestCase) {
  if (
    !(await confirm({
      title: t("testMgmt.case.deleteTitle"),
      message: t("testMgmt.case.deleteConfirm", { name: item.title }),
      confirmText: t("common.delete"),
      variant: "danger",
    }))
  ) {
    return;
  }
  try {
    await testMgmtApi.removeCase(props.workspaceId, props.projectId, item.id);
    toast.success(t("testMgmt.case.deleteSuccess"));
    await loadCases();
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("testMgmt.case.deleteFailed"));
  }
}

/* ------------------------------------------------------------------ */
/* 展示辅助                                                            */
/* ------------------------------------------------------------------ */

function stepCount(item: TestCase): number {
  return parseSteps(item.steps).length;
}

function updatedAt(item: TestCase): string {
  return formatAbsoluteDate(item.updated_at);
}

onMounted(loadCases);
</script>

<template>
  <div class="mx-auto max-w-5xl space-y-6">
    <!-- 头部 -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">
          {{ t("testMgmt.case.title") }}
        </h1>
        <p class="mt-1 text-sm text-[var(--text-tertiary)]">
          {{ t("testMgmt.case.subtitle") }}
        </p>
      </div>
      <AppButton @click="openCreateCase">
        <DynamicIcon name="Plus" :size="14" /> {{ t("testMgmt.case.newCase") }}
      </AppButton>
    </div>

    <AppLoadingState v-if="loading" :text="t('common.loading')" />
    <AppErrorState
      v-else-if="error"
      :message="error"
      :retry="t('common.retry')"
      @retry="loadCases"
    />

    <template v-else>
      <AppEmptyState
        v-if="!cases.length"
        icon="🧪"
        :title="t('testMgmt.case.emptyTitle')"
        :description="t('testMgmt.case.emptyDesc')"
        :cta-text="t('testMgmt.case.newCase')"
        @cta-click="openCreateCase"
      />

      <!-- 用例列表 -->
      <div
        v-else
        class="overflow-x-auto rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-1)]"
      >
        <table class="w-full min-w-[720px] text-left text-sm">
          <thead>
            <tr class="border-b border-[var(--border-subtle)] text-xs text-[var(--text-tertiary)]">
              <th scope="col" class="px-4 py-3 font-medium">
                {{ t("testMgmt.case.titleLabel") }}
              </th>
              <th scope="col" class="px-4 py-3 font-medium">
                {{ t("testMgmt.case.priorityLabel") }}
              </th>
              <th scope="col" class="px-4 py-3 font-medium">
                {{ t("testMgmt.case.stepsLabel") }}
              </th>
              <th scope="col" class="px-4 py-3 font-medium">
                {{ t("testMgmt.case.preconditionLabel") }}
              </th>
              <th scope="col" class="px-4 py-3 font-medium">
                {{ t("common.updatedAt") }}
              </th>
              <th scope="col" class="px-4 py-3 text-right font-medium">
                {{ t("common.actions") }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in cases"
              :key="item.id"
              class="border-b border-[var(--border-subtle)] last:border-b-0 hover:bg-[var(--surface-2)]"
            >
              <td class="max-w-[280px] px-4 py-3">
                <div class="truncate font-medium">{{ item.title }}</div>
                <div
                  v-if="item.description"
                  class="mt-0.5 truncate text-xs text-[var(--text-tertiary)]"
                >
                  {{ item.description }}
                </div>
              </td>
              <td class="px-4 py-3">
                <AppBadge variant="info">{{ priorityLabel(item.priority) }}</AppBadge>
              </td>
              <td class="whitespace-nowrap px-4 py-3 text-[var(--text-secondary)]">
                {{ t("testMgmt.case.stepCount", { count: stepCount(item) }) }}
              </td>
              <td class="max-w-[240px] px-4 py-3">
                <span
                  v-if="item.precondition"
                  class="block truncate text-xs text-[var(--text-secondary)]"
                  :title="item.precondition"
                >
                  {{ item.precondition }}
                </span>
                <span v-else class="text-xs text-[var(--text-tertiary)]">
                  {{ t("testMgmt.case.noPrecondition") }}
                </span>
              </td>
              <td class="whitespace-nowrap px-4 py-3 text-xs text-[var(--text-tertiary)]">
                {{ updatedAt(item) }}
              </td>
              <td class="whitespace-nowrap px-4 py-3 text-right">
                <div class="flex items-center justify-end gap-2">
                  <AppButton size="sm" variant="secondary" @click="openEditCase(item)">
                    {{ t("common.edit") }}
                  </AppButton>
                  <AppButton size="sm" variant="danger" @click="deleteCase(item)">
                    {{ t("common.delete") }}
                  </AppButton>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>

    <!-- 新建 / 编辑弹窗 -->
    <AppModal
      :visible="showCaseModal"
      :title="editingCase ? t('testMgmt.case.editCase') : t('testMgmt.case.newCase')"
      width="560px"
      @close="showCaseModal = false"
    >
      <div class="space-y-4">
        <div>
          <label class="mb-1 block text-xs text-[var(--text-tertiary)]">
            {{ t("testMgmt.case.titleLabel") }} *
          </label>
          <input
            v-model="caseForm.title"
            class="w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm"
            :placeholder="t('testMgmt.case.titlePlaceholder')"
          />
        </div>

        <div>
          <label class="mb-1 block text-xs text-[var(--text-tertiary)]">
            {{ t("testMgmt.case.descriptionLabel") }}
          </label>
          <textarea
            v-model="caseForm.description"
            rows="2"
            class="w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm"
            :placeholder="t('testMgmt.case.descriptionPlaceholder')"
          ></textarea>
        </div>

        <div>
          <label class="mb-1 block text-xs text-[var(--text-tertiary)]">
            {{ t("testMgmt.case.preconditionLabel") }}
          </label>
          <textarea
            v-model="caseForm.precondition"
            rows="2"
            class="w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm"
            :placeholder="t('testMgmt.case.preconditionPlaceholder')"
          ></textarea>
        </div>

        <div>
          <label class="mb-1 block text-xs text-[var(--text-tertiary)]">
            {{ t("testMgmt.case.stepsLabel") }}
          </label>
          <textarea
            v-model="caseForm.stepsText"
            rows="5"
            class="w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 font-mono text-sm"
            :placeholder="t('testMgmt.case.stepsPlaceholder')"
          ></textarea>
          <p class="mt-1 text-xs text-[var(--text-tertiary)]">
            {{ t("testMgmt.case.stepsHint") }}
          </p>
        </div>

        <div>
          <label class="mb-1 block text-xs text-[var(--text-tertiary)]">
            {{ t("testMgmt.case.priorityLabel") }}
          </label>
          <select
            v-model="caseForm.priority"
            class="w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm"
          >
            <option v-for="opt in PRIORITY_OPTIONS" :key="opt.value" :value="opt.value">
              {{ t(opt.labelKey) }}
            </option>
          </select>
        </div>
      </div>

      <template #footer>
        <AppButton variant="secondary" @click="showCaseModal = false">
          {{ t("common.cancel") }}
        </AppButton>
        <AppButton :loading="savingCase" @click="saveCase">
          {{ t("common.save") }}
        </AppButton>
      </template>
    </AppModal>
  </div>
</template>
