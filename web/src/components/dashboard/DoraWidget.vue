<script setup lang="ts">
/**
 * DoraWidget — 研发效能（DORA）四指标。
 *
 * 数据由组件自行从 metricsApi.getDORA 拉取（与 MetricsView 共用同一后端接口），
 * 展示部署频率 / 变更前置时间 / 变更失败率 / 故障恢复时间 四个指标数字与效能等级。
 */
import { computed, onMounted, ref } from "vue";
import { metricsApi, type DORAResult } from "@/api/services/metrics";
import { useTranslation } from "@/composables/useTranslation";

const { t } = useTranslation();

const props = defineProps<{
  wsId?: number;
  projectId?: number;
  config?: Record<string, any>;
}>();

const loading = ref(true);
const error = ref("");
const dora = ref<DORAResult | null>(null);

const levelVariant: Record<string, string> = {
  elite: "dora-level--elite",
  high: "dora-level--high",
  medium: "dora-level--medium",
  low: "dora-level--low",
};
const levelLabels = computed<Record<string, string>>(() => ({
  elite: t("dashboard.widget.dora.level.elite"),
  high: t("dashboard.widget.dora.level.high"),
  medium: t("dashboard.widget.dora.level.medium"),
  low: t("dashboard.widget.dora.level.low"),
}));

async function load() {
  if (!props.wsId || !props.projectId) {
    loading.value = false;
    return;
  }
  loading.value = true;
  error.value = "";
  try {
    dora.value = await metricsApi.getDORA(props.wsId, props.projectId);
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t("common.loadFailed");
  } finally {
    loading.value = false;
  }
}

function fmt(n: number, digits = 2): string {
  return Number.isFinite(n) ? n.toFixed(digits) : "0";
}

onMounted(load);
</script>

<template>
  <div class="dora-widget">
    <div v-if="loading" class="dora-widget__hint">{{ t("common.loading") }}</div>
    <div v-else-if="error" class="dora-widget__hint dora-widget__hint--error">{{ error }}</div>
    <template v-else-if="dora">
      <div class="dora-widget__level">
        <span class="dora-widget__level-label">{{ t("dashboard.widget.dora.levelLabel") }}</span>
        <span class="dora-level" :class="levelVariant[dora.performance_level] ?? levelVariant.low">
          {{ levelLabels[dora.performance_level] ?? dora.performance_level }}
        </span>
      </div>
      <div class="dora-widget__grid">
        <div class="dora-stat">
          <span class="dora-stat__label">{{ t("dashboard.widget.dora.deploymentFreq") }}</span>
          <span class="dora-stat__value">{{ fmt(dora.deployment_freq_per_day) }}<small>{{ t("dashboard.widget.dora.freqUnit") }}</small></span>
        </div>
        <div class="dora-stat">
          <span class="dora-stat__label">{{ t("dashboard.widget.dora.leadTime") }}</span>
          <span class="dora-stat__value">{{ fmt(dora.lead_time_for_changes_hours) }}<small>{{ t("dashboard.widget.dora.hourUnit") }}</small></span>
        </div>
        <div class="dora-stat">
          <span class="dora-stat__label">{{ t("dashboard.widget.dora.failureRate") }}</span>
          <span class="dora-stat__value">{{ (dora.change_failure_rate * 100).toFixed(1) }}<small>{{ t("dashboard.widget.dora.percentUnit") }}</small></span>
        </div>
        <div class="dora-stat">
          <span class="dora-stat__label">{{ t("dashboard.widget.dora.mttr") }}</span>
          <span class="dora-stat__value">{{ fmt(dora.mttr_hours) }}<small>{{ t("dashboard.widget.dora.hourUnit") }}</small></span>
        </div>
      </div>
    </template>
    <div v-else class="dora-widget__hint">{{ t("dashboard.widget.dora.empty") }}</div>
  </div>
</template>

<style scoped>
.dora-widget {
  display: flex;
  flex-direction: column;
  gap: 10px;
  height: 100%;
}

.dora-widget__hint {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 100%;
  font-size: 13px;
  color: var(--text-tertiary);
}

.dora-widget__hint--error {
  color: var(--danger-500);
}

.dora-widget__level {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.dora-widget__level-label {
  font-size: 12px;
  color: var(--text-tertiary);
}

.dora-level {
  padding: 2px 10px;
  border-radius: 12px;
  font-size: 11px;
  font-weight: 500;
}

.dora-level--elite {
  background: var(--success-50);
  color: var(--success-600);
}

.dora-level--high {
  background: var(--brand-50);
  color: var(--brand-600);
}

.dora-level--medium {
  background: var(--warning-50);
  color: var(--warning-600);
}

.dora-level--low {
  background: var(--danger-50);
  color: var(--danger-600);
}

.dora-widget__grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 8px;
}

.dora-stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 10px;
  border-radius: var(--radius-sm, 6px);
  background: var(--surface-2);
}

.dora-stat__label {
  font-size: 11px;
  color: var(--text-tertiary);
}

.dora-stat__value {
  font-size: 18px;
  font-weight: 600;
  color: var(--text-primary);
}

.dora-stat__value small {
  font-size: 11px;
  font-weight: 400;
  color: var(--text-tertiary);
  margin-left: 2px;
}
</style>
