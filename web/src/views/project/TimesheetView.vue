<template>
  <AppPageContainer max="1200px">
    <div class="timesheet">
      <!-- 页头 -->
      <div class="ts-header">
        <div class="ts-header__left">
          <h2 class="ts-title">{{ t("view.timesheet.title") }}</h2>
          <p class="ts-subtitle">{{ t("view.timesheet.subtitle") }}</p>
        </div>
        <div class="ts-header__right">
          <div class="ts-range">
            <span class="ts-label">{{ t("view.timesheet.dateRange") }}</span>
            <div class="ts-range__controls">
              <input
                v-model="startDate"
                type="date"
                class="ts-date-input"
                :max="endDate || undefined"
                @change="loadData"
              />
              <span class="ts-date-sep">{{ t("view.timesheet.to") }}</span>
              <input
                v-model="endDate"
                type="date"
                class="ts-date-input"
                :min="startDate || undefined"
                @change="loadData"
              />
              <button
                class="ts-btn"
                :class="{ 'ts-btn--active': isLast7Days }"
                @click="setRange(7)"
              >
                {{ t("view.timesheet.last7Days") }}
              </button>
              <button
                class="ts-btn"
                :class="{ 'ts-btn--active': isLast30Days }"
                @click="setRange(30)"
              >
                {{ t("view.timesheet.last30Days") }}
              </button>
            </div>
          </div>
          <div class="ts-dims">
            <span class="ts-label">{{ t("view.timesheet.dimension") }}</span>
            <div class="ts-dims__controls">
              <button
                class="ts-btn"
                :class="{ 'ts-btn--active': groupBy === 'member' }"
                @click="switchGroup('member')"
              >
                {{ t("view.timesheet.groupByMember") }}
              </button>
              <button
                class="ts-btn"
                :class="{ 'ts-btn--active': groupBy === 'work_item' }"
                @click="switchGroup('work_item')"
              >
                {{ t("view.timesheet.groupByWorkItem") }}
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- 汇总卡片 -->
      <div class="ts-summary">
        <div class="ts-summary__card">
          <span class="ts-summary__label">{{ t("view.timesheet.totalHours") }}</span>
          <span class="ts-summary__value">{{ formatHours(totalHours) }}</span>
        </div>
        <div class="ts-summary__card">
          <span class="ts-summary__label">{{ t("view.timesheet.totalRecords") }}</span>
          <span class="ts-summary__value">{{ totalRecords }}</span>
        </div>
        <div class="ts-summary__card">
          <span class="ts-summary__label">{{
            groupBy === "member" ? t("view.timesheet.memberCount") : t("view.timesheet.workItemCount")
          }}</span>
          <span class="ts-summary__value">{{ items.length }}</span>
        </div>
        <div class="ts-summary__card">
          <span class="ts-summary__label">{{ t("view.timesheet.currentRange") }}</span>
          <span class="ts-summary__value ts-summary__value--small">
            {{ startDate || "-" }} ~ {{ endDate || "-" }}
          </span>
        </div>
      </div>

      <!-- 加载状态 -->
      <div v-if="loading" class="ts-state">
        <span class="ts-spinner"></span>
        <span>{{ t("common.loading") }}</span>
      </div>

      <!-- 错误状态 -->
      <div v-else-if="errorMessage" class="ts-state ts-state--error">
        <p>{{ t("view.timesheet.loadFailed") }}</p>
        <p class="ts-state__detail">{{ errorMessage }}</p>
        <button class="ts-btn" @click="loadData">{{ t("common.retry") }}</button>
      </div>

      <!-- 空状态 -->
      <div v-else-if="items.length === 0" class="ts-state">
        <p>{{ t("view.timesheet.emptyTitle") }}</p>
        <p class="ts-state__hint">{{ t("view.timesheet.emptyHint") }}</p>
      </div>

      <!-- 表格 + 条形图 -->
      <template v-else>
        <div class="ts-panel">
          <table class="ts-table">
            <thead>
              <tr>
                <th class="ts-table__name">{{ t("view.timesheet.nameColumn") }}</th>
                <th>{{ t("view.timesheet.keyColumn") }}</th>
                <th class="ts-table__num">{{ t("view.timesheet.hoursColumn") }}</th>
                <th class="ts-table__num">{{ t("view.timesheet.countColumn") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in items" :key="item.key">
                <td class="ts-table__name" :title="item.name || `#${item.key}`">
                  {{ item.name || `#${item.key}` }}
                </td>
                <td class="ts-table__key">#{{ item.key }}</td>
                <td class="ts-table__num">{{ formatHours(item.hours) }}</td>
                <td class="ts-table__num">{{ item.count }}</td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="ts-panel">
          <h3 class="ts-panel__title">
            {{
              groupBy === "member"
                ? t("view.timesheet.chartByMember")
                : t("view.timesheet.chartByWorkItem")
            }}
          </h3>
          <div ref="chartEl" class="ts-chart"></div>
        </div>
      </template>
    </div>
  </AppPageContainer>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from "vue";
import { useRoute } from "vue-router";
import { init, use } from "echarts/core";
import { BarChart } from "echarts/charts";
import { GridComponent, TooltipComponent } from "echarts/components";
import { CanvasRenderer } from "echarts/renderers";
import type { ECharts, EChartsCoreOption } from "echarts/core";
import {
  issueApi,
  type TimeLogSummaryGroupBy,
  type TimeLogSummaryItem,
} from "@/api/services/issue";
import { AppPageContainer } from "@/components";
import { useTranslation } from "@/composables/useTranslation";

// ECharts 按需注册（tree-shaking）
use([BarChart, GridComponent, TooltipComponent, CanvasRenderer]);

const route = useRoute();
const { t } = useTranslation();
const wsId = Number(route.params.workspaceId);
const projectId = Number(route.params.projectId);

const loading = ref(false);
const errorMessage = ref("");
const items = ref<TimeLogSummaryItem[]>([]);
const startDate = ref("");
const endDate = ref("");
const groupBy = ref<TimeLogSummaryGroupBy>("member");

const chartEl = ref<HTMLDivElement | null>(null);
const chartInstance = shallowRef<ECharts | null>(null);

function formatDate(d: Date): string {
  return d.toISOString().slice(0, 10);
}

function formatHours(h: number): string {
  if (h < 1) return `${Math.round(h * 60)} ${t("view.timesheet.minuteUnit")}`;
  return `${h.toFixed(1)} ${t("view.timesheet.hourUnit")}`;
}

const isLast7Days = computed(
  () => startDate.value === formatDate(new Date(Date.now() - 6 * 24 * 60 * 60 * 1000)),
);
const isLast30Days = computed(
  () => startDate.value === formatDate(new Date(Date.now() - 29 * 24 * 60 * 60 * 1000)),
);

const totalHours = computed(() => items.value.reduce((sum, i) => sum + i.hours, 0));
const totalRecords = computed(() => items.value.reduce((sum, i) => sum + i.count, 0));

function setRange(days: number): void {
  const now = new Date();
  endDate.value = formatDate(now);
  startDate.value = formatDate(new Date(now.getTime() - (days - 1) * 24 * 60 * 60 * 1000));
  loadData();
}

function switchGroup(g: TimeLogSummaryGroupBy): void {
  if (groupBy.value === g) return;
  groupBy.value = g;
  loadData();
}

async function loadData(): Promise<void> {
  if (!startDate.value || !endDate.value) return;
  loading.value = true;
  errorMessage.value = "";
  try {
    const data = await issueApi.getTimeLogSummary(wsId, projectId, {
      start: startDate.value,
      end: endDate.value,
      group_by: groupBy.value,
      project_id: projectId,
    });
    items.value = data.items ?? [];
  } catch (err) {
    console.error("加载工时汇总失败:", err);
    items.value = [];
    errorMessage.value = err instanceof Error ? err.message : String(err);
  } finally {
    loading.value = false;
  }
}

/* ---- 横向条形图 ---- */

const chartNames = computed(() =>
  items.value.map((i) => (i.name ? (i.name.length > 12 ? `${i.name.slice(0, 12)}…` : i.name) : `#${i.key}`)),
);

function buildChartOption(): EChartsCoreOption {
  return {
    tooltip: {
      trigger: "axis",
      axisPointer: { type: "shadow" },
      valueFormatter: (value: number | string) => `${Number(value).toFixed(1)} ${t("view.timesheet.hourUnit")}`,
    },
    grid: { top: 8, left: 8, right: 56, bottom: 8, containLabel: true },
    xAxis: {
      type: "value",
      splitLine: { lineStyle: { color: "var(--border-subtle)" } },
      axisLabel: { color: "var(--text-tertiary)", fontSize: 11 },
    },
    yAxis: {
      type: "category",
      inverse: true,
      data: chartNames.value,
      axisLine: { lineStyle: { color: "var(--border-default)" } },
      axisLabel: { color: "var(--text-secondary)", fontSize: 11 },
    },
    series: [
      {
        type: "bar",
        barWidth: "55%",
        data: items.value.map((i) => i.hours),
        itemStyle: { color: "var(--brand-500)", borderRadius: [0, 3, 3, 0] },
        label: {
          show: true,
          position: "right",
          color: "var(--text-tertiary)",
          fontSize: 11,
          formatter: (p: { value: number | string }) =>
            `${Number(p.value).toFixed(1)} ${t("view.timesheet.hourUnit")}`,
        },
      },
    ],
  };
}

function renderChart(): void {
  if (!chartEl.value || items.value.length === 0) return;
  if (!chartInstance.value) {
    chartInstance.value = init(chartEl.value);
  }
  chartInstance.value.setOption(buildChartOption(), true);
}

function handleResize(): void {
  chartInstance.value?.resize();
}

watch(items, () => renderChart());

onMounted(() => {
  // 默认近 30 天（维度为「按成员」）
  const now = new Date();
  endDate.value = formatDate(now);
  startDate.value = formatDate(new Date(now.getTime() - 29 * 24 * 60 * 60 * 1000));
  loadData();
  window.addEventListener("resize", handleResize);
});

onBeforeUnmount(() => {
  window.removeEventListener("resize", handleResize);
  chartInstance.value?.dispose();
  chartInstance.value = null;
});
</script>

<style scoped>
.timesheet {
  padding: 24px;
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Helvetica, Arial, sans-serif;
}

.ts-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  margin-bottom: 24px;
  flex-wrap: wrap;
  gap: 16px;
}
.ts-title {
  font-size: 20px;
  font-weight: 600;
  color: var(--text-primary);
  margin: 0;
}
.ts-subtitle {
  font-size: 13px;
  color: var(--text-tertiary);
  margin: 4px 0 0;
}
.ts-header__right {
  display: flex;
  gap: 24px;
  flex-wrap: wrap;
}
.ts-label {
  display: block;
  font-size: 12px;
  color: var(--text-tertiary);
  font-weight: 500;
  margin-bottom: 6px;
}
.ts-range__controls,
.ts-dims__controls {
  display: flex;
  align-items: center;
  gap: 8px;
}
.ts-date-input {
  padding: 6px 10px;
  border: 1px solid var(--border-default);
  border-radius: 6px;
  font-size: 13px;
  color: var(--text-primary);
  background: var(--bg-primary);
}
.ts-date-sep {
  font-size: 13px;
  color: var(--text-tertiary);
}
.ts-btn {
  padding: 6px 12px;
  border-radius: 6px;
  font-size: 12px;
  cursor: pointer;
  border: 1px solid var(--border-default);
  background: var(--bg-primary);
  color: var(--text-primary);
  transition: all 0.15s;
}
.ts-btn:hover {
  background: var(--bg-secondary);
  border-color: var(--border-hover);
}
.ts-btn--active {
  background: var(--brand-500);
  border-color: var(--brand-500);
  color: #fff;
}

/* ---- Summary ---- */
.ts-summary {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 12px;
  margin-bottom: 24px;
}
.ts-summary__card {
  background: var(--bg-secondary);
  border: 1px solid var(--border-default);
  border-radius: 8px;
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.ts-summary__label {
  font-size: 12px;
  color: var(--text-tertiary);
}
.ts-summary__value {
  font-size: 22px;
  font-weight: 600;
  color: var(--text-primary);
}
.ts-summary__value--small {
  font-size: 14px;
  word-break: break-all;
}

/* ---- States ---- */
.ts-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 48px;
  color: var(--text-tertiary);
  font-size: 14px;
}
.ts-state--error {
  color: var(--danger-500, #e5484d);
}
.ts-state__detail {
  font-size: 12px;
  opacity: 0.8;
}
.ts-state__hint {
  font-size: 12px;
  margin-top: 4px;
}
.ts-spinner {
  width: 16px;
  height: 16px;
  border: 2px solid var(--border-default);
  border-top-color: var(--brand-500);
  border-radius: 50%;
  animation: ts-spin 0.8s linear infinite;
}
@keyframes ts-spin {
  to {
    transform: rotate(360deg);
  }
}

/* ---- Panel / Table ---- */
.ts-panel {
  border: 1px solid var(--border-default);
  border-radius: 8px;
  padding: 16px;
  margin-bottom: 24px;
}
.ts-panel__title {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-primary);
  margin: 0 0 12px;
}
.ts-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}
.ts-table th,
.ts-table td {
  text-align: left;
  padding: 8px 12px;
  border-bottom: 1px solid var(--border-subtle);
  color: var(--text-secondary);
}
.ts-table th {
  font-size: 12px;
  color: var(--text-tertiary);
  font-weight: 500;
  background: var(--bg-secondary);
}
.ts-table tbody tr:last-child td {
  border-bottom: none;
}
.ts-table__name {
  max-width: 360px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-primary);
}
.ts-table__key {
  color: var(--text-tertiary);
  font-size: 12px;
}
.ts-table__num {
  text-align: right !important;
  font-variant-numeric: tabular-nums;
}
.ts-chart {
  width: 100%;
  height: 320px;
}

@media (max-width: 768px) {
  .ts-summary {
    grid-template-columns: repeat(2, 1fr);
  }
}
</style>
