/**
 * HomeView — 工作台首页。
 * 展示聚合信息：快捷操作、我的任务、迭代概览与最近访问。数据来自 workbenchApi.getSummary。
 */
<template>
  <div class="workbench">
    <div class="wb-header">
      <h2>{{ t('workbench.title') }}</h2>
      <span class="wb-greeting">{{ greeting }}</span>
    </div>

    <AppLoadingState v-if="loading" :text="t('workbench.loading')" />
    <AppErrorState v-else-if="error" :message="error" @retry="load" />

    <template v-else>
      <!-- 快捷操作 -->
      <section class="wb-section">
        <h3>{{ t('workbench.quickActions') }}</h3>
        <div class="quick-actions">
          <button v-for="act in quickActions" :key="act.type" class="qa-btn" @click="handleAction(act)">
            <span class="qa-icon">{{ act.icon }}</span>
            <span class="qa-label">{{ act.label }}</span>
          </button>
        </div>
      </section>

      <div class="wb-grid">
        <!-- 我的任务 -->
        <section class="wb-section">
          <h3>{{ t('workbench.myTasks') }}</h3>
          <div class="task-section">
            <div v-if="overdueTasks.length" class="task-group">
              <div class="task-group-title overdue">{{ t('workbench.overdueCount', { count: overdueTasks.length }) }}</div>
              <div v-for="t in overdueTasks.slice(0,5)" :key="t.id" class="task-item" @click="goIssue(t.group_id, t.id)">
                <span class="task-id">{{ t.identifier }}</span>
                <span class="task-name">{{ t.title }}</span>
                <span class="task-meta">{{ t.project_name }}</span>
              </div>
            </div>
            <div v-if="todayTasks.length" class="task-group">
              <div class="task-group-title today">{{ t('workbench.todayCount', { count: todayTasks.length }) }}</div>
              <div v-for="t in todayTasks.slice(0,5)" :key="t.id" class="task-item" @click="goIssue(t.group_id, t.id)">
                <span class="task-id">{{ t.identifier }}</span>
                <span class="task-name">{{ t.title }}</span>
                <span class="task-meta">{{ t.project_name }}</span>
              </div>
            </div>
            <div v-if="inProgressTasks.length" class="task-group">
              <div class="task-group-title in-progress">{{ t('workbench.inProgressCount', { count: inProgressTasks.length }) }}</div>
              <div v-for="t in inProgressTasks.slice(0,5)" :key="t.id" class="task-item" @click="goIssue(t.group_id, t.id)">
                <span class="task-id">{{ t.identifier }}</span>
                <span class="task-name">{{ t.title }}</span>
                <span class="task-meta">{{ t.project_name }}</span>
              </div>
            </div>
          </div>
          <AppEmptyState v-if="noTasks" :text="t('workbench.noPendingTasks')" />
        </section>

        <!-- 迭代概览 -->
        <section class="wb-section">
          <h3>{{ t('workbench.sprintOverview') }}</h3>
          <AppEmptyState v-if="!currentSprint && !nextSprint" :text="t('workbench.noSprintData')" />
          <div v-else class="sprint-cards">
            <div v-if="currentSprint" class="sprint-card active">
              <div class="sc-status active">{{ t('sprint.status.active') }}</div>
              <div class="sc-name">{{ currentSprint.sprint_name }}</div>
              <div class="sc-project">{{ currentSprint.project_name }}</div>
              <ProgressBar :percent="currentSprint.progress * 100" />
              <div class="sc-stats">{{ t('workbench.sprintStats', { count: currentSprint.my_issue_count, days: currentSprint.days_remaining }) }}</div>
              <router-link :to="`/${wsId}/projects/${currentSprint.project_id}/sprints/${currentSprint.sprint_id}`" class="sc-link">{{ t('workbench.viewDetails') }}</router-link>
            </div>
            <div v-if="nextSprint" class="sprint-card">
              <div class="sc-status planned">{{ t('sprint.status.planning') }}</div>
              <div class="sc-name">{{ nextSprint.sprint_name }}</div>
              <div class="sc-project">{{ nextSprint.project_name }}</div>
              <div v-if="nextSprint.days_remaining" class="sc-date">{{ t('workbench.daysRemaining', { days: nextSprint.days_remaining }) }}</div>
            </div>
          </div>
        </section>
      </div>

      <!-- 最近访问 -->
      <section v-if="recentItems.length" class="wb-section">
        <h3>{{ t('workbench.recentAccess') }}</h3>
        <div class="recent-list">
          <div v-for="item in recentItems.slice(0,10)" :key="`${item.item_type}-${item.item_id}`" class="recent-item" @click="goRecent(item)">
            <span class="ri-type">{{ typeLabel(item.item_type) }}</span>
            <span class="ri-name">{{ item.title }}</span>
            <span class="ri-meta">{{ item.identifier || ('#' + item.item_id) }}</span>
          </div>
        </div>
      </section>
    </template>
</div>
</template>
  </div>
<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { workbenchApi, type WorkbenchSummary, type QuickActionSet } from '@/api/services/workbench'
import { useWorkspaceStore } from '@/stores/workspace'
import AppLoadingState from '@/components/AppLoadingState.vue'
import AppErrorState from '@/components/AppErrorState.vue'
import AppEmptyState from '@/components/AppEmptyState.vue'
import ProgressBar from '@/components/ProgressBar.vue'
import { useTranslation } from '@/composables/useTranslation'

const { t } = useTranslation()

const router = useRouter()
const wsStore = useWorkspaceStore()

const loading = ref(true)
const error = ref<string | null>(null)
const summary = ref<WorkbenchSummary | null>(null)

const wsId = computed(() => wsStore.currentId)

/** 根据当前小时返回问候语 */
const greeting = computed(() => {
  const h = new Date().getHours()
  if (h < 12) return t('workbench.greeting.morning')
  if (h < 18) return t('workbench.greeting.afternoon')
  return t('workbench.greeting.evening')
})

/** 快捷操作：从后端 QuickActionSet 转换为 UI Action 列表 */
interface QuickActionItem { type: string; label: string; icon: string; route: string; }
const quickActions = computed<QuickActionItem[]>(() => {
  const qa: QuickActionSet | undefined = summary.value?.quick_actions;
  if (!qa) return [];
  const out: QuickActionItem[] = [];
  if (qa.can_create_issue) out.push({ type: 'create_issue', label: t('workbench.quickCreateIssue'), icon: '➕', route: `/${wsId.value}/projects` });
  if (qa.can_start_sprint) out.push({ type: 'create_sprint', label: t('workbench.quickCreateSprint'), icon: '🏃', route: `/${wsId.value}/projects` });
  return out;
})

/** 逾期任务列表 */
const overdueTasks = computed(() => summary.value?.my_issues?.overdue ?? [])
/** 今日到期任务列表 */
const todayTasks = computed(() => summary.value?.my_issues?.today ?? [])
/** 进行中任务列表 */
const inProgressTasks = computed(() => summary.value?.my_issues?.in_progress ?? [])
/** 是否完全没有任务（用于展示空态） */
const noTasks = computed(() => overdueTasks.value.length === 0 && todayTasks.value.length === 0 && inProgressTasks.value.length === 0)

/** 当前进行中的迭代 */
const currentSprint = computed(() => summary.value?.sprint_overviews?.find(s => s.status === 'active') ?? null)
/** 下一个即将开始的迭代 */
const nextSprint = computed(() => summary.value?.sprint_overviews?.find(s => s.status === 'planned') ?? null)
/** 最近访问实体列表 */
const recentItems = computed(() => summary.value?.recent_items ?? [])

/** 拉取工作台汇总数据 */
async function load() {
  loading.value = true
  error.value = null
  try {
    summary.value = await workbenchApi.getSummary(wsStore.current!.id)
  } catch (e: any) {
    error.value = e?.message || t('workbench.loadFailed')
  } finally {
    loading.value = false
  }
}

/** 跳转到指定需求/任务/缺陷详情页 */
function goIssue(projectId: number, seqId: number) {
  router.push(`/${wsId.value}/projects/${projectId}/issues/${seqId}`)
}

/** 跳转到最近访问的实体详情页（当前仅支持 issue） */
function goRecent(item: any) {
  if (item.item_type === 'issue') {
    router.push(`/${wsId.value}/projects/${item.project_id}/issues/${item.item_id}`)
  }
}

/** 执行快捷操作：若有配置路由则跳转 */
function handleAction(act: QuickActionItem) {
  if (act.route) router.push(act.route)
}

/** 将实体类型转换为展示标签 */
function typeLabel(kind: string): string {
  const map: Record<string, string> = {
    issue: 'workbench.type.issue',
    sprint: 'workbench.type.sprint',
    version: 'workbench.type.version',
  }
  return map[kind] ? t(map[kind]) : kind
}


onMounted(() => {
  if (wsStore.current) load()
})
</script>

<style scoped>
.workbench { max-width: 960px; margin: 0 auto; padding: 24px; }
.wb-header { margin-bottom: 24px; display: flex; align-items: baseline; gap: 16px; }
.wb-header h2 { font-size: 22px; font-weight: 700; color: var(--text-primary); margin: 0; }
.wb-greeting { color: var(--text-tertiary); font-size: 14px; }
.wb-section { margin-bottom: 24px; }
.wb-section h3 { font-size: 14px; font-weight: 600; color: var(--text-secondary); text-transform: uppercase; margin-bottom: 12px; letter-spacing: 0.5px; }
.wb-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 24px; }
@media (max-width: 768px) { .wb-grid { grid-template-columns: 1fr; } }

.quick-actions { display: flex; gap: 10px; flex-wrap: wrap; }
.qa-btn { display: flex; align-items: center; gap: 6px; padding: 8px 14px; background: white; border: 1px solid var(--border-subtle); border-radius: 8px; cursor: pointer; font-size: 14px; color: var(--text-primary); }
.qa-btn:hover { background: var(--surface-2); border-color: var(--border-subtle); }
.qa-icon { font-size: 16px; }
.qa-label { font-weight: 500; }

.task-group { margin-bottom: 12px; }
.task-group-title { font-size: 12px; font-weight: 600; padding: 2px 8px; border-radius: 4px; display: inline-block; margin-bottom: 6px; }
.task-group-title.overdue { color: var(--danger-500); background: var(--danger-50); }
.task-group-title.today { color: var(--warning-500); background: var(--warning-50); }
.task-group-title.in-progress { color: var(--brand-600); background: var(--brand-50); }

.task-item { display: flex; align-items: center; gap: 8px; padding: 8px 10px; border-radius: 6px; cursor: pointer; font-size: 14px; }
.task-item:hover { background: var(--surface-2); }
.task-id { color: var(--text-tertiary); font-family: monospace; font-size: 12px; min-width: 28px; }
.task-name { flex: 1; color: var(--text-primary); }
.task-meta { color: var(--text-tertiary); font-size: 12px; }

.sprint-cards { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
.sprint-card { background: white; border: 1px solid var(--border-subtle); border-radius: 8px; padding: 14px; }
.sprint-card.active { border-color: var(--brand-100); background: var(--surface-2); }
.sc-status { font-size: 11px; font-weight: 600; border-radius: 4px; padding: 1px 8px; display: inline-block; margin-bottom: 6px; }
.sc-status.active { background: var(--brand-100); color: var(--brand-600); }
.sc-status.planned { background: var(--surface-2); color: var(--text-secondary); }
.sc-name { font-size: 15px; font-weight: 600; color: var(--text-primary); margin-bottom: 4px; }
.sc-project { font-size: 12px; color: var(--text-tertiary); margin-bottom: 8px; }
.sc-stats { font-size: 12px; color: var(--text-secondary); margin-top: 6px; }
.sc-link { font-size: 13px; color: var(--brand-500); text-decoration: none; margin-top: 6px; display: inline-block; }
.sc-date { font-size: 13px; color: var(--text-secondary); }

.recent-list { display: flex; flex-wrap: wrap; gap: 8px; }
.recent-item { display: flex; align-items: center; gap: 6px; padding: 6px 12px; background: white; border: 1px solid var(--border-subtle); border-radius: 6px; cursor: pointer; font-size: 13px; }
.recent-item:hover { background: var(--surface-2); }
.ri-type { font-size: 11px; color: var(--text-tertiary); background: var(--surface-2); padding: 1px 6px; border-radius: 3px; }
.ri-name { color: var(--text-primary); }
.ri-meta { color: var(--text-tertiary); font-size: 11px; }
</style>
