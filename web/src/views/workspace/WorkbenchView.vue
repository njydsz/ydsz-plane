<script setup lang="ts">
/**
 * 工作台 — 个人效率首页。
 * 聚合「我的需求/任务/缺陷」分桶 + 迭代概览 + 最近访问 + 周效率趋势。
 * 数据来源：workbenchApi.getSummary / getEfficiency（后端 workbench 域）。
 */
import { computed, onMounted, ref } from "vue";
import { useRoute, useRouter } from "vue-router";

import {
  workbenchApi,
  type WorkbenchSummary,
  type EfficiencyReport,
} from "@/api/services/workbench";
import { AppEmptyState, AppErrorState, AppSkeleton } from "@/components";
import { useTranslation } from "@/composables/useTranslation";

const { t } = useTranslation();

const route = useRoute();
const router = useRouter();

const workspaceId = computed(() => Number(route.params.workspaceId ?? 0));

const loading = ref(true);
const error = ref("");
const summary = ref<WorkbenchSummary | null>(null);
const efficiency = ref<EfficiencyReport | null>(null);

async function load() {
  if (!workspaceId.value) {
    loading.value = false;
    return;
  }
  loading.value = true;
  error.value = "";
  try {
    const [s, e] = await Promise.all([
      workbenchApi.getSummary(workspaceId.value),
      workbenchApi.getEfficiency(workspaceId.value).catch(() => null),
    ]);
    summary.value = s;
    efficiency.value = e;
  } catch (err: unknown) {
    error.value = err instanceof Error ? err.message : t("workbench.loadFailed");
  } finally {
    loading.value = false;
  }
}

function openIssue() {
  // IssueDigest 不含 project_id，无法定位到具体项目内详情；跳到我的需求/任务/缺陷列表兜底
  router.push(`/${workspaceId.value}/my-issues`);
}

/** 打开最近访问项：优先项目内详情，缺失 project_id 时退回列表页 */
function openRecentItem(r: { item_type: string; item_id: number }) {
  if (r.item_type === "issue" || r.item_type === "task" || r.item_type === "requirement" || r.item_type === "defect") {
    router.push(`/${workspaceId.value}/my-issues`);
    return;
  }
  if (r.item_type === "sprint") {
    router.push(`/${workspaceId.value}/sprints`);
    return;
  }
  if (r.item_type === "version") {
    router.push(`/${workspaceId.value}/versions`);
    return;
  }
  // 未知类型兜底到我的工作项
  router.push(`/${workspaceId.value}/my-issues`);
}

function typeLabel(code?: string): string {
  const map: Record<string, string> = {
    epic: t("workbench.typeEpic"),
    requirement: t("issue.typeRequirement"),
    task: t("issue.typeTask"),
    defect: t("issue.typeDefect"),
  };
  return map[code ?? ""] ?? code ?? "";
}

/** 分桶渲染配置：key → 标题（排除 total 计数） */
type BucketKey = Exclude<keyof WorkbenchSummary["my_issues"], "total">;
const BUCKETS = computed<Array<{ key: BucketKey; label: string }>>(() => [
  { key: "overdue", label: t("workbench.overdue") },
  { key: "today", label: t("workbench.todayDue") },
  { key: "upcoming", label: t("workbench.upcoming") },
  { key: "in_progress", label: t("workbench.inProgress") },
  { key: "backlog", label: t("workbench.todo") },
]);

onMounted(load);
</script>

<template>
  <div class="space-y-6">
    <div class="flex items-center justify-between">
      <h1 class="text-2xl font-bold tracking-tight">{{ t("workbench.title") }}</h1>
      <button
        v-if="summary"
        class="text-sm text-[var(--brand-600)] hover:underline"
        @click="load"
      >
        {{ t("workbench.refresh") }}
      </button>
    </div>

    <!-- 加载中 -->
    <div v-if="loading" class="space-y-3">
      <AppSkeleton v-for="i in 5" :key="i" class="h-16 w-full" />
    </div>

    <!-- 错误 -->
    <AppErrorState v-else-if="error" :message="error" @retry="load" />

    <!-- 空态 -->
    <AppEmptyState
      v-else-if="!workspaceId || !summary"
      :title="t('workbench.emptyTitle')"
      :description="t('workbench.emptyDesc')"
    />

    <template v-else>
      <!-- 顶部统计卡片 -->
      <div class="grid grid-cols-2 gap-4 md:grid-cols-4">
        <div class="rounded-lg border border-[var(--border-subtle)] p-4">
          <div class="text-xs text-[var(--text-tertiary)]">{{ t("workbench.myIssuesTotal") }}</div>
          <div class="mt-1 text-2xl font-bold text-[var(--text-primary)]">
            {{ summary.my_issues.total }}
          </div>
        </div>
        <div class="rounded-lg border border-[var(--border-subtle)] p-4">
          <div class="text-xs text-[var(--text-tertiary)]">{{ t("workbench.overdue") }}</div>
          <div class="mt-1 text-2xl font-bold text-[var(--danger)]">
            {{ summary.overdue_count }}
          </div>
        </div>
        <div class="rounded-lg border border-[var(--border-subtle)] p-4">
          <div class="text-xs text-[var(--text-tertiary)]">{{ t("workbench.blocked") }}</div>
          <div class="mt-1 text-2xl font-bold text-[var(--warning)]">
            {{ summary.blocked_count }}
          </div>
        </div>
        <div class="rounded-lg border border-[var(--border-subtle)] p-4">
          <div class="text-xs text-[var(--text-tertiary)]">{{ t("workbench.weekPoints") }}</div>
          <div class="mt-1 text-2xl font-bold text-[var(--brand-600)]">
            {{ efficiency?.week_points ?? "-" }}
          </div>
        </div>
      </div>

      <!-- 我的需求/任务/缺陷分桶 -->
      <section>
        <h2 class="mb-3 text-sm font-semibold text-[var(--text-secondary)]">{{ t("workbench.myIssuesTitle") }}</h2>
        <div class="space-y-4">
          <div
            v-for="bucket in BUCKETS"
            :key="bucket.key"
            class="rounded-lg border border-[var(--border-subtle)] overflow-hidden"
          >
            <div class="flex items-center justify-between bg-[var(--surface-2)] px-4 py-2">
              <span class="text-sm font-medium text-[var(--text-primary)]">{{ bucket.label }}</span>
              <span class="text-xs text-[var(--text-tertiary)]">
                {{ t("workbench.itemsUnit", { count: summary.my_issues[bucket.key]?.length ?? 0 }) }}
              </span>
            </div>
            <div v-if="summary.my_issues[bucket.key]?.length" class="divide-y divide-[var(--border-subtle)]">
              <div
                v-for="d in summary.my_issues[bucket.key]"
                :key="d.id"
                class="flex cursor-pointer items-center gap-3 px-4 py-2.5 hover:bg-[var(--surface-2)] transition-colors"
                @click="openIssue()"
              >
                <span class="font-mono text-xs text-[var(--brand-600)]">{{ d.identifier }}</span>
                <span class="flex-1 truncate text-sm text-[var(--text-primary)]">{{ d.title }}</span>
                <span class="text-xs text-[var(--text-tertiary)]">{{ typeLabel(d.type_code) }}</span>
                <span
                  v-if="d.target_date"
                  class="text-xs text-[var(--text-tertiary)]"
                >{{ d.target_date.slice(0, 10) }}</span>
              </div>
            </div>
            <div v-else class="px-4 py-2 text-xs text-[var(--text-tertiary)]">{{ t("workbench.emptyBucket") }}</div>
          </div>
        </div>
      </section>

      <!-- 迭代概览 -->
      <section v-if="summary.sprint_overviews.length">
        <h2 class="mb-3 text-sm font-semibold text-[var(--text-secondary)]">{{ t("workbench.mySprints") }}</h2>
        <div class="space-y-3">
          <div
            v-for="sp in summary.sprint_overviews"
            :key="sp.sprint_id"
            class="rounded-lg border border-[var(--border-subtle)] p-4"
          >
            <div class="flex items-center justify-between">
              <span class="text-sm font-medium text-[var(--text-primary)]">{{ sp.sprint_name }}</span>
              <span class="text-xs text-[var(--text-tertiary)]">
                {{ sp.project_name }} · {{ t("workbench.daysRemaining", { days: sp.days_remaining }) }}
              </span>
            </div>
            <div class="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-[var(--surface-2)]">
              <div
                class="h-full rounded-full bg-[var(--brand-600)]"
                :style="{ width: `${Math.min(100, sp.progress)}%` }"
              />
            </div>
            <div class="mt-1 text-xs text-[var(--text-tertiary)]">
              {{ sp.progress }}% · {{ t("workbench.myItemsInSprint", { count: sp.my_issue_count }) }}
            </div>
          </div>
        </div>
      </section>

      <!-- 最近访问 -->
      <section v-if="summary.recent_items.length">
        <h2 class="mb-3 text-sm font-semibold text-[var(--text-secondary)]">{{ t("workbench.recentAccess") }}</h2>
        <div class="flex flex-wrap gap-2">
          <button
            v-for="r in summary.recent_items"
            :key="`${r.item_type}-${r.item_id}`"
            class="rounded-md border border-[var(--border-subtle)] px-3 py-1.5 text-sm text-[var(--text-secondary)] hover:bg-[var(--surface-2)] hover:border-[var(--brand-500)] hover:text-[var(--text-primary)] transition-colors"
            @click="openRecentItem(r)"
          >
            {{ r.title }}
          </button>
        </div>
      </section>
    </template>
  </div>
</template>
