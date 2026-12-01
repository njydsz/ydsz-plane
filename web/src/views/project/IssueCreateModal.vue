<script setup lang="ts">
/**
 * 创建需求/任务/缺陷弹窗 — 类型/标题/优先级/经办人/标签等表单。
 */

import { computed, ref, watch } from "vue";

import { aiApi, type ClassifyResult, type DuplicateCandidate } from "@/api/services/ai";
import { contentTemplateApi, type ContentTemplate } from "@/api/services/contentTemplate";
import { type CreateIssueInput, type IssueType } from "@/api/services/issue";
import { labelApi, type Label } from "@/api/services/label";
import { versionApi, type Version } from "@/api/services/version";
import { useIssueStore } from "@/stores/issue";
import { useTranslation } from "@/composables/useTranslation";
import { AppButton, RichTextEditor, DynamicIcon } from "@/components";

const props = defineProps<{
  workspaceId: number;
  projectId: number;
  visible: boolean;
  /** 预选类型（可选，不传则由用户选择） */
  presetType?: IssueType;
  /** 从哪个需求/任务/缺陷提缺陷（可选，用于一键从需求提缺陷） */
  sourceIssueId?: number;
  /** 父需求/任务/缺陷 ID（可选，用于 WBS 子需求/任务/缺陷创建） */
  parentId?: number;
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "created", issueId: number): void;
}>();

const issueStore = useIssueStore();
const { t } = useTranslation();

// ---- 表单状态 ----
const currentStep = ref<"type" | "form">(props.presetType ? "form" : "type");
const selectedType = ref<IssueType>(props.presetType ?? "task");
const submitting = ref(false);
const errorMsg = ref("");

// 基础字段
const name = ref("");
const description = ref("");
const priorityRef = ref<string>("medium");
const point = ref<number | null>(null);
const parentIdInput = ref<number | null>(null);
const isDraft = ref(false);

// 缺陷专属字段
const severity = ref<number>(3);
const foundPhase = ref("");
const reproduceSteps = ref("");
const reproduceExpected = ref("");
const reproduceActual = ref("");
const environment = ref("");
const foundVersionId = ref<number | null>(null);
const fixVersionId = ref<number | null>(null);
const rootCauseCategory = ref("");
const verifierId = ref("");
const versions = ref<Version[]>([]);

// ---- 标签（独立 CRUD，创建时多选） ----
const labelOptions = ref<Label[]>([]);
const selectedLabelIds = ref<number[]>([]);

async function loadLabels() {
  try {
    const r = await labelApi.list(props.workspaceId, props.projectId);
    labelOptions.value = r.results ?? [];
  } catch {
    labelOptions.value = [];
  }
}

// ---- AI 智能辅助 ----
const aiEnabled = ref(false);
const classifyResult = ref<ClassifyResult | null>(null);
const duplicates = ref<DuplicateCandidate[]>([]);
const aiLoading = ref(false);
const aiError = ref<string | null>(null);
let aiAbort: AbortController | null = null;
let aiTimer: ReturnType<typeof setTimeout> | null = null;

// ---- 内容模板 ----
const templates = ref<ContentTemplate[]>([]);
const selectedTemplate = ref<ContentTemplate | null>(null);
const templatesLoading = ref(false);

/** 检测 AI 功能是否可用 */
async function checkAiStatus() {
  try {
    const status = await aiApi.getStatus(props.workspaceId, props.projectId);
    aiEnabled.value = status.enabled;
    aiError.value = null;
  } catch {
    aiEnabled.value = false;
    aiError.value = t("view.issueDetail.create.aiStatusUnavailable");
  }
}

/** 防抖调用 AI 分类 + 重复检测 */
function scheduleAiCheck() {
  if (!aiEnabled.value || currentStep.value !== "form") return;
  if (aiTimer) clearTimeout(aiTimer);
  aiTimer = setTimeout(runAiCheck, 800);
}

async function runAiCheck() {
  const title = name.value.trim();
  if (title.length < 4) return;

  aiAbort?.abort();
  aiAbort = new AbortController();
  aiLoading.value = true;
  aiError.value = null;

  // 使用 allSettled，单条推理失败也保留另一条结果，并向用户给出可见提示
  const [classifyRes, dupRes] = await Promise.allSettled([
    aiApi.smartClassify(props.workspaceId, props.projectId, title, description.value),
    aiApi.detectDuplicates(props.workspaceId, props.projectId, title, description.value),
  ]);

  classifyResult.value = classifyRes.status === "fulfilled" ? classifyRes.value : null;
  duplicates.value = dupRes.status === "fulfilled" ? dupRes.value : [];

  const anyFailed = classifyRes.status === "rejected" || dupRes.status === "rejected";
  if (anyFailed) {
    aiError.value = t("view.issueDetail.create.aiPartialFailure");
  }
  aiLoading.value = false;
}

/** 采纳 AI 推荐类型 */
function applyAiType(type: string) {
  if (["requirement", "task", "defect"].includes(type)) {
    selectedType.value = type as IssueType;
    classifyResult.value = null;
  }
}

/** 采纳 AI 推荐优先级 */
function applyAiPriority(priority: string) {
  if (["critical", "high", "medium", "low"].includes(priority)) {
    priorityRef.value = priority;
    classifyResult.value = null;
  }
}

// ---- 派生 ----
const requiresExtraFields = computed(() => selectedType.value === "defect");

const canSubmit = computed(() => {
  if (!name.value.trim()) return false;
  return true;
});

// 加载版本列表（缺陷表单用）
async function loadVersions() {
  try {
    const res = await versionApi.listVersions(props.workspaceId, props.projectId);
    versions.value = Array.isArray(res) ? res : (res as { results: Version[] }).results ?? [];
  } catch { /* 版本列表不可用时静默忽略 */ }
}

// 加载内容模板列表
async function loadTemplates() {
  templatesLoading.value = true;
  try {
    templates.value = await contentTemplateApi.list(props.workspaceId, props.projectId);
  } catch { /* 模板列表不可用时静默忽略 */ }
  templatesLoading.value = false;
}

// 应用模板到表单
function applyTemplate(tpl: ContentTemplate) {
  selectedTemplate.value = tpl;
  const cj = tpl.content_json || {};
  if (cj.name && typeof cj.name === "string") {
    name.value = cj.name;
  }
  if (tpl.content_html) {
    description.value = tpl.content_html;
  }
  if (cj.priority && typeof cj.priority === "string") {
    priorityRef.value = cj.priority;
  }
  if (cj.point != null && typeof cj.point === "number") {
    point.value = cj.point;
  }
}

// 清除模板选择
function clearTemplate() {
  selectedTemplate.value = null;
}

/** 工作项类型标签（类型选择卡 / AI 推荐 / 标题前缀共用） */
function typeLabel(type: string): string {
  const map: Record<string, string> = {
    epic: t("view.issueDetail.type.epic"),
    requirement: t("view.issueDetail.type.requirement"),
    task: t("view.issueDetail.type.task"),
    defect: t("view.issueDetail.type.defect"),
  };
  return map[type] ?? type;
}

/** 优先级标签（AI 推荐 pill 用） */
function priorityLabel(priority: string): string {
  const map: Record<string, string> = {
    urgent: t("issue.priorityCritical"),
    high: t("issue.priorityHigh"),
    medium: t("issue.priorityMedium"),
    low: t("issue.priorityLow"),
    none: t("view.placeholder.priority"),
  };
  return map[priority] ?? priority;
}

const typeOptions = computed<{ value: IssueType; label: string; desc: string }[]>(() => [
  { value: "epic", label: t("view.issueDetail.type.epic"), desc: t("view.issueDetail.create.typeDesc.epic") },
  { value: "requirement", label: t("view.issueDetail.type.requirement"), desc: t("view.issueDetail.create.typeDesc.requirement") },
  { value: "task", label: t("view.issueDetail.type.task"), desc: t("view.issueDetail.create.typeDesc.task") },
  { value: "defect", label: t("view.issueDetail.type.defect"), desc: t("view.issueDetail.create.typeDesc.defect") },
]);

// ---- 监听 visible 重置表单 ----
watch(
  () => props.visible,
  (v) => {
    if (v) {
      currentStep.value = props.presetType ? "form" : "type";
      selectedType.value = props.presetType ?? "task";
      name.value = "";
      description.value = "";
      priorityRef.value = "medium";
      point.value = null;
      parentIdInput.value = props.parentId ?? null;
      isDraft.value = false;
      severity.value = 3;
      foundPhase.value = "";
      reproduceSteps.value = "";
      reproduceExpected.value = "";
      reproduceActual.value = "";
      environment.value = "";
      foundVersionId.value = null;
      fixVersionId.value = null;
      rootCauseCategory.value = "";
      verifierId.value = "";
      errorMsg.value = "";
      classifyResult.value = null;
      duplicates.value = [];
      aiError.value = null;
      selectedTemplate.value = null;
      templates.value = [];
      selectedLabelIds.value = [];
      loadVersions();
      void loadTemplates();
      void checkAiStatus();
      void loadLabels();
    }
  },
);

// ---- AI：标题/描述变化时触发防抖检测 ----
watch([name, description], () => {
  scheduleAiCheck();
});

// ---- Actions ----
function selectType(type: IssueType) {
  selectedType.value = type;
  currentStep.value = "form";
}

function backToType() {
  if (props.presetType) return;
  currentStep.value = "type";
}

async function submit() {
  if (!canSubmit.value || submitting.value) return;
  submitting.value = true;
  errorMsg.value = "";

  const input: CreateIssueInput = {
    type: selectedType.value,
    name: name.value.trim(),
    priority: priorityRef.value as CreateIssueInput["priority"],
    is_draft: isDraft.value,
  };

  if (description.value.trim()) {
    input.description_html = description.value.trim();
  }
  if (point.value != null) {
    input.point = point.value;
  }
  if (selectedLabelIds.value.length > 0) {
    input.labels = [...selectedLabelIds.value];
  }
  if (parentIdInput.value != null) {
    input.parent_id = parentIdInput.value;
  }

  // 缺陷专属字段
  if (selectedType.value === "defect") {
    input.severity = severity.value;
    if (foundPhase.value.trim()) {
      input.found_phase = foundPhase.value.trim();
    }
    // reproduce_steps 拆分为三个字段
    const rsSteps = reproduceSteps.value.trim();
    const rsExpected = reproduceExpected.value.trim();
    const rsActual = reproduceActual.value.trim();
    if (rsSteps || rsExpected || rsActual) {
      input.reproduce_steps = {
        steps: rsSteps,
        expected: rsExpected,
        actual: rsActual,
      };
    }
    if (environment.value.trim()) {
      input.environment = { value: environment.value.trim() };
    }
    if (foundVersionId.value != null) {
      input.found_version_id = foundVersionId.value;
    }
    if (fixVersionId.value != null) {
      input.fix_version_id = fixVersionId.value;
    }
    if (rootCauseCategory.value) {
      input.root_cause_category = rootCauseCategory.value;
    }
    if (verifierId.value.trim()) {
      const vid = Number(verifierId.value.trim());
      if (!isNaN(vid) && vid > 0) {
        input.verifier_id = vid;
      }
    }
  }

  try {
    const iss = await issueStore.createIssue(props.workspaceId, props.projectId, input);
    emit("created", iss.id);
    emit("close");
  } catch (e: unknown) {
    errorMsg.value = e instanceof Error ? e.message : t("view.issueDetail.create.createFailed");
  } finally {
    submitting.value = false;
  }
}

function cancel() {
  emit("close");
}
</script>

<template>
  <Teleport to="body">
    <div v-if="visible" class="modal-overlay" @click.self="cancel">
      <div class="modal" @click.stop>
        <!-- 标题栏 -->
        <div class="modal__header">
          <h2 class="modal__title">
            {{ currentStep === "type" ? t('issue.create') : t('view.issueDetail.create.newPrefix') + typeLabel(selectedType) }}
          </h2>
          <button class="modal__close" :disabled="submitting" @click="cancel"><DynamicIcon name="X" :size="18" /></button>
        </div>

        <!-- Step 1: 选择类型 -->
        <div v-if="currentStep === 'type'" class="modal__body">
          <p class="modal__hint">{{ t('view.issueDetail.create.selectTypeHint') }}</p>
          <div class="type-grid">
            <button
              v-for="opt in typeOptions"
              :key="opt.value"
              class="type-card"
              @click="selectType(opt.value)"
            >
              <span class="type-card__icon">
                {{ opt.value === "requirement" ? "📋" : opt.value === "task" ? "✅" : "🐛" }}
              </span>
              <span class="type-card__label">{{ opt.label }}</span>
              <span class="type-card__desc">{{ opt.desc }}</span>
            </button>
          </div>
        </div>

        <!-- Step 2: 填写表单 -->
        <div v-else class="modal__body">
          <div v-if="errorMsg" class="form-error">{{ errorMsg }}</div>

          <div class="form-group">
            <label class="form-label">
              {{ t('common.name') }} <span class="required">*</span>
            </label>
            <input
              v-model="name"
              class="form-input"
              :placeholder="t('view.issueDetail.create.namePlaceholder')"
              maxlength="500"
              autofocus
              @keydown.enter.prevent="submit"
            />
            <span class="form-hint">{{ name.length }}/500</span>
          </div>

          <!-- AI 智能建议条 -->
          <div v-if="aiEnabled && currentStep === 'form' && (classifyResult || duplicates.length > 0 || aiLoading || aiError)" class="ai-suggestions">
            <div v-if="aiLoading" class="ai-suggestions__loading">
              <span class="ai-spinner"></span> {{ t('view.issueDetail.create.aiAnalyzing') }}
            </div>
            <div v-else-if="aiError" class="ai-suggestions__error">
              <span class="ai-tag ai-tag--warn">{{ t('view.issueDetail.create.aiTag') }}</span>
              <span class="ai-error-text">{{ aiError }}</span>
            </div>
            <template v-else>
              <div v-if="classifyResult" class="ai-suggestions__classify">
                <span class="ai-tag">{{ t('view.issueDetail.create.aiRecommend') }}</span>
                <span class="ai-label">{{ t('issue.type') }}</span>
                <button class="ai-pill" :class="{ 'ai-pill--active': selectedType === classifyResult.type_code }" @click="applyAiType(classifyResult.type_code)">
                  {{ typeLabel(classifyResult.type_code) }}
                </button>
                <span class="ai-label">{{ t('issue.priority') }}</span>
                <button class="ai-pill" :class="{ 'ai-pill--active': priorityRef === classifyResult.priority }" @click="applyAiPriority(classifyResult.priority)">
                  {{ priorityLabel(classifyResult.priority) }}
                </button>
                <span class="ai-confidence">{{ Math.round(classifyResult.confidence * 100) }}%</span>
              </div>
              <div v-if="duplicates.length > 0" class="ai-suggestions__dups">
                <span class="ai-tag ai-tag--warn">{{ t('view.issueDetail.create.possiblyDuplicate') }}</span>
                <span v-for="dup in duplicates.slice(0, 3)" :key="dup.issue_id" class="ai-dup-item">
                  {{ dup.identifier }} · {{ dup.title }} ({{ Math.round(dup.similarity * 100) }}%)
                </span>
              </div>
            </template>
          </div>

          <!-- 内容模板选择 -->
          <div v-if="templates.length > 0" class="form-group">
            <label class="form-label">{{ t('view.issueDetail.create.fromTemplate') }}</label>
            <div class="template-picker">
              <div
                v-for="tpl in templates.filter(t => t.template_type === selectedType || selectedType === 'epic')"
                :key="tpl.id"
                class="template-picker__item"
                :class="{ 'template-picker__item--active': selectedTemplate?.id === tpl.id }"
                @click="applyTemplate(tpl)"
              >
                <span class="template-picker__name">{{ tpl.name }}</span>
                <span v-if="tpl.is_default" class="template-picker__badge">{{ t('view.issueDetail.create.defaultBadge') }}</span>
              </div>
              <button
                v-if="selectedTemplate"
                class="template-picker__clear"
                @click="clearTemplate"
              >
                {{ t('view.issueDetail.create.clearTemplate') }}
              </button>
            </div>
          </div>

          <div class="form-group">
            <label class="form-label">{{ t('common.description') }}</label>
            <RichTextEditor
              v-model:content-html="description"
              variant="comment"
              :placeholder="t('view.placeholder.description')"
              :min-height="'80px'"
              :workspace-id="workspaceId"
              :project-id="projectId"
            />
          </div>

          <div class="form-row">
            <div class="form-group form-group--inline">
              <label class="form-label">{{ t('issue.priority') }}</label>
              <select v-model="priorityRef" class="form-select">
                <option value="urgent">{{ t('issue.priorityCritical') }}</option>
                <option value="high">{{ t('issue.priorityHigh') }}</option>
                <option value="medium">{{ t('issue.priorityMedium') }}</option>
                <option value="low">{{ t('issue.priorityLow') }}</option>
                <option value="none">{{ t('view.placeholder.priority') }}</option>
              </select>
            </div>

            <div v-if="selectedType !== 'defect'" class="form-group form-group--inline">
              <label class="form-label">{{ t('view.issueDetail.create.storyPoint') }}</label>
              <input v-model.number="point" type="number" class="form-input form-input--sm" min="0" max="100" placeholder="--" />
            </div>
          </div>

          <!-- 标签多选 -->
          <div v-if="labelOptions.length > 0" class="form-group">
            <label class="form-label">{{ t('view.issueDetail.create.label') }}</label>
            <div class="label-picker">
              <label
                v-for="l in labelOptions"
                :key="l.id"
                class="label-picker__item"
                :class="{ 'label-picker__item--active': selectedLabelIds.includes(l.id) }"
              >
                <input
                  v-model="selectedLabelIds"
                  type="checkbox"
                  :value="l.id"
                  class="label-picker__input"
                />
                <span class="label-picker__dot" :style="{ backgroundColor: l.color || 'var(--brand-500)' }" />
                {{ l.name }}
              </label>
            </div>
          </div>

          <!-- 缺陷专属字段 -->
          <div v-if="requiresExtraFields" class="defect-fields">
            <div class="defect-fields__title">{{ t('view.detail.defectInfo') }}</div>
            <div class="form-row">
              <div class="form-group form-group--inline">
                <label class="form-label">
                  {{ t('issue.severity') }} <span class="required">*</span>
                </label>
                <select v-model="severity" class="form-select">
                  <option :value="5">{{ t('view.issueDetail.create.severities.s5Fatal') }}</option>
                  <option :value="4">{{ t('view.issueDetail.create.severities.s4Serious') }}</option>
                  <option :value="3">{{ t('view.issueDetail.create.severities.s3General') }}</option>
                  <option :value="2">{{ t('view.issueDetail.create.severities.s2Minor') }}</option>
                  <option :value="1">{{ t('view.issueDetail.create.severities.s1Suggestion') }}</option>
                </select>
              </div>
              <div class="form-group form-group--inline">
                <label class="form-label">{{ t('view.issueDetail.create.foundPhase') }}</label>
                <select v-model="foundPhase" class="form-select">
                  <option value="">{{ t('view.issueDetail.create.pleaseSelect') }}</option>
                  <option value="unit">{{ t('view.issueDetail.create.phases.unitTest') }}</option>
                  <option value="integration">{{ t('view.issueDetail.create.phases.integration') }}</option>
                  <option value="uat">{{ t('view.issueDetail.create.phases.uat') }}</option>
                  <option value="production">{{ t('view.issueDetail.create.phases.production') }}</option>
                  <option value="customer">{{ t('view.issueDetail.create.phases.customer') }}</option>
                </select>
              </div>
            </div>

            <div class="form-row">
              <div class="form-group form-group--inline">
                <label class="form-label">{{ t('view.issueDetail.create.foundVersion') }}</label>
                <select v-model="foundVersionId" class="form-select">
                  <option :value="null">{{ t('view.issueDetail.create.pleaseSelect') }}</option>
                  <option v-for="v in versions" :key="v.id" :value="v.id">{{ v.name }}</option>
                </select>
              </div>
              <div class="form-group form-group--inline">
                <label class="form-label">{{ t('view.issueDetail.create.fixVersion') }}</label>
                <select v-model="fixVersionId" class="form-select">
                  <option :value="null">{{ t('view.issueDetail.create.pleaseSelect') }}</option>
                  <option v-for="v in versions" :key="v.id" :value="v.id">{{ v.name }}</option>
                </select>
              </div>
            </div>

            <div class="form-group">
              <label class="form-label">{{ t('view.detail.reproSteps') }}</label>
              <textarea
                v-model="reproduceSteps"
                class="form-input form-input--textarea"
                rows="3"
                :placeholder="t('view.issueDetail.create.reproStepsPlaceholder')"
              ></textarea>
            </div>

            <div class="form-group">
              <label class="form-label">{{ t('view.detail.expectedResultSection') }}</label>
              <textarea
                v-model="reproduceExpected"
                class="form-input form-input--textarea"
                rows="2"
                :placeholder="t('view.issueDetail.create.expectedPlaceholder')"
              ></textarea>
            </div>

            <div class="form-group">
              <label class="form-label">{{ t('view.detail.actualResultSection') }}</label>
              <textarea
                v-model="reproduceActual"
                class="form-input form-input--textarea"
                rows="2"
                :placeholder="t('view.issueDetail.create.actualPlaceholder')"
              ></textarea>
            </div>

            <div class="form-row">
              <div class="form-group form-group--inline">
                <label class="form-label">{{ t('view.issueDetail.create.rootCause.category') }}</label>
                <select v-model="rootCauseCategory" class="form-select">
                  <option value="">{{ t('view.issueDetail.create.pleaseSelect') }}</option>
                  <option value="requirement">{{ t('view.issueDetail.create.rootCause.requirement') }}</option>
                  <option value="technical">{{ t('view.issueDetail.create.rootCause.technical') }}</option>
                  <option value="environment">{{ t('view.issueDetail.create.rootCause.environment') }}</option>
                  <option value="data">{{ t('view.issueDetail.create.rootCause.data') }}</option>
                  <option value="other">{{ t('view.issueDetail.create.rootCause.other') }}</option>
                </select>
              </div>
              <div class="form-group form-group--inline">
                <label class="form-label">{{ t('view.issueDetail.create.verifier') }}</label>
                <input
                  v-model="verifierId"
                  type="text"
                  class="form-input"
                  :placeholder="t('view.issueDetail.create.verifierPlaceholder')"
                />
              </div>
            </div>

            <div class="form-group">
              <label class="form-label">{{ t('view.detail.environment') }}</label>
              <input
                v-model="environment"
                type="text"
                class="form-input"
                :placeholder="t('view.issueDetail.create.environmentPlaceholder')"
              />
            </div>
          </div>

          <!-- 高级选项 -->
          <details class="form-advanced">
            <summary class="form-advanced__toggle">{{ t('view.issueDetail.create.advancedOptions') }}</summary>
            <div class="form-advanced__body">
              <div class="form-group form-group--inline">
                <label class="form-label">{{ t('view.issueDetail.create.parentIdLabel') }}</label>
                <input
                  v-model.number="parentIdInput"
                  type="number"
                  class="form-input form-input--sm"
                  :placeholder="t('view.issueDetail.create.parentIdPlaceholder')"
                  min="1"
                />
              </div>
              <div class="form-check">
                <input id="chk-draft" v-model="isDraft" type="checkbox" />
                <label for="chk-draft">{{ t('view.issueDetail.create.draftCheckbox') }}</label>
              </div>
            </div>
          </details>

          <!-- 操作栏 -->
          <div class="modal__actions">
            <AppButton v-if="!props.presetType" variant="ghost" :disabled="submitting" @click="backToType">
              {{ t('view.issueDetail.create.backToType') }}
            </AppButton>
            <div class="spacer"></div>
            <AppButton variant="secondary" :disabled="submitting" @click="cancel">{{ t('common.cancel') }}</AppButton>
            <AppButton :loading="submitting" :disabled="!canSubmit || submitting" @click="submit">
              {{ submitting ? t('view.issueDetail.create.creating') : t('common.create') }}
            </AppButton>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
/* ===== Overlay ===== */
.modal-overlay {
  position: fixed;
  inset: 0;
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(0, 0, 0, 0.4);
  backdrop-filter: blur(2px);
}

.modal {
  width: 560px;
  max-height: 90vh;
  background: var(--surface-1);
  border: 1px solid var(--border-default);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-popover);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

/* ===== Header ===== */
.modal__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 20px;
  border-bottom: 1px solid var(--border-subtle);
  flex-shrink: 0;
}

.modal__title {
  font-size: 16px;
  font-weight: 600;
  color: var(--text-primary);
  margin: 0;
}

.modal__close {
  width: 28px;
  height: 28px;
  display: flex;
  align-items: center;
  justify-content: center;
  border: none;
  background: none;
  color: var(--text-tertiary);
  cursor: pointer;
  border-radius: var(--radius-sm);
  font-size: 14px;
  font-family: inherit;
}

.modal__close:hover {
  background: var(--surface-3);
  color: var(--text-primary);
}

/* ===== Body ===== */
.modal__body {
  padding: 20px;
  overflow-y: auto;
  flex: 1;
}

.modal__hint {
  font-size: 13px;
  color: var(--text-tertiary);
  margin: 0 0 16px;
}

/* ===== Type Grid ===== */
.type-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 12px;
}

.type-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 20px 12px;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-md);
  background: var(--surface-1);
  cursor: pointer;
  transition: border-color 0.15s, box-shadow 0.15s;
  text-align: center;
  font-family: inherit;
}

.type-card:hover {
  border-color: var(--brand-500);
  box-shadow: 0 0 0 2px var(--brand-50);
}

.type-card__icon {
  font-size: 28px;
}

.type-card__label {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-primary);
}

.type-card__desc {
  font-size: 11px;
  color: var(--text-tertiary);
  line-height: 1.4;
}

/* ===== Form ===== */
.form-group {
  margin-bottom: 16px;
}

.form-group--inline {
  flex: 1;
  min-width: 0;
}

.form-row {
  display: flex;
  gap: 12px;
}

.form-label {
  display: block;
  font-size: 12px;
  font-weight: 500;
  color: var(--text-secondary);
  margin-bottom: 4px;
}

.required {
  color: var(--danger-500);
}

.form-input,
.form-textarea,
.form-select {
  width: 100%;
  padding: 8px 10px;
  font-size: 13px;
  font-family: inherit;
  color: var(--text-primary);
  background: var(--surface-2);
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  outline: none;
  transition: border-color 0.15s;
}

.form-input:focus,
.form-textarea:focus,
.form-select:focus {
  border-color: var(--brand-500);
  box-shadow: 0 0 0 2px var(--brand-50);
}

.form-textarea {
  resize: vertical;
  min-height: 80px;
}

.form-input--sm {
  max-width: 120px;
}

.form-select {
  cursor: pointer;
}

.form-hint {
  font-size: 11px;
  color: var(--text-tertiary);
  margin-top: 2px;
}

.form-error {
  padding: 8px 12px;
  border-radius: var(--radius-sm);
  background: var(--danger-50);
  color: var(--danger-600);
  font-size: 12px;
  margin-bottom: 16px;
}

.form-check {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--text-secondary);
  margin-top: 12px;
}

.form-check input[type="checkbox"] {
  width: 16px;
  height: 16px;
  accent-color: var(--brand-500);
}

/* ===== Defect Fields ===== */
.defect-fields {
  margin-top: 8px;
  padding: 14px;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  background: var(--surface-2);
}

.defect-fields__title {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-secondary);
  margin-bottom: 12px;
}

/* ===== Advanced ===== */
.form-advanced {
  margin-top: 8px;
}

.form-advanced__toggle {
  font-size: 12px;
  color: var(--text-tertiary);
  cursor: pointer;
  padding: 4px 0;
}

.form-advanced__toggle:hover {
  color: var(--brand-500);
}

.form-advanced__body {
  padding: 12px 0 0;
}

/* ===== Actions ===== */
.modal__actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 20px;
  padding-top: 16px;
  border-top: 1px solid var(--border-subtle);
}

.spacer {
  flex: 1;
}

/* ===== AI Suggestions ===== */
.ai-suggestions {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 16px;
  padding: 10px 12px;
  background: var(--surface-2);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  font-size: 12px;
}

.ai-suggestions__loading {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--text-tertiary);
}

.ai-spinner {
  display: inline-block;
  width: 12px;
  height: 12px;
  border: 2px solid var(--border-subtle);
  border-top-color: var(--brand-500);
  border-radius: 50%;
  animation: ai-spin 0.6s linear infinite;
}

@keyframes ai-spin {
  to { transform: rotate(360deg); }
}

.ai-suggestions__classify,
.ai-suggestions__dups {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.ai-tag {
  font-size: 10px;
  font-weight: 600;
  padding: 2px 6px;
  border-radius: 3px;
  background: var(--brand-50);
  color: var(--brand-600);
}

.ai-tag--warn {
  background: var(--warning-50);
  color: var(--warning-600);
}

.ai-label {
  color: var(--text-tertiary);
  font-size: 11px;
}

.ai-pill {
  padding: 2px 8px;
  font-size: 11px;
  border: 1px solid var(--border-subtle);
  border-radius: 10px;
  background: var(--surface-1);
  color: var(--text-secondary);
  cursor: pointer;
  font-family: inherit;
  transition: all 0.15s;
}

.ai-pill:hover {
  border-color: var(--brand-500);
  color: var(--brand-500);
}

.ai-pill--active {
  border-color: var(--brand-500);
  background: var(--brand-50);
  color: var(--brand-600);
}

.ai-confidence {
  color: var(--text-tertiary);
  font-size: 10px;
}

.ai-dup-item {
  color: var(--text-secondary);
  font-size: 11px;
}

/* ===== Template Picker ===== */
.template-picker {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.template-picker__item {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 10px;
  border: 1px solid var(--border-default);
  border-radius: 14px;
  font-size: 12px;
  color: var(--text-secondary);
  background: var(--bg-primary);
  cursor: pointer;
  transition: all 0.15s;
}
.template-picker__item:hover {
  border-color: var(--brand-400);
  color: var(--brand-600);
}
.template-picker__item--active {
  background: var(--brand-50);
  border-color: var(--brand-500);
  color: var(--brand-700);
}
.template-picker__name {
  max-width: 120px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.template-picker__badge {
  font-size: 9px;
  padding: 1px 5px;
  background: var(--brand-100);
  color: var(--brand-700);
  border-radius: 8px;
}
.template-picker__clear {
  padding: 4px 8px;
  font-size: 11px;
  color: var(--text-tertiary);
  background: transparent;
  border: none;
  cursor: pointer;
}
.template-picker__clear:hover {
  color: var(--danger-500);
}
.label-picker {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.label-picker__item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  font-size: 12px;
  color: var(--text-secondary);
  border: 1px solid var(--border-subtle);
  border-radius: 999px;
  cursor: pointer;
  transition: all 0.15s;
}
.label-picker__item:hover {
  border-color: var(--brand-400);
}
.label-picker__item--active {
  color: var(--brand-600);
  border-color: var(--brand-400);
  background: var(--brand-50);
}
.label-picker__input {
  display: none;
}
.label-picker__dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
}
</style>
