<template>
  <div class="space-y-6">
    <div>
      <h1 class="text-2xl font-bold tracking-tight">{{ t("apiToken.title") }}</h1>
      <p class="text-sm text-muted-foreground mt-1">
        {{ t("apiToken.subtitle") }}
      </p>
    </div>

    <div class="rounded-lg border p-4 space-y-3">
      <h2 class="font-semibold">{{ t("apiToken.createTitle") }}</h2>
      <div class="flex gap-2">
        <input
          v-model="newTokenName"
          type="text"
          placeholder="{{ t('apiToken.namePlaceholder') }}"
          class="flex-1 rounded-md border border-input bg-background px-3 py-2 text-sm"
        />
        <button
          :disabled="!newTokenName || creating"
          class="rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90 disabled:opacity-50"
          @click="createToken"
        >
          {{ creating ? t("apiToken.creating") : t("apiToken.create") }}
        </button>
      </div>
      <div v-if="createdToken" class="rounded-md border p-3">
        <p class="text-sm font-medium">
          {{ t("apiToken.createdNotice") }}
        </p>
        <code class="mt-1 block break-all rounded p-2 text-xs font-mono">
          {{ createdToken }}
        </code>
      </div>
    </div>

    <div class="space-y-2">
      <h2 class="font-semibold">{{ t("apiToken.myTokens") }}</h2>
      <div v-if="loading" class="text-sm text-muted-foreground">{{ t("common.loading") }}</div>
      <div v-else-if="tokens.length === 0" class="text-sm text-muted-foreground">
        {{ t("apiToken.empty") }}
      </div>
      <div v-for="token in tokens" :key="token.id" class="flex items-center justify-between rounded-lg border p-3">
        <div>
          <p class="font-medium text-sm">{{ token.name }}</p>
          <p class="text-xs text-muted-foreground">
            {{ t("apiToken.createdAt", { date: new Date(token.created_at).toLocaleDateString() }) }}
          </p>
        </div>
        <button
          class="rounded-md border px-3 py-1 text-xs font-medium hover:bg-muted"
          @click="revokeToken(token.id)"
        >
          {{ t("apiToken.revokeAction") }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from "vue";

import { apiTokenApi, type ApiToken } from "@/api/services/api-tokens";
import { toast } from "@/lib/toast";
import { useConfirm } from "@/composables/useConfirm";
import { useTranslation } from "@/composables/useTranslation";

const confirm = useConfirm();
const { t } = useTranslation();
const tokens = ref<ApiToken[]>([]);
const newTokenName = ref("");
const loading = ref(false);
const creating = ref(false);
const createdToken = ref<string | null>(null);

async function fetchTokens() {
  loading.value = true;
  try {
    tokens.value = await apiTokenApi.list();
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("apiToken.loadFailed"));
  } finally {
    loading.value = false;
  }
}

async function createToken() {
  creating.value = true;
  createdToken.value = null;
  try {
    const data = await apiTokenApi.create({ name: newTokenName.value, scopes: [] });
    createdToken.value = data.token;
    newTokenName.value = "";
    await fetchTokens();
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("apiToken.createFailed"));
  } finally {
    creating.value = false;
  }
}

async function revokeToken(id: number) {
  if (!await confirm({
    title: t("apiToken.revokeTitle"),
    message: t("apiToken.revokeMessage"),
    confirmText: t("apiToken.revokeAction"),
    variant: "danger",
  })) return;
  try {
    await apiTokenApi.revoke(id);
    await fetchTokens();
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("apiToken.revokeFailed"));
  }
}

onMounted(fetchTokens);
</script>
