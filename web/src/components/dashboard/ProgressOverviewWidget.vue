<script setup lang="ts">
/**
 * ProgressOverviewWidget — 4 个统计卡片（总数/已完成/进行中/完成率）。
 * 底部展示 overdue/blocked/active 警示徽章。
 */
import type { ProgressOverviewData } from "@/api/services/dashboard";
import { useTranslation } from "@/composables/useTranslation";

const { t } = useTranslation();

defineProps<{
  data?: ProgressOverviewData;
}>();

function formatRate(n: number): string {
  return (n * 100).toFixed(1) + "%";
}
</script>

<template>
  <div class="progress-overview">
    <div class="progress-overview__grid">
      <div class="stat-card stat-card--total">
        <span class="stat-card__label">{{ t("dashboard.widget.progressOverview.total") }}</span>
        <span class="stat-card__value">{{ data?.total_issues ?? 0 }}</span>
      </div>
      <div class="stat-card stat-card--done">
        <span class="stat-card__label">{{ t("dashboard.widget.progressOverview.done") }}</span>
        <span class="stat-card__value">{{ data?.done_issues ?? 0 }}</span>
      </div>
      <div class="stat-card stat-card--in-progress">
        <span class="stat-card__label">{{ t("dashboard.widget.progressOverview.inProgress") }}</span>
        <span class="stat-card__value">{{ data?.in_progress ?? 0 }}</span>
      </div>
      <div class="stat-card stat-card--rate">
        <span class="stat-card__label">{{ t("dashboard.widget.progressOverview.completionRate") }}</span>
        <span class="stat-card__value">{{ data ? formatRate(data.completion_rate) : "0%" }}</span>
      </div>
    </div>

    <div v-if="data" class="progress-overview__badges">
      <span v-if="data.overdue_issues > 0" class="badge badge--danger">
        {{ t("dashboard.widget.progressOverview.overdueBadge", { count: data.overdue_issues }) }}
      </span>
      <span v-if="data.blocked_issues > 0" class="badge badge--warning">
        {{ t("dashboard.widget.progressOverview.blockedBadge", { count: data.blocked_issues }) }}
      </span>
      <span v-if="data.active_sprints > 0" class="badge badge--info">
        {{ t("dashboard.widget.progressOverview.activeSprints", { count: data.active_sprints }) }}
      </span>
    </div>
  </div>
</template>

<style scoped>
.progress-overview {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.progress-overview__grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 8px;
}

.stat-card {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px;
  border-radius: var(--radius-sm, 6px);
  background: var(--surface-2);
}

.stat-card__label {
  font-size: 12px;
  color: var(--text-tertiary);
}

.stat-card__value {
  font-size: 22px;
  font-weight: 600;
  color: var(--text-primary);
}

.stat-card--done .stat-card__value {
  color: var(--success-500);
}

.stat-card--in-progress .stat-card__value {
  color: var(--brand-500);
}

.progress-overview__badges {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 10px;
  border-radius: 12px;
  font-size: 11px;
  font-weight: 500;
}

.badge--danger {
  background: var(--danger-50);
  color: var(--danger-600);
}

.badge--warning {
  background: var(--warning-50);
  color: var(--warning-600);
}

.badge--info {
  background: var(--brand-50);
  color: var(--brand-600);
}
</style>
