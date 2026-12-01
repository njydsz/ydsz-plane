<script setup lang="ts">
/**
 * 交付报告页 — 展示版本的交付统计与准出资格。
 */

import { computed, onMounted, ref } from "vue";
import { useRoute } from "vue-router";

import { versionApi, type DeliveryReport, type Version, type SprintRef } from "@/api/services/version";
import { AppBadge, AppButton, AppErrorState, AppLoadingState, AppPageContainer, ProgressBar } from "@/components";
import { useTranslation } from "@/composables/useTranslation";

const route = useRoute();
const { t, locale } = useTranslation();

const projectId = computed(() => Number(route.params.projectId));
const workspaceId = computed(() => Number(route.params.workspaceId ?? 0));
const versionId = computed(() => Number(route.params.versionId));

const version = ref<Version | null>(null);
const report = ref<DeliveryReport | null>(null);
const sprints = ref<SprintRef[]>([]);
const loading = ref(true);
const error = ref("");
const printMode = ref(false);

let wsIdVal = 0;

/* ---------- computed ---------- */

const passRatePercent = computed(() => Math.round((report.value?.pass_rate ?? 0) * 100));
const completionPercent = computed(() => Math.round((version.value?.progress?.completion_rate ?? 0) * 100));
const fixRatePercent = computed(() => Math.round((version.value?.quality?.fix_rate ?? 0) * 100));

const qualityGatePassed = computed(() => (version.value?.quality?.critical_bugs ?? 0) === 0);

const sprintStatusLabel = computed<Record<string, string>>(() => ({
  planned: t("view.deliveryReport.sprintStatus.planned"),
  active: t("view.deliveryReport.sprintStatus.active"),
  completed: t("view.deliveryReport.sprintStatus.completed"),
}));

/** 按当前语言环境格式化时间戳 */
function formatTimestamp(value: string | number | Date): string {
  return new Date(value).toLocaleString(locale.value);
}

/* ---------- data ---------- */

async function resolveWsId(): Promise<number> {
  if (wsIdVal) return wsIdVal;
  const { workspaceApi } = await import("@/api/services/workspace");
  const ws = await workspaceApi.get(workspaceId.value);
  wsIdVal = ws.id;
  return wsIdVal;
}

async function load() {
  loading.value = true;
  error.value = "";
  try {
    const wsId = await resolveWsId();
    const [v, r, s] = await Promise.all([
      versionApi.getVersion(wsId, projectId.value, versionId.value),
      versionApi.getDeliveryReport(wsId, projectId.value, versionId.value),
      versionApi.listVersionSprints(wsId, projectId.value, versionId.value),
    ]);
    version.value = v;
    report.value = r;
    sprints.value = s.results ?? [];
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t("view.deliveryReport.loadFailed");
  } finally {
    loading.value = false;
  }
}

function handlePrint() {
  printMode.value = true;
  setTimeout(() => {
    window.print();
    printMode.value = false;
  }, 100);
}

onMounted(load);
</script>

<template>
  
  <AppPageContainer max="900px">
    <div class="delivery-report" :class="{ 'delivery-report--print': printMode }">
    <!-- Loading -->
    <AppLoadingState v-if="loading" :text="t('view.deliveryReport.loading')" />

    <!-- Error -->
    <AppErrorState
      v-else-if="error"
      :message="error"
      @retry="load"
    />

    <template v-else-if="version && report">
      <!-- Header -->
      <header class="report-header" :class="{ 'no-print': !printMode }">
        <div class="report-header__left">
          <button class="report-header__back" @click="$router.back()">{{ t("view.deliveryReport.back") }}</button>
          <div>
            <h1 class="report-header__title">{{ t("version.deliveryReport") }}</h1>
            <p class="report-header__subtitle">{{ version.name }} · {{ version.semver }}</p>
          </div>
        </div>
        <div class="report-header__actions no-print">
          <AppButton variant="secondary" size="sm" @click="handlePrint">
            {{ t("view.deliveryReport.printExport") }}
          </AppButton>
        </div>
      </header>

      <!-- Overall Status Banner -->
      <div class="status-banner" :class="report.eligible_to_release ? 'status-banner--pass' : 'status-banner--fail'">
        <span class="status-banner__icon">{{ report.eligible_to_release ? '✅' : '⚠️' }}</span>
        <span class="status-banner__text">
          {{ report.eligible_to_release
            ? t('view.deliveryReport.eligiblePass')
            : t('view.deliveryReport.eligibleFail')
          }}
        </span>
      </div>

      <!-- Key Metrics Grid -->
      <section class="metrics-grid">
        <div class="metric-card">
          <div class="metric-card__icon">📊</div>
          <div class="metric-card__value">{{ completionPercent }}%</div>
          <div class="metric-card__label">{{ t("view.deliveryReport.completionProgress") }}</div>
          <ProgressBar
            :percent="completionPercent"
            size="sm"
            :color="completionPercent >= 80 ? 'var(--success-500)' : 'var(--warning-500)'"
            :show-label="false"
          />
        </div>

        <div class="metric-card">
          <div class="metric-card__icon">🐛</div>
          <div class="metric-card__value">{{ report.fixed_bug_count }} / {{ report.bug_count }}</div>
          <div class="metric-card__label">{{ t("view.deliveryReport.bugFixRate") }}</div>
          <ProgressBar
            :percent="fixRatePercent"
            size="sm"
            :color="fixRatePercent >= 80 ? 'var(--success-500)' : 'var(--warning-500)'"
            :show-label="false"
          />
        </div>

        <div class="metric-card">
          <div class="metric-card__icon">🎯</div>
          <div class="metric-card__value">{{ passRatePercent }}%</div>
          <div class="metric-card__label">{{ t("view.deliveryReport.overallPassRate") }}</div>
          <ProgressBar
            :percent="passRatePercent"
            size="sm"
            :color="passRatePercent >= 80 ? 'var(--success-500)' : 'var(--danger-500)'"
            :show-label="false"
          />
        </div>

        <div class="metric-card" :class="qualityGatePassed ? 'metric-card--pass' : 'metric-card--fail'">
          <div class="metric-card__icon">{{ qualityGatePassed ? '✅' : '❌' }}</div>
          <div class="metric-card__value">{{ qualityGatePassed ? t('view.deliveryReport.gatePassed') : t('view.deliveryReport.gateFailed') }}</div>
          <div class="metric-card__label">{{ t("version.qualityGate") }}</div>
          <div class="metric-card__detail">
            {{ t('view.deliveryReport.criticalOpen', { count: version.quality?.critical_bugs ?? 0 }) }}
          </div>
        </div>
      </section>

      <!-- Detail Section: Overview -->
      <section class="report-section">
        <h2 class="report-section__title">{{ t("view.deliveryReport.overviewTitle") }}</h2>
        <div class="stat-grid">
          <div class="stat-item">
            <span class="stat-item__label">{{ t("view.deliveryReport.statSprintCount") }}</span>
            <span class="stat-item__value">{{ report.sprint_count }}</span>
          </div>
          <div class="stat-item">
            <span class="stat-item__label">{{ t("view.deliveryReport.statTotalIssues") }}</span>
            <span class="stat-item__value">{{ report.total_issues }}</span>
          </div>
          <div class="stat-item">
            <span class="stat-item__label">{{ t("view.deliveryReport.statCompletedIssues") }}</span>
            <span class="stat-item__value">{{ report.completed_issues }}</span>
          </div>
          <div class="stat-item">
            <span class="stat-item__label">{{ t("view.deliveryReport.statTotalPoints") }}</span>
            <span class="stat-item__value">{{ Math.round(report.total_points) }}</span>
          </div>
          <div class="stat-item">
            <span class="stat-item__label">{{ t("view.deliveryReport.statCompletedPoints") }}</span>
            <span class="stat-item__value">{{ Math.round(report.completed_points) }}</span>
          </div>
          <div class="stat-item">
            <span class="stat-item__label">{{ t("view.deliveryReport.statBugCount") }}</span>
            <span class="stat-item__value">{{ report.bug_count }}</span>
          </div>
          <div class="stat-item">
            <span class="stat-item__label">{{ t("view.deliveryReport.statFixedBugs") }}</span>
            <span class="stat-item__value">{{ report.fixed_bug_count }}</span>
          </div>
          <div class="stat-item">
            <span class="stat-item__label">{{ t("view.deliveryReport.overallPassRate") }}</span>
            <span class="stat-item__value">{{ passRatePercent }}%</span>
          </div>
          <div class="stat-item">
            <span class="stat-item__label">{{ t("view.deliveryReport.statGeneratedAt") }}</span>
            <span class="stat-item__value stat-item__value--date">
              {{ formatTimestamp(report.generated_at) }}
            </span>
          </div>
        </div>
      </section>

      <!-- Detail Section: Sprint Breakdown -->
      <section v-if="sprints.length > 0" class="report-section">
        <h2 class="report-section__title">{{ t("view.deliveryReport.sprintDetailsTitle") }}</h2>
        <div class="sprint-table-wrap">
          <table class="sprint-table">
            <thead>
              <tr>
                <th>{{ t("view.deliveryReport.thSprintName") }}</th>
                <th>{{ t("view.deliveryReport.thStatus") }}</th>
                <th>{{ t("view.deliveryReport.thTime") }}</th>
                <th>{{ t("view.deliveryReport.thCommittedPoints") }}</th>
                <th>{{ t("view.deliveryReport.thDonePoints") }}</th>
                <th>{{ t("view.deliveryReport.thAchievementRate") }}</th>
                <th>{{ t("view.deliveryReport.thIssueCount") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="s in sprints" :key="s.sprint_id">
                <td class="sprint-table__name">{{ s.name }}</td>
                <td>
                  <AppBadge :variant="s.status === 'completed' ? 'success' : s.status === 'active' ? 'warning' : 'default'">
                    {{ sprintStatusLabel[s.status] ?? s.status }}
                  </AppBadge>
                </td>
                <td class="sprint-table__date">
                  {{ s.start_date ?? '?' }} → {{ s.end_date ?? '?' }}
                </td>
                <td class="sprint-table__num">{{ s.progress?.total_points ?? 0 }}</td>
                <td class="sprint-table__num">{{ s.progress?.done_points ?? 0 }}</td>
                <td class="sprint-table__num">
                  <span :class="(s.progress && s.progress.total_points > 0 && (s.progress.done_points / s.progress.total_points) >= 0.8) ? 'text-success' : ''">
                    {{ s.progress && s.progress.total_points > 0
                      ? Math.round((s.progress.done_points / s.progress.total_points) * 100)
                      : 0 }}%
                  </span>
                </td>
                <td class="sprint-table__num">
                  {{ s.progress?.done_issues ?? 0 }} / {{ s.progress?.total_issues ?? 0 }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- Release Notes Preview -->
      <section v-if="version.release_notes" class="report-section">
        <h2 class="report-section__title">Release Notes</h2>
        <div class="notes-block">
          <pre class="notes-block__md">{{ version.release_notes }}</pre>
        </div>
      </section>

      <!-- Footer -->
      <footer class="report-footer no-print">
        <p class="report-footer__text">
          {{ t('view.deliveryReport.footerGenerated', { time: formatTimestamp(report.generated_at) }) }}
        </p>
      </footer>
    </template>
  
    </div>
  </AppPageContainer>

</template>

<style scoped>
.delivery-report {
  
}

/* ---- header ---- */
.report-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  margin-bottom: 20px;
  gap: 16px;
  flex-wrap: wrap;
}
.report-header__left { display: flex; align-items: flex-start; gap: 12px; }
.report-header__back {
  font-size: 13px;
  color: var(--text-tertiary);
  background: none;
  border: none;
  cursor: pointer;
  padding: 4px 0;
  white-space: nowrap;
  margin-top: 1px;
}
.report-header__back:hover { color: var(--brand-500); }
.report-header__title { margin: 0; font-size: 20px; font-weight: 600; }
.report-header__subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--text-tertiary);
  font-family: var(--font-mono);
}
.report-header__actions { display: flex; gap: 8px; }

/* ---- banner ---- */
.status-banner {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 14px 16px;
  border-radius: var(--radius-md);
  margin-bottom: 20px;
  font-size: 14px;
  font-weight: 500;
}
.status-banner--pass {
  background: rgba(15, 194, 123, 0.08);
  color: var(--success-500);
  border: 1px solid rgba(15, 194, 123, 0.2);
}
.status-banner--fail {
  background: rgba(245, 158, 11, 0.08);
  color: var(--warning-500);
  border: 1px solid rgba(245, 158, 11, 0.2);
}
.status-banner__icon { font-size: 18px; }

/* ---- metrics grid ---- */
.metrics-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 12px;
  margin-bottom: 24px;
}

.metric-card {
  background: var(--surface-1);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.metric-card--pass { border-color: rgba(15, 194, 123, 0.3); }
.metric-card--fail { border-color: rgba(220, 47, 47, 0.3); }
.metric-card__icon { font-size: 20px; }
.metric-card__value {
  font-size: 20px;
  font-weight: 700;
  font-family: var(--font-mono);
  color: var(--text-primary);
}
.metric-card__label {
  font-size: 12px;
  color: var(--text-tertiary);
}
.metric-card__detail {
  font-size: 11px;
  color: var(--text-tertiary);
  font-family: var(--font-mono);
}

/* ---- section ---- */
.report-section {
  background: var(--surface-1);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  padding: 20px;
  margin-bottom: 16px;
}
.report-section__title {
  margin: 0 0 14px;
  font-size: 15px;
  font-weight: 600;
  color: var(--text-primary);
}

/* ---- stat grid ---- */
.stat-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 10px;
}
.stat-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 10px 12px;
  background: var(--surface-2);
  border-radius: var(--radius-sm);
}
.stat-item__label {
  font-size: 11px;
  color: var(--text-tertiary);
}
.stat-item__value {
  font-size: 15px;
  font-weight: 600;
  font-family: var(--font-mono);
  color: var(--text-primary);
}
.stat-item__value--date {
  font-size: 11px;
  font-weight: 400;
  color: var(--text-tertiary);
}

/* ---- sprint table ---- */
.sprint-table-wrap {
  overflow-x: auto;
}
.sprint-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}
.sprint-table th {
  font-size: 11px;
  font-weight: 600;
  color: var(--text-tertiary);
  text-align: left;
  padding: 8px 10px;
  border-bottom: 2px solid var(--border-subtle);
  white-space: nowrap;
}
.sprint-table td {
  padding: 9px 10px;
  border-bottom: 1px solid var(--border-subtle);
}
.sprint-table__name { font-weight: 500; }
.sprint-table__date {
  font-size: 11px;
  color: var(--text-tertiary);
  font-family: var(--font-mono);
}
.sprint-table__num {
  font-family: var(--font-mono);
  font-size: 12px;
}

/* ---- notes block ---- */
.notes-block {
  background: var(--surface-2);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  padding: 16px;
}
.notes-block__md {
  margin: 0;
  font-size: 13px;
  font-family: var(--font-mono);
  color: var(--text-primary);
  white-space: pre-wrap;
  word-break: break-word;
  line-height: 1.7;
}

/* ---- footer ---- */
.report-footer {
  text-align: center;
  padding: 16px 0;
}
.report-footer__text {
  margin: 0;
  font-size: 12px;
  color: var(--text-tertiary);
}

/* ---- print ---- */
@media print {
  .no-print { display: none !important; }
  .delivery-report--print {
    max-width: 100%;
    padding: 20px;
  }
  .report-section {
    break-inside: avoid;
  }
}

.text-success { color: var(--success-500); }

@media (max-width: 768px) {
  .metrics-grid { grid-template-columns: repeat(2, 1fr); }
  .stat-grid { grid-template-columns: repeat(2, 1fr); }
}
</style>
