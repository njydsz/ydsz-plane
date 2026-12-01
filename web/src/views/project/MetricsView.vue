<script setup lang="ts">
/**
 * MetricsView — 效能度量仪表盘。
 *
 * 聚合 DORA 四指标 + 速度 + 前置时间 + 质量 + 资源负载，
 * 使用 Card Grid 展示，每个卡片含：标题、当前值、等级标签、趋势指标。
 *
 * 大厂对标：Linear 的 Insights、GitLab 的 Vortex 度量页、
 * 字节飞书的项目效能面板。原则是「一屏看全局、重点指标突出、异常红色预警」。
 */
import { computed, onMounted, ref, watch } from "vue";
import { useRoute } from "vue-router";
import VChart from "vue-echarts";
import { use } from "echarts/core";
import { BarChart, LineChart, ScatterChart } from "echarts/charts";
import {
  GridComponent,
  LegendComponent,
  MarkLineComponent,
  TitleComponent,
  TooltipComponent,
} from "echarts/components";
import { CanvasRenderer } from "echarts/renderers";
import type { EChartsOption } from "echarts";

import {
  metricsApi,
  type CFDDataPoint,
  type ControlChartResult,
  type DORAResult,
  type LeadTimeResult,
  type QualityMetrics,
  type ResourceLoadResult,
  type VelocityResult,
  type WeeklyThroughput,
} from "@/api/services/metrics";
import { AppBadge, AppCard, AppErrorState, AppLoadingState, AppPageContainer } from "@/components";
import { useWorkspaceContext } from "@/composables/useWorkspaceContext";
import { useTranslation } from "@/composables/useTranslation";

/* ---- ECharts 按需注册（tree-shaking） ---- */
use([
  BarChart,
  LineChart,
  ScatterChart,
  GridComponent,
  LegendComponent,
  MarkLineComponent,
  TitleComponent,
  TooltipComponent,
  CanvasRenderer,
]);

const route = useRoute();
const { wsId, ready } = useWorkspaceContext();
const { t } = useTranslation();

const projectId = computed(() => Number(route.params.projectId));

// -------- 状态 --------
const loading = ref(true);
const error = ref("");
const velocity = ref<VelocityResult | null>(null);
const leadTime = ref<LeadTimeResult | null>(null);
const quality = ref<QualityMetrics | null>(null);
const dora = ref<DORAResult | null>(null);
const resource = ref<ResourceLoadResult | null>(null);
const cfd = ref<CFDDataPoint[] | null>(null);
const controlChart = ref<ControlChartResult | null>(null);
const throughput = ref<WeeklyThroughput[] | null>(null);

// -------- DORA 等级 → variant 映射 --------
const levelVariant: Record<string, "success" | "info" | "warning" | "danger"> = {
  elite: "success",
  high: "info",
  medium: "warning",
  low: "danger",
};
const levelLabels = computed<Record<string, string>>(() => ({
  elite: t("metrics.view.level.elite"),
  high: t("metrics.view.level.high"),
  medium: t("metrics.view.level.medium"),
  low: t("metrics.view.level.low"),
}));

/** DORA 四指标展示行（标签 + 值 + 单位 + 等级）。 */
const doraMetrics = computed(() => {
  const d = dora.value;
  if (!d) return null;
  return [
    {
      key: "deployment_frequency",
      labelKey: "metrics.dora.deploymentFrequency",
      value: d.deployment_freq_per_day,
      unitKey: "metrics.view.unit.perDay",
      level: d.performance_level,
    },
    {
      key: "lead_time_for_changes",
      labelKey: "metrics.dora.leadTimeForChanges",
      value: d.lead_time_for_changes_hours,
      unitKey: "metrics.view.unit.hour",
      level: d.performance_level,
    },
    {
      key: "mean_time_to_restore",
      labelKey: "metrics.dora.timeToRestore",
      value: d.mttr_hours,
      unitKey: "metrics.view.unit.hour",
      level: d.performance_level,
    },
    {
      key: "change_failure_rate",
      labelKey: "metrics.dora.changeFailureRate",
      value: (d.change_failure_rate * 100).toFixed(1),
      unitKey: "metrics.view.unit.percent",
      level: d.performance_level,
    },
  ];
});

// --------
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const ws = wsId.value;
    const pid = projectId.value;

    const [v, lt, q, d, r, c, cc, tp] = await Promise.all([
      metricsApi.getVelocity(ws, pid).catch(() => null),
      metricsApi.getLeadTime(ws, pid).catch(() => null),
      metricsApi.getQuality(ws, pid).catch(() => null),
      metricsApi.getDORA(ws, pid).catch(() => null),
      metricsApi.getResourceLoad(ws, pid).catch(() => null),
      metricsApi.getCFD(ws, pid).catch(() => null),
      metricsApi.getControlChart(ws, pid).catch(() => null),
      metricsApi.getWeeklyThroughput(ws, pid).catch(() => null),
    ]);
    velocity.value = v;
    leadTime.value = lt;
    quality.value = q;
    dora.value = d;
    resource.value = r;
    cfd.value = c;
    controlChart.value = cc;
    throughput.value = tp;
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t("metrics.view.loadFailed");
  } finally {
    loading.value = false;
  }
}

onMounted(() => {
  if (ready.value) void load();
});
watch(ready, (r) => {
  if (r) void load();
});

/** 速度趋势方向：最近迭代 vs 平均 */
const velocityTrend = computed(() => {
  if (!velocity.value || velocity.value.trend.length === 0) return null;
  const latest = velocity.value.trend[velocity.value.trend.length - 1];
  const diff = latest.completed_count - velocity.value.average;
  return { latest: latest.completed_count, diff, average: velocity.value.average };
});

/** 前置时间天数（p50） */
const leadTimeDays = computed(() => {
  if (!leadTime.value) return null;
  return (leadTime.value.percentiles.p50_hours / 24).toFixed(1);
});

/** 质量综合评分（简化的启发式：0-100） */
const qualityScore = computed(() => {
  if (!quality.value) return null;
  // 缺陷密度越低越好（上限 5 个/百点），逃逸率越低越好，重开率越低越好
  const densityScore = Math.max(0, 100 - quality.value.defect_density * 20);
  const escapeScore = Math.max(0, 100 - quality.value.escape_rate * 100);
  const reopenScore = Math.max(0, 100 - quality.value.reopen_rate * 100);
  return Math.round((densityScore + escapeScore + reopenScore) / 3);
});

/* ================= 分析图（CFD / 控制图 / 周吞吐量） ================= */

/** CFD 累积流图：按状态组堆叠面积，直观反映在制品积压与交付趋势。 */
const cfdOption = computed<EChartsOption>(() => {
  const points = cfd.value ?? [];
  const dates = points.map((p) => p.date);
  const series = [
    { name: t("metrics.view.status.done"), key: "done" as const, color: "var(--success-500)" },
    { name: t("metrics.view.status.inProgress"), key: "in_progress" as const, color: "var(--warning-500)" },
    { name: t("metrics.view.status.todo"), key: "todo" as const, color: "var(--brand-200)" },
    { name: t("metrics.view.status.backlog"), key: "backlog" as const, color: "var(--brand-200)" },
    { name: t("metrics.view.status.cancelled"), key: "cancelled" as const, color: "var(--text-tertiary)" },
  ];
  return {
    backgroundColor: "transparent",
    tooltip: { trigger: "axis" },
    legend: { bottom: 0 },
    grid: { left: 8, right: 16, top: 24, bottom: 40, containLabel: true },
    xAxis: { type: "category", data: dates, boundaryGap: false },
    yAxis: { type: "value", minInterval: 1 },
    series: series.map((s) => ({
      name: s.name,
      type: "line",
      stack: "cfd",
      smooth: true,
      showSymbol: false,
      areaStyle: { opacity: 0.75 },
      lineStyle: { width: 1.5 },
      itemStyle: { color: s.color },
      emphasis: { focus: "series" },
      data: points.map((p) => p[s.key]),
    })),
  };
});

/** 前置时间控制图：散点（单个需求/任务/缺陷）+ P50/P85/P95/UCL 参考线 + 7 点移动均线。 */
const controlChartOption = computed<EChartsOption>(() => {
  const cc = controlChart.value;
  if (!cc) return {};
  const days = cc.points.map((p) => p.date);
  const ma = cc.moving_avg_7d.map((m) => m.value);
  const lines = [
    { label: `P50 ${cc.p50.toFixed(1)}d`, value: cc.p50, color: "var(--brand-500)" },
    { label: `P85 ${cc.p85.toFixed(1)}d`, value: cc.p85, color: "var(--brand-500)" },
    { label: `P95 ${cc.p95.toFixed(1)}d`, value: cc.p95, color: "var(--danger-500)" },
    { label: `UCL ${cc.upper_control_limit.toFixed(1)}d`, value: cc.upper_control_limit, color: "var(--warning-500)" },
  ];
  return {
    backgroundColor: "transparent",
    tooltip: {
      trigger: "item",
      formatter: (p: any) =>
        `${p.marker}${p.name}: <b>${Number(p.value[1]).toFixed(1)}${t("metrics.view.dayShort")}</b>`,
    },
    legend: { bottom: 0 },
    grid: { left: 8, right: 16, top: 24, bottom: 40, containLabel: true },
    xAxis: { type: "category", data: days },
    yAxis: { type: "value", name: t("metrics.view.controlYAxis") },
    series: [
      {
        name: t("metrics.view.controlSeries"),
        type: "scatter",
        symbolSize: 7,
        itemStyle: { color: "var(--text-tertiary)", opacity: 0.75 },
        data: cc.points.map((p, i) => [days[i], p.lead_days]),
      },
      {
        name: t("metrics.view.movingAvg"),
        type: "line",
        smooth: true,
        showSymbol: false,
        lineStyle: { width: 2, color: "var(--warning-500)" },
        data: ma,
        z: 3,
      },
      ...lines.map((l) => ({
        name: l.label,
        type: "line" as const,
        markLine: {
          silent: true,
          symbol: "none" as const,
          label: { formatter: l.label, position: "insideEndTop" as const },
          lineStyle: { type: "dashed" as const, color: l.color },
          data: [{ yAxis: l.value }],
        },
        data: [] as number[],
      })),
    ],
  };
});

/** 周吞吐量：柱（完成需求数）+ 线（完成故事点）双轴组合。 */
const throughputOption = computed<EChartsOption>(() => {
  const rows = throughput.value ?? [];
  const labels = rows.map((r) => r.week_start.slice(5));
  return {
    backgroundColor: "transparent",
    tooltip: { trigger: "axis" },
    legend: { bottom: 0 },
    grid: { left: 8, right: 8, top: 24, bottom: 40, containLabel: true },
    xAxis: { type: "category", data: labels },
    yAxis: [
      { type: "value", name: t("metrics.view.yAxisIssues"), minInterval: 1 },
      { type: "value", name: t("metrics.view.yAxisPoints"), splitLine: { show: false } },
    ],
    series: [
      {
        name: t("metrics.view.seriesCompletedIssues"),
        type: "bar",
        barMaxWidth: 28,
        itemStyle: { color: "var(--brand-500)", borderRadius: [4, 4, 0, 0] },
        data: rows.map((r) => r.completed),
      },
      {
        name: t("metrics.view.seriesCompletedPoints"),
        type: "line",
        yAxisIndex: 1,
        smooth: true,
        showSymbol: false,
        lineStyle: { width: 2, color: "var(--warning-500)" },
        itemStyle: { color: "var(--warning-500)" },
        data: rows.map((r) => r.points),
      },
    ],
  };
});
</script>

<template>
  <AppLoadingState v-if="loading" :text="t('metrics.view.loading')" />
  <AppErrorState v-else-if="error" :message="error" @retry="load" />
  <AppPageContainer v-else max="1100px">
    <div class="metrics-dashboard">
    <header class="metrics-dashboard__header">
      <h1>{{ t("metrics.title") }}</h1>
      <p class="subtitle">{{ t("metrics.view.subtitle") }}</p>
    </header>

    <!-- 无数据空态 -->
    <AppEmptyState
      v-if="!dora && !velocity && !leadTime && !quality && !resource"
      scenario="analytics"
      :cta-text="''"
      class="metrics-empty"
    />

    <!-- DORA 四指标 -->
    <template v-else>
      <section v-if="doraMetrics" class="card-grid card-grid--dora">
      <AppCard
        v-for="(metric, index) in doraMetrics"
        :key="metric.key + index"
        class="metric-card"
        padding="sm"
      >
        <div class="metric-card__header">
          <span class="metric-card__title">{{ t(metric.labelKey) }}</span>
          <AppBadge :variant="levelVariant[metric.level]">
            {{ levelLabels[metric.level] }}
          </AppBadge>
        </div>
        <div class="metric-card__value">
          {{ metric.value }}
          <span class="metric-card__unit">{{ t(metric.unitKey) }}</span>
        </div>
      </AppCard>
    </section>

    <!-- 速度 + 前置时间 + 质量 -->
    <section class="card-grid card-grid--secondary">
      <!-- 平均速度 -->
      <AppCard v-if="velocityTrend" class="metric-card" padding="sm">
        <div class="metric-card__header">
          <span class="metric-card__title">{{ t("metrics.view.velocityTitle") }}</span>
          <AppBadge v-if="velocityTrend.diff > 0" variant="success">{{ t("metrics.view.aboveAverage") }}</AppBadge>
          <AppBadge v-else-if="velocityTrend.diff < 0" variant="warning">{{ t("metrics.view.belowAverage") }}</AppBadge>
        </div>
        <div class="metric-card__value">
          {{ velocityTrend.latest }}
          <span class="metric-card__unit">{{ t("metrics.view.unit.pointPerSprint") }}</span>
        </div>
        <div class="metric-card__sub">
          {{ t("metrics.view.velocitySub", { avg: velocityTrend.average.toFixed(1), count: velocity?.sprint_count ?? 0 }) }}
        </div>
      </AppCard>

      <!-- 前置时间 -->
      <AppCard v-if="leadTimeDays" class="metric-card" padding="sm">
        <div class="metric-card__header">
          <span class="metric-card__title">{{ t("metrics.view.leadTimeTitle") }}</span>
        </div>
        <div class="metric-card__value">
          {{ leadTimeDays }}
          <span class="metric-card__unit">{{ t("metrics.view.unit.day") }}</span>
        </div>
        <div class="metric-card__sub">
          {{ t("metrics.view.leadTimeSub", {
            p85: (leadTime!.percentiles.p85_hours / 24).toFixed(1),
            p95: (leadTime!.percentiles.p95_hours / 24).toFixed(1),
          }) }}
        </div>
      </AppCard>

      <!-- 质量综合 -->
      <AppCard v-if="qualityScore !== null" class="metric-card" padding="sm">
        <div class="metric-card__header">
          <span class="metric-card__title">{{ t("metrics.view.qualityTitle") }}</span>
          <AppBadge :variant="qualityScore >= 80 ? 'success' : qualityScore >= 60 ? 'warning' : 'danger'">
            {{ qualityScore >= 80 ? t("metrics.view.qualityGood") : qualityScore >= 60 ? t("metrics.view.qualityFair") : t("metrics.view.qualityPoor") }}
          </AppBadge>
        </div>
        <div class="metric-card__value">
          {{ qualityScore }}
          <span class="metric-card__unit">{{ t("metrics.view.unit.of100") }}</span>
        </div>
        <div class="metric-card__sub">
          {{ t("metrics.view.qualitySub", {
            density: quality!.defect_density,
            rate: (quality!.escape_rate * 100).toFixed(0),
          }) }}
        </div>
      </AppCard>

      <!-- 资源负载 -->
      <AppCard v-if="resource" class="metric-card" padding="sm">
        <div class="metric-card__header">
          <span class="metric-card__title">{{ t("metrics.view.wipTitle") }}</span>
        </div>
        <div class="metric-card__value">
          {{ resource.active_wip }}
          <span class="metric-card__unit">{{ t("metrics.view.wipUnit") }}</span>
        </div>
        <div class="metric-card__sub">
          {{ t("metrics.view.wipSub", { total: resource.total_started_issues }) }}
        </div>
      </AppCard>
    </section>

    <!-- ===== 分析图：CFD / 控制图 / 周吞吐量 ===== -->
    <section v-if="cfd" class="chart-block">
      <AppCard padding="sm">
        <div class="chart-block__header">
          <span>{{ t("metrics.view.cfdTitle") }}</span>
          <span class="chart-block__hint">{{ t("metrics.view.cfdHint") }}</span>
        </div>
        <VChart class="analytics-chart" :option="cfdOption" autoresize />
      </AppCard>
    </section>

    <section v-if="controlChart" class="chart-block">
      <AppCard padding="sm">
        <div class="chart-block__header">
          <span>{{ t("metrics.view.controlTitle") }}</span>
          <span class="chart-block__hint">{{ t("metrics.view.controlHint") }}</span>
        </div>
        <VChart class="analytics-chart" :option="controlChartOption" autoresize />
      </AppCard>
    </section>

    <section v-if="throughput?.length" class="chart-block">
      <AppCard padding="sm">
        <div class="chart-block__header">
          <span>{{ t("metrics.view.throughputTitle") }}</span>
          <span class="chart-block__hint">{{ t("metrics.view.throughputHint") }}</span>
        </div>
        <VChart class="analytics-chart" :option="throughputOption" autoresize />
      </AppCard>
    </section>
    </template>
    </div>
  </AppPageContainer>
</template>

<style scoped>
.metrics-dashboard {
  
  
}

.metrics-dashboard__header {
  margin-bottom: 24px;
}

.metrics-dashboard__header h1 {
  font-size: 22px;
  font-weight: 600;
  margin: 0;
}

.subtitle {
  color: var(--text-tertiary);
  font-size: 13px;
  margin-top: 4px;
}

/* ===== Card Grid ===== */
.card-grid {
  display: grid;
  gap: 16px;
  margin-bottom: 24px;
}

.card-grid--dora {
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
}

.card-grid--secondary {
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
}

/* ===== Metric Card ===== */
.metric-card__header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.metric-card__title {
  font-size: 13px;
  color: var(--text-secondary);
  font-weight: 500;
}

.metric-card__value {
  font-size: 28px;
  font-weight: 700;
  color: var(--text-primary);
  line-height: 1.2;
}

.metric-card__unit {
  font-size: 13px;
  font-weight: 400;
  color: var(--text-tertiary);
  margin-left: 4px;
}

.metric-card__sub {
  font-size: 12px;
  color: var(--text-tertiary);
  margin-top: 8px;
}

/* ===== 分析图区块 ===== */
.chart-block {
  margin-bottom: 24px;
}

.chart-block__header {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  font-size: 14px;
  font-weight: 600;
  color: var(--text-primary);
}

.chart-block__hint {
  font-size: 12px;
  font-weight: 400;
  color: var(--text-tertiary);
}

.analytics-chart {
  width: 100%;
  height: 320px;
  margin-top: 8px;
}

.empty {
  text-align: center;
  padding: 64px 0;
  color: var(--text-tertiary);
  font-size: 14px;
}
</style>
