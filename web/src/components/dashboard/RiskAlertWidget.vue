<script setup lang="ts">
/**
 * RiskAlertWidget - 风险告警卡片列表。
 * severity 颜色映射：critical -> red, high -> orange, medium -> yellow, low -> blue, info -> gray。
 * 右上角 resolve 按钮。
 */
import { computed } from "vue";
import type { RiskAlert } from "@/api/services/dashboard";
import { formatRelativeTime } from "@/lib/formatTime";
import { useTranslation } from "@/composables/useTranslation";

const { t } = useTranslation();

const props = defineProps<{
  /** 告警列表 */
  data?: RiskAlert[];
  /** 兼容外部传入 alerts 形式 */
  alerts?: RiskAlert[];
}>();

const emit = defineEmits<{
  resolve: [alertId: number];
}>();

const alertList = computed(() => props.data ?? props.alerts ?? []);

function severityClass(severity: RiskAlert["severity"]): string {
  return `alert-card--${severity}`;
}

function severityLabel(severity: RiskAlert["severity"]): string {
  const map: Record<string, string> = {
    critical: t("dashboard.widget.riskAlert.severity.critical"),
    high: t("dashboard.widget.riskAlert.severity.high"),
    medium: t("dashboard.widget.riskAlert.severity.medium"),
    low: t("dashboard.widget.riskAlert.severity.low"),
    info: t("dashboard.widget.riskAlert.severity.info"),
  };
  return map[severity] ?? severity;
}
</script>

<template>
  <div class="risk-alerts">
    <div v-if="alertList.length" class="risk-alerts__list">
      <div
        v-for="alert in alertList"
        :key="alert.id"
        class="alert-card"
        :class="[
          severityClass(alert.severity),
          { 'alert-card--resolved': alert.is_resolved },
        ]"
      >
        <div class="alert-card__header">
          <span
            class="alert-card__severity"
            :class="`severity-badge--${alert.severity}`"
          >
            {{ severityLabel(alert.severity) }}
          </span>
          <span class="alert-card__title">{{ alert.title }}</span>
          <button
            v-if="!alert.is_resolved"
            class="alert-card__resolve"
            type="button"
            :title="t('dashboard.widget.riskAlert.resolveTitle')"
            @click="emit('resolve', alert.id)"
          >
            {{ t("dashboard.widget.riskAlert.resolve") }}
          </button>
          <span v-else class="alert-card__resolved-tag">{{ t("dashboard.widget.riskAlert.resolved") }}</span>
        </div>
        <p class="alert-card__desc">{{ alert.description }}</p>
        <span class="alert-card__time">{{ formatRelativeTime(alert.created_at) }}</span>
      </div>
    </div>
    <div v-else class="risk-alerts__empty">{{ t("dashboard.widget.riskAlert.empty") }}</div>
  </div>
</template>

<style scoped>
.risk-alerts {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.risk-alerts__list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.alert-card {
  padding: 12px;
  border-radius: var(--radius-sm, 6px);
  border: 1px solid var(--border-subtle);
  background: var(--surface-1);
  transition: opacity 0.2s;
}

.alert-card--resolved {
  opacity: 0.55;
}

.alert-card--critical {
  border-left: 3px solid var(--danger-500);
}

.alert-card--high {
  border-left: 3px solid var(--warning-500);
}

.alert-card--medium {
  border-left: 3px solid var(--priority-medium);
}

.alert-card--low {
  border-left: 3px solid var(--info-500);
}

.alert-card--info {
  border-left: 3px solid var(--text-tertiary);
}

.alert-card__header {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
}

.alert-card__severity {
  flex-shrink: 0;
  font-size: 10px;
  font-weight: 600;
  padding: 2px 6px;
  border-radius: 3px;
}

.severity-badge--critical {
  background: var(--danger-50);
  color: var(--danger-600);
}

.severity-badge--high {
  background: var(--warning-50);
  color: var(--warning-600);
}

.severity-badge--medium {
  background: var(--warning-50);
  color: var(--warning-500);
}

.severity-badge--low {
  background: var(--info-50);
  color: var(--info-500);
}

.severity-badge--info {
  background: var(--surface-3);
  color: var(--text-tertiary);
}

.alert-card__title {
  font-size: 13px;
  font-weight: 500;
  color: var(--text-primary);
  flex: 1;
}

.alert-card__resolve {
  flex-shrink: 0;
  background: none;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm, 6px);
  padding: 2px 10px;
  font-size: 11px;
  color: var(--text-secondary);
  cursor: pointer;
  font-family: inherit;
  transition: background 0.15s, border-color 0.15s, color 0.15s;
}

.alert-card__resolve:hover {
  background: var(--success-50);
  border-color: var(--success-500);
  color: var(--success-600);
}

.alert-card__resolved-tag {
  font-size: 11px;
  color: var(--text-tertiary);
}

.alert-card__desc {
  margin: 4px 0;
  font-size: 12px;
  color: var(--text-secondary);
  line-height: 1.5;
}

.alert-card__time {
  font-size: 11px;
  color: var(--text-tertiary);
}

.risk-alerts__empty {
  padding: 24px 0;
  text-align: center;
  color: var(--text-tertiary);
  font-size: 13px;
}
</style>
