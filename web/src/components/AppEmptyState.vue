<script setup lang="ts">
/**
 * AppEmptyState — 情感化空状态组件。
 *
 * 特性：
 *   - scenario: 预设场景模板 (issues / projects / sprints / modules / search / ...)
 *   - Inline SVG 插画系统（无需外部资源）
 *   - cta / secondaryCta: 主/次行动按钮
 *   - illustrationSize: sm / md / lg
 *
 * 使用方式：
 *   <AppEmptyState scenario="issues" @cta-click="createIssue" />
 *   <AppEmptyState title="暂无数据" description="开始创建第一个需求/任务/缺陷" />
 */

import { computed } from "vue"

import { useTranslation } from "@/composables/useTranslation"

/** 预设空状态场景枚举（自动匹配插画 + 标题 + 描述）。 */
export type EmptyScenario =
  | "default"
  | "issues"
  | "projects"
  | "sprints"
  | "modules"
  | "search"
  | "notifications"
  | "labels"
  | "members"
  | "analytics"
  | "views"
  | "inbox"
  | "api-token"
  | "webhooks"
  | "error"
  | "gantt"
  | "calendar"
  | "pages"
  | "cycles"
  | "automation"
  | "comments"

/** 插画尺寸（sm/md/lg）。 */
export type IllustrationSize = "sm" | "md" | "lg"

const props = withDefaults(
  defineProps<{
    /** 预设场景 — 自动配好插画+标题+描述 */
    scenario?: EmptyScenario
    /** 主标题 (scenario 未提供时使用) */
    title?: string
    /** 副描述 (scenario 未提供时使用) */
    description?: string
    /** 插画尺寸 */
    illustrationSize?: IllustrationSize
    /** 自定义图标/emoji（优先级高于 scenario 内置插画） */
    icon?: string
    /** 主 CTA 按钮文字（便捷属性，替代 slot cta） */
    ctaText?: string
    /** 次 CTA 按钮文字（便捷属性，替代 slot secondary） */
    secondaryText?: string
    /** 紧凑模式（减少内联边距，用于嵌套容器内） */
    compact?: boolean
  }>(),
  {
    scenario: "default",
    title: "",
    description: "",
    illustrationSize: "md",
    icon: "",
    ctaText: "",
    secondaryText: "",
    compact: false,
  },
)

const emit = defineEmits<{
  "cta-click": []
  "secondary-click": []
}>()

/* ---- 场景模板（文案走 i18n） ---- */
const { t } = useTranslation()

const scenarioMap = computed<
  Record<Exclude<EmptyScenario, "default" | "error">, { title: string; description: string }>
>(() => ({
  issues: {
    title: t("emptyState.scenario.issues.title"),
    description: t("emptyState.scenario.issues.description"),
  },
  projects: {
    title: t("emptyState.scenario.projects.title"),
    description: t("emptyState.scenario.projects.description"),
  },
  sprints: {
    title: t("emptyState.scenario.sprints.title"),
    description: t("emptyState.scenario.sprints.description"),
  },
  modules: {
    title: t("emptyState.scenario.modules.title"),
    description: t("emptyState.scenario.modules.description"),
  },
  search: {
    title: t("emptyState.scenario.search.title"),
    description: t("emptyState.scenario.search.description"),
  },
  notifications: {
    title: t("emptyState.scenario.notifications.title"),
    description: t("emptyState.scenario.notifications.description"),
  },
  labels: {
    title: t("emptyState.scenario.labels.title"),
    description: t("emptyState.scenario.labels.description"),
  },
  members: {
    title: t("emptyState.scenario.members.title"),
    description: t("emptyState.scenario.members.description"),
  },
  analytics: {
    title: t("emptyState.scenario.analytics.title"),
    description: t("emptyState.scenario.analytics.description"),
  },
  views: {
    title: t("emptyState.scenario.views.title"),
    description: t("emptyState.scenario.views.description"),
  },
  inbox: {
    title: t("emptyState.scenario.inbox.title"),
    description: t("emptyState.scenario.inbox.description"),
  },
  "api-token": {
    title: t("emptyState.scenario.apiToken.title"),
    description: t("emptyState.scenario.apiToken.description"),
  },
  webhooks: {
    title: t("emptyState.scenario.webhooks.title"),
    description: t("emptyState.scenario.webhooks.description"),
  },
  gantt: {
    title: t("emptyState.scenario.gantt.title"),
    description: t("emptyState.scenario.gantt.description"),
  },
  calendar: {
    title: t("emptyState.scenario.calendar.title"),
    description: t("emptyState.scenario.calendar.description"),
  },
  pages: {
    title: t("emptyState.scenario.pages.title"),
    description: t("emptyState.scenario.pages.description"),
  },
  cycles: {
    title: t("emptyState.scenario.cycles.title"),
    description: t("emptyState.scenario.cycles.description"),
  },
  automation: {
    title: t("emptyState.scenario.automation.title"),
    description: t("emptyState.scenario.automation.description"),
  },
  comments: {
    title: t("emptyState.scenario.comments.title"),
    description: t("emptyState.scenario.comments.description"),
  },
}))

const resolvedTitle = computed(() => {
  if (props.scenario === "error") return t("emptyState.errorTitle")
  if (props.scenario !== "default" && scenarioMap.value[props.scenario]) {
    return scenarioMap.value[props.scenario].title
  }
  return props.title || t("common.noData")
})

const resolvedDescription = computed(() => {
  if (props.scenario === "error") return t("emptyState.errorDesc")
  if (props.scenario !== "default" && scenarioMap.value[props.scenario]) {
    return scenarioMap.value[props.scenario].description
  }
  return props.description
})

/* ---- 尺寸 ---- */
const sizeMap: Record<IllustrationSize, number> = { sm: 64, md: 96, lg: 128 }
const illustrationPx = computed(() => sizeMap[props.illustrationSize])
</script>

<template>
  <div class="app-empty" :class="[`app-empty--${illustrationSize}`, { 'app-empty--compact': compact }]">
    <!-- 自定义 emoji 图标（优先级最高） -->
    <div v-if="icon" class="app-empty__emoji">{{ icon }}</div>

    <!-- 场景插画（SVG 内联） -->
    <svg
      v-else-if="scenario !== 'default' && scenario !== 'error'"
      class="app-empty__illustration"
      :width="illustrationPx"
      :height="illustrationPx"
      viewBox="0 0 96 96"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      aria-hidden="true"
    >
      <!-- Issues: 卡片 + 勾选 -->
      <g v-if="scenario === 'issues'">
        <rect x="14" y="20" width="68" height="56" rx="8" fill="var(--neutral-200)" />
        <rect x="22" y="28" width="28" height="4" rx="2" fill="var(--neutral-600)" opacity="0.7" />
        <rect x="22" y="38" width="40" height="3" rx="1.5" fill="var(--neutral-500)" opacity="0.5" />
        <rect x="22" y="46" width="34" height="3" rx="1.5" fill="var(--neutral-500)" opacity="0.5" />
        <rect x="22" y="58" width="16" height="8" rx="2" fill="var(--brand-default)" opacity="0.15" />
        <circle cx="72" cy="22" r="14" fill="var(--brand-default)" />
        <path d="M66 22l4 4 8-8" stroke="white" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" />
      </g>

      <!-- Projects: 文件夹 -->
      <g v-else-if="scenario === 'projects'">
        <path d="M16 28a4 4 0 014-4h16l6 6h24a4 4 0 014 4v36a4 4 0 01-4 4H20a4 4 0 01-4-4V28z" fill="var(--brand-300)" opacity="0.3" />
        <path d="M16 36h64a4 4 0 014 4v28a4 4 0 01-4 4H16V36z" fill="var(--neutral-200)" />
        <rect x="22" y="46" width="18" height="4" rx="2" fill="var(--neutral-600)" opacity="0.6" />
        <rect x="22" y="54" width="30" height="3" rx="1.5" fill="var(--neutral-500)" opacity="0.4" />
      </g>

      <!-- Sprints: 火山/冲刺 -->
      <g v-else-if="scenario === 'sprints'">
        <circle cx="48" cy="56" r="28" fill="var(--neutral-200)" />
        <path d="M32 56l8-16 8 12 6-8 6 8 8-12v24H32z" fill="var(--brand-default)" opacity="0.3" />
        <circle cx="68" cy="28" r="12" fill="var(--warning-300)" opacity="0.4" />
        <path d="M65 28l3 3 6-6" stroke="white" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
      </g>

      <!-- Modules: 积木/模块 -->
      <g v-else-if="scenario === 'modules'">
        <rect x="16" y="40" width="24" height="24" rx="4" fill="var(--brand-200)" />
        <rect x="44" y="40" width="24" height="24" rx="4" fill="var(--success-200)" />
        <rect x="30" y="20" width="24" height="24" rx="4" fill="var(--warning-200)" />
        <rect x="44" y="56" width="36" height="24" rx="4" fill="var(--neutral-200)" opacity="0.6" />
      </g>

      <!-- Search: 放大镜 -->
      <g v-else-if="scenario === 'search'">
        <circle cx="44" cy="44" r="20" stroke="var(--neutral-400)" stroke-width="4" fill="none" />
        <path d="M58 58l16 16" stroke="var(--neutral-400)" stroke-width="4" stroke-linecap="round" />
        <circle cx="44" cy="44" r="8" fill="var(--neutral-200)" />
      </g>

      <!-- Inbox: 收件箱 -->
      <g v-else-if="scenario === 'inbox'">
        <rect x="16" y="32" width="64" height="40" rx="6" fill="var(--neutral-200)" />
        <path d="M16 32l32 20 32-20" stroke="var(--neutral-400)" stroke-width="2.5" fill="none" />
        <path d="M32 20h12l8 12H24z" fill="var(--brand-200)" />
      </g>

      <!-- Notifications: 铃铛 -->
      <g v-else-if="scenario === 'notifications'">
        <path d="M48 16c-12 0-20 8-20 22v8l-6 8h52l-6-8v-8c0-14-8-22-20-22z" fill="var(--neutral-200)" />
        <rect x="44" y="10" width="8" height="12" rx="4" fill="var(--brand-default)" opacity="0.6" />
        <ellipse cx="48" cy="76" rx="10" ry="4" fill="var(--neutral-300)" />
      </g>

      <!-- Labels: 标签 -->
      <g v-else-if="scenario === 'labels'">
        <path d="M20 28l20-12 32 12v32l-32 16-20-16z" fill="var(--neutral-200)" />
        <circle cx="36" cy="44" r="6" fill="var(--brand-default)" opacity="0.5" />
      </g>

      <!-- Members: 人群 -->
      <g v-else-if="scenario === 'members'">
        <circle cx="36" cy="32" r="10" fill="var(--brand-200)" />
        <circle cx="60" cy="32" r="10" fill="var(--success-200)" />
        <circle cx="48" cy="48" r="10" fill="var(--warning-200)" />
        <path d="M20 72c0-10 8-18 18-18s18 8 18 18" stroke="var(--neutral-300)" stroke-width="3" fill="none" />
        <path d="M52 72c0-10 8-18 18-18s18 8 18 18" stroke="var(--neutral-300)" stroke-width="3" fill="none" />
      </g>

      <!-- Analytics: 图表 -->
      <g v-else-if="scenario === 'analytics'">
        <rect x="20" y="56" width="10" height="20" rx="2" fill="var(--brand-default)" opacity="0.6" />
        <rect x="36" y="44" width="10" height="32" rx="2" fill="var(--brand-default)" opacity="0.4" />
        <rect x="52" y="34" width="10" height="42" rx="2" fill="var(--brand-default)" opacity="0.7" />
        <rect x="68" y="48" width="10" height="28" rx="2" fill="var(--brand-default)" opacity="0.5" />
      </g>

      <!-- Views: 视图/网格 -->
      <g v-else-if="scenario === 'views'">
        <rect x="16" y="20" width="28" height="24" rx="4" fill="var(--neutral-200)" />
        <rect x="52" y="20" width="28" height="24" rx="4" fill="var(--neutral-200)" />
        <rect x="16" y="52" width="28" height="24" rx="4" fill="var(--brand-200)" />
        <rect x="52" y="52" width="28" height="24" rx="4" fill="var(--neutral-200)" />
      </g>

      <!-- API Token: 钥匙 -->
      <g v-else-if="scenario === 'api-token'">
        <circle cx="36" cy="44" r="14" stroke="var(--neutral-400)" stroke-width="4" fill="none" />
        <path d="M46 54l30 30" stroke="var(--neutral-400)" stroke-width="4" stroke-linecap="round" />
        <path d="M70 70l-6 6M76 76l-6 6" stroke="var(--neutral-400)" stroke-width="3" stroke-linecap="round" />
      </g>

      <!-- Webhooks: 钩子/链接 -->
      <g v-else-if="scenario === 'webhooks'">
        <rect x="16" y="36" width="28" height="24" rx="4" fill="var(--neutral-200)" />
        <rect x="52" y="36" width="28" height="24" rx="4" fill="var(--neutral-200)" />
        <path d="M44 48h8" stroke="var(--brand-default)" stroke-width="3" stroke-linecap="round" stroke-dasharray="2 3" />
        <circle cx="44" cy="48" r="4" fill="var(--brand-default)" opacity="0.4" />
        <circle cx="52" cy="48" r="4" fill="var(--brand-default)" opacity="0.4" />
      </g>

      <!-- Gantt: 时间轴 -->
      <g v-else-if="scenario === 'gantt'">
        <rect x="12" y="24" width="72" height="8" rx="4" fill="var(--brand-default)" opacity="0.7" />
        <rect x="12" y="40" width="48" height="8" rx="4" fill="var(--brand-default)" opacity="0.4" />
        <rect x="12" y="56" width="60" height="8" rx="4" fill="var(--success-default)" opacity="0.5" />
        <rect x="12" y="72" width="32" height="8" rx="4" fill="var(--warning-default)" opacity="0.4" />
        <line x1="12" y1="18" x2="12" y2="84" stroke="var(--neutral-300)" stroke-width="1.5" />
      </g>

      <!-- Calendar: 日历 -->
      <g v-else-if="scenario === 'calendar'">
        <rect x="18" y="20" width="60" height="56" rx="6" fill="var(--neutral-200)" />
        <rect x="18" y="20" width="60" height="16" rx="6" fill="var(--brand-default)" opacity="0.6" />
        <circle cx="32" cy="50" r="4" fill="var(--neutral-300)" />
        <circle cx="48" cy="50" r="4" fill="var(--neutral-300)" />
        <circle cx="64" cy="50" r="4" fill="var(--neutral-300)" />
        <circle cx="40" cy="64" r="4" fill="var(--neutral-300)" />
        <circle cx="56" cy="64" r="4" fill="var(--brand-300)" />
      </g>

      <!-- Pages: 文档/书 -->
      <g v-else-if="scenario === 'pages'">
        <path d="M24 20h24l8 8v44a4 4 0 01-4 4H24a4 4 0 01-4-4V24a4 4 0 014-4z" fill="var(--neutral-200)" />
        <path d="M48 20v8h8" fill="var(--brand-200)" />
        <rect x="28" y="36" width="24" height="3" rx="1.5" fill="var(--neutral-500)" opacity="0.6" />
        <rect x="28" y="44" width="18" height="2" rx="1" fill="var(--neutral-400)" opacity="0.4" />
        <rect x="28" y="50" width="22" height="2" rx="1" fill="var(--neutral-400)" opacity="0.4" />
      </g>

      <!-- Cycles: 循环/时间盒 -->
      <g v-else-if="scenario === 'cycles'">
        <circle cx="48" cy="48" r="28" stroke="var(--neutral-300)" stroke-width="4" fill="none" stroke-dasharray="8 4" />
        <path d="M48 28v20l12 8" stroke="var(--brand-default)" stroke-width="3" stroke-linecap="round" />
        <circle cx="48" cy="48" r="4" fill="var(--brand-default)" />
      </g>

      <!-- Automation: 闪电/齿轮 -->
      <g v-else-if="scenario === 'automation'">
        <circle cx="48" cy="48" r="20" stroke="var(--neutral-300)" stroke-width="3" fill="none" />
        <circle cx="48" cy="48" r="10" stroke="var(--brand-default)" stroke-width="2" fill="none" />
        <path d="M44 28l4-4 4 4M52 68l-4 4-4-4M28 44l-4 4 4 4M68 52l4-4-4-4" stroke="var(--neutral-400)" stroke-width="2" stroke-linecap="round" />
        <path d="M48 36v8h6l-6 12v-8h-6l6-12z" fill="var(--brand-default)" opacity="0.7" />
      </g>

      <!-- Comments: 对话气泡 -->
      <g v-else-if="scenario === 'comments'">
        <path d="M22 24h44a4 4 0 014 4v28a4 4 0 01-4 4H36l-14 12V28a4 4 0 014-4z" fill="var(--neutral-200)" />
        <rect x="28" y="34" width="24" height="3" rx="1.5" fill="var(--neutral-400)" opacity="0.5" />
        <rect x="28" y="42" width="16" height="2" rx="1" fill="var(--neutral-300)" opacity="0.4" />
      </g>

      <!-- Default fallback: simple box -->
      <g v-else>
        <circle cx="48" cy="48" r="32" fill="var(--neutral-200)" />
        <rect x="32" y="40" width="32" height="4" rx="2" fill="var(--neutral-500)" opacity="0.5" />
        <rect x="36" y="48" width="24" height="3" rx="1.5" fill="var(--neutral-400)" opacity="0.4" />
      </g>
    </svg>

    <!-- Error 插画 -->
    <svg
      v-else-if="scenario === 'error'"
      class="app-empty__illustration"
      :width="illustrationPx"
      :height="illustrationPx"
      viewBox="0 0 96 96"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      aria-hidden="true"
    >
      <circle cx="48" cy="48" r="40" fill="var(--danger-50)" />
      <path d="M48 28v24" stroke="var(--danger-500)" stroke-width="5" stroke-linecap="round" />
      <circle cx="48" cy="66" r="3" fill="var(--danger-500)" />
    </svg>

    <!-- 标题与描述 -->
    <h3 class="app-empty__title">{{ resolvedTitle }}</h3>
    <p v-if="resolvedDescription" class="app-empty__desc">{{ resolvedDescription }}</p>

    <!-- 默认插槽（自定义内容） -->
    <div v-if="$slots.default" class="app-empty__content">
      <slot />
    </div>

    <!-- CTA 按钮 -->
    <div v-if="$slots.cta || $slots.secondary || ctaText || secondaryText" class="app-empty__actions">
      <button
        v-if="$slots.cta || ctaText"
        class="app-empty__cta"
        @click="emit('cta-click')"
      >
        <slot name="cta">{{ ctaText }}</slot>
      </button>
      <button
        v-if="$slots.secondary || secondaryText"
        class="app-empty__cta app-empty__cta--secondary"
        @click="emit('secondary-click')"
      >
        <slot name="secondary">{{ secondaryText }}</slot>
      </button>
    </div>
  </div>
</template>

<style scoped>
.app-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 48px 24px;
  text-align: center;
}

.app-empty--sm { padding: 32px 16px; }
.app-empty--md { padding: 48px 24px; }
.app-empty--lg { padding: 64px 32px; }

/* ---- 紧凑模式（嵌套容器内） ---- */
.app-empty--compact { padding: 20px 12px; }
.app-empty--compact .app-empty__title { font-size: 14px; margin-bottom: 4px; }
.app-empty--compact .app-empty__desc { font-size: 12px; margin-bottom: 10px; }
.app-empty--compact .app-empty__illustration { margin-bottom: 8px; }

/* ---- 入场动画 ---- */
@keyframes emptyFadeIn {
  from { opacity: 0; transform: translateY(8px); }
  to   { opacity: 1; transform: translateY(0); }
}

.app-empty {
  animation: emptyFadeIn 0.35s ease-out;
}

.app-empty__emoji {
  font-size: 48px;
  margin-bottom: 12px;
}

.app-empty__illustration {
  margin-bottom: 16px;
}

.app-empty--sm .app-empty__illustration { width: 64px; height: 64px; }
.app-empty--md .app-empty__illustration { width: 96px; height: 96px; }
.app-empty--lg .app-empty__illustration { width: 128px; height: 128px; }

.app-empty__title {
  font-size: 16px;
  font-weight: 600;
  color: var(--txt-primary, var(--text-primary));
  margin: 0 0 8px;
}

.app-empty__desc {
  font-size: 13px;
  color: var(--txt-tertiary, var(--text-tertiary));
  margin: 0 0 16px;
  line-height: 1.5;
  max-width: 320px;
}

.app-empty__content {
  margin-bottom: 12px;
}

.app-empty__actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  justify-content: center;
}

.app-empty__cta {
  padding: 6px 14px;
  border-radius: var(--radius-sm, 6px);
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  border: 1px solid var(--border-default);
  background: var(--bg-surface-1, var(--surface-1));
  color: var(--txt-primary);
  transition: all 0.15s;
  font-family: inherit;
}

.app-empty__cta:hover {
  background: var(--bg-surface-2, var(--surface-2));
}

.app-empty__cta--secondary {
  background: transparent;
  border-color: transparent;
  color: var(--txt-secondary, var(--text-secondary));
}

.app-empty__cta--secondary:hover {
  background: var(--bg-surface-2);
}
</style>
