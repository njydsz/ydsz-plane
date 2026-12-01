<script setup lang="ts">
/**
 * DefectAnalyticsView — 项目缺陷分析报表页。
 *
 * 对标 Jira Issue Statistics / Plane Analytics / Linear Insights。
 * 提供多维度交叉分析：严重程度、发现阶段、模块、根因、缺陷龄、趋势。
 * 纯只读视图，所有数据由后端聚合接口一次性返回。
 */
import { computed, onMounted, ref, watch } from "vue";
import { useRoute } from "vue-router";
import type { EChartsCoreOption } from "echarts";

import { defectAnalyticsApi, SEVERITY_LABELS, PHASE_LABELS } from "@/api/services/defectAnalytics";
import type { DefectAnalytics, SeverityCount, PhaseCount, ModuleCount, RootCauseCount, AgeBucket, TrendPoint, DefectAgeAnalysis, DefectAgeStat, RootCauseAnalysis, RootCauseStat } from "@/api/services/defectAnalytics";
import { useWorkspaceStore } from "@/stores/workspace";
import { AppButton, AppEmptyState, AppErrorState, AppLoadingState, AppPageContainer } from "@/components";
import ChartWidget from "@/components/dashboard/ChartWidget.vue";
import { toast } from "@/lib/toast";
import { useTranslation } from "@/composables/useTranslation";

const route = useRoute();
const { t } = useTranslation();
const wsStore = useWorkspaceStore();

const projectId = computed(() => Number(route.params.projectId));
const wsId = computed(() => wsStore.current?.id ?? 0);

const loading = ref(true);
const error = ref("");
const analytics = ref<DefectAnalytics | null>(null);
const defectAge = ref<DefectAgeAnalysis | null>(null);
const rootCause = ref<RootCauseAnalysis | null>(null);

/** 时间范围快捷选项 */
const TIME_RANGES = [
  { value: "30d", labelKey: "view.defectAnalytics.range30" },
  { value: "90d", labelKey: "view.defectAnalytics.range90" },
  { value: "180d", labelKey: "view.defectAnalytics.range180" },
  { value: "all", labelKey: "view.defectAnalytics.rangeAll" },
];

function getDateRange(range: string): { from?: string; to?: string } {
  if (range === "all") return {};
  const days = parseInt(range.replace("d", ""), 10);
  const to = new Date();
  const from = new Date(Date.now() - days * 86400000);
  return {
    from: from.toISOString().slice(0, 10),
    to: to.toISOString().slice(0, 10),
  };
}

const selectedRange = ref("90d");
const dateFrom = ref<string | undefined>();
const dateTo = ref<string | undefined>();

function setRange(range: string) {
  selectedRange.value = range;
  const { from, to } = getDateRange(range);
  dateFrom.value = from;
  dateTo.value = to;
  void load();
}

async function load() {
  if (!wsId.value) return;
  loading.value = true;
  error.value = "";
  try {
    const [a, da, rc] = await Promise.all([
      defectAnalyticsApi.getAnalytics(wsId.value, projectId.value, {
        date_from: dateFrom.value,
        date_to: dateTo.value,
      }),
      defectAnalyticsApi.getDefectAge(wsId.value, projectId.value, {
        date_from: dateFrom.value,
        date_to: dateTo.value,
      }),
      defectAnalyticsApi.getRootCause(wsId.value, projectId.value, {
        date_from: dateFrom.value,
        date_to: dateTo.value,
      }),
    ]);
    analytics.value = a;
    defectAge.value = da;
    rootCause.value = rc;
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t("view.defectAnalytics.loadFailed");
  } finally {
    loading.value = false;
  }
}

async function handleExport() {
  if (!wsId.value) return;
  try {
    const blob = await defectAnalyticsApi.exportDefects(wsId.value, projectId.value, {
      date_from: dateFrom.value,
      date_to: dateTo.value,
    });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `defect-analytics-${projectId.value}-${Date.now()}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  } catch {
    toast.error(t("view.defectAnalytics.exportFailed"));
  }
}

onMounted(() => {
  setRange("90d");
});

watch([wsId], () => {
  if (wsId.value) setRange(selectedRange.value);
});

// --- 图表构造函数 ---

const SEVERITY_COLORS = ["var(--danger-500)", "var(--warning-500)", "var(--warning-500)", "var(--warning-500)", "var(--success-500)"];

function severityChartOption(data: SeverityCount[]): EChartsCoreOption {
  if (!data.length) return emptyChartOption();
  return {
    tooltip: { trigger: "item", formatter: "{b}: {c} ({d}%)" },
    legend: { orient: "horizontal", bottom: 0, textStyle: { color: "var(--text-secondary)", fontSize: 12 } },
    series: [{
      type: "pie",
      radius: ["35%", "65%"],
      center: ["50%", "42%"],
      itemStyle: { borderRadius: 4, borderColor: "var(--surface-1)", borderWidth: 2 },
      label: { show: false },
      data: data.map((d, i) => ({
        name: d.label || SEVERITY_LABELS[d.severity] || `L${d.severity}`,
        value: d.count,
        itemStyle: { color: SEVERITY_COLORS[i % SEVERITY_COLORS.length] },
      })),
    }],
  };
}

function phaseChartOption(data: PhaseCount[]): EChartsCoreOption {
  if (!data.length) return emptyChartOption();
  return {
    tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
    grid: { left: 90, right: 24, top: 16, bottom: 24 },
    xAxis: { type: "value", axisLabel: { color: "var(--text-secondary)" } },
    yAxis: {
      type: "category",
      data: data.map((d) => PHASE_LABELS[d.phase] || d.phase),
      axisLabel: { color: "var(--text-secondary)" },
    },
    series: [{
      type: "bar",
      data: data.map((d) => d.count),
      itemStyle: { color: "var(--chart-1)", borderRadius: [0, 4, 4, 0] },
      barWidth: 16,
    }],
  };
}

function moduleChartOption(data: ModuleCount[]): EChartsCoreOption {
  if (!data.length) return emptyChartOption();
  return {
    tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
    grid: { left: 90, right: 24, top: 16, bottom: 24 },
    xAxis: { type: "value", axisLabel: { color: "var(--text-secondary)" } },
    yAxis: {
      type: "category",
      data: data.map((d) => d.module_name || t("view.defectAnalytics.unclassified")),
      axisLabel: { color: "var(--text-secondary)" },
    },
    series: [{
      type: "bar",
      data: data.map((d) => d.count),
      itemStyle: { color: "var(--chart-2)", borderRadius: [0, 4, 4, 0] },
      barWidth: 16,
    }],
  };
}

function rootCauseChartOption(data: RootCauseCount[]): EChartsCoreOption {
  if (!data.length) return emptyChartOption();
  return {
    tooltip: { trigger: "item", formatter: "{b}: {c} ({d}%)" },
    legend: { orient: "horizontal", bottom: 0, textStyle: { color: "var(--text-secondary)", fontSize: 12 } },
    series: [{
      type: "pie",
      radius: ["35%", "65%"],
      center: ["50%", "42%"],
      itemStyle: { borderRadius: 4, borderColor: "var(--surface-1)", borderWidth: 2 },
      label: { show: false },
      data: data.map((d, i) => ({
        name: d.root_cause || t("view.defectAnalytics.unclassified"),
        value: d.count,
        itemStyle: { color: `var(--chart-${(i % 6) + 1})` },
      })),
    }],
  };
}

function ageChartOption(data: AgeBucket[]): EChartsCoreOption {
  if (!data.length) return emptyChartOption();
  return {
    tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
    grid: { left: 40, right: 24, top: 16, bottom: 32 },
    xAxis: {
      type: "category",
      data: data.map((d) => d.range),
      axisLabel: { color: "var(--text-secondary)", fontSize: 11 },
    },
    yAxis: { type: "value", axisLabel: { color: "var(--text-secondary)" } },
    series: [{
      type: "bar",
      data: data.map((d) => d.count),
      itemStyle: { color: "var(--chart-3)", borderRadius: [4, 4, 0, 0] },
      barWidth: "60%",
    }],
  };
}

function trendChartOption(data: TrendPoint[]): EChartsCoreOption {
  if (!data.length) return emptyChartOption();
  return {
    tooltip: { trigger: "axis" },
    legend: {
      data: [t("view.defectAnalytics.newLabel"), t("view.defectAnalytics.resolvedLabel")],
      top: 0,
      textStyle: { color: "var(--text-secondary)" },
    },
    grid: { left: 40, right: 24, top: 32, bottom: 32 },
    xAxis: {
      type: "category",
      boundaryGap: false,
      data: data.map((d) => d.date.slice(5)),
      axisLabel: { color: "var(--text-secondary)", fontSize: 11 },
    },
    yAxis: { type: "value", axisLabel: { color: "var(--text-secondary)" } },
    series: [
      { name: t("view.defectAnalytics.newLabel"), type: "line", smooth: true, data: data.map((d) => d.opened), itemStyle: { color: "var(--danger-500)" }, areaStyle: { opacity: 0.1 } },
      { name: t("view.defectAnalytics.resolvedLabel"), type: "line", smooth: true, data: data.map((d) => d.resolved), itemStyle: { color: "var(--success-500)" }, areaStyle: { opacity: 0.1 } },
    ],
  };
}

function emptyChartOption(): EChartsCoreOption {
  return {
    title: { text: t("view.defectAnalytics.emptyChart"), left: "center", top: "center", textStyle: { color: "var(--text-tertiary)", fontSize: 13 } },
  };
}

// --- 新增图表 ---

function defectAgeChartOption(data: DefectAgeStat[]): EChartsCoreOption {
  if (!data.length) return emptyChartOption();
  return {
    tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
    legend: {
      data: [
        t("view.defectAnalytics.minDays"),
        t("view.defectAnalytics.avgDays"),
        t("view.defectAnalytics.maxDays"),
        t("view.defectAnalytics.medianDays"),
      ],
      top: 0,
      textStyle: { color: "var(--text-secondary)", fontSize: 11 },
    },
    grid: { left: 80, right: 24, top: 36, bottom: 24 },
    xAxis: {
      type: "category",
      data: data.map((d) => d.state_name),
      axisLabel: { color: "var(--text-secondary)", fontSize: 11 },
    },
    yAxis: { type: "value", axisLabel: { color: "var(--text-secondary)" }, name: t("view.defectAnalytics.ageYAxis") },
    series: [
      { name: t("view.defectAnalytics.minDays"), type: "bar", data: data.map((d) => d.min_days), itemStyle: { color: "var(--success-500)" }, barGap: "10%" },
      { name: t("view.defectAnalytics.avgDays"), type: "bar", data: data.map((d) => d.avg_days), itemStyle: { color: "var(--brand-600)" } },
      { name: t("view.defectAnalytics.maxDays"), type: "bar", data: data.map((d) => d.max_days), itemStyle: { color: "var(--danger-500)" } },
      { name: t("view.defectAnalytics.medianDays"), type: "bar", data: data.map((d) => d.median_days), itemStyle: { color: "var(--warning-500)" } },
    ],
  };
}

function rootCausePieOption(data: RootCauseStat[]): EChartsCoreOption {
  if (!data.length) return emptyChartOption();
  return {
    tooltip: { trigger: "item", formatter: "{b}: {c} ({d}%)" },
    legend: { orient: "horizontal", bottom: 0, textStyle: { color: "var(--text-secondary)", fontSize: 12 } },
    series: [{
      type: "pie",
      radius: ["40%", "68%"],
      center: ["50%", "45%"],
      itemStyle: { borderRadius: 4, borderColor: "var(--surface-1)", borderWidth: 2 },
      label: { show: true, formatter: "{b}\n{d}%", fontSize: 11 },
      data: data.map((d, i) => ({
        name: d.root_cause === "unfilled" ? t("view.defectAnalytics.unclassified") : d.root_cause,
        value: d.count,
        itemStyle: { color: `var(--chart-${(i % 6) + 1})` },
      })),
    }],
  };
}

const OVERDUE_COLORS: Record<number, string> = {
  1: "var(--danger-500)",
  2: "var(--warning-500)",
  3: "var(--warning-500)",
  4: "var(--warning-500)",
  5: "var(--success-500)",
};
</script>

<template>
  
  <AppPageContainer max="1200px">
    <div class="defect-analytics">
    <!-- 顶部栏 -->
    <header class="page-header">
      <div>
        <h1 class="page-title">{{ t("view.defectAnalytics.title") }}</h1>
        <p class="page-subtitle">{{ t("view.defectAnalytics.subtitle") }}</p>
      </div>
      <div class="header-actions">
        <!-- 时间范围选择 -->
        <div class="range-tabs">
          <button
            v-for="r in TIME_RANGES"
            :key="r.value"
            :class="['range-tab', { active: selectedRange === r.value }]"
            @click="setRange(r.value)"
          >
            {{ t(r.labelKey) }}
          </button>
        </div>
        <!-- 导出按钮 -->
        <AppButton variant="secondary" :disabled="loading || !analytics" @click="handleExport">
          {{ t("view.defectAnalytics.exportCsv") }}
        </AppButton>
      </div>
    </header>

    <!-- 加载中 -->
    <AppLoadingState v-if="loading" />
    <!-- 加载错误 -->
    <AppErrorState v-else-if="error" :message="error" @retry="load" />
    <!-- 空数据 -->
    <AppEmptyState v-else-if="analytics && analytics.total_defects === 0" :description="t('view.defectAnalytics.emptyDesc')" />
    <!-- 图表内容 -->
    <template v-else-if="analytics">
      <!-- 关键指标卡片 -->
      <section class="kpi-grid">
        <div class="kpi-card">
          <span class="kpi-label">{{ t("view.defectAnalytics.kpiTotal") }}</span>
          <span class="kpi-value">{{ analytics.total_defects }}</span>
        </div>
        <div class="kpi-card">
          <span class="kpi-label">{{ t("view.defectAnalytics.kpiOpen") }}</span>
          <span class="kpi-value text-danger">{{ analytics.open_defects }}</span>
        </div>
        <div class="kpi-card">
          <span class="kpi-label">{{ t("view.defectAnalytics.kpiResolved") }}</span>
          <span class="kpi-value text-success">{{ analytics.resolved_defects }}</span>
        </div>
        <div class="kpi-card">
          <span class="kpi-label">{{ t("view.defectAnalytics.kpiAvgAge") }}</span>
          <span class="kpi-value">{{ analytics.avg_age_days.toFixed(1) }}<small>{{ t("view.defectAnalytics.dayUnit") }}</small></span>
        </div>
      </section>

      <!-- 趋势折线图 -->
      <section class="chart-card chart-wide">
        <h3 class="chart-title">{{ t("view.defectAnalytics.chartTrend") }}</h3>
        <ChartWidget :option="trendChartOption(analytics.trend)" :height="280" />
      </section>

      <!-- 2×2 网格：严重程度、发现阶段、模块、根因 -->
      <section class="chart-grid">
        <div class="chart-card">
          <h3 class="chart-title">{{ t("view.defectAnalytics.chartSeverity") }}</h3>
          <ChartWidget :option="severityChartOption(analytics.severity_dist)" :height="260" />
        </div>
        <div class="chart-card">
          <h3 class="chart-title">{{ t("view.defectAnalytics.chartPhase") }}</h3>
          <ChartWidget :option="phaseChartOption(analytics.phase_dist)" :height="260" />
        </div>
        <div class="chart-card">
          <h3 class="chart-title">{{ t("view.defectAnalytics.chartModule") }}</h3>
          <ChartWidget :option="moduleChartOption(analytics.module_dist)" :height="260" />
        </div>
        <div class="chart-card">
          <h3 class="chart-title">{{ t("view.defectAnalytics.chartRootCause") }}</h3>
          <ChartWidget :option="rootCauseChartOption(analytics.root_cause_dist)" :height="260" />
        </div>
      </section>

      <!-- 缺陷龄分布 -->
      <section class="chart-card chart-wide">
        <h3 class="chart-title">{{ t("view.defectAnalytics.chartAge") }}</h3>
        <ChartWidget :option="ageChartOption(analytics.age_buckets)" :height="260" />
      </section>

      <!-- 缺陷龄按状态分析（新增） -->
      <section v-if="defectAge && defectAge.state_stats.length" class="chart-card chart-wide">
        <h3 class="chart-title">
          {{ t("view.defectAnalytics.chartAgeByState") }}
          <span v-if="defectAge.overdue_count" class="badge-overdue">{{ t('view.defectAnalytics.overdueBadge', { count: defectAge.overdue_count }) }}</span>
        </h3>
        <ChartWidget :option="defectAgeChartOption(defectAge.state_stats)" :height="320" />
      </section>

      <!-- 超阈值缺陷列表（新增） -->
      <section v-if="defectAge && defectAge.overdue_items.length" class="chart-card chart-wide">
        <h3 class="chart-title">{{ t("view.defectAnalytics.overdueTitle", { count: defectAge.overdue_items.length }) }}</h3>
        <div class="overdue-table-wrap">
          <table class="overdue-table">
            <thead>
              <tr>
                <th>{{ t("view.defectAnalytics.thId") }}</th>
                <th>{{ t("view.defectAnalytics.thTitle") }}</th>
                <th>{{ t("view.defectAnalytics.thSeverity") }}</th>
                <th>{{ t("view.defectAnalytics.thStatus") }}</th>
                <th>{{ t("view.defectAnalytics.thAge") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in defectAge.overdue_items" :key="item.id">
                <td class="mono">{{ item.identifier }}</td>
                <td class="overflow-name" :title="item.name">{{ item.name }}</td>
                <td>
                  <span class="sev-tag" :style="{ background: OVERDUE_COLORS[item.severity || 5] || 'var(--success-500)' }">
                    {{ item.severity_label }}
                  </span>
                </td>
                <td>{{ item.state_name }}</td>
                <td class="text-danger">
                  <strong>{{ item.age_days }}</strong> {{ t("view.defectAnalytics.dayUnit") }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- 根因分布饼图（含占比，新增） -->
      <section v-if="rootCause && rootCause.items.length" class="chart-card chart-wide">
        <h3 class="chart-title">{{ t("view.defectAnalytics.rootCauseDistTitle") }}</h3>
        <div class="root-cause-layout">
          <div class="pie-wrap">
            <ChartWidget :option="rootCausePieOption(rootCause.items)" :height="300" />
          </div>
          <div class="root-cause-table">
            <table>
              <thead><tr><th>{{ t("view.defectAnalytics.thRootCause") }}</th><th>{{ t("view.defectAnalytics.thCount") }}</th><th>{{ t("view.defectAnalytics.thPercent") }}</th></tr></thead>
              <tbody>
                <tr v-for="(rc, i) in rootCause.items" :key="rc.root_cause">
                  <td>
                    <span class="legend-dot" :style="{ background: `var(--chart-${(i % 6) + 1})` }"></span>
                    {{ rc.root_cause === "unfilled" ? t("view.defectAnalytics.unclassified") : rc.root_cause }}
                  </td>
                  <td>{{ rc.count }}</td>
                  <td>{{ rc.percentage }}%</td>
                </tr>
                <tr class="total-row">
                  <td><strong>{{ t("view.defectAnalytics.total") }}</strong></td>
                  <td><strong>{{ rootCause.total_count }}</strong></td>
                  <td><strong>100%</strong></td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </section>
    </template>
    </div>
  </AppPageContainer>
</template>

<style scoped>
.defect-analytics {
  
  
  padding: 24px;
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  flex-wrap: wrap;
  gap: 16px;
}

.page-title {
  font-size: 22px;
  font-weight: 600;
  margin: 0;
  color: var(--text-primary);
}

.page-subtitle {
  font-size: 13px;
  color: var(--text-tertiary);
  margin: 4px 0 0;
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 12px;
}

.range-tabs {
  display: flex;
  background: var(--surface-2);
  border-radius: 6px;
  padding: 2px;
}

.range-tab {
  padding: 5px 12px;
  font-size: 12px;
  border: none;
  background: transparent;
  color: var(--text-secondary);
  cursor: pointer;
  border-radius: 4px;
  transition: all 0.15s;
}

.range-tab.active {
  background: var(--surface-1);
  color: var(--text-primary);
  font-weight: 500;
}

/* KPI 卡片 */
.kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 12px;
}

.kpi-card {
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.kpi-label {
  font-size: 12px;
  color: var(--text-tertiary);
}

.kpi-value {
  font-size: 24px;
  font-weight: 600;
  color: var(--text-primary);
}

.kpi-value small {
  font-size: 13px;
  font-weight: 400;
  margin-left: 2px;
}

.text-danger { color: var(--danger-500); }
.text-success { color: var(--success-500); }

/* 图表卡片 */
.chart-card {
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 16px;
}

.chart-wide {
  width: 100%;
}

.chart-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 12px;
}

.chart-title {
  font-size: 14px;
  font-weight: 500;
  color: var(--text-primary);
  margin: 0 0 8px;
}

/* 响应式 */
@media (max-width: 768px) {
  .kpi-grid { grid-template-columns: repeat(2, 1fr); }
  .chart-grid { grid-template-columns: 1fr; }
  .root-cause-layout { flex-direction: column; }
}

/* --- 新增：超阈值表格 --- */
.overdue-table-wrap { overflow-x: auto; }

.overdue-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.overdue-table th {
  text-align: left;
  padding: 8px 12px;
  border-bottom: 2px solid var(--border);
  color: var(--text-tertiary);
  font-weight: 500;
}

.overdue-table td {
  padding: 10px 12px;
  border-bottom: 1px solid var(--border);
}

.overdue-table tbody tr:hover { background: var(--surface-2); }

.overflow-name {
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mono { font-family: var(--font-mono); }

.sev-tag {
  display: inline-block;
  padding: 1px 8px;
  border-radius: 10px;
  font-size: 11px;
  font-weight: 500;
  color: var(--text-on-color);
}

.badge-overdue {
  display: inline-block;
  margin-left: 8px;
  padding: 1px 8px;
  border-radius: 10px;
  background: var(--danger-50);
  color: var(--danger-500);
  font-size: 12px;
  font-weight: 500;
}

/* --- 新增：根因分布双栏布局 --- */
.root-cause-layout {
  display: flex;
  gap: 20px;
  align-items: flex-start;
}

.pie-wrap {
  flex: 0 0 340px;
}

.root-cause-table {
  flex: 1;
  min-width: 200px;
}

.root-cause-table table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.root-cause-table th {
  text-align: left;
  padding: 6px 10px;
  border-bottom: 2px solid var(--border);
  color: var(--text-tertiary);
  font-weight: 500;
}

.root-cause-table td {
  padding: 8px 10px;
  border-bottom: 1px solid var(--border);
}

.root-cause-table .total-row td {
  border-top: 2px solid var(--border);
  border-bottom: none;
  padding-top: 10px;
}

.legend-dot {
  display: inline-block;
  width: 10px;
  height: 10px;
  border-radius: 50%;
  margin-right: 6px;
  vertical-align: middle;
}
</style>
