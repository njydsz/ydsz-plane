<script setup lang="ts">
/**
 * 工作空间仪表盘 — 跨项目汇总：项目完成率对比 + 风险告警 + 仪表盘模板。
 * 数据来源：dashboardApi（工作空间级方法）。
 */
import { computed, onMounted, ref } from "vue";
import { useRoute } from "vue-router";

import {
  dashboardApi,
  type ProjectCompareItem,
  type RiskAlert,
} from "@/api/services/dashboard";
import { AppEmptyState, AppErrorState, AppSkeleton } from "@/components";
import { useTranslation } from "@/composables/useTranslation";

const { t } = useTranslation();
const route = useRoute();
const workspaceId = computed(() => Number(route.params.workspaceId ?? 0));

const loading = ref(true);
const error = ref("");
const compare = ref<ProjectCompareItem[]>([]);
const alerts = ref<RiskAlert[]>([]);

async function load() {
  if (!workspaceId.value) { loading.value = false; return; }
  loading.value = true;
  error.value = "";
  try {
    const [c, a] = await Promise.all([
      dashboardApi.getProjectCompare(workspaceId.value),
      dashboardApi.listWorkspaceAlerts(workspaceId.value),
    ]);
    compare.value = c ?? [];
    alerts.value = a ?? [];
  } catch (err: unknown) {
    error.value = err instanceof Error ? err.message : t("view.workspaceDashboard.loadFailed");
  } finally {
    loading.value = false;
  }
}

function severityLabel(s: RiskAlert["severity"]): string {
  const map: Record<string, string> = {
    info: t("view.workspaceDashboard.severityInfo"),
    low: t("view.workspaceDashboard.severityLow"),
    medium: t("view.workspaceDashboard.severityMedium"),
    high: t("view.workspaceDashboard.severityHigh"),
    critical: t("view.workspaceDashboard.severityCritical"),
  };
  return map[s] ?? s;
}

onMounted(load);
</script>

<template>
  <div class="space-y-6">
    <div class="flex items-center justify-between">
      <h1 class="text-2xl font-bold tracking-tight">{{ t("dashboard.title") }}</h1>
      <button class="text-sm text-[var(--brand-600)] hover:underline" @click="load">{{ t("workbench.refresh") }}</button>
    </div>

    <div v-if="loading" class="space-y-3">
      <AppSkeleton v-for="i in 4" :key="i" class="h-20 w-full" />
    </div>

    <AppErrorState v-else-if="error" :message="error" @retry="load" />

    <template v-else>
      <!-- 项目对比 -->
      <section>
        <h2 class="mb-3 text-sm font-semibold text-[var(--text-secondary)]">{{ t("view.workspaceDashboard.completionTitle") }}</h2>
        <AppEmptyState
          v-if="compare.length === 0"
          :title="t('view.workspaceDashboard.emptyCompareTitle')"
          :description="t('view.workspaceDashboard.emptyCompareDesc')"
        />
        <div v-else class="space-y-3">
          <div
            v-for="p in compare"
            :key="p.project_id"
            class="rounded-md border border-[var(--border-subtle)] p-4"
          >
            <div class="flex items-center justify-between">
              <div class="flex items-center gap-2">
                <span class="font-mono text-xs text-[var(--brand-600)]">{{ p.identifier }}</span>
                <span class="text-sm font-medium text-[var(--text-primary)]">{{ p.project_name }}</span>
              </div>
              <span class="text-sm font-medium text-[var(--text-primary)]">
                {{ Math.round(p.completion_rate * 100) }}%
              </span>
            </div>
            <div class="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-[var(--surface-2)]">
              <div
                class="h-full rounded-full bg-[var(--brand-600)]"
                :style="{ width: `${Math.min(100, p.completion_rate * 100)}%` }"
              />
            </div>
            <div class="mt-1 text-xs text-[var(--text-tertiary)]">
              {{ t("view.workspaceDashboard.statSummary", { done: p.done_issues, total: p.total_issues, defects: p.defect_count, sprints: p.active_sprint_count }) }}
            </div>
          </div>
        </div>
      </section>

      <!-- 风险告警 -->
      <section>
        <h2 class="mb-3 text-sm font-semibold text-[var(--text-secondary)]">{{ t("view.workspaceDashboard.alertsTitle") }}</h2>
        <AppEmptyState
          v-if="alerts.length === 0"
          :title="t('view.workspaceDashboard.emptyAlertTitle')"
          :description="t('view.workspaceDashboard.emptyAlertDesc')"
        />
        <div v-else class="space-y-2">
          <div
            v-for="a in alerts"
            :key="a.id"
            class="flex items-start gap-3 rounded-md border border-[var(--border-subtle)] px-4 py-3"
          >
            <span
              class="mt-1 h-2 w-2 shrink-0 rounded-full"
              :class="a.severity === 'critical' || a.severity === 'high'
                ? 'bg-[var(--danger)]'
                : a.severity === 'medium' ? 'bg-[var(--warning)]' : 'bg-[var(--text-tertiary)]'"
            />
            <div class="flex-1 min-w-0">
              <div class="text-sm font-medium text-[var(--text-primary)]">{{ a.title }}</div>
              <div class="mt-0.5 text-xs text-[var(--text-secondary)]">{{ a.description }}</div>
            </div>
            <span class="text-xs text-[var(--text-tertiary)]">{{ severityLabel(a.severity) }}</span>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>
