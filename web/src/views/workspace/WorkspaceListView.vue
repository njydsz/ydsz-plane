<script setup lang="ts">
/**
 * 工作空间列表 — 首页，展示当前用户加入的所有工作空间 + 新建入口。
 * 数据来源：workspaceApi.list / create。
 */
import { onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";

import { workspaceApi, type Workspace } from "@/api/services/workspace";
import { AppEmptyState, AppErrorState, AppSkeleton } from "@/components";
import { toast } from "@/lib/toast";
import { useTranslation } from "@/composables/useTranslation";

const { t } = useTranslation();
const router = useRouter();
const route = useRoute();

const loading = ref(true);
const error = ref("");
const workspaces = ref<Workspace[]>([]);
const showForm = ref(false);
const saving = ref(false);
const form = ref({ name: "", slug: "" });

async function load() {
  loading.value = true;
  error.value = "";
  try {
    workspaces.value = await workspaceApi.list();
  } catch (err: unknown) {
    error.value = err instanceof Error ? err.message : t("workspace.list.loadFailed");
  } finally {
    loading.value = false;
  }
}

/** 当通过 `/?action=create` 进入时（例如侧栏「新建空间」按钮），
 *  自动展开新建工作空间表单，并清掉 URL 上的 query，避免刷新再次触发。 */
function maybeOpenCreateFromQuery() {
  if (route.query.action === "create") {
    showForm.value = true;
    const { action: _omit, ...rest } = route.query;
    void _omit;
    router.replace({ path: "/", query: rest });
  }
}

async function create() {
  if (!form.value.name.trim()) {
    toast.warning(t("workspace.list.nameRequired"));
    return;
  }
  saving.value = true;
  try {
    const ws = await workspaceApi.create(form.value);
    form.value = { name: "", slug: "" };
    showForm.value = false;
    await load();
    router.push(`/${ws.id}/workbench`);
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : t("workspace.list.createFailed"));
  } finally {
    saving.value = false;
  }
}

function open(ws: Workspace) {
  router.push(`/${ws.id}/workbench`);
}

onMounted(async () => {
  await load();
  maybeOpenCreateFromQuery();
});

// 兜底：用户后续以编程式导航回 home（带 action=create）时仍能自动展开
watch(
  () => route.query.action,
  (action) => {
    if (action === "create") {
      maybeOpenCreateFromQuery();
    }
  },
);
</script>

<template>
  <div class="mx-auto max-w-4xl space-y-6">
    <div class="flex items-center justify-between">
      <h1 class="text-2xl font-bold tracking-tight">{{ t("workspace.list.title") }}</h1>
      <button
        v-if="!showForm"
        class="rounded-md bg-[var(--brand-600)] px-3 py-1.5 text-sm font-medium text-white hover:bg-[var(--brand-700)]"
        @click="showForm = true"
      >
        {{ t("workspace.list.createNew") }}
      </button>
    </div>

    <!-- 新建表单 -->
    <div v-if="showForm" class="space-y-3 rounded-md border border-[var(--border-subtle)] p-4">
      <div class="grid grid-cols-2 gap-3">
        <div>
          <label class="text-xs text-[var(--text-tertiary)]">{{ t("workspace.list.nameLabel") }}</label>
          <input v-model="form.name" type="text" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" :placeholder="t('workspace.list.namePlaceholder')" />
        </div>
        <div>
          <label class="text-xs text-[var(--text-tertiary)]">{{ t("workspace.list.slugLabel") }}</label>
          <input v-model="form.slug" type="text" class="mt-1 w-full rounded-md border border-[var(--border-subtle)] px-3 py-2 text-sm" :placeholder="t('workspace.list.slugPlaceholder')" />
        </div>
      </div>
      <div class="flex items-center gap-2">
        <button
          :disabled="saving"
          class="rounded-md bg-[var(--brand-600)] px-4 py-2 text-sm font-medium text-white hover:bg-[var(--brand-700)] disabled:opacity-50"
          @click="create"
        >
          {{ saving ? t("workspace.list.creating") : t("common.create") }}
        </button>
        <button
          :disabled="saving"
          class="rounded-md border border-[var(--border-subtle)] px-4 py-2 text-sm text-[var(--text-secondary)] hover:bg-[var(--bg-secondary)] disabled:opacity-50"
          @click="showForm = false; form = { name: '', slug: '' }"
        >
          {{ t("common.cancel") }}
        </button>
      </div>
    </div>

    <div v-if="loading" class="space-y-3">
      <AppSkeleton v-for="i in 3" :key="i" class="h-16 w-full" />
    </div>

    <AppErrorState v-else-if="error" :message="error" @retry="load" />

    <AppEmptyState
      v-else-if="workspaces.length === 0"
      :title="t('workspace.list.emptyTitle')"
      :description="t('workspace.list.emptyDesc')"
    />

    <div v-else class="grid gap-4 sm:grid-cols-2">
      <button
        v-for="ws in workspaces"
        :key="ws.id"
        class="flex items-center gap-3 rounded-lg border border-[var(--border-subtle)] p-4 text-left hover:bg-[var(--surface-2)] transition-colors"
        @click="open(ws)"
      >
        <div
          class="flex h-10 w-10 items-center justify-center rounded-md bg-[var(--brand-600)] text-lg font-bold text-white"
        >
          {{ ws.name.slice(0, 1).toUpperCase() }}
        </div>
        <div class="min-w-0">
          <div class="truncate text-sm font-medium text-[var(--text-primary)]">{{ ws.name }}</div>
          <div class="mt-0.5 text-xs text-[var(--text-tertiary)]">
            {{ ws.slug }}<span v-if="ws.member_count != null"> · {{ t("workspace.list.memberCountShort", { count: ws.member_count }) }}</span>
          </div>
        </div>
      </button>
    </div>
  </div>
</template>
