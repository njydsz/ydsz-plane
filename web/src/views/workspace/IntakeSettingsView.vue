<script setup lang="ts">
/**
 * 收件箱设置 — 提报渠道管理与工单审核（对标 Jira Service Management / TAPD 提报）。
 * 能力：渠道 CRUD + 公开链接复制 + 工单列表 + 接受/拒绝/归档 + 转正为正式工作项。
 */
import { computed, onMounted, ref } from "vue";
import { useRoute } from "vue-router";

import {
  intakeApi,
  type IntakeChannel,
  type IntakeIssue,
} from "@/api/services/intake";
import { AppEmptyState, AppErrorState, AppSkeleton } from "@/components";
import { toast } from "@/lib/toast";
import { useConfirm } from "@/composables/useConfirm";
import { useTranslation } from "@/composables/useTranslation";

const confirm = useConfirm();
const { t } = useTranslation();
const route = useRoute();
const workspaceId = computed(() => Number(route.params.workspaceId ?? 0));

const loading = ref(true);
const error = ref("");

// ---- 渠道 ----
const channels = ref<IntakeChannel[]>([]);
const showChannelForm = ref(false);
const saving = ref(false);
const channelForm = ref({ name: "", description: "", slug: "", project_id: undefined as number | undefined });

// ---- 工单 ----
const issues = ref<IntakeIssue[]>([]);
const statusFilter = ref("");
const detail = ref<IntakeIssue | null>(null);
const showDetail = ref(false);
const promoteForm = ref({ type_code: "requirement", severity: 3, found_phase: "内测" });
const showPromote = ref(false);

async function load() {
  if (!workspaceId.value) { loading.value = false; return; }
  loading.value = true;
  error.value = "";
  try {
    const [ch, iss] = await Promise.all([
      intakeApi.listChannels(workspaceId.value),
      intakeApi.listIssues(workspaceId.value, { limit: 200 }),
    ]);
    channels.value = ch.results ?? [];
    issues.value = iss.results ?? [];
  } catch (err: unknown) {
    error.value = err instanceof Error ? err.message : t("view.intakeSettings.loadFailed");
  } finally {
    loading.value = false;
  }
}

async function loadIssues() {
  try {
    const r = await intakeApi.listIssues(workspaceId.value, {
      status: statusFilter.value || undefined,
      limit: 200,
    });
    issues.value = r.results ?? [];
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("view.intakeSettings.loadIssuesFailed"));
  }
}

async function createChannel() {
  if (!channelForm.value.name.trim()) { toast.warning(t("view.intakeSettings.channelNameRequired")); return; }
  saving.value = true;
  try {
    await intakeApi.createChannel(workspaceId.value, channelForm.value);
    channelForm.value = { name: "", description: "", slug: "", project_id: undefined };
    showChannelForm.value = false;
    toast.success(t("view.intakeSettings.channelCreated"));
    await load();
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("view.intakeSettings.createFailed"));
  } finally {
    saving.value = false;
  }
}

async function toggleChannel(ch: IntakeChannel) {
  try {
    await intakeApi.updateChannel(workspaceId.value, ch.id, { is_active: !ch.is_active });
    await load();
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("view.intakeSettings.actionFailed"));
  }
}

async function removeChannel(ch: IntakeChannel) {
  if (!await confirm({
    title: t("view.intakeSettings.deleteChannelTitle"),
    message: t("view.intakeSettings.deleteChannelMessage", { name: ch.name }),
    confirmText: t("common.delete"),
    variant: "danger",
  })) return;
  try {
    await intakeApi.removeChannel(workspaceId.value, ch.id);
    toast.success(t("view.intakeSettings.channelDeleted"));
    await load();
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("view.intakeSettings.deleteFailed"));
  }
}

function copyLink(ch: IntakeChannel) {
  const base = `${location.origin}/intake/${workspaceId.value}/${ch.slug}`;
  void navigator.clipboard?.writeText(base).then(
    () => toast.success(t("view.intakeSettings.publicLinkCopied")),
    () => toast.error(t("view.intakeSettings.copyFailed")),
  );
}

function openDetail(it: IntakeIssue) {
  detail.value = it;
  showDetail.value = true;
  showPromote.value = false;
}

async function flow(it: IntakeIssue, action: "accept" | "reject" | "archive") {
  try {
    if (action === "accept") await intakeApi.acceptIssue(workspaceId.value, it.id);
    else if (action === "reject") await intakeApi.rejectIssue(workspaceId.value, it.id);
    else await intakeApi.archiveIssue(workspaceId.value, it.id);
    toast.success(t("common.success"));
    showDetail.value = false;
    await loadIssues();
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("view.intakeSettings.actionFailed"));
  }
}

async function promote() {
  if (!detail.value) return;
  try {
    const updated = await intakeApi.promoteIssue(workspaceId.value, detail.value.id, {
      type_code: promoteForm.value.type_code,
      severity: promoteForm.value.type_code === "defect" ? promoteForm.value.severity : undefined,
      found_phase: promoteForm.value.type_code === "defect" ? promoteForm.value.found_phase : undefined,
    });
    toast.success(t("view.intakeSettings.promoted", {
      name: updated.linked_entity_identifier ?? t("view.intakeSettings.workItem"),
    }));
    showDetail.value = false;
    await loadIssues();
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("view.intakeSettings.promoteFailed"));
  }
}

const STATUS_TEXT = computed<Record<string, string>>(() => ({
  open: t("view.intake.status.open"),
  accepted: t("view.intake.status.accepted"),
  rejected: t("view.intake.status.rejected"),
  archived: t("view.intake.status.archived"),
}));
const PRIORITY_TEXT = computed<Record<string, string>>(() => ({
  urgent: t("view.intake.priority.urgent"),
  high: t("view.intake.priority.high"),
  medium: t("view.intake.priority.medium"),
  low: t("view.intake.priority.low"),
  none: t("view.intake.priority.none"),
}));

onMounted(load);
</script>

<template>
  <div class="mx-auto max-w-6xl space-y-6">
    <div class="flex items-center justify-between">
      <h1 class="text-2xl font-bold tracking-tight">{{ t("view.intakeSettings.title") }}</h1>
      <button
        class="rounded-md bg-[var(--brand-600)] px-4 py-2 text-sm font-medium text-white hover:bg-[var(--brand-700)]"
        @click="showChannelForm = !showChannelForm"
      >
        {{ showChannelForm ? t("common.cancel") : t("view.intakeSettings.createChannel") }}
      </button>
    </div>

    <div v-if="loading" class="space-y-3">
      <AppSkeleton v-for="i in 4" :key="i" class="h-14 w-full" />
    </div>

    <AppErrorState v-else-if="error" :message="error" @retry="load" />

    <template v-else>
      <!-- 创建渠道表单 -->
      <section v-if="showChannelForm" class="space-y-3 rounded-md border border-[var(--border-subtle)] p-4">
        <h2 class="text-sm font-semibold text-[var(--text-secondary)]">{{ t("view.intakeSettings.newChannelTitle") }}</h2>
        <div class="grid gap-3 md:grid-cols-2">
          <div>
            <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.intakeSettings.nameRequiredLabel") }}</label>
            <input v-model="channelForm.name" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" :placeholder="t('view.intakeSettings.namePlaceholder')" />
          </div>
          <div>
            <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.intakeSettings.slugLabel") }}</label>
            <input v-model="channelForm.slug" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" placeholder="product-intake" />
          </div>
          <div class="md:col-span-2">
            <label class="text-xs text-[var(--text-tertiary)]">{{ t("common.description") }}</label>
            <textarea v-model="channelForm.description" rows="2" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" :placeholder="t('view.intakeSettings.descriptionPlaceholder')"></textarea>
          </div>
        </div>
        <button
          :disabled="saving"
          class="rounded-md bg-[var(--brand-600)] px-4 py-2 text-sm font-medium text-white hover:bg-[var(--brand-700)] disabled:opacity-50"
          @click="createChannel"
        >
          {{ saving ? t("view.intakeSettings.creating") : t("common.create") }}
        </button>
      </section>

      <!-- 渠道列表 -->
      <section class="space-y-3 rounded-md border border-[var(--border-subtle)] p-4">
        <h2 class="text-sm font-semibold text-[var(--text-secondary)]">{{ t("view.intakeSettings.channelsTitle", { count: channels.length }) }}</h2>
        <AppEmptyState v-if="!channels.length" :title="t('view.intakeSettings.channelsEmptyTitle')" :desc="t('view.intakeSettings.channelsEmptyDesc')" />
        <div v-else class="space-y-2">
          <div
            v-for="ch in channels"
            :key="ch.id"
            class="flex items-center justify-between rounded-md border border-[var(--border-subtle)] px-3 py-2.5"
          >
            <div class="min-w-0">
              <div class="flex items-center gap-2">
                <span class="text-sm font-medium">{{ ch.name }}</span>
                <span class="rounded bg-[var(--bg-secondary)] px-1.5 py-0.5 text-xs text-[var(--text-tertiary)]">{{ ch.slug }}</span>
                <span
                  class="rounded px-1.5 py-0.5 text-xs"
                  :class="ch.is_active ? 'bg-[var(--success-bg)] text-[var(--success)]' : 'bg-[var(--bg-secondary)] text-[var(--text-tertiary)]'"
                >{{ ch.is_active ? t("view.intakeSettings.channelActive") : t("view.intakeSettings.channelInactive") }}</span>
              </div>
              <p class="mt-0.5 truncate text-xs text-[var(--text-tertiary)]">
                {{ ch.description || t("view.intakeSettings.noDescription") }} · {{ t("view.intakeSettings.issueCount", { count: ch.issue_count ?? 0 }) }}
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <button class="text-xs text-[var(--text-secondary)] hover:text-[var(--brand-600)]" :title="t('view.intakeSettings.copyPublicLinkTitle')" @click="copyLink(ch)">{{ t("view.intakeSettings.copyLink") }}</button>
              <button class="text-xs text-[var(--text-secondary)] hover:text-[var(--brand-600)]" :title="t('view.intakeSettings.toggleActiveTitle')" @click="toggleChannel(ch)">{{ ch.is_active ? t("view.intakeSettings.disableAction") : t("view.intakeSettings.enableAction") }}</button>
              <button class="text-xs text-[var(--danger)] hover:text-[var(--danger)]" @click="removeChannel(ch)">{{ t("common.delete") }}</button>
            </div>
          </div>
        </div>
      </section>

      <!-- 工单列表 -->
      <section class="space-y-3 rounded-md border border-[var(--border-subtle)] p-4">
        <div class="flex items-center justify-between">
          <h2 class="text-sm font-semibold text-[var(--text-secondary)]">{{ t("view.intakeSettings.issuesTitle", { count: issues.length }) }}</h2>
          <select v-model="statusFilter" class="rounded-md border border-[var(--border-subtle)] px-2 py-1.5 text-sm" @change="loadIssues">
            <option value="">{{ t("view.intakeSettings.allStatuses") }}</option>
            <option value="open">{{ t("view.intake.status.open") }}</option>
            <option value="accepted">{{ t("view.intake.status.accepted") }}</option>
            <option value="rejected">{{ t("view.intake.status.rejected") }}</option>
            <option value="archived">{{ t("view.intake.status.archived") }}</option>
          </select>
        </div>

        <AppEmptyState v-if="!issues.length" :title="t('view.intakeSettings.issuesEmptyTitle')" :desc="t('view.intakeSettings.issuesEmptyDesc')" />
        <div v-else class="space-y-2">
          <div
            v-for="it in issues"
            :key="it.id"
            class="flex cursor-pointer items-center justify-between rounded-md border border-[var(--border-subtle)] px-3 py-2.5 transition-colors hover:bg-[var(--bg-secondary)]"
            @click="openDetail(it)"
          >
            <div class="min-w-0">
              <div class="flex items-center gap-2">
                <span class="text-sm font-medium">{{ it.name }}</span>
                <span class="font-mono text-xs text-[var(--text-tertiary)]">{{ it.tracking_id }}</span>
                <span
                  class="rounded px-1.5 py-0.5 text-xs"
                  :class="{
                    'bg-[var(--warning-bg)] text-[var(--warning)]': it.status === 'open',
                    'bg-[var(--success-bg)] text-[var(--success)]': it.status === 'accepted',
                    'bg-[var(--bg-secondary)] text-[var(--text-tertiary)]': it.status === 'rejected' || it.status === 'archived',
                  }"
                >{{ STATUS_TEXT[it.status] }}</span>
              </div>
              <p class="mt-0.5 truncate text-xs text-[var(--text-tertiary)]">
                {{ it.channel_name || t("view.intakeSettings.unknownChannel") }} · {{ it.submitter_email }} · {{ t("view.intakeSettings.priorityLabel", { priority: PRIORITY_TEXT[it.priority] ?? it.priority }) }}
              </p>
            </div>
            <span v-if="it.linked_entity_identifier" class="shrink-0 text-xs text-[var(--brand-600)]">{{ it.linked_entity_identifier }}</span>
          </div>
        </div>
      </section>
    </template>

    <!-- 工单详情抽屉 -->
    <div v-if="showDetail && detail" class="fixed inset-0 z-50 flex justify-end bg-black/30" @click.self="showDetail = false">
      <div class="h-full w-full max-w-md space-y-4 overflow-y-auto bg-[var(--color-background-primary)] p-6 shadow-xl">
        <div class="flex items-start justify-between">
          <div>
            <h3 class="text-lg font-semibold">{{ detail.name }}</h3>
            <p class="font-mono text-xs text-[var(--text-tertiary)]">{{ detail.tracking_id }} · {{ STATUS_TEXT[detail.status] }}</p>
          </div>
          <button class="text-xl leading-none text-[var(--text-tertiary)]" @click="showDetail = false">×</button>
        </div>

        <dl class="space-y-2 text-sm">
          <div class="flex justify-between"><dt class="text-[var(--text-tertiary)]">{{ t("view.intakeSettings.detailChannel") }}</dt><dd>{{ detail.channel_name || "—" }}</dd></div>
          <div class="flex justify-between"><dt class="text-[var(--text-tertiary)]">{{ t("view.intakeSettings.detailSubmitter") }}</dt><dd>{{ detail.submitter_name || t("view.intakeSettings.anonymous") }}（{{ detail.submitter_email }}）</dd></div>
          <div class="flex justify-between"><dt class="text-[var(--text-tertiary)]">{{ t("view.intakeSettings.detailPriority") }}</dt><dd>{{ PRIORITY_TEXT[detail.priority] ?? detail.priority }}</dd></div>
          <div class="flex justify-between"><dt class="text-[var(--text-tertiary)]">{{ t("view.intakeSettings.detailSubmittedAt") }}</dt><dd>{{ new Date(detail.created_at).toLocaleString() }}</dd></div>
          <div v-if="detail.linked_entity_identifier" class="flex justify-between"><dt class="text-[var(--text-tertiary)]">{{ t("view.intakeSettings.promotedTo") }}</dt><dd class="text-[var(--brand-600)]">{{ detail.linked_entity_identifier }}</dd></div>
        </dl>

        <div>
          <h4 class="mb-1 text-xs font-semibold text-[var(--text-tertiary)]">{{ t("common.description") }}</h4>
          <pre class="whitespace-pre-wrap rounded-md bg-[var(--bg-secondary)] p-3 text-sm">{{ detail.description || t("view.intakeSettings.noContent") }}</pre>
        </div>

        <!-- 转正表单 -->
        <div v-if="showPromote" class="space-y-3 rounded-md border border-[var(--border-subtle)] p-3">
          <h4 class="text-sm font-semibold">{{ t("view.intakeSettings.promoteTitle") }}</h4>
          <select v-model="promoteForm.type_code" class="w-full rounded-md border border-[var(--border-subtle)] px-2 py-2 text-sm">
            <option value="requirement">{{ t("issue.typeRequirement") }}</option>
            <option value="task">{{ t("issue.typeTask") }}</option>
            <option value="defect">{{ t("issue.typeDefect") }}</option>
          </select>
          <template v-if="promoteForm.type_code === 'defect'">
            <select v-model.number="promoteForm.severity" class="w-full rounded-md border border-[var(--border-subtle)] px-2 py-2 text-sm">
              <option :value="1">{{ t("view.intakeSettings.severityLevel1") }}</option>
              <option :value="2">{{ t("view.intakeSettings.severityLevel2") }}</option>
              <option :value="3">{{ t("view.intakeSettings.severityLevel3") }}</option>
              <option :value="4">{{ t("view.intakeSettings.severityLevel4") }}</option>
              <option :value="5">{{ t("view.intakeSettings.severityLevel5") }}</option>
            </select>
            <input v-model="promoteForm.found_phase" class="w-full rounded-md border border-[var(--border-subtle)] px-2 py-2 text-sm" :placeholder="t('view.intakeSettings.foundPhasePlaceholder')" />
          </template>
          <div class="flex gap-2">
            <button class="flex-1 rounded-md bg-[var(--brand-600)] px-3 py-2 text-sm text-white hover:bg-[var(--brand-700)]" @click="promote">{{ t("view.intakeSettings.confirmPromote") }}</button>
            <button class="rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" @click="showPromote = false">{{ t("common.cancel") }}</button>
          </div>
        </div>

        <div class="flex flex-wrap gap-2 pt-2">
          <template v-if="detail.status === 'open'">
            <button class="rounded-md bg-[var(--success)] px-3 py-2 text-sm text-white" @click="flow(detail, 'accept')">{{ t("view.intakeSettings.accept") }}</button>
            <button class="rounded-md bg-[var(--danger)] px-3 py-2 text-sm text-white" @click="flow(detail, 'reject')">{{ t("view.intakeSettings.reject") }}</button>
            <button class="rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" @click="flow(detail, 'archive')">{{ t("view.intakeSettings.archiveAction") }}</button>
          </template>
          <button
            v-if="detail.status === 'accepted' && !detail.linked_entity_id"
            class="rounded-md bg-[var(--brand-600)] px-3 py-2 text-sm text-white"
            @click="showPromote = !showPromote"
          >
            {{ showPromote ? t("view.intakeSettings.cancelPromote") : t("view.intakeSettings.promoteAction") }}
          </button>
          <button v-if="detail.status === 'accepted' || detail.status === 'rejected'" class="rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" @click="flow(detail, 'archive')">{{ t("view.intakeSettings.archiveAction") }}</button>
        </div>
      </div>
    </div>
  </div>
</template>


