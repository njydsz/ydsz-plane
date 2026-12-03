<script setup lang="ts">
/**
 * 收件箱公开页 — 匿名提报 + 提交跟踪（免登录）。
 * 两个路由模式：
 *  - /intake/:workspaceId/:slug  公开提报表单（按渠道 slug 提交）
 *  - /intake/track               提交者凭 tracking_id + 邮箱跟踪状态
 */
import { computed, ref } from "vue";
import { useRoute } from "vue-router";

import { intakeApi, type IntakeChannel, type IntakeIssue } from "@/api/services/intake";
import { AppErrorState } from "@/components";
import { useTranslation } from "@/composables/useTranslation";

const { t } = useTranslation();
const route = useRoute();

// 路由模式判定：/intake/:wsId/:slug → 提交模式；/intake/track → 跟踪模式
const isSubmitMode = computed(() => Boolean(route.params.slug));
const channelSlug = computed(() => String(route.params.slug ?? ""));

const channel = ref<IntakeChannel | null>(null);
const channelError = ref("");
const loadingChannel = ref(true);

const form = ref({
  name: "",
  description: "",
  submitter_name: "",
  submitter_email: "",
  priority: "medium",
});
const submitting = ref(false);
const submitted = ref<IntakeIssue | null>(null);
const submitError = ref("");

// ---- 跟踪模式 ----
const trackForm = ref({ tracking_id: "", submitter_email: "" });
const tracking = ref(false);
const trackResult = ref<IntakeIssue | null>(null);
const trackError = ref("");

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

async function loadChannel() {
  if (!isSubmitMode.value) return;
  loadingChannel.value = true;
  channelError.value = "";
  try {
    channel.value = await intakeApi.publicGetChannel(channelSlug.value);
  } catch (err: unknown) {
    channelError.value = err instanceof Error ? err.message : t("view.intakePublic.channelUnavailable");
  } finally {
    loadingChannel.value = false;
  }
}

async function submit() {
  if (!form.value.name.trim()) { submitError.value = t("view.intakePublic.titleRequired"); return; }
  if (!form.value.submitter_email.trim()) { submitError.value = t("view.intakePublic.emailRequired"); return; }
  submitError.value = "";
  submitting.value = true;
  try {
    submitted.value = await intakeApi.publicSubmitIssue({
      channel_slug: channelSlug.value,
      name: form.value.name,
      description: form.value.description,
      submitter_name: form.value.submitter_name,
      submitter_email: form.value.submitter_email,
      priority: form.value.priority,
    });
  } catch (err: unknown) {
    submitError.value = err instanceof Error ? err.message : t("view.intakePublic.submitFailed");
  } finally {
    submitting.value = false;
  }
}

async function track() {
  if (!trackForm.value.tracking_id.trim() || !trackForm.value.submitter_email.trim()) {
    trackError.value = t("view.intakePublic.trackRequired");
    return;
  }
  trackError.value = "";
  tracking.value = true;
  try {
    trackResult.value = await intakeApi.publicTrackIssue(
      trackForm.value.tracking_id.trim(),
      trackForm.value.submitter_email.trim(),
    );
  } catch (err: unknown) {
    trackResult.value = null;
    trackError.value = err instanceof Error ? err.message : t("view.intakePublic.queryFailed");
  } finally {
    tracking.value = false;
  }
}

loadChannel();
</script>

<template>
  <div class="mx-auto flex min-h-screen max-w-lg flex-col justify-center px-4 py-10">
    <div class="mb-6 text-center">
      <h1 class="text-2xl font-bold tracking-tight">{{ isSubmitMode ? (channel?.name ?? t("view.intakePublic.titleFallback")) : t("view.intakePublic.trackTitle") }}</h1>
      <p class="mt-1 text-sm text-[var(--text-tertiary)]">
        {{ isSubmitMode ? (channel?.description || t("view.intakePublic.submitSubtitleFallback")) : t("view.intakePublic.trackSubtitle") }}
      </p>
    </div>

    <!-- 提交模式 -->
    <template v-if="isSubmitMode">
      <div v-if="loadingChannel" class="space-y-3">
        <div v-for="i in 3" :key="i" class="h-11 animate-pulse rounded-md bg-[var(--bg-secondary)]" />
      </div>
      <AppErrorState v-else-if="channelError" :message="channelError" />

      <div v-else-if="submitted" class="space-y-4 rounded-xl border border-[var(--border-subtle)] p-6 text-center">
        <div class="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-[var(--success-bg)] text-2xl">✓</div>
        <h2 class="text-lg font-semibold">{{ t("view.intakePublic.submittedTitle") }}</h2>
        <p class="text-sm text-[var(--text-tertiary)]">{{ t("view.intakePublic.submittedHint") }}</p>
        <p class="rounded-md bg-[var(--bg-secondary)] py-2 font-mono text-lg font-semibold text-[var(--brand-600)]">{{ submitted.tracking_id }}</p>
        <div class="text-left text-sm">
          <div class="flex justify-between py-1"><span class="text-[var(--text-tertiary)]">{{ t("view.intakePublic.titleLabel") }}</span><span>{{ submitted.name }}</span></div>
          <div class="flex justify-between py-1"><span class="text-[var(--text-tertiary)]">{{ t("view.intakePublic.currentStatus") }}</span><span>{{ STATUS_TEXT[submitted.status] }}</span></div>
          <div class="flex justify-between py-1"><span class="text-[var(--text-tertiary)]">{{ t("view.intakePublic.priorityLabel") }}</span><span>{{ PRIORITY_TEXT[submitted.priority] ?? submitted.priority }}</span></div>
        </div>
        <RouterLink to="/intake/track" class="inline-block text-sm text-[var(--brand-600)]">{{ t("view.intakePublic.goTrack") }}</RouterLink>
      </div>

      <form v-else class="space-y-4 rounded-xl border border-[var(--border-subtle)] p-6" @submit.prevent="submit">
        <div>
          <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.intakePublic.titleLabelRequired") }}</label>
          <input v-model="form.name" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" :placeholder="t('view.intakePublic.titlePlaceholder')" />
        </div>
        <div>
          <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.intakePublic.descriptionLabel") }}</label>
          <textarea v-model="form.description" rows="5" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" :placeholder="t('view.intakePublic.descriptionPlaceholder')"></textarea>
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.intakePublic.nameLabel") }}</label>
            <input v-model="form.submitter_name" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" :placeholder="t('view.intakePublic.namePlaceholder')" />
          </div>
          <div>
            <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.intakePublic.priorityLabel") }}</label>
            <select v-model="form.priority" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-2 py-2 text-sm">
              <option value="low">{{ t("view.intake.priority.low") }}</option>
              <option value="medium">{{ t("view.intake.priority.medium") }}</option>
              <option value="high">{{ t("view.intake.priority.high") }}</option>
              <option value="urgent">{{ t("view.intake.priority.urgent") }}</option>
            </select>
          </div>
        </div>
        <div>
          <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.intakePublic.emailLabelRequired") }}</label>
          <input v-model="form.submitter_email" type="email" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" :placeholder="t('view.intakePublic.emailPlaceholder')" />
        </div>
        <p v-if="submitError" class="text-sm text-[var(--danger)]">{{ submitError }}</p>
        <button
          :disabled="submitting"
          class="w-full rounded-md bg-[var(--brand-600)] px-4 py-2.5 text-sm font-medium text-white hover:bg-[var(--brand-700)] disabled:opacity-50"
        >
          {{ submitting ? t("view.intakePublic.submitting") : t("view.intakePublic.submitAction") }}
        </button>
        <RouterLink to="/intake/track" class="block text-center text-xs text-[var(--text-tertiary)] hover:text-[var(--brand-600)]">{{ t("view.intakePublic.trackLink") }}</RouterLink>
      </form>
    </template>

    <!-- 跟踪模式 -->
    <template v-else>
      <form class="space-y-4 rounded-xl border border-[var(--border-subtle)] p-6" @submit.prevent="track">
        <div>
          <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.intakePublic.trackingIdLabel") }}</label>
          <input v-model="trackForm.tracking_id" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" :placeholder="t('view.intakePublic.trackingIdPlaceholder')" />
        </div>
        <div>
          <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.intakePublic.submitEmailLabel") }}</label>
          <input v-model="trackForm.submitter_email" type="email" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" :placeholder="t('view.intakePublic.submitEmailPlaceholder')" />
        </div>
        <p v-if="trackError" class="text-sm text-[var(--danger)]">{{ trackError }}</p>
        <button :disabled="tracking" class="w-full rounded-md bg-[var(--brand-600)] px-4 py-2.5 text-sm font-medium text-white hover:bg-[var(--brand-700)] disabled:opacity-50">
          {{ tracking ? t("view.intakePublic.querying") : t("view.intakePublic.queryAction") }}
        </button>
      </form>

      <div v-if="trackResult" class="mt-4 space-y-3 rounded-xl border border-[var(--border-subtle)] p-6">
        <div class="flex items-center justify-between">
          <span class="font-medium">{{ trackResult.name }}</span>
          <span
            class="rounded px-1.5 py-0.5 text-xs"
            :class="{
              'bg-[var(--warning-bg)] text-[var(--warning)]': trackResult.status === 'open',
              'bg-[var(--success-bg)] text-[var(--success)]': trackResult.status === 'accepted',
              'bg-[var(--bg-secondary)] text-[var(--text-tertiary)]': trackResult.status === 'rejected' || trackResult.status === 'archived',
            }"
          >{{ STATUS_TEXT[trackResult.status] }}</span>
        </div>
        <div class="text-sm text-[var(--text-tertiary)]">
          <p>{{ t("view.intakePublic.channelLabel") }}：{{ trackResult.channel_name || "—" }}</p>
          <p>{{ t("view.intakePublic.submittedAtLabel") }}：{{ new Date(trackResult.created_at).toLocaleString() }}</p>
          <p v-if="trackResult.linked_entity_identifier">{{ t("view.intakePublic.promotedLabel") }}：{{ trackResult.linked_entity_identifier }}</p>
        </div>
      </div>

      <RouterLink to="/login" class="mt-4 block text-center text-xs text-[var(--text-tertiary)] hover:text-[var(--brand-600)]">{{ t("view.intakePublic.backToLogin") }}</RouterLink>
    </template>
  </div>
</template>

