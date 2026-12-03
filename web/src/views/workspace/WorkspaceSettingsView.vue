<script setup lang="ts">
/**
 * 工作空间设置 — 基本信息、Logo、成员邀请管理。
 * 数据来源：workspaceApi。
 */
import { computed, onMounted, ref } from "vue";
import { useRoute } from "vue-router";

import {
  workspaceApi,
  type Workspace,
  type Invitation,
} from "@/api/services/workspace";
import { AppErrorState, AppSkeleton } from "@/components";
import { toast } from "@/lib/toast";
import { useBrandColor } from "@/composables/useBrandColor";
import { useTranslation } from "@/composables/useTranslation";

const { t } = useTranslation();

const route = useRoute();
const workspaceId = computed(() => Number(route.params.workspaceId ?? 0));

const loading = ref(true);
const error = ref("");
const ws = ref<Workspace | null>(null);
const invitations = ref<Invitation[]>([]);
const saving = ref(false);

const form = ref({ name: "", timezone: "Asia/Shanghai", language: "zh-CN", brand_color: "" });
const invite = ref({ email: "", role: "member" });

// 品牌色
const workspaceBrandColor = ref<string | undefined>(undefined);
const brand = useBrandColor(workspaceBrandColor);
const brandSaving = ref(false);

async function load() {
  if (!workspaceId.value) { loading.value = false; return; }
  loading.value = true;
  error.value = "";
  try {
    const [w, inv] = await Promise.all([
      workspaceApi.get(workspaceId.value),
      workspaceApi.listInvitations(workspaceId.value).catch(() => [] as Invitation[]),
    ]);
    ws.value = w;
    form.value = { name: w.name, timezone: w.timezone, language: w.language, brand_color: "" };
    workspaceBrandColor.value = w.brand_color || undefined;
    invitations.value = inv;
  } catch (err: unknown) {
    error.value = err instanceof Error ? err.message : t("view.workspaceSettings.loadFailed");
  } finally {
    loading.value = false;
  }
}

async function save() {
  if (!form.value.name.trim()) { toast.warning(t("view.workspaceSettings.nameRequired")); return; }
  saving.value = true;
  try {
    // brand_color 仅在非空时下发；空字符串发出去会触发 hexcolor 校验失败（"参数校验失败"）
    const payload: { name: string; timezone: string; language: string; brand_color?: string } = {
      name: form.value.name,
      timezone: form.value.timezone,
      language: form.value.language,
    };
    if (form.value.brand_color) payload.brand_color = form.value.brand_color;
    await workspaceApi.update(workspaceId.value, payload);
    toast.success(t("view.workspaceSettings.saved"));
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("view.workspaceSettings.saveFailed"));
  } finally {
    saving.value = false;
  }
}

async function saveBrandColor(color: string) {
  brandSaving.value = true;
  try {
    await workspaceApi.update(workspaceId.value, { brand_color: color || undefined });
    workspaceBrandColor.value = color || undefined;
    toast.success(t("view.workspaceSettings.brandColorUpdated"));
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("view.workspaceSettings.saveFailed"));
  } finally {
    brandSaving.value = false;
  }
}

async function sendInvite() {
  if (!invite.value.email.trim()) { toast.warning(t("view.workspaceSettings.emailRequired")); return; }
  try {
    await workspaceApi.sendInvitation(workspaceId.value, invite.value);
    invite.value.email = "";
    toast.success(t("view.workspaceSettings.inviteSent"));
    invitations.value = await workspaceApi.listInvitations(workspaceId.value);
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("view.workspaceSettings.sendFailed"));
  }
}

async function revoke(inv: Invitation) {
  try {
    await workspaceApi.revokeInvitation(workspaceId.value, inv.id);
    invitations.value = invitations.value.filter((i) => i.id !== inv.id);
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("view.workspaceSettings.revokeFailed"));
  }
}

onMounted(load);
</script>

<template>
  <div class="mx-auto max-w-3xl space-y-6">
    <h1 class="text-2xl font-bold tracking-tight">{{ t("view.workspaceSettings.title") }}</h1>

    <div v-if="loading" class="space-y-3">
      <AppSkeleton v-for="i in 3" :key="i" class="h-16 w-full" />
    </div>

    <AppErrorState v-else-if="error" :message="error" @retry="load" />

    <template v-else>
      <!-- 基本信息 -->
      <section class="space-y-3 rounded-md border border-[var(--border-subtle)] p-4">
        <h2 class="text-sm font-semibold text-[var(--text-secondary)]">{{ t("view.workspaceSettings.generalTitle") }}</h2>
        <div>
          <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.workspaceSettings.nameLabel") }}</label>
          <input v-model="form.name" type="text" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" />
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.workspaceSettings.timezoneLabel") }}</label>
            <input v-model="form.timezone" type="text" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" />
          </div>
          <div>
            <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.workspaceSettings.languageLabel") }}</label>
            <select v-model="form.language" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm">
              <option value="zh-CN">{{ t("view.workspaceSettings.langZh") }}</option>
              <option value="en">{{ t("view.workspaceSettings.langEn") }}</option>
            </select>
          </div>
        </div>
        <button
          :disabled="saving"
          class="rounded-md bg-[var(--brand-600)] px-4 py-2 text-sm font-medium text-white hover:bg-[var(--brand-700)] disabled:opacity-50"
          @click="save"
        >
          {{ saving ? t("view.workspaceSettings.saving") : t("common.save") }}
        </button>
      </section>

      <!-- 品牌定制 -->
      <section class="space-y-3 rounded-md border border-[var(--border-subtle)] p-4">
        <h2 class="text-sm font-semibold text-[var(--text-secondary)]">{{ t("view.workspaceSettings.brandTitle") }}</h2>
        <p class="text-xs text-[var(--text-tertiary)]">{{ t("view.workspaceSettings.brandDesc") }}</p>
        <div>
          <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.workspaceSettings.brandColorLabel") }}</label>
          <div class="mt-2 flex items-center gap-3">
            <input
              v-model="brand.currentColor"
              type="color"
              class="h-9 w-12 cursor-pointer rounded border border-[var(--border-subtle)] p-0.5"
            />
            <input
              v-model="brand.currentColor"
              type="text"
              placeholder="var(--brand-600)"
              class="w-28 rounded-md border border-[var(--border-subtle)] px-3 py-1.5 text-sm uppercase"
            />
            <button
              :disabled="brandSaving"
              class="rounded-md bg-[var(--brand-600)] px-3 py-1.5 text-xs font-medium text-white hover:bg-[var(--brand-700)] disabled:opacity-50"
              @click="saveBrandColor(brand.currentColor)"
            >
              {{ brandSaving ? t("view.workspaceSettings.applying") : t("view.workspaceSettings.apply") }}
            </button>
            <button
              class="rounded-md border border-[var(--border-subtle)] px-3 py-1.5 text-xs text-[var(--text-secondary)] hover:bg-[var(--bg-secondary)]"
              @click="brand.resetBrandColor(); saveBrandColor('')"
            >
              {{ t("view.workspaceSettings.resetAction") }}
            </button>
          </div>
        </div>
        <div class="mt-2">
          <label class="text-xs text-[var(--text-tertiary)]">{{ t("view.workspaceSettings.presetLabel") }}</label>
          <div class="mt-2 flex flex-wrap gap-2">
            <button
              v-for="preset in brand.presets"
              :key="preset.value"
              class="flex items-center gap-1.5 rounded-md border border-[var(--border-subtle)] px-2.5 py-1.5 text-xs transition-all hover:border-[var(--brand-400)] hover:shadow-sm"
              :class="{ 'ring-2 ring-[var(--brand-500)] ring-offset-1': brand.currentColor === preset.value }"
              @click="brand.setBrandColor(preset.value); saveBrandColor(preset.value)"
            >
              <span
                class="inline-block h-3.5 w-3.5 rounded-full border border-[var(--border-subtle)]"
                :style="{ backgroundColor: preset.value }"
              ></span>
              {{ preset.name }}
            </button>
          </div>
        </div>
      </section>

      <!-- 成员邀请 -->
      <section class="space-y-3 rounded-md border border-[var(--border-subtle)] p-4">
        <h2 class="text-sm font-semibold text-[var(--text-secondary)]">{{ t("view.workspaceSettings.inviteTitle") }}</h2>
        <div class="flex gap-2">
          <input
            v-model="invite.email"
            type="email"
            placeholder="member@example.com"
            class="flex-1 rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm"
          />
          <select v-model="invite.role" class="rounded-md border border-[var(--border-subtle)] px-2 py-2 text-sm">
            <option value="member">{{ t("view.workspaceSettings.roleMember") }}</option>
            <option value="admin">{{ t("view.workspaceSettings.roleAdmin") }}</option>
            <option value="guest">{{ t("view.workspaceSettings.roleGuest") }}</option>
          </select>
          <button
            class="rounded-md bg-[var(--brand-600)] px-4 py-2 text-sm font-medium text-white hover:bg-[var(--brand-700)]"
            @click="sendInvite"
          >
            {{ t("view.workspaceSettings.inviteAction") }}
          </button>
        </div>

        <div v-if="invitations.length" class="space-y-2">
          <div
            v-for="inv in invitations"
            :key="inv.id"
            class="flex items-center justify-between rounded-md border border-[var(--border-subtle)] px-3 py-2"
          >
            <div class="text-sm">
              <span class="text-[var(--text-primary)]">{{ inv.email }}</span>
              <span class="ml-2 text-xs text-[var(--text-tertiary)]">
                {{ inv.role }} · {{ inv.status }}
              </span>
            </div>
            <button
              v-if="inv.status === 'pending'"
              class="text-xs text-[var(--danger)]"
              @click="revoke(inv)"
            >
              {{ t("view.workspaceSettings.revokeAction") }}
            </button>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>
