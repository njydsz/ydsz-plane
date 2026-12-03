/**
 * CommandPalette (⌘K) — 全局命令面板。
 * 提供 Jump / Create / Search 三类命令源，支持模糊过滤、键盘导航、分组展示。
 */
<template>
  <Teleport to="body">
    <Transition name="cp-overlay">
      <div v-if="open" class="cp-overlay" @click.self="close">
        <div class="cp-dialog" role="dialog" aria-modal="true" :aria-label="t('commandPalette.ariaLabel')">
          <!-- 输入区 -->
          <div class="cp-input-wrap">
            <kbd class="cp-input-kbd">⌘K</kbd>
            <DynamicIcon name="Search" :size="18" class="cp-search-icon" />
            <input
              ref="inputRef"
              v-model="query"
              class="cp-input"
              :placeholder="mode === 'search' ? t('commandPalette.placeholderSearch') : t('commandPalette.placeholderCommand')"
              @keydown.esc="close"
              @keydown.enter="handleEnter"
              @keydown.down.prevent="moveDown"
              @keydown.up.prevent="moveUp"
              @input="handleInput"
            />
            <kbd class="cp-input-kbd cp-input-kbd--esc">ESC</kbd>
          </div>

          <!-- 主体 -->
          <div class="cp-body">
            <!-- 命令模式 (无搜索词) -->
            <template v-if="!query.trim() && mode === 'command'">
              <!-- 最近访问分组 -->
              <div v-if="recentItemsInWs.length > 0" class="cp-group">
                <div class="cp-group-title">{{ t('commandPalette.recentGroup') }}</div>
                <div
                  v-for="(item, idx) in recentItemsInWs.slice(0, 5)"
                  :key="'recent-' + item.type + '-' + item.id"
                  class="cp-item"
                  :class="{ 'cp-item--selected': selectedGroup === 'recent' && selectedIdx === idx }"
                  @click="goToRecent(item)"
                  @mousemove="selectedGroup = 'recent'; selectedIdx = idx"
                >
                  <span class="cp-item-icon">{{ item.icon }}</span>
                  <span class="cp-item-label">{{ item.name }}</span>
                  <span class="cp-item-meta">{{ item.projectName || typeLabel(item.type) }}</span>
                </div>
              </div>

              <div v-for="group in commandGroups" :key="group.title" class="cp-group">
                <div class="cp-group-title">{{ group.title }}</div>
                <div
                  v-for="(cmd, idx) in group.commands"
                  :key="cmd.id"
                  class="cp-item"
                  :class="{ 'cp-item--selected': isSelected(group, idx) }"
                  @click="execute(cmd)"
                  @mousemove="selectedGroup = group.title; selectedIdx = idx"
                >
                  <span class="cp-item-icon" :style="{ background: cmd.iconBg }">
                    {{ cmd.icon }}
                  </span>
                  <span class="cp-item-label">{{ cmd.label }}</span>
                  <kbd v-if="cmd.shortcut" class="cp-item-shortcut">{{ cmd.shortcut }}</kbd>
                </div>
              </div>

              <!-- 最近使用命令分组 -->
              <div v-if="recentCommands.length > 0" class="cp-group">
                <div class="cp-group-title">{{ t('commandPalette.recentCommandsGroup') }}</div>
                <div
                  v-for="(cmd, idx) in recentCommands.slice(0, RECENT_SHOW)"
                  :key="'recent-cmd-' + cmd.id"
                  class="cp-item"
                  :class="{ 'cp-item--selected': selectedGroup === 'recent-cmd' && selectedIdx === idx }"
                  @click="executeRecentCommand(cmd)"
                  @mousemove="selectedGroup = 'recent-cmd'; selectedIdx = idx"
                >
                  <span class="cp-item-icon" :style="{ background: cmd.iconBg }">
                    {{ cmd.icon }}
                  </span>
                  <span class="cp-item-label">{{ cmd.label }}</span>
                  <kbd v-if="cmd.shortcut" class="cp-item-shortcut">{{ cmd.shortcut }}</kbd>
                </div>
              </div>
            </template>

            <!-- 搜索模式 -->
            <template v-else>
              <!-- Loading -->
              <div v-if="store.loading" class="cp-status">
                <span class="cp-spinner" />{{ t('commandPalette.searching') }}
              </div>

              <!-- Results -->
              <template v-else-if="store.results">
                <!-- issues -->
                <div v-if="store.results.results.issues?.length" class="cp-group">
                  <div class="cp-group-title">{{ t('commandPalette.search.groupIssue') }}</div>
                  <div
                    v-for="(item, idx) in store.results.results.issues"
                    :key="'issue-' + item.id"
                    class="cp-item"
                    :class="{ 'cp-item--selected': isSelected('search', idx) }"
                    @click="goTo('issue', item)"
                    @mousemove="selectItem('search', idx)"
                  >
                    <span class="cp-item-icon cp-item-icon--hash">#</span>
                    <!-- eslint-disable-next-line vue/no-v-html -- highlight 由服务端 ts_headline 生成，内容已转义 -->
                    <span class="cp-item-label" v-html="item.highlight || item.name" />
                    <span class="cp-item-meta">{{ item.project_name }}</span>
                  </div>
                </div>

                <!-- sprints -->
                <div v-if="store.results.results.sprints?.length" class="cp-group">
                  <div class="cp-group-title">{{ t('commandPalette.search.groupSprint') }}</div>
                  <div
                    v-for="(item, idx) in store.results.results.sprints"
                    :key="'sprint-' + item.id"
                    class="cp-item"
                    :class="{ 'cp-item--selected': isSelected('search', offsetSprint + idx) }"
                    @click="goTo('sprint', item)"
                    @mousemove="selectItem('search', offsetSprint + idx)"
                  >
                    <span class="cp-item-icon" style="background: var(--extended-color-purple-50);">🏃</span>
                    <!-- eslint-disable-next-line vue/no-v-html -- highlight 由服务端 ts_headline 生成，内容已转义 -->
                    <span class="cp-item-label" v-html="item.highlight || item.name" />
                    <span class="cp-item-meta">{{ item.project_name }}</span>
                  </div>
                </div>

                <!-- versions -->
                <div v-if="store.results.results.versions?.length" class="cp-group">
                  <div class="cp-group-title">{{ t('commandPalette.search.groupVersion') }}</div>
                  <div
                    v-for="(item, idx) in store.results.results.versions"
                    :key="'version-' + item.id"
                    class="cp-item"
                    :class="{ 'cp-item--selected': isSelected('search', offsetVersion + idx) }"
                    @click="goTo('version', item)"
                    @mousemove="selectItem('search', offsetVersion + idx)"
                  >
                    <span class="cp-item-icon" style="background: var(--extended-color-emerald-50);">🚀</span>
                    <!-- eslint-disable-next-line vue/no-v-html -- highlight 由服务端 ts_headline 生成，内容已转义 -->
                    <span class="cp-item-label" v-html="item.highlight || item.name" />
                    <span class="cp-item-meta">{{ item.project_name }}</span>
                  </div>
                </div>

                <!-- projects -->
                <div v-if="store.results.results.projects?.length" class="cp-group">
                  <div class="cp-group-title">{{ t('commandPalette.search.groupProject') }}</div>
                  <div
                    v-for="(item, idx) in store.results.results.projects"
                    :key="'project-' + item.id"
                    class="cp-item"
                    :class="{ 'cp-item--selected': isSelected('search', offsetProject + idx) }"
                    @click="goTo('project', item)"
                    @mousemove="selectItem('search', offsetProject + idx)"
                  >
                    <span class="cp-item-icon" style="background: var(--extended-color-indigo-50);">📁</span>
                    <!-- eslint-disable-next-line vue/no-v-html -- highlight 由服务端 ts_headline 生成，内容已转义 -->
                    <span class="cp-item-label" v-html="item.highlight || item.name" />
                    <span class="cp-item-meta">{{ item.identifier ?? t('commandPalette.type.project') }}</span>
                  </div>
                </div>

                <!-- 空结果 -->
                <div v-if="isEmpty && !store.loading" class="cp-status">
                  <span class="cp-status-icon">🔍</span>
                  {{ t('commandPalette.emptyResult', { query }) }}
                </div>
              </template>

              <!-- 无搜索词提示 -->
              <div v-else-if="query.trim() && !store.loading && !store.results" class="cp-status">
                {{ t('commandPalette.searchHint') }}
              </div>
            </template>
          </div>

          <!-- 底部 hint -->
          <div class="cp-footer">
            <span><kbd>↑</kbd><kbd>↓</kbd> {{ t('commandPalette.footerNavigate') }}</span>
            <span><kbd>↵</kbd> {{ t('commandPalette.footerConfirm') }}</span>
            <span><kbd>ESC</kbd> {{ t('commandPalette.footerClose') }}</span>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { ref, computed, watch, nextTick, onMounted, onUnmounted } from "vue"
import { useRouter, useRoute } from "vue-router"
import { useSearchStore } from "@/stores/search"
import { useWorkspaceStore } from "@/stores/workspace"
import { useRecentVisitedStore } from "@/stores/recent-visited"
import { useTranslation } from "@/composables/useTranslation"

// ---------------------------------------------------------------------------
//  Router / Store
// ---------------------------------------------------------------------------
const { t } = useTranslation()
const router = useRouter()
const route = useRoute()
const store = useSearchStore()
const wsStore = useWorkspaceStore()
const recentStore = useRecentVisitedStore()

const open = computed(() => store.open)

// ---------------------------------------------------------------------------
//  Context-aware: 当前是否在项目内
// ---------------------------------------------------------------------------
/** 当前工作空间内的最近访问 */
const recentItemsInWs = computed(() =>
  wsStore.currentId ? recentStore.getByWorkspace(wsStore.currentId) : [],
)

// ---------------------------------------------------------------------------
//  Local state
// ---------------------------------------------------------------------------
const query = ref("")
const inputRef = ref<HTMLInputElement | null>(null)
const selectedGroup = ref(t("commandPalette.group.jump"))
const selectedIdx = ref(-1)
const mode = ref<"command" | "search">("command")

/** 最近使用命令列表（从 localStorage 读取） */
const recentCommands = ref<CommandDef[]>([])

/** localStorage key */
const RECENT_CMDS_KEY = "command-palette-recent"
/** 最多缓存条数 */
const RECENT_MAX = 20
/** 展示条数 */
const RECENT_SHOW = 5

let debounceTimer: ReturnType<typeof setTimeout> | null = null

// ---------------------------------------------------------------------------
//  Command definitions (Jump + Create)
// ---------------------------------------------------------------------------
interface CommandDef {
  id: string
  label: string
  icon: string
  iconBg: string
  shortcut?: string
  action: () => void
}

interface CommandGroupDef {
  title: string
  commands: CommandDef[]
}

const commandGroups = computed<CommandGroupDef[]>(() => {
  const wsId = wsStore.currentId
  const projectId = route.params.projectId ? Number(route.params.projectId) : null

  const groups: CommandGroupDef[] = [
    {
      title: t("commandPalette.group.jump"),
      commands: [
        {
          id: "go-home",
          label: t("commandPalette.cmd.home"),
          icon: "🏠",
          iconBg: "var(--brand-50)",
          action: () => router.push(`/${wsId}`),
        },
        {
          id: "go-projects",
          label: t("commandPalette.cmd.projects"),
          icon: "📁",
          iconBg: "var(--brand-50)",
          action: () => router.push(`/${wsId}/projects`),
        },
        {
          id: "go-search",
          label: t("commandPalette.cmd.globalSearch"),
          icon: "🔍",
          iconBg: "var(--neutral-200)",
          shortcut: "Ctrl+K",
          action: () => { mode.value = "search" },
        },
        {
          id: "go-notifications",
          label: t("commandPalette.cmd.notifications"),
          icon: "🔔",
          iconBg: "var(--amber-50)",
          action: () => router.push(`/${wsId}/notifications`),
        },
        {
          id: "go-workbench",
          label: t("commandPalette.cmd.workbench"),
          icon: "📋",
          iconBg: "var(--extended-color-indigo-50)",
          action: () => router.push(`/${wsId}/workbench`),
        },
        {
          id: "go-settings",
          label: t("commandPalette.cmd.workspaceSettings"),
          icon: "⚙️",
          iconBg: "var(--neutral-200)",
          action: () => router.push(`/${wsId}/settings`),
        },
      ],
    },
  ]

  // 项目上下文命令（进入项目后展示项目级视图跳转）
  if (projectId) {
    groups.push({
      title: t("commandPalette.group.project"),
      commands: [
        { id: "pj-dashboard", label: t("commandPalette.cmd.pjDashboard"), icon: "📊", iconBg: "var(--brand-50)", action: () => router.push(`/${wsId}/projects/${projectId}/dashboard`) },
        { id: "pj-board", label: t("commandPalette.cmd.pjBoard"), icon: "🗂️", iconBg: "var(--brand-50)", action: () => router.push(`/${wsId}/projects/${projectId}/board`) },
        { id: "pj-list", label: t("commandPalette.cmd.pjList"), icon: "📃", iconBg: "var(--brand-50)", action: () => router.push(`/${wsId}/projects/${projectId}/list`) },
        { id: "pj-sprints", label: t("commandPalette.cmd.pjSprints"), icon: "🏃", iconBg: "var(--extended-color-purple-50)", action: () => router.push(`/${wsId}/projects/${projectId}/sprints`) },
        { id: "pj-versions", label: t("commandPalette.cmd.pjVersions"), icon: "🏷️", iconBg: "var(--extended-color-emerald-50)", action: () => router.push(`/${wsId}/projects/${projectId}/versions`) },
        { id: "pj-pages", label: t("commandPalette.cmd.pjPages"), icon: "📄", iconBg: "var(--amber-50)", action: () => router.push(`/${wsId}/projects/${projectId}/pages`) },
        { id: "pj-gantt", label: t("commandPalette.cmd.pjGantt"), icon: "📈", iconBg: "var(--extended-color-indigo-50)", action: () => router.push(`/${wsId}/projects/${projectId}/gantt`) },
        { id: "pj-calendar", label: t("commandPalette.cmd.pjCalendar"), icon: "📅", iconBg: "var(--brand-50)", action: () => router.push(`/${wsId}/projects/${projectId}/calendar`) },
        { id: "pj-metrics", label: t("commandPalette.cmd.pjMetrics"), icon: "📉", iconBg: "var(--extended-color-cyan-50)", action: () => router.push(`/${wsId}/projects/${projectId}/metrics`) },
        { id: "pj-analytics", label: t("commandPalette.cmd.pjAnalytics"), icon: "🐞", iconBg: "var(--danger-50)", action: () => router.push(`/${wsId}/projects/${projectId}/analytics`) },
        { id: "pj-automation", label: t("commandPalette.cmd.pjAutomation"), icon: "🤖", iconBg: "var(--extended-color-purple-50)", action: () => router.push(`/${wsId}/projects/${projectId}/automation`) },
        { id: "pj-settings", label: t("commandPalette.cmd.pjSettings"), icon: "⚙️", iconBg: "var(--neutral-200)", action: () => router.push(`/${wsId}/projects/${projectId}/settings`) },
      ],
    })
  }

  groups.push({
    title: t("commandPalette.group.create"),
    commands: [
      {
        id: "create-issue",
        label: t("commandPalette.cmd.createIssue"),
        icon: "✏️",
        iconBg: "var(--brand-50)",
        shortcut: "C",
        action: () => {
          // 如果在项目内，打开创建弹窗；否则先跳项目列表
          const projectId = route.params.projectId
          if (projectId) {
            window.dispatchEvent(new CustomEvent("command:create-issue", { detail: { projectId } }))
          }
          router.push(`/${wsId}/projects`)
        },
      },
      {
        id: "create-project",
        label: t("commandPalette.cmd.createProject"),
        icon: "📂",
        iconBg: "var(--extended-color-emerald-50)",
        action: () => window.dispatchEvent(new CustomEvent("command:create-project")),
      },
      {
        id: "create-sprint",
        label: t("commandPalette.cmd.createSprint"),
        icon: "🏃",
        iconBg: "var(--extended-color-purple-50)",
        action: () => window.dispatchEvent(new CustomEvent("command:create-sprint")),
      },
    ],
  })

  // 设置分组（工作空间级设置入口）
  groups.push({
    title: t("commandPalette.group.settings"),
    commands: [
      { id: "st-webhooks", label: t("commandPalette.cmd.stWebhooks"), icon: "🔗", iconBg: "var(--neutral-200)", action: () => router.push(`/${wsId}/settings/webhooks`) },
      { id: "st-notifications", label: t("commandPalette.cmd.stNotifications"), icon: "🔔", iconBg: "var(--brand-50)", action: () => router.push(`/${wsId}/settings/notifications`) },
      { id: "st-audit", label: t("commandPalette.cmd.stAudit"), icon: "🛡️", iconBg: "var(--extended-color-indigo-50)", action: () => router.push(`/${wsId}/audit-logs`) },
      { id: "st-apikeys", label: t("commandPalette.cmd.stApikeys"), icon: "🗝️", iconBg: "var(--danger-50)", action: () => router.push({ path: `/${wsId}/settings`, query: { tab: "api-tokens" } }) },
    ],
  })

  return groups
})

// ---------------------------------------------------------------------------
//  Selection / Navigation
// ---------------------------------------------------------------------------
const allCommandFlat = computed(() => {
  const groups = commandGroups.value
  const base = groups.flatMap((g, gi) => g.commands.map((cmd, ci) => ({ group: g.title, idx: ci, gi, cmd })))
  // 追加最近使用分组
  const recentCmds = recentCommands.value.slice(0, RECENT_SHOW)
  if (recentCmds.length > 0) {
    return [...base, ...recentCmds.map((cmd, ci) => ({ group: "recent-cmd" as const, idx: ci, gi: groups.length, cmd }))]
  }
  return base
})

const offsetSprint = computed(() => store.results?.results.issues?.length ?? 0)
const offsetVersion = computed(() => offsetSprint.value + (store.results?.results.sprints?.length ?? 0))
const offsetProject = computed(() => offsetVersion.value + (store.results?.results.versions?.length ?? 0))

function isSelected(group: Pick<CommandGroupDef, "title"> | string, idx: number) {
  const g = typeof group === "string" ? group : group.title
  return selectedGroup.value === g && selectedIdx.value === idx
}

function selectItem(groupTitle: string, idx: number) {
  selectedGroup.value = groupTitle
  selectedIdx.value = idx
}

function moveDown() {
  if (mode.value === "command") {
    const flat = allCommandFlat.value
    if (flat.length === 0) return
    const currentGlobalIdx = flat.findIndex(f => f.group === selectedGroup.value && f.idx === selectedIdx.value)
    const next = currentGlobalIdx + 1
    if (next >= flat.length) return
    selectedGroup.value = flat[next].group
    selectedIdx.value = flat[next].idx
  } else {
    // Search mode: navigate through search results
    const allItems = getAllSearchItems()
    if (allItems.length === 0) return
    const totalFlatIdx = getTotalFlatIdx()
    selectedIdx.value = Math.min(totalFlatIdx + 1, allItems.length - 1)
    // Recalculate selectedGroup based on position
    const issueCount = store.results?.results.issues?.length ?? 0
    const sprintCount = store.results?.results.sprints?.length ?? 0
    const versionCount = store.results?.results.versions?.length ?? 0
    if (selectedIdx.value < issueCount) {
      selectedGroup.value = "search-issues"
    } else if (selectedIdx.value < issueCount + sprintCount) {
      selectedGroup.value = "search-sprints"
    } else if (selectedIdx.value < issueCount + sprintCount + versionCount) {
      selectedGroup.value = "search-versions"
    } else {
      selectedGroup.value = "search-projects"
    }
  }
}

function moveUp() {
  if (mode.value === "command") {
    const flat = allCommandFlat.value
    if (flat.length === 0) return
    const currentGlobalIdx = flat.findIndex(f => f.group === selectedGroup.value && f.idx === selectedIdx.value)
    const prev = currentGlobalIdx - 1
    if (prev < 0) return
    selectedGroup.value = flat[prev].group
    selectedIdx.value = flat[prev].idx
  } else {
    const totalFlatIdx = getTotalFlatIdx()
    selectedIdx.value = Math.max(totalFlatIdx - 1, 0)
    // Recalculate selectedGroup
    const issueCount = store.results?.results.issues?.length ?? 0
    const sprintCount = store.results?.results.sprints?.length ?? 0
    const versionCount = store.results?.results.versions?.length ?? 0
    if (selectedIdx.value < issueCount) {
      selectedGroup.value = "search-issues"
    } else if (selectedIdx.value < issueCount + sprintCount) {
      selectedGroup.value = "search-sprints"
    } else if (selectedIdx.value < issueCount + sprintCount + versionCount) {
      selectedGroup.value = "search-versions"
    } else {
      selectedGroup.value = "search-projects"
    }
  }
}

function getTotalFlatIdx(): number {
  if (selectedGroup.value === "search-issues") return selectedIdx.value
  if (selectedGroup.value === "search-sprints") return (store.results?.results.issues?.length ?? 0) + selectedIdx.value
  if (selectedGroup.value === "search-versions") return (store.results?.results.issues?.length ?? 0) + (store.results?.results.sprints?.length ?? 0) + selectedIdx.value
  if (selectedGroup.value === "search-projects") return offsetProject.value + selectedIdx.value
  return selectedIdx.value
}

function getAllSearchItems(): any[] {
  const r = store.results
  if (!r) return []
  return [
    ...(r.results.issues || []).map(i => ({ ...i, _type: 'issue' })),
    ...(r.results.sprints || []).map(i => ({ ...i, _type: 'sprint' })),
    ...(r.results.versions || []).map(i => ({ ...i, _type: 'version' })),
    ...(r.results.projects || []).map(i => ({ ...i, _type: 'project' })),
  ]
}

function getSelectedSearchItem(): any {
  const items = getAllSearchItems()
  const flatIdx = getTotalFlatIdx()
  if (flatIdx >= 0 && flatIdx < items.length) return items[flatIdx]
  return null
}

// ---------------------------------------------------------------------------
//  Actions
// ---------------------------------------------------------------------------
function execute(cmd: CommandDef) {
  saveRecentCommand(cmd)
  cmd.action()
  close()
}

/** 执行最近使用列表中的命令 */
function executeRecentCommand(cmd: CommandDef) {
  saveRecentCommand(cmd)
  cmd.action()
  close()
}

/** 将命令写入 localStorage 最近使用（去重 + FIFO，上限 RECENT_MAX 条） */
function saveRecentCommand(cmd: CommandDef) {
  try {
    const stored = localStorage.getItem(RECENT_CMDS_KEY)
    let list: CommandDef[] = stored ? JSON.parse(stored) : []
    // 去重：移除同 id 的旧条目
    list = list.filter((c: CommandDef) => c.id !== cmd.id)
    // 头部插入
    list.unshift({ ...cmd, action: () => {} })
    // 截断至上限
    if (list.length > RECENT_MAX) list = list.slice(0, RECENT_MAX)
    localStorage.setItem(RECENT_CMDS_KEY, JSON.stringify(list))
    recentCommands.value = list
  } catch {
    /* localStorage 不可用时静默忽略 */
  }
}

/** 从 localStorage 加载最近使用命令列表 */
function loadRecentCommands() {
  try {
    const stored = localStorage.getItem(RECENT_CMDS_KEY)
    if (stored) {
      const list: CommandDef[] = JSON.parse(stored)
      recentCommands.value = list
    }
  } catch {
    recentCommands.value = []
  }
}

function goTo(type: string, item: any) {
  const wsId = wsStore.currentId
  if (type === 'issue') {
    router.push(`/${wsId}/projects/${item.project_id}/issues/${item.id}`)
    recentStore.add({
      id: item.id,
      type: "issue",
      name: item.name,
      projectName: item.project_name,
      workspaceId: wsId,
      href: `/${wsId}/projects/${item.project_id}/issues/${item.id}`,
      icon: "#",
    })
  }
  else if (type === 'sprint') {
    router.push(`/${wsId}/projects/${item.project_id}/sprints/${item.id}`)
    recentStore.add({
      id: item.id,
      type: "sprint",
      name: item.name,
      projectName: item.project_name,
      workspaceId: wsId,
      href: `/${wsId}/projects/${item.project_id}/sprints/${item.id}`,
      icon: "🏃",
    })
  }
  else if (type === 'version') {
    router.push(`/${wsId}/projects/${item.project_id}/versions/${item.id}`)
    recentStore.add({
      id: item.id,
      type: "version",
      name: item.name,
      projectName: item.project_name,
      workspaceId: wsId,
      href: `/${wsId}/projects/${item.project_id}/versions/${item.id}`,
      icon: "🚀",
    })
  }
  else if (type === 'project') {
    router.push(`/${wsId}/projects/${item.id}`)
    recentStore.add({
      id: item.id,
      type: "project",
      name: item.name,
      projectName: item.name,
      workspaceId: wsId,
      href: `/${wsId}/projects/${item.id}`,
      icon: "📁",
    })
  }
  close()
}

/** 跳转到最近访问记录 */
function goToRecent(item: import("@/stores/recent-visited").RecentItem) {
  router.push(item.href)
  recentStore.add({
    id: item.id,
    type: item.type,
    name: item.name,
    projectName: item.projectName,
    workspaceId: item.workspaceId,
    href: item.href,
    icon: item.icon,
  })
  close()
}

/** 类型 → 标签 */
function typeLabel(type: string): string {
  const map: Record<string, string> = {
    issue: t("commandPalette.type.issue"),
    sprint: t("commandPalette.type.sprint"),
    version: t("commandPalette.type.version"),
    project: t("commandPalette.type.project"),
  }
  return map[type] ?? type
}

function handleEnter() {
  if (mode.value === "command") {
    const cmd = allCommandFlat.value.find(f => f.group === selectedGroup.value && f.idx === selectedIdx.value)
    if (cmd) execute(cmd.cmd)
  } else {
    const item = getSelectedSearchItem()
    if (item) goTo(item._type, item)
  }
}

// ---------------------------------------------------------------------------
//  Search debounce
// ---------------------------------------------------------------------------
function handleInput() {
  selectedIdx.value = -1
  selectedGroup.value = t("commandPalette.group.jump")

  // Mode switching based on query
  if (query.value.trim()) {
    mode.value = "search"
  } else {
    mode.value = "command"
    store.clear()
    return
  }

  if (debounceTimer) clearTimeout(debounceTimer)
  debounceTimer = setTimeout(() => {
    if (query.value.trim() && wsStore.current) {
      store.search(wsStore.current.id, query.value)
    }
  }, 200)
}

// ---------------------------------------------------------------------------
//  Computed
// ---------------------------------------------------------------------------
const isEmpty = computed(() => {
  const r = store.results
  if (!r) return true
  return (!r.results.issues?.length) && (!r.results.sprints?.length) && (!r.results.versions?.length)
})

// ---------------------------------------------------------------------------
//  Open / Close
// ---------------------------------------------------------------------------
function close() {
  store.clear()
  query.value = ""
  selectedIdx.value = -1
  selectedGroup.value = t("commandPalette.group.jump")
  mode.value = "command"
}

watch(open, (val) => {
  if (val) {
    query.value = ""
    mode.value = "command"
    selectedIdx.value = -1
    selectedGroup.value = t("commandPalette.group.jump")
    loadRecentCommands()
    nextTick(() => inputRef.value?.focus())
  }
})

// ---------------------------------------------------------------------------
//  Global hotkey
// ---------------------------------------------------------------------------
function handleKeydown(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key === 'k') {
    e.preventDefault()
    store.toggle()
  }
  // 'c' for quick create (when not in input)
  if (e.key === 'c' && !e.ctrlKey && !e.metaKey && !e.altKey) {
    const target = e.target as HTMLElement
    const isInput = target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable
    if (!isInput && wsStore.currentId) {
      e.preventDefault()
      mode.value = "command"
      // Set filter to show create commands
      selectedGroup.value = t("commandPalette.group.create")
      selectedIdx.value = 0
      // Open palette if not open
      if (!store.open) store.toggle()
      // If palette is already open, just switch mode
      query.value = ""
    }
  }
}

onMounted(() => {
  document.addEventListener('keydown', handleKeydown)
})

onUnmounted(() => {
  document.removeEventListener('keydown', handleKeydown)
})
</script>

<style scoped>
/* ---- Overlay ---- */
.cp-overlay {
  position: fixed;
  inset: 0;
  z-index: 9999;
  display: flex;
  align-items: flex-start;
  justify-content: center;
  padding-top: 12vh;
  background: var(--bg-backdrop, rgba(15, 23, 42, 0.4));
  backdrop-filter: blur(4px);
}

/* ---- Dialog ---- */
.cp-dialog {
  width: 600px;
  max-width: 92vw;
  max-height: 70vh;
  display: flex;
  flex-direction: column;
  background: var(--bg-surface-1);
  border-radius: var(--radius-lg, 12px);
  box-shadow: var(--shadow-overlay-200);
  border: 1px solid var(--border-subtle);
  overflow: hidden;
}

/* ---- Input ---- */
.cp-input-wrap {
  display: flex;
  align-items: center;
  padding: 12px 16px;
  border-bottom: 1px solid var(--border-subtle);
  gap: 10px;
}

.cp-input-kbd {
  font-size: 10px;
  padding: 2px 6px;
  border-radius: 4px;
  background: var(--bg-layer-1);
  color: var(--txt-tertiary);
  font-family: var(--font-mono);
  border: 1px solid var(--border-subtle);
  flex-shrink: 0;
}

.cp-input-kbd--esc {
  margin-left: auto;
}

.cp-search-icon {
  color: var(--txt-tertiary);
  flex-shrink: 0;
}

.cp-input {
  flex: 1;
  border: none;
  outline: none;
  font-size: 15px;
  color: var(--txt-primary);
  background: transparent;
  min-width: 0;
}

.cp-input::placeholder {
  color: var(--txt-placeholder);
}

/* ---- Body ---- */
.cp-body {
  max-height: 380px;
  overflow-y: auto;
  padding: 8px 0;
  flex: 1;
}

.cp-group {
  padding: 4px 0;
}

.cp-group-title {
  padding: 6px 16px;
  font-size: 11px;
  font-weight: 600;
  color: var(--txt-tertiary);
  text-transform: uppercase;
  letter-spacing: 0.5px;
}

.cp-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 16px;
  cursor: pointer;
  font-size: 14px;
  border-radius: 4px;
  margin: 0 4px;
  transition: background 0.1s;
}

.cp-item:hover,
.cp-item--selected {
  background: var(--bg-accent-subtle, var(--brand-50));
}

.cp-item-icon {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 14px;
  flex-shrink: 0;
}

.cp-item-icon--hash {
  background: var(--neutral-200);
  color: var(--txt-tertiary);
  font-weight: 600;
  font-size: 12px;
}

.cp-item-label {
  flex: 1;
  color: var(--txt-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cp-item-label :deep(b) {
  font-weight: 600;
  color: var(--txt-accent-primary);
}

.cp-item-meta {
  font-size: 12px;
  color: var(--txt-tertiary);
  flex-shrink: 0;
}

.cp-item-shortcut {
  font-size: 11px;
  padding: 2px 6px;
  border-radius: 4px;
  background: var(--bg-layer-1);
  color: var(--txt-tertiary);
  font-family: var(--font-mono);
  border: 1px solid var(--border-subtle);
}

/* ---- Status ---- */
.cp-status {
  padding: 24px;
  text-align: center;
  color: var(--txt-tertiary);
  font-size: 14px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
}

.cp-status-icon {
  font-size: 20px;
}

.cp-spinner {
  width: 14px;
  height: 14px;
  border: 2px solid var(--border-subtle);
  border-top-color: var(--brand-default);
  border-radius: 50%;
  animation: cp-spin 0.6s linear infinite;
  display: inline-block;
}

@keyframes cp-spin {
  to { transform: rotate(360deg); }
}

/* ---- Footer ---- */
.cp-footer {
  display: flex;
  gap: 16px;
  padding: 8px 16px;
  border-top: 1px solid var(--border-subtle);
  font-size: 11px;
  color: var(--txt-tertiary);
}

.cp-footer kbd {
  padding: 1px 4px;
  border-radius: 3px;
  background: var(--bg-layer-1);
  border: 1px solid var(--border-subtle);
  font-family: var(--font-mono);
  font-size: 10px;
}

/* ---- Transition ---- */
.cp-overlay-enter-active,
.cp-overlay-leave-active {
  transition: opacity 0.15s ease;
}

.cp-overlay-enter-active .cp-dialog,
.cp-overlay-leave-active .cp-dialog {
  transition: transform 0.15s ease, opacity 0.15s ease;
}

.cp-overlay-enter-from,
.cp-overlay-leave-to {
  opacity: 0;
}

.cp-overlay-enter-from .cp-dialog,
.cp-overlay-leave-to .cp-dialog {
  transform: translateY(-8px) scale(0.98);
  opacity: 0;
}
</style>
