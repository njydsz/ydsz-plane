<script setup lang="ts">
/**
 * AutomationView — 项目级自动化规则配置视图。
 *
 * 能力：
 *  - 规则列表展示（状态徽章 / 触发器类型 / 动作数 / 失败次数）
 *  - 创建 / 编辑表单（触发器 + 条件列表 + 动作列表）
 *  - 模板快速创建入口
 *  - Dry-Run 干跑测试
 *  - 规则执行历史查看
 *  - 启用 / 禁用 toggle
 */
import { onMounted, reactive, ref } from "vue";

import {
  automationApi,
  type AutomationRule,
  type AutomationTemplate,
  type DryRunResult,
  type RuleDSL,
  type RuleDSLAction,
  type RuleExecution,
  type TriggerType,
} from "@/api/services/automation";
import { ApiError } from "@/api/client";
import { toast } from "@/lib/toast";
import { AppButton, AppLoadingState, AppErrorState, DynamicIcon } from "@/components";
import { useWorkspaceContext } from "@/composables/useWorkspaceContext";
import { useConfirm } from "@/composables/useConfirm";
import { useTranslation } from "@/composables/useTranslation";

const confirm = useConfirm();
const { t } = useTranslation();

/* ------------------------------------------------------------------ */
/* Constants                                                          */
/* ------------------------------------------------------------------ */

const TRIGGER_OPTIONS: { value: TriggerType; labelKey: string }[] = [
  { value: "issue.created", labelKey: "automation.trigger.issueCreated" },
  { value: "issue.updated", labelKey: "automation.trigger.issueUpdated" },
  { value: "issue.status_changed", labelKey: "automation.trigger.issueStatusChanged" },
  { value: "issue.assigned", labelKey: "automation.trigger.issueAssigned" },
  { value: "issue.commented", labelKey: "automation.trigger.issueCommented" },
  { value: "sprint.started", labelKey: "automation.trigger.sprintStarted" },
  { value: "sprint.completed", labelKey: "automation.trigger.sprintCompleted" },
  { value: "version.released", labelKey: "automation.trigger.versionReleased" },
  { value: "cron", labelKey: "automation.trigger.cron" },
];

const OPERATOR_OPTIONS = [
  { value: "eq", labelKey: "automation.operator.eq" },
  { value: "neq", labelKey: "automation.operator.neq" },
  { value: "gt", labelKey: "automation.operator.gt" },
  { value: "lt", labelKey: "automation.operator.lt" },
  { value: "contains", labelKey: "automation.operator.contains" },
];

const ACTION_OPTIONS = [
  { value: "transition_status", labelKey: "automation.action.transitionStatus" },
  { value: "assign", labelKey: "automation.action.assign" },
  { value: "update_field", labelKey: "automation.action.updateField" },
  { value: "send_notification", labelKey: "automation.action.sendNotification" },
  { value: "create_issue", labelKey: "automation.action.createIssue" },
  { value: "copy_field", labelKey: "automation.action.copyField" },
];

const STATUS_BADGE: Record<string, { key: string; cls: string }> = {
  draft: { key: "automation.rule.statusDraft", cls: "au-badge--draft" },
  active: { key: "automation.rule.statusActive", cls: "au-badge--active" },
  disabled: { key: "automation.rule.statusDisabled", cls: "au-badge--disabled" },
  error: { key: "automation.rule.statusError", cls: "au-badge--error" },
};

/* ------------------------------------------------------------------ */
/* Execution status map                                                */
/* ------------------------------------------------------------------ */
const EXECUTION_STATUS: Record<string, { key: string; cls: string }> = {
  success: { key: "automation.execution.success", cls: "au-badge--active" },
  failed: { key: "automation.execution.failed", cls: "au-badge--error" },
  skipped: { key: "automation.execution.skipped", cls: "au-badge--draft" },
};

/* ------------------------------------------------------------------ */
/* Workspace context                                                   */
/* ------------------------------------------------------------------ */

const { wsId, projectId, ready, error: ctxError } = useWorkspaceContext();

/* ------------------------------------------------------------------ */
/* List state                                                          */
/* ------------------------------------------------------------------ */

const loading = ref(false);
const loadError = ref("");
const rules = ref<AutomationRule[]>([]);
const templates = ref<AutomationTemplate[]>([]);

/* ------------------------------------------------------------------ */
/* Form state                                                          */
/* ------------------------------------------------------------------ */

const showForm = ref(false);
const editingRule = ref<AutomationRule | null>(null);
const formSaving = ref(false);
const formError = ref("");

interface FormData {
  name: string;
  description: string;
  triggerType: TriggerType;
  conditions: Array<{ field: string; operator: string; value: string }>;
  actions: Array<{ type: string; params: Record<string, string> }>;
}

const form = reactive<FormData>({
  name: "",
  description: "",
  triggerType: "issue.created",
  conditions: [],
  actions: [],
});

/* ------------------------------------------------------------------ */
/* Template dropdown                                                   */
/* ------------------------------------------------------------------ */

const showTemplateMenu = ref(false);
const templateLoading = ref(false);

/* ------------------------------------------------------------------ */
/* Execution history drawer                                            */
/* ------------------------------------------------------------------ */

const showHistory = ref(false);
const executions = ref<RuleExecution[]>([]);
const historyLoading = ref(false);
const historyRuleName = ref("");

/* ------------------------------------------------------------------ */
/* Dry-Run panel                                                       */
/* ------------------------------------------------------------------ */

const showDryRun = ref(false);
const dryRunLoading = ref(false);
const dryRunResult = ref<DryRunResult | null>(null);

/* ------------------------------------------------------------------ */
/* List actions                                                        */
/* ------------------------------------------------------------------ */

async function loadRules() {
  if (!ready.value) return;
  loading.value = true;
  loadError.value = "";
  try {
    const res = await automationApi.list(wsId.value, projectId.value, { limit: 100 });
    rules.value = res.items;
  } catch (e: any) {
    loadError.value = e instanceof ApiError ? e.message : t("automation.loadFailed");
  } finally {
    loading.value = false;
  }
}

async function loadTemplates() {
  if (!ready.value) return;
  try {
    templates.value = await automationApi.listTemplates(wsId.value, projectId.value);
  } catch {
    templates.value = [];
  }
}

async function loadAll() {
  await Promise.all([loadRules(), loadTemplates()]);
}

async function removeRule(rule: AutomationRule) {
  if (!await confirm({ title: t("automation.deleteRuleTitle"), message: t("automation.deleteRuleConfirm", { name: rule.name }), confirmText: t("common.delete"), variant: "danger" })) return;
  try {
    await automationApi.delete(wsId.value, projectId.value, rule.id);
    rules.value = rules.value.filter((r) => r.id !== rule.id);
    toast.success(t("automation.deleteSuccess"));
  } catch (e: any) {
    toast.error(t("automation.deleteFailedWith", { message: e instanceof ApiError ? e.message : e }));
  }
}

async function toggleRule(rule: AutomationRule) {
  const enable = rule.status === "disabled" || rule.status === "draft";
  try {
    const updated = await automationApi.toggle(wsId.value, projectId.value, rule.id, enable, rule.version);
    rules.value = rules.value.map((r) => (r.id === rule.id ? updated : r));
    toast.success(enable ? t("automation.toggleEnableSuccess") : t("automation.toggleDisableSuccess"));
  } catch (e: any) {
    toast.error(t("automation.toggleFailedWith", { message: e instanceof ApiError ? e.message : e }));
  }
}

/* ------------------------------------------------------------------ */
/* Form helpers                                                        */
/* ------------------------------------------------------------------ */

function triggerLabel(type: string): string {
  const opt = TRIGGER_OPTIONS.find((o) => o.value === type);
  return opt ? t(opt.labelKey) : type;
}

function statusBadge(rule: AutomationRule): { text: string; cls: string } {
  const badge = STATUS_BADGE[rule.status];
  return badge ? { text: t(badge.key), cls: badge.cls } : { text: rule.status, cls: "" };
}

function formatTime(s?: string | null): string {
  return s ? s.replace("T", " ").slice(0, 19) : "-";
}

function buildDSL(): RuleDSL {
  const actions: RuleDSLAction[] = form.actions.map((a) => ({
    type: a.type,
    params: a.params,
  }));
  const conditions = form.conditions
    .filter((c) => c.field.trim())
    .map((c) => ({ field: c.field.trim(), operator: c.operator, value: c.value }));
  return {
    trigger: { type: form.triggerType },
    conditions: conditions.length > 0 ? conditions : undefined,
    actions,
  };
}

function openCreate() {
  editingRule.value = null;
  form.name = "";
  form.description = "";
  form.triggerType = "issue.created";
  form.conditions = [];
  form.actions = [];
  formError.value = "";
  showTemplateMenu.value = false;
  showForm.value = true;
}

function openEdit(rule: AutomationRule) {
  editingRule.value = rule;
  form.name = rule.name;
  form.description = rule.description ?? "";
  form.triggerType = rule.dsl.trigger.type;
  form.conditions = (rule.dsl.conditions ?? []).map((c) => ({
    field: c.field,
    operator: c.operator,
    value: String(c.value ?? ""),
  }));
  form.actions = rule.dsl.actions.map((a) => ({
    type: a.type,
    params: { ...(a.params ?? {}) },
  }));
  formError.value = "";
  showForm.value = true;
}

function closeForm() {
  showForm.value = false;
  editingRule.value = null;
}

function addCondition() {
  form.conditions.push({ field: "", operator: "eq", value: "" });
}

function removeCondition(idx: number) {
  form.conditions.splice(idx, 1);
}

function addAction() {
  form.actions.push({ type: "transition_status", params: { target_state: "" } });
}

function removeAction(idx: number) {
  form.actions.splice(idx, 1);
}

function onActionTypeChange(idx: number) {
  const type = form.actions[idx].type;
  const defaults: Record<string, Record<string, string>> = {
    transition_status: { target_state: "" },
    assign: { assignee: "" },
    update_field: { field: "", value: "" },
    send_notification: { recipient: "", channel: "", message: "" },
    create_issue: { project_id: "", type: "" },
    copy_field: { source: "", target: "" },
  };
  form.actions[idx].params = defaults[type] ?? {};
}

/* ------------------------------------------------------------------ */
/* Dry-Run                                                             */
/* ------------------------------------------------------------------ */

async function runDryRun() {
  dryRunLoading.value = true;
  dryRunResult.value = null;
  showDryRun.value = true;
  try {
    const dsl = buildDSL();
    dryRunResult.value = await automationApi.dryRun(wsId.value, projectId.value, dsl);
    if (dryRunResult.value.valid) {
      toast.success(t("automation.dryRunPassed"));
    }
  } catch (e: any) {
    toast.error(t("automation.dryRunFailedWith", { message: e instanceof ApiError ? e.message : e }));
  } finally {
    dryRunLoading.value = false;
  }
}

/* ------------------------------------------------------------------ */
/* Save                                                                */
/* ------------------------------------------------------------------ */

async function saveForm(activate: boolean) {
  formError.value = "";
  if (!form.name.trim()) {
    formError.value = t("automation.nameRequired");
    return;
  }
  if (form.actions.length === 0) {
    formError.value = t("automation.actionRequired");
    return;
  }

  formSaving.value = true;
  try {
    const dsl = buildDSL();
    if (editingRule.value) {
      await automationApi.update(wsId.value, projectId.value, editingRule.value.id, {
        name: form.name.trim(),
        description: form.description.trim() || undefined,
        dsl,
        status: activate ? "active" : undefined,
        version: editingRule.value.version,
      });
      toast.success(activate ? t("automation.updateActivateSuccess") : t("automation.updateSuccess"));
    } else {
      await automationApi.create(wsId.value, projectId.value, {
        name: form.name.trim(),
        description: form.description.trim() || undefined,
        dsl,
        status: activate ? "active" : "draft",
      });
      toast.success(activate ? t("automation.createActivateSuccess") : t("automation.draftSaved"));
    }
    closeForm();
    await loadRules();
  } catch (e: any) {
    formError.value = e instanceof ApiError ? e.message : t("automation.saveFailed");
  } finally {
    formSaving.value = false;
  }
}

/* ------------------------------------------------------------------ */
/* Templates                                                           */
/* ------------------------------------------------------------------ */

async function createFromTemplate(tpl: AutomationTemplate) {
  templateLoading.value = true;
  try {
    const rule = await automationApi.createFromTemplate(wsId.value, projectId.value, tpl.slug);
    toast.success(t("automation.templateCreateSuccess"));
    showTemplateMenu.value = false;
    await loadRules();
    openEdit(rule);
  } catch (e: any) {
    toast.error(t("automation.templateCreateFailedWith", { message: e instanceof ApiError ? e.message : e }));
  } finally {
    templateLoading.value = false;
  }
}

/* ------------------------------------------------------------------ */
/* Execution history                                                   */
/* ------------------------------------------------------------------ */

async function viewHistory(rule: AutomationRule) {
  historyRuleName.value = rule.name;
  showHistory.value = true;
  historyLoading.value = true;
  try {
    executions.value = await automationApi.listExecutions(wsId.value, projectId.value, 50);
  } catch (e: any) {
    toast.error(t("automation.historyLoadFailedWith", { message: e instanceof ApiError ? e.message : e }));
    executions.value = [];
  } finally {
    historyLoading.value = false;
  }
}

function closeHistory() {
  showHistory.value = false;
  executions.value = [];
}

function execStatus(s: string): { text: string; cls: string } {
  const status = EXECUTION_STATUS[s];
  return status ? { text: t(status.key), cls: status.cls } : { text: s, cls: "" };
}

/* ------------------------------------------------------------------ */
/* Lifecycle                                                           */
/* ------------------------------------------------------------------ */

onMounted(() => {
  // useWorkspaceContext already resolves via watchEffect;
  // we just need to react to `ready` becoming true.
});

// Re-load when workspace context becomes ready
import { watch } from "vue";
watch(ready, (v) => {
  if (v) loadAll();
});
</script>

<template>
  <AppLoadingState v-if="!ready && !ctxError" :text="t('automation.loadingContext')" />
  <AppErrorState v-else-if="ctxError || loadError" :message="ctxError || loadError" @retry="loadAll" />

  <div v-else class="au-view">
    <!-- ===== Header ===== -->
    <header class="au-header">
      <div>
        <h1>{{ t("automation.title") }}</h1>
        <p class="au-sub">{{ t("automation.subtitle") }}</p>
      </div>
      <div class="au-header__actions">
        <!-- Template dropdown -->
        <div class="au-dropdown-wrapper">
          <AppButton @click="openCreate">
            <DynamicIcon name="Plus" :size="14" /> {{ t("automation.create") }}
          </AppButton>
          <AppButton
            class="au-dropdown-toggle"
            :disabled="templateLoading"
            :title="t('automation.fromTemplateTitle')"
            @click="showTemplateMenu = !showTemplateMenu"
          >
            <span class="au-caret" :class="{ open: showTemplateMenu }"><DynamicIcon name="ChevronDown" :size="14" /></span>
          </AppButton>
          <div v-if="showTemplateMenu" class="au-dropdown-menu" @mouseleave="showTemplateMenu = false">
            <div v-if="templates.length === 0" class="au-dropdown-empty">{{ t("automation.noTemplates") }}</div>
            <button
              v-for="tpl in templates"
              :key="tpl.slug"
              class="au-dropdown-item"
              :disabled="templateLoading"
              @click="createFromTemplate(tpl)"
            >
              <span class="au-dropdown-item__icon">{{ tpl.icon ?? "📋" }}</span>
              <div class="au-dropdown-item__body">
                <strong>{{ tpl.name }}</strong>
                <span>{{ tpl.description }}</span>
              </div>
            </button>
          </div>
        </div>
      </div>
    </header>

    <!-- ===== Rule list ===== -->
    <AppLoadingState v-if="loading" :text="t('automation.loadingRules')" />

    <div v-else-if="rules.length" class="au-list">
      <div v-for="r in rules" :key="r.id" class="au-card">
        <div class="au-card__main">
          <div class="au-card__head">
            <strong class="au-card__name">{{ r.name }}</strong>
            <span class="wh-badge" :class="statusBadge(r).cls">
              {{ statusBadge(r).text }}
              <span v-if="r.failure_count > 0" class="au-badge-count">{{ r.failure_count }}</span>
            </span>
          </div>
          <p v-if="r.description" class="au-card__desc">{{ r.description }}</p>
          <div class="au-card__tags">
            <span class="ev-tag">{{ triggerLabel(r.dsl.trigger.type) }}</span>
            <span class="au-au-count">
              {{ t("automation.actionsCount", { count: r.dsl.actions.length }) }}
            </span>
            <span v-if="r.last_triggered_at" class="au-meta">
              {{ t("automation.lastTriggered") }} {{ formatTime(r.last_triggered_at) }}
            </span>
            <span v-if="r.failure_count > 0" class="au-meta au-meta--err">
              {{ t("automation.failureCount", { count: r.failure_count }) }}
            </span>
          </div>
        </div>
        <div class="au-card__actions">
          <AppButton size="sm" variant="secondary" @click="toggleRule(r)">
            {{ r.status === "disabled" || r.status === "draft" ? t("common.enable") : t("common.disable") }}
          </AppButton>
          <AppButton size="sm" variant="secondary" @click="viewHistory(r)">{{ t("automation.history") }}</AppButton>
          <AppButton size="sm" variant="secondary" @click="openEdit(r)">{{ t("automation.edit") }}</AppButton>
          <AppButton size="sm" variant="danger" @click="removeRule(r)">{{ t("common.delete") }}</AppButton>
        </div>
      </div>
    </div>

    <p v-else class="au-empty">{{ t("automation.emptyRules") }}</p>

    <!-- ===== Create / Edit form overlay ===== -->
    <div v-if="showForm" class="wh-overlay" @click.self="closeForm">
      <div class="wh-modal wh-modal--lg">
        <h2>{{ editingRule ? t("automation.edit") : t("automation.create") }}</h2>

        <label class="wh-field">
          <span class="wh-label">{{ t("automation.formName") }} <i>*</i></span>
          <input v-model="form.name" class="wh-input" maxlength="128" :placeholder="t('automation.formNamePlaceholder')" />
        </label>

        <label class="wh-field">
          <span class="wh-label">{{ t("automation.formDescription") }}</span>
          <textarea
            v-model="form.description"
            class="wh-input au-textarea"
            maxlength="500"
            :placeholder="t('automation.formDescriptionPlaceholder')"
          />
        </label>

        <label class="wh-field">
          <span class="wh-label">{{ t("automation.triggerTypeLabel") }} <i>*</i></span>
          <select v-model="form.triggerType" class="wh-input">
            <option v-for="o in TRIGGER_OPTIONS" :key="o.value" :value="o.value">
              {{ t(o.labelKey) }}
            </option>
          </select>
        </label>

        <!-- Version (edit mode, read-only) -->
        <label v-if="editingRule" class="wh-field">
          <span class="wh-label">{{ t("automation.version") }}</span>
          <input :value="editingRule.version" class="wh-input" disabled />
        </label>

        <!-- ===== Conditions ===== -->
        <fieldset class="wh-field au-fieldset">
          <legend class="wh-label">{{ t("automation.conditionsLegend") }}</legend>
          <div v-if="form.conditions.length" class="au-cond-list">
            <div v-for="(c, idx) in form.conditions" :key="idx" class="au-cond-row">
              <input v-model="c.field" class="wh-input au-cond-field" :placeholder="t('automation.fieldPlaceholder')" />
              <select v-model="c.operator" class="wh-input au-cond-op">
                <option v-for="o in OPERATOR_OPTIONS" :key="o.value" :value="o.value">{{ t(o.labelKey) }}</option>
              </select>
              <input v-model="c.value" class="wh-input au-cond-val" :placeholder="t('automation.valuePlaceholder')" />
              <AppButton size="sm" variant="danger" :title="t('automation.deleteCondition')" @click="removeCondition(idx)">×</AppButton>
            </div>
          </div>
          <AppButton size="sm" variant="secondary" class="au-add-btn" @click="addCondition"><DynamicIcon name="Plus" :size="14" /> {{ t("automation.addCondition") }}</AppButton>
        </fieldset>

        <!-- ===== Actions ===== -->
        <fieldset class="wh-field au-fieldset">
          <legend class="wh-label">{{ t("automation.actionsLegend") }} <i>*</i>（{{ t("automation.actionsCount", { count: form.actions.length }) }}）</legend>
          <div v-if="form.actions.length" class="au-act-list">
            <div v-for="(a, idx) in form.actions" :key="idx" class="au-act-row">
              <div class="au-act-row__head">
                <span class="au-act-row__num">{{ idx + 1 }}</span>
                <select v-model="a.type" class="wh-input au-act-type" @change="onActionTypeChange(idx)">
                  <option v-for="o in ACTION_OPTIONS" :key="o.value" :value="o.value">{{ t(o.labelKey) }}</option>
                </select>
                <AppButton size="sm" variant="danger" :title="t('automation.deleteAction')" @click="removeAction(idx)">×</AppButton>
              </div>
              <!-- transition_status params -->
              <template v-if="a.type === 'transition_status'">
                <input v-model="a.params.target_state" class="wh-input au-act-param" :placeholder="t('automation.param.targetState')" />
              </template>
              <!-- assign params -->
              <template v-else-if="a.type === 'assign'">
                <input v-model="a.params.assignee" class="wh-input au-act-param" :placeholder="t('automation.param.assignee')" />
              </template>
              <!-- update_field params -->
              <template v-else-if="a.type === 'update_field'">
                <input v-model="a.params.field" class="wh-input au-act-param" :placeholder="t('automation.param.fieldName')" />
                <input v-model="a.params.value" class="wh-input au-act-param" :placeholder="t('automation.param.newValue')" />
              </template>
              <!-- send_notification params -->
              <template v-else-if="a.type === 'send_notification'">
                <input v-model="a.params.recipient" class="wh-input au-act-param" :placeholder="t('automation.param.recipient')" />
                <input v-model="a.params.channel" class="wh-input au-act-param" :placeholder="t('automation.param.channel')" />
                <input v-model="a.params.message" class="wh-input au-act-param au-act-param--wide" :placeholder="t('automation.param.message')" />
              </template>
              <!-- create_issue params -->
              <template v-else-if="a.type === 'create_issue'">
                <input v-model="a.params.project_id" class="wh-input au-act-param" :placeholder="t('automation.param.targetProjectId')" />
                <input v-model="a.params.type" class="wh-input au-act-param" :placeholder="t('automation.param.issueType')" />
              </template>
              <!-- copy_field params -->
              <template v-else-if="a.type === 'copy_field'">
                <input v-model="a.params.source" class="wh-input au-act-param" :placeholder="t('automation.param.sourceField')" />
                <input v-model="a.params.target" class="wh-input au-act-param" :placeholder="t('automation.param.targetField')" />
              </template>
            </div>
          </div>
          <AppButton size="sm" variant="secondary" class="au-add-btn" @click="addAction"><DynamicIcon name="Plus" :size="14" /> {{ t("automation.addAction") }}</AppButton>
        </fieldset>

        <!-- Dry-Run result panel -->
        <div v-if="showDryRun || dryRunResult" class="au-dryrun">
          <div class="au-dryrun__head">
            <strong>{{ t("automation.dryRunTitle") }}</strong>
            <AppButton size="sm" variant="ghost" @click="showDryRun = false; dryRunResult = null">×</AppButton>
          </div>
          <div v-if="dryRunLoading" class="au-dryrun__loading">{{ t("automation.validating") }}</div>
          <div v-else-if="dryRunResult" class="au-dryrun__body">
            <div class="au-dryrun__status">
              <span
                class="wh-badge"
                :class="dryRunResult.valid ? 'active' : 'unhealthy'"
              >
                {{ dryRunResult.valid ? t("automation.validationPassed") : t("automation.validationFailed") }}
              </span>
              <span class="au-meta">{{ t("automation.actionCount", { count: dryRunResult.actions_count }) }}</span>
              <span class="au-meta">{{ t("automation.triggerTypeLabel") }}：{{ triggerLabel(dryRunResult.trigger_type) }}</span>
            </div>
            <ul v-if="dryRunResult.errors.length" class="au-dryrun__errors">
              <li v-for="(err, i) in dryRunResult.errors" :key="i">{{ err }}</li>
            </ul>
            <ul v-if="dryRunResult.warnings.length" class="au-dryrun__warnings">
              <li v-for="(w, i) in dryRunResult.warnings" :key="i">{{ w }}</li>
            </ul>
          </div>
        </div>

        <p v-if="formError" class="wh-err">{{ formError }}</p>

        <div class="wh-modal-actions">
          <AppButton :loading="formSaving" :disabled="formSaving" @click="saveForm(true)">
            {{ formSaving ? t("automation.saving") : editingRule ? t("automation.updateActivateSuccess") : t("automation.createActivateSuccess") }}
          </AppButton>
          <AppButton variant="secondary" :disabled="formSaving" @click="saveForm(false)">
            {{ editingRule ? t("automation.save") : t("automation.saveDraft") }}
          </AppButton>
          <AppButton variant="secondary" :loading="dryRunLoading" :disabled="dryRunLoading" @click="runDryRun">
            {{ dryRunLoading ? t("automation.validatingBtn") : t("automation.dryRun") }}
          </AppButton>
          <AppButton variant="ghost" @click="closeForm">{{ t("common.cancel") }}</AppButton>
        </div>
      </div>
    </div>

    <!-- ===== Execution history drawer ===== -->
    <div v-if="showHistory" class="wh-overlay" @click.self="closeHistory">
      <div class="wh-modal wh-modal--lg">
        <h2>{{ t("automation.historyTitle", { name: historyRuleName }) }}</h2>
        <AppLoadingState v-if="historyLoading" :text="t('automation.loadingHistory')" />
        <table v-else-if="executions.length" class="wh-log-table">
          <thead>
            <tr>
              <th>{{ t("automation.colTime") }}</th>
              <th>{{ t("automation.colTriggerEvent") }}</th>
              <th>{{ t("automation.colStatus") }}</th>
              <th>{{ t("automation.colActions") }}</th>
              <th>{{ t("automation.colDuration") }}</th>
              <th>{{ t("automation.colError") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="e in executions"
              :key="e.id"
              :class="{ 'au-log-row--failed': e.status === 'failed' }"
            >
              <td class="meta">{{ formatTime(e.created_at) }}</td>
              <td><span class="ev-tag">{{ triggerLabel(e.trigger_event) || e.trigger_event }}</span></td>
              <td>
                <span class="wh-badge" :class="execStatus(e.status).cls">
                  {{ execStatus(e.status).text }}
                </span>
              </td>
              <td class="meta au-log-actions">
                <span v-for="(a, i) in e.actions_executed" :key="i" class="au-log-action">{{ a }}</span>
              </td>
              <td class="meta">{{ e.duration_ms ? `${e.duration_ms}ms` : "-" }}</td>
              <td class="wh-log-err">{{ e.error_message ?? "-" }}</td>
            </tr>
          </tbody>
        </table>
        <p v-else class="au-empty">{{ t("automation.noExecutions") }}</p>
        <AppButton variant="secondary" style="margin-top:12px" @click="closeHistory">{{ t("common.close") }}</AppButton>
      </div>
    </div>
  </div>


</template>

<style scoped>
.au-view { max-width: 880px; }

/* Header */
.au-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  margin-bottom: 24px;
}

.au-header h1 { margin: 0; font-size: 20px; }
.au-sub { color: var(--text-tertiary); font-size: 13px; margin: 4px 0 0; }

.au-header__actions {
  display: flex;
  position: relative;
}

.au-dropdown-wrapper {
  display: flex;
  position: relative;
}

.au-dropdown-toggle {
  border-top-left-radius: 0 !important;
  border-bottom-left-radius: 0 !important;
  padding: 8px 8px !important;
  display: flex;
  align-items: center;
}

.au-caret {
  display: inline-block;
  transition: transform 0.15s;
  font-size: 10px;
}
.au-caret.open { transform: rotate(180deg); }

.au-dropdown-menu {
  position: absolute;
  top: 100%;
  right: 0;
  z-index: 400;
  min-width: 280px;
  max-height: 320px;
  overflow-y: auto;
  background: var(--surface-1);
  border: 1px solid var(--border-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-popover);
  margin-top: 4px;
}

.au-dropdown-empty {
  padding: 12px;
  font-size: 13px;
  color: var(--text-tertiary);
  text-align: center;
}

.au-dropdown-item {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px;
  width: 100%;
  background: none;
  border: none;
  border-bottom: 1px solid var(--border-subtle);
  cursor: pointer;
  text-align: left;
  font-family: inherit;
  color: var(--text-primary);
}
.au-dropdown-item:last-child { border-bottom: none; }
.au-dropdown-item:hover { background: var(--surface-2); }
.au-dropdown-item:disabled { opacity: 0.5; cursor: not-allowed; }

.au-dropdown-item__icon { font-size: 18px; flex-shrink: 0; }
.au-dropdown-item__body { display: flex; flex-direction: column; gap: 2px; }
.au-dropdown-item__body strong { font-size: 13px; font-weight: 500; }
.au-dropdown-item__body span { font-size: 11px; color: var(--text-tertiary); }

/* List */
.au-list { display: flex; flex-direction: column; gap: 12px; }

.au-card {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  padding: 16px;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-md);
  background: var(--surface-1);
}

.au-card__main { flex: 1; min-width: 0; }
.au-card__head { display: flex; align-items: center; gap: 8px; margin-bottom: 4px; }
.au-card__name { font-size: 14px; }

.au-card__desc {
  font-size: 12px;
  color: var(--text-tertiary);
  margin: 0 0 8px;
}

.au-card__tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 11px;
}

.au-au-count {
  font-size: 11px;
  color: var(--text-tertiary);
  padding: 1px 6px;
  border-radius: 3px;
  background: var(--surface-3);
}

.au-meta { color: var(--text-tertiary); }
.au-meta--err { color: var(--danger-500); font-weight: 500; }

.au-card__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-left: 16px;
  flex-shrink: 0;
}

/* Badge count */
.au-badge-count {
  margin-left: 4px;
  font-size: 10px;
  background: rgba(255, 255, 255, 0.25);
  padding: 0 4px;
  border-radius: 6px;
}

.au-empty { color: var(--text-tertiary); font-size: 13px; padding: 32px 0; }

/* Textarea */
.au-textarea {
  min-height: 60px;
  resize: vertical;
  font-family: inherit;
}

/* Fieldset */
.au-fieldset {
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  padding: 12px 14px;
  margin-bottom: 14px;
}

/* Conditions / Actions */
.au-cond-list, .au-act-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 8px;
}

.au-cond-row {
  display: flex;
  gap: 6px;
  align-items: center;
}

.au-cond-field { flex: 2; }
.au-cond-op { flex: 1; min-width: 100px; }
.au-cond-val { flex: 2; }

.au-act-row {
  padding: 10px;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--surface-2);
}

.au-act-row__head {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 6px;
}

.au-act-row__num {
  font-size: 11px;
  font-weight: 600;
  color: var(--text-tertiary);
  width: 18px;
  text-align: center;
  flex-shrink: 0;
}

.au-act-type { flex: 1; }

.au-act-param {
  margin-top: 4px;
}

.au-act-param--wide { width: 100%; }

.au-add-btn {
  align-self: flex-start;
}

/* Dry run panel */
.au-dryrun {
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  margin-bottom: 12px;
  overflow: hidden;
}

.au-dryrun__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 12px;
  background: var(--surface-2);
  font-size: 13px;
}

.au-dryrun__loading {
  padding: 12px;
  font-size: 12px;
  color: var(--text-tertiary);
  text-align: center;
}

.au-dryrun__body { padding: 10px 12px; }

.au-dryrun__status {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 8px;
  flex-wrap: wrap;
}

.au-dryrun__errors {
  list-style: none;
  padding: 0;
  margin: 0 0 6px;
  font-size: 12px;
  color: var(--danger-500);
}

.au-dryrun__errors li::before { content: "✕ "; }

.au-dryrun__warnings {
  list-style: none;
  padding: 0;
  margin: 0;
  font-size: 12px;
  color: var(--warning-500);
}

.au-dryrun__warnings li::before { content: "⚠ "; }

/* Log table */
.au-log-row--failed { background: rgba(220, 47, 47, 0.04); }

.au-log-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 2px;
}

.au-log-action {
  font-size: 11px;
  padding: 1px 5px;
  border-radius: 3px;
  background: var(--surface-3);
  color: var(--text-secondary);
}

.wh-badge {
  display: inline-block;
  padding: 1px 8px;
  border-radius: 99px;
  font-size: 11px;
  font-weight: 500;
}

.wh-badge.active { background: var(--success-50); color: var(--success-500); }
.wh-badge.paused { background: var(--surface-3); color: var(--text-tertiary); }
.wh-badge.unhealthy { background: var(--danger-50); color: var(--danger-500); }
.wh-badge.draft { background: var(--surface-3); color: var(--text-tertiary); }
.wh-badge.disabled { background: var(--warning-50); color: var(--warning-500); }
.wh-badge.error { background: var(--danger-50); color: var(--danger-500); }

/* au-prefixed badge variants (used by AutomationView status maps) */
.au-badge--active { background: var(--success-50); color: var(--success-500); }
.au-badge--draft { background: var(--surface-3); color: var(--text-tertiary); }
.au-badge--disabled { background: var(--warning-50); color: var(--warning-500); }
.au-badge--error { background: var(--danger-50); color: var(--danger-500); }

/* The wh-badge base class must also be applied when using au-badge--* variants
   since they share the same visual base. We rely on the template composing both classes. */

.ev-tag {
  padding: 1px 6px;
  border-radius: 3px;
  font-size: 11px;
  background: var(--surface-3);
  color: var(--text-secondary);
}

.wh-overlay {
  position: fixed;
  inset: 0;
  z-index: 300;
  background: rgba(0,0,0,0.3);
  display: flex;
  align-items: center;
  justify-content: center;
}

.wh-modal {
  background: var(--surface-1);
  border-radius: var(--radius-md);
  padding: 24px;
  width: 560px;
  max-height: 90vh;
  overflow-y: auto;
  box-shadow: var(--shadow-popover);
}

.wh-modal--lg { width: 720px; }
.wh-modal h2 { margin: 0 0 16px; font-size: 16px; }

.wh-field { display: block; margin-bottom: 14px; }
.wh-label { font-size: 13px; color: var(--text-secondary); display: block; margin-bottom: 4px; }
.wh-label i { color: var(--danger-500); font-style: normal; }
.wh-input {
  width: 100%;
  padding: 8px 10px;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  font-size: 13px;
  color: var(--text-primary);
  background: var(--surface-1);
  font-family: inherit;
  outline: none;
  box-sizing: border-box;
}

.wh-input:focus { border-color: var(--brand-500); box-shadow: 0 0 0 2px var(--brand-50); }

.wh-err { color: var(--danger-500); font-size: 12px; margin: 8px 0 0; }

.wh-modal-actions { display: flex; gap: 8px; margin-top: 16px; flex-wrap: wrap; }

.wh-log-table { width: 100%; border-collapse: collapse; font-size: 12px; }
.wh-log-table th { text-align: left; padding: 6px 8px; color: var(--text-tertiary); font-weight: 500; border-bottom: 1px solid var(--border-subtle); }
.wh-log-table td { padding: 6px 8px; border-bottom: 1px solid var(--border-subtle); color: var(--text-primary); }
.wh-log-err { max-width: 200px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--danger-500); }

.mono { font-family: var(--font-mono); }
.meta { color: var(--text-tertiary); font-size: 12px; }
</style>
