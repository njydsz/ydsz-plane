<script setup lang="ts">
/**
 * KnowledgePageDetailView — 单篇文档详情 + Tiptap Markdown 编辑器。
 *
 * 功能：
 *   - Tiptap Markdown 编辑器（@tiptap/extension-markdown）+ 实时预览切换
 *   - 标题行内编辑、状态 badge（draft / published / archived）
 *   - 版本历史 tab：快照列表 + 查看 / 回滚
 *   - 关联需求/任务/缺陷 tab：搜索需求/任务/缺陷 + 增删关联
 *   - 乐观锁 version 字段（PATCH 时携带当前 version）
 */
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useEditor, EditorContent } from "@tiptap/vue-3";

import { completeExtensions } from "@/lib/editor/extensions";
import {
  knowledgeApi,
  type KnowledgePage,
  type KnowledgePageRelation,
  type KnowledgePageVersion,
  type PageStatus,
} from "@/api/services/knowledge";
import { searchApi } from "@/api/services/search";
import { AppButton, PageCommentThread, DynamicIcon } from "@/components";
import { renderMarkdown } from "@/lib/markdown";
import { useWorkspaceStore } from "@/stores/workspace";
import { toast } from "@/lib/toast";
import { useConfirm } from "@/composables/useConfirm";
import { useTranslation } from "@/composables/useTranslation";

const confirm = useConfirm();
const { t } = useTranslation();

/* ===== Props / Emit ===== */
const props = defineProps<{
  page: KnowledgePage;
  workspaceId: number;
  spaceId: number;
}>();

const wsStore = useWorkspaceStore();

/** 是否具备评论审核权限（comment:moderate）——驱动评论隐藏 / 取消隐藏入口 */
const canModerateComment = computed(() => wsStore.hasPermission("comment:moderate"));

const emit = defineEmits<{
  (e: "deleted", id: number): void;
  (e: "saved", page: KnowledgePage): void;
}>();

/* ===== 编辑器状态 ===== */
const editorMd = ref(props.page.content_md ?? "");
const dirty = ref(false);
const saving = ref(false);
const previewMode = ref(false);

const editor = useEditor({
  extensions: completeExtensions(t("knowledge.editorPlaceholder")),
  content: editorMd.value,
  editable: true,
  editorProps: {
    attributes: {
      class: "km-editor__content",
    },
  },
  onUpdate({ editor: ed }) {
    editorMd.value = ed.getHTML();
    dirty.value = true;
  },
});

/* 同步外部 content_md 变化 */
watch(
  () => props.page.content_md,
  (val) => {
    if (editor.value && val !== undefined && val !== editor.value.getHTML()) {
      editor.value.commands.setContent(val, { emitUpdate: false });
      editorMd.value = val;
      dirty.value = false;
    }
  },
);

onBeforeUnmount(() => {
  editor.value?.destroy();
});

/* ===== 状态 ===== */
const statusLabels = computed<Record<PageStatus, string>>(() => ({
  draft: t("knowledge.status.draft"),
  published: t("knowledge.status.published"),
  archived: t("knowledge.status.archived"),
}));

/* ===== 保存 ===== */
async function savePage() {
  if (!dirty.value) return;
  saving.value = true;
  try {
    const updated = await knowledgeApi.updatePage(
      props.workspaceId, props.spaceId, props.page.id,
      {
        title: props.page.title,
        content_md: editorMd.value,
        version: props.page.version,
      },
    );
    dirty.value = false;
    toast.success(t("knowledge.saveSuccessVersion", { version: updated.version }));
    emit("saved", updated);
    await loadVersions();
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("knowledge.saveFailed"));
  } finally {
    saving.value = false;
  }
}

/* ===== 状态切换 ===== */
async function changeStatus(status: PageStatus) {
  if (props.page.status === status) return;
  const confirms: Partial<Record<PageStatus, { title: string; message: string }>> = {
    published: {
      title: t("knowledge.confirmPublishTitle"),
      message: t("knowledge.confirmPublishMessage", { title: props.page.title }),
    },
    archived: {
      title: t("knowledge.confirmArchiveTitle"),
      message: t("knowledge.confirmArchiveMessage", { title: props.page.title }),
    },
    draft: {
      title: t("knowledge.confirmDraftTitle"),
      message: t("knowledge.confirmDraftMessage", { title: props.page.title }),
    },
  };
  const action = confirms[status];
  if (action && !await confirm({ ...action, confirmText: t("common.confirm") })) return;
  try {
    const updated = await knowledgeApi.updatePage(
      props.workspaceId, props.spaceId, props.page.id,
      { status, version: props.page.version },
    );
    emit("saved", updated);
    toast.success(
      t("knowledge.statusUpdated", { label: statusLabels.value[status] }),
    );
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("knowledge.statusUpdateFailed"));
  }
}

/* ===== 版本历史 ===== */
const versions = ref<KnowledgePageVersion[]>([]);
const versionsLoading = ref(false);
const viewingVersion = ref<KnowledgePageVersion | null>(null);

/* ===== 版本对比 ===== */
const diffSourceVer = ref<KnowledgePageVersion | null>(null);
const diffTargetVer = ref<KnowledgePageVersion | null>(null);
const showDiffView = ref(false);

function selectForDiff(v: KnowledgePageVersion) {
  if (!diffSourceVer.value) {
    diffSourceVer.value = v;
  } else if (!diffTargetVer.value && v.id !== diffSourceVer.value.id) {
    diffTargetVer.value = v;
  } else {
    diffSourceVer.value = v;
    diffTargetVer.value = null;
  }
}

function startDiff() {
  if (diffSourceVer.value && diffTargetVer.value) {
    showDiffView.value = true;
  }
}

function exitDiff() {
  showDiffView.value = false;
  diffSourceVer.value = null;
  diffTargetVer.value = null;
}

/** 简单的行内 diff 计算 */
const diffResult = computed(() => {
  if (!diffSourceVer.value || !diffTargetVer.value) return [];
  const oldLines = (diffSourceVer.value.content_md ?? "").split("\n");
  const newLines = (diffTargetVer.value.content_md ?? "").split("\n");
  const result: Array<{ type: "same" | "add" | "del"; text: string }> = [];

  // 简化 diff：逐行对比（LCS 简化版）
  const maxLen = Math.max(oldLines.length, newLines.length);
  const oldSet = new Set(oldLines);
  const newSet = new Set(newLines);

  for (const line of oldLines) {
    if (!newSet.has(line)) {
      result.push({ type: "del", text: line });
    }
  }
  for (const line of newLines) {
    if (!oldSet.has(line)) {
      result.push({ type: "add", text: line });
    } else {
      result.push({ type: "same", text: line });
    }
  }
  // 如果上面的结果太冗长，回退到逐行对比
  if (result.length > maxLen * 2) {
    result.length = 0;
    for (let i = 0; i < maxLen; i++) {
      const o = oldLines[i] ?? "";
      const n = newLines[i] ?? "";
      if (o === n) {
        result.push({ type: "same", text: o });
      } else {
        if (o) result.push({ type: "del", text: o });
        if (n) result.push({ type: "add", text: n });
      }
    }
  }
  return result;
});

async function loadVersions() {
  versionsLoading.value = true;
  try {
    versions.value = await knowledgeApi.listVersions(
      props.workspaceId, props.spaceId, props.page.id,
    );
  } catch {
    versions.value = [];
  } finally {
    versionsLoading.value = false;
  }
}

function viewVersion(v: KnowledgePageVersion) {
  viewingVersion.value = v;
  previewMode.value = true;
}

function exitVersionPreview() {
  viewingVersion.value = null;
  previewMode.value = false;
}

async function revertToVersion(v: KnowledgePageVersion) {
  if (!await confirm({
    title: t("knowledge.revertConfirmTitle"),
    message: t("knowledge.revertConfirmMessage", { version: v.version }),
    confirmText: t("knowledge.revertAction"),
    variant: "danger",
  })) return;
  try {
    const updated = await knowledgeApi.revertVersion(
      props.workspaceId, props.spaceId, props.page.id, v.version,
    );
    editorMd.value = updated.content_md ?? "";
    if (editor.value) {
      editor.value.commands.setContent(updated.content_md ?? "", { emitUpdate: false });
    }
    dirty.value = false;
    exitVersionPreview();
    emit("saved", updated);
    toast.success(t("knowledge.revertedVersion", { version: v.version }));
    await loadVersions();
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("knowledge.revertFailed"));
  }
}

/* ===== 侧边栏 Tab ===== */
const activeTab = ref<"history" | "relations">("history");

/* ===== 关联需求/任务/缺陷 ===== */
const relations = ref<KnowledgePageRelation[]>([]);
const relationsLoading = ref(false);
const relationSearch = ref("");
const relationResults = ref<
  Array<{ id: number; identifier: string; name: string; project_id: number; project_name: string }>
>([]);
const relationSearchOpen = ref(false);
const addingRelation = ref(false);

async function loadRelations() {
  relationsLoading.value = true;
  try {
    relations.value = await knowledgeApi.listRelations(
      props.workspaceId, props.spaceId, props.page.id,
    );
  } catch {
    relations.value = [];
  } finally {
    relationsLoading.value = false;
  }
}

async function searchIssues() {
  if (!relationSearch.value.trim()) {
    relationResults.value = [];
    return;
  }
  try {
    const res = await searchApi.searchWorkspace(props.workspaceId, {
      q: relationSearch.value.trim(),
      types: "issue",
      limit: 8,
    });
    relationResults.value = (res.results.issues ?? []).map((i) => ({
      id: i.id,
      identifier: i.identifier ?? `#${i.id}`,
      name: i.name,
      project_id: i.project_id,
      project_name: i.project_name ?? "",
    }));
  } catch {
    relationResults.value = [];
  }
}

async function addRelation(issueId: number) {
  addingRelation.value = true;
  try {
    await knowledgeApi.addRelation(props.workspaceId, props.spaceId, props.page.id, issueId);
    relationSearch.value = "";
    relationResults.value = [];
    relationSearchOpen.value = false;
    toast.success(t("knowledge.linkAdded"));
    await loadRelations();
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("knowledge.addLinkFailed"));
  } finally {
    addingRelation.value = false;
  }
}

async function removeRelation(rel: KnowledgePageRelation) {
  if (!await confirm({
    title: t("knowledge.removeLinkTitle"),
    message: t("knowledge.removeLinkMessage"),
    confirmText: t("common.delete"),
    variant: "danger",
  })) return;
  try {
    await knowledgeApi.removeRelation(props.workspaceId, props.spaceId, props.page.id, rel.id);
    relations.value = relations.value.filter((r) => r.id !== rel.id);
    toast.success(t("knowledge.linkRemoved"));
  } catch (e: unknown) {
    toast.error(e instanceof Error ? e.message : t("knowledge.removeLinkFailed"));
  }
}

/* ===== 工具 ===== */
function fmtTime(iso: string): string {
  const d = new Date(iso);
  return `${d.getFullYear()}/${String(d.getMonth() + 1).padStart(2, "0")}/${String(
    d.getDate(),
  ).padStart(2, "0")} ${String(d.getHours()).padStart(2, "0")}:${String(
    d.getMinutes(),
  ).padStart(2, "0")}`;
}

onMounted(() => {
  loadVersions();
  loadRelations();
});

// 保留既有实现（模板暂未引用）
defineExpose({
  EditorContent,
  PageCommentThread,
  DynamicIcon,
  renderMarkdown,
  canModerateComment,
  selectForDiff,
  startDiff,
  exitDiff,
  diffResult,
  viewVersion,
  revertToVersion,
  activeTab,
  searchIssues,
  addRelation,
  removeRelation,
  fmtTime,
});
</script>

<template>
  <div class="kpage">
    <!-- 标题栏 -->
    <header class="kpage__header">
      <span class="kpage__title">{{ page.title }}</span>
      <div class="kpage__meta">
        <span
          class="status-badge"
          :class="`status-badge--${page.status}`"
        >{{ statusLabels[page.status] }}</span>
        <span class="kpage__version">v{{ page.version }}</span>
        <span v-if="dirty" class="kpage__dirty-dot" :title="t('knowledge.unsaved')">*</span>
      </div>
    </header>

    <!-- 状态操作栏 -->
    <div class="kpage__toolbar">
      <div class="kpage__status-actions">
        <AppButton
          v-if="page.status !== 'published'"
          size="sm"
          variant="secondary"
          @click="changeStatus('published')"
        >
{{ t("knowledge.publish") }}
</AppButton>
        <AppButton
          v-if="page.status !== 'draft'"
          size="sm"
          variant="secondary"
          @click="changeStatus('draft')"
        >
{{ t("knowledge.toDraft") }}
</AppButton>
        <AppButton
          v-if="page.status !== 'archived'"
          size="sm"
          variant="secondary"
          @click="changeStatus('archived')"
        >
{{ t("knowledge.archive") }}
</AppButton>
        <AppButton
          v-if="page.status === 'archived'"
          size="sm"
          variant="secondary"
          @click="changeStatus('published')"
        >
{{ t("knowledge.republish") }}
</AppButton>
      </div>
      <div class="kpage__actions">
        <span v-if="saving" class="kpage__saving">{{ t("knowledge.saving") }}</span>
        <AppButton
          size="sm"
          :loading="saving"
          :disabled="saving || !dirty"
          @click="savePage"
        >
{{ saving ? t("knowledge.saving") : t("knowledge.save") }}
</AppButton>
      </div>
    </div>

    <!-- 编辑器 / 预览 -->
    <div class="kpage__editor-wrap">
      <!-- 编辑工具栏 -->
      <div v-if="!previewMode && editor" class="km-toolbar">
        <button
          class="km-toolbar__btn"
          title="{{ t('richEditor.toolbar.bold') }}"
          @click="editor.chain().focus().toggleBold().run()"
        >
<strong>B</strong>
</button>
        <button
          class="km-toolbar__btn"
          title="{{ t('richEditor.toolbar.italic') }}"
          @click="editor.chain().focus().toggleItalic().run()"
        >
<em>I</em>
</button>
        <button
          class="km-toolbar__btn"
          title="{{ t('richEditor.toolbar.heading2') }}"
          @click="editor.chain().focus().toggleHeading({ level: 2 }).run()"
        >
H2
</button>
        <button
          class="km-toolbar__btn"
          title="{{ t('richEditor.toolbar.heading3') }}"
          @click="editor.chain().focus().toggleHeading({ level: 3 }).run()"
        >
H3
</button>
        <button
          class="km-toolbar__btn"
          title="{{ t('richEditor.toolbar.bulletList') }}"
          @click="editor.chain().focus().toggleBulletList().run()"
        >
•≡
</button>
        <button
          class="km-toolbar__btn"
          title="{{ t('richEditor.toolbar.orderedList') }}"
          @click="editor.chain().focus().toggleOrderedList().run()"
        >
1≡
</button>
        <button
          class="km-toolbar__btn"
          title="{{ t('richEditor.toolbar.taskList') }}"
          @click="editor.chain().focus().toggleTaskList().run()"
        >
☑
</button>
        <button
          class="km-toolbar__btn"
          title="{{ t('richEditor.toolbar.codeBlock') }}"
          @click="editor.chain().focus().toggleCodeBlock().run()"
        >
&lt;/&gt;
</button>
        <button
          class="km-toolbar__btn"
          title="{{ t('richEditor.toolbar.blockquote') }}"
          @click="editor.chain().focus().toggleBlockquote().run()"
        >
❝
</button>
      </div>

      <!-- 预览模式标题栏 -->
      <div v-if="previewMode" class="km-preview-bar">
        <span v-if="viewingVersion">
          {{ t("knowledge.viewingVersion", { version: viewingVersion.version }) }}
          <template v-if="viewingVersion.change_summary"> · {{ viewingVersion.change_summary }}</template></span></div></div></div></template>
          · {{ fmtTime(viewingVersion.created_at) }}
        </span>
        <span v-else>{{ t("knowledge.previewMode") }}</span>
        <AppButton size="sm" variant="secondary" @click="exitVersionPreview">{{ t("knowledge.backToEdit") }}</AppButton>
      </div>

      <!-- 编辑区 / 预览区 -->
      <div class="km-editor">
        <EditorContent
          v-if="!previewMode && editor"
          :editor="editor"
          class="km-editor__tiptap"
        />
        <!-- eslint-disable vue/no-v-html -->
        <div
          v-else
          class="km-editor__preview"
          v-html="renderMarkdown(viewingVersion?.content_md ?? editorMd)"
        />
        <!-- eslint-enable vue/no-v-html -->
      </div>
    </div>

    <!-- 页面评论 -->
    <div class="kpage__comments">
      <PageCommentThread
        :workspace-id="workspaceId"
        :page-id="page.id"
        page-type="knowledge"
        :can-moderate="canModerateComment"
      />
    </div>

    <!-- 侧边栏 tabs -->
    <div class="kpage__sidebar">
      <div class="kpage__tabs">
        <button
          class="kpage__tab"
          :class="{ 'kpage__tab--active': activeTab === 'history' }"
          @click="activeTab = 'history'"
        >
          {{ t("knowledge.versionHistory") }}
</button>
        <button
          class="kpage__tab"
          :class="{ 'kpage__tab--active': activeTab === 'relations' }"
          @click="activeTab = 'relations'"
        >
          {{ t("knowledge.linkIssue") }}
</button>
      </div>

      <!-- 历史版本 -->
      <div v-if="activeTab === 'history'" class="kpage__tab-content">
        <!-- 版本对比选择提示 -->
        <div v-if="diffSourceVer || diffTargetVer" class="diff-hint">
          <span>{{ t("knowledge.diffSelected", { source: diffSourceVer ? `v${diffSourceVer.version}` : "?", target: diffTargetVer ? `v${diffTargetVer.version}` : "?" }) }}</span>
          <AppButton size="sm" :disabled="!diffSourceVer || !diffTargetVer" @click="startDiff">{{ t("knowledge.compare") }}</AppButton>
          <AppButton size="sm" variant="ghost" @click="exitDiff">{{ t("common.cancel") }}</AppButton>
        </div>
        <div v-if="versionsLoading" class="text-muted">{{ t("common.loading") }}</div>
        <div v-else-if="versions.length === 0" class="text-muted">{{ t("knowledge.versionEmpty") }}</div>
        <div v-else class="versions-list">
          <div
            v-for="v in versions"
            :key="v.id"
            class="version-item"
            :class="{
              'version-item--active': viewingVersion?.id === v.id,
              'version-item--diff-source': diffSourceVer?.id === v.id,
              'version-item--diff-target': diffTargetVer?.id === v.id,
            }"
          >
            <span class="version-item__number">v{{ v.version }}</span>
            <span class="version-item__time">{{ fmtTime(v.created_at) }}</span>
            <span class="version-item__summary">{{ v.change_summary || "—" }}</span>
            <AppButton size="sm" variant="ghost" @click="viewVersion(v)">{{ t("knowledge.view") }}</AppButton>
            <AppButton size="sm" variant="ghost" @click="selectForDiff(v)">{{ t("knowledge.compare") }}</AppButton>
            <AppButton
              size="sm"
              variant="ghost"
              @click="revertToVersion(v)"
            >
{{ t("knowledge.revertAction") }}
</AppButton>
          </div>
        </div>
      </div>

      <!-- 版本对比弹窗 -->
      <Teleport to="body">
        <div v-if="showDiffView" class="diff-modal" @click.self="exitDiff">
          <div class="diff-modal__panel">
            <div class="diff-modal__header">
              <h3>{{ t("knowledge.diffTitle") }}</h3>
              <span class="diff-modal__versions">
                <span class="diff-modal__old">v{{ diffSourceVer?.version }}</span>
                →
                <span class="diff-modal__new">v{{ diffTargetVer?.version }}</span>
              </span>
              <AppButton size="sm" variant="ghost" @click="exitDiff"><DynamicIcon name="X" :size="14" /></AppButton>
            </div>
            <div class="diff-modal__body">
              <div
                v-for="(line, idx) in diffResult"
                :key="idx"
                class="diff-line"
                :class="{
                  'diff-line--add': line.type === 'add',
                  'diff-line--del': line.type === 'del',
                }"
              >
                <span class="diff-line__mark">{{ line.type === 'add' ? '+' : line.type === 'del' ? '-' : ' ' }}</span>
                <span class="diff-line__text">{{ line.text || ' ' }}</span>
              </div>
            </div>
          </div>
        </div>
      </Teleport>

      <!-- 关联需求/任务/缺陷 -->
      <div v-if="activeTab === 'relations'" class="kpage__tab-content">
        <div class="rel-search">
          <input
            v-model="relationSearch"
            type="text"
            class="form-input"
            placeholder="{{ t('knowledge.searchIssuePlaceholder') }}"
            @input="searchIssues"
            @focus="relationSearchOpen = true"
          />
        </div>

        <!-- 搜索结果 -->
        <div v-if="relationSearchOpen && relationResults.length > 0" class="rel-results">
          <div
            v-for="r in relationResults"
            :key="r.id"
            class="rel-result"
          >
            <div class="rel-result__info">
              <span class="rel-result__id">{{ r.identifier }}</span>
              <span class="rel-result__name" :title="r.name">{{ r.name }}</span>
              <span class="rel-result__proj">{{ r.project_name }}</span>
            </div>
            <AppButton
              size="sm"
              :disabled="addingRelation"
              @click="addRelation(r.id)"
            >
              <DynamicIcon name="Plus" :size="14" />
            </AppButton>
          </div>
        </div>

        <!-- 已关联列表 -->
        <div v-if="relationsLoading" class="text-muted" style="margin-top: 8px">{{ t("common.loading") }}</div>
        <div v-else-if="relations.length === 0" class="text-muted" style="margin-top: 8px">{{ t("knowledge.relationsEmpty") }}</div>
        <div v-else class="rel-list">
          <div v-for="rel in relations" :key="rel.id" class="rel-item">
            <span class="rel-item__type">{{ t("knowledge.issueRef", { id: rel.issue_id }) }}</span>
            <AppButton size="sm" variant="ghost" class="rel-item__remove" @click="removeRelation(rel)"><DynamicIcon name="X" :size="14" /></AppButton>
          </div>
        </div>
      </div>
    </div>
  </div>
<style scoped>
/* ---- 标题栏 ---- */
.kpage__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-bottom: 12px;
  margin-bottom: 12px;
  border-bottom: 1px solid var(--border-subtle);
}
.kpage__title {
  font-size: 20px;
  font-weight: 600;
  color: var(--text-primary);
  flex: 1;
  min-width: 0;
}
.kpage__meta {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}
.status-badge {
  font-size: 11px;
  padding: 2px 8px;
  border-radius: 999px;
  font-weight: 500;
}
.status-badge--draft {
  background: var(--surface-3);
  color: var(--text-tertiary);
}
.status-badge--published {
  background: var(--success-50);
  color: var(--success-600);
}
.status-badge--archived {
  background: var(--warning-50);
  color: var(--warning-600);
}
.kpage__version {
  font-family: var(--font-mono, monospace);
  font-size: 12px;
  color: var(--text-tertiary);
}
.kpage__dirty-dot {
  font-size: 16px;
  color: var(--warning-500);
}

/* ---- 工具栏 ---- */
.kpage__toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 12px;
  flex-wrap: wrap;
}
.kpage__status-actions {
  display: flex;
  gap: 6px;
}
.kpage__actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.kpage__saving {
  font-size: 12px;
  color: var(--text-tertiary);
}

/* ---- 编辑器区域 ---- */
.kpage__editor-wrap {
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  overflow: hidden;
  margin-bottom: 16px;
}

/* toolbar */
.km-toolbar {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 4px 8px;
  background: var(--surface-2);
  border-bottom: 1px solid var(--border-subtle);
  flex-wrap: wrap;
}
.km-toolbar__btn {
  min-width: 26px;
  height: 26px;
  padding: 0 5px;
  font-size: 12px;
  font-weight: 600;
  color: var(--text-secondary);
  background: none;
  border: 1px solid transparent;
  border-radius: var(--radius-sm);
  cursor: pointer;
  font-family: inherit;
}
.km-toolbar__btn:hover {
  background: var(--surface-3);
  border-color: var(--border-default);
}

/* preview bar */
.km-preview-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 6px 12px;
  background: var(--warning-50);
  border-bottom: 1px solid var(--warning-300);
  font-size: 12px;
  color: var(--warning-700);
}

/* editor */
.km-editor {
  min-height: 40vh;
}
.km-editor__tiptap {
  padding: 12px 16px;
  font-size: 14px;
  line-height: 1.75;
}
.km-editor__tiptap :deep(.ProseMirror) {
  outline: none;
  color: var(--text-primary);
}
.km-editor__tiptap :deep(.ProseMirror h2) {
  font-size: 18px;
  font-weight: 600;
  margin: 16px 0 8px;
}
.km-editor__tiptap :deep(.ProseMirror h3) {
  font-size: 16px;
  font-weight: 600;
  margin: 12px 0 6px;
}
.km-editor__tiptap :deep(.ProseMirror p) {
  margin: 0 0 8px;
}
.km-editor__tiptap :deep(.ProseMirror ul),
.km-editor__tiptap :deep(.ProseMirror ol) {
  padding-left: 24px;
  margin: 4px 0 8px;
}
.km-editor__tiptap :deep(.ProseMirror blockquote) {
  border-left: 3px solid var(--brand-300);
  padding-left: 12px;
  margin: 8px 0;
  color: var(--text-tertiary);
}
.km-editor__tiptap :deep(.ProseMirror code) {
  background: var(--surface-3);
  padding: 2px 6px;
  border-radius: 4px;
  font-size: 13px;
  font-family: var(--font-mono, monospace);
}
.km-editor__tiptap :deep(.ProseMirror pre) {
  background: var(--surface-2);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  padding: 12px;
  margin: 8px 0;
  overflow-x: auto;
}
.km-editor__tiptap :deep(.ProseMirror pre code) {
  background: none;
  padding: 0;
}
.km-editor__tiptap :deep(.ProseMirror ul[data-type="taskList"]) {
  list-style: none;
  padding-left: 0;
}
.km-editor__tiptap :deep(.ProseMirror ul[data-type="taskList"] li) {
  display: flex;
  gap: 6px;
  align-items: flex-start;
}
.km-editor__tiptap :deep(.ProseMirror p.is-editor-empty:first-child::before) {
  content: attr(data-placeholder);
  float: left;
  color: var(--text-tertiary);
  pointer-events: none;
  height: 0;
}

/* preview */
.km-editor__preview {
  min-height: 40vh;
  max-height: 60vh;
  overflow-y: auto;
  padding: 14px 16px;
  font-size: 14px;
  line-height: 1.75;
  color: var(--text-secondary);
  word-break: break-word;
}
.km-editor__preview :deep(h1),
.km-editor__preview :deep(h2),
.km-editor__preview :deep(h3) {
  color: var(--text-primary);
  margin: 1.2em 0 0.5em;
  line-height: 1.35;
}
.km-editor__preview :deep(h1) { font-size: 22px; border-bottom: 1px solid var(--border-subtle); padding-bottom: 8px; }
.km-editor__preview :deep(h2) { font-size: 18px; }
.km-editor__preview :deep(h3) { font-size: 16px; }
.km-editor__preview :deep(p) { margin: 0.6em 0; }
.km-editor__preview :deep(a) { color: var(--brand-500); }
.km-editor__preview :deep(code) {
  font-family: var(--font-mono, monospace);
  font-size: 12px;
  background: var(--surface-3);
  padding: 1px 5px;
  border-radius: 4px;
}
.km-editor__preview :deep(pre) {
  background: var(--surface-2);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  padding: 12px;
  overflow-x: auto;
}
.km-editor__preview :deep(pre code) { background: none; padding: 0; font-size: 12px; line-height: 1.6; }
.km-editor__preview :deep(blockquote) {
  margin: 0.8em 0;
  padding: 4px 14px;
  border-left: 3px solid var(--brand-300);
  color: var(--text-tertiary);
  background: var(--surface-2);
}
.km-editor__preview :deep(ul),
.km-editor__preview :deep(ol) { padding-left: 24px; margin: 0.6em 0; }
.km-editor__preview :deep(table) { border-collapse: collapse; margin: 0.8em 0; width: 100%; font-size: 13px; }
.km-editor__preview :deep(th),
.km-editor__preview :deep(td) { border: 1px solid var(--border-default); padding: 6px 10px; }
.km-editor__preview :deep(th) { background: var(--surface-2); font-weight: 600; }
.km-editor__preview :deep(img) { max-width: 100%; border-radius: var(--radius-sm); }
.km-editor__preview :deep(hr) { border: none; border-top: 1px solid var(--border-subtle); margin: 1.2em 0; }

/* ---- 页面评论 ---- */
.kpage__comments {
  margin-top: 16px;
}

/* ---- 侧边栏 ---- */
.kpage__sidebar {
  border-top: 1px solid var(--border-subtle);
  padding-top: 16px;
}
.kpage__tabs {
  display: flex;
  gap: 4px;
  margin-bottom: 12px;
  border-bottom: 1px solid var(--border-subtle);
}
.kpage__tab {
  padding: 6px 14px;
  font-size: 12px;
  font-family: inherit;
  background: none;
  border: none;
  border-bottom: 2px solid transparent;
  color: var(--text-tertiary);
  cursor: pointer;
  transition: color 0.15s, border-color 0.15s;
}
.kpage__tab--active {
  color: var(--brand-600);
  border-bottom-color: var(--brand-500);
  font-weight: 500;
}
.kpage__tab:hover {
  color: var(--text-primary);
}

.kpage__tab-content {
  max-height: 240px;
  overflow-y: auto;
}

/* 版本列表 */
.versions-list,
.rel-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.version-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 5px 8px;
  border-radius: var(--radius-sm);
  font-size: 12px;
}
.version-item:hover { background: var(--surface-2); }
.version-item--active { background: var(--warning-50); }
.version-item__number {
  font-family: var(--font-mono, monospace);
  font-weight: 600;
  color: var(--brand-500);
  min-width: 36px;
}
.version-item__time {
  color: var(--text-tertiary);
  font-size: 11px;
  white-space: nowrap;
}
.version-item__summary {
  flex: 1;
  color: var(--text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 关联 */
.rel-search { margin-bottom: 8px; }
.rel-results {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-bottom: 8px;
}
.rel-result {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 6px 10px;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  font-size: 12px;
}
.rel-result:hover { background: var(--surface-2); }
.rel-result__info {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
}
.rel-result__id {
  font-family: var(--font-mono, monospace);
  font-weight: 500;
  color: var(--brand-500);
  flex-shrink: 0;
}
.rel-result__name {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-primary);
}
.rel-result__proj {
  font-size: 11px;
  color: var(--text-tertiary);
  flex-shrink: 0;
}

.rel-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 5px 8px;
  border-radius: var(--radius-sm);
  font-size: 12px;
}
.rel-item:hover { background: var(--surface-2); }
.rel-item__type {
  font-family: var(--font-mono, monospace);
  color: var(--brand-500);
  font-weight: 500;
}
.rel-item__remove { opacity: 0; transition: opacity 0.15s; }
.rel-item:hover .rel-item__remove { opacity: 1; }

/* ---- 通用 ---- */
.text-muted {
  color: var(--text-tertiary);
  font-size: 12px;
}
.form-input {
  width: 100%;
  padding: 6px 10px;
  font-size: 12px;
  font-family: inherit;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  background: var(--surface-1);
  color: var(--text-primary);
  outline: none;
  box-sizing: border-box;
}
.form-input:focus {
  border-color: var(--brand-500);
  box-shadow: 0 0 0 2px var(--brand-50);
}

/* ---- 版本对比 ---- */
.diff-hint {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  margin-bottom: 8px;
  background: var(--surface-2);
  border-radius: var(--radius-sm);
  font-size: 12px;
}
.diff-hint span { flex: 1; }

.version-item--diff-source { border-left: 3px solid var(--danger); }
.version-item--diff-target { border-left: 3px solid var(--success); }

.diff-modal {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.6);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
}
.diff-modal__panel {
  background: var(--surface-1);
  border-radius: 12px;
  width: 90vw;
  max-width: 900px;
  max-height: 80vh;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.diff-modal__header {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 16px 20px;
  border-bottom: 1px solid var(--border-color);
}
.diff-modal__header h3 { margin: 0; font-size: 16px; }
.diff-modal__versions {
  font-size: 13px;
  color: var(--text-secondary);
}
.diff-modal__old { color: var(--danger); }
.diff-modal__new { color: var(--success); }
.diff-modal__body {
  overflow-y: auto;
  padding: 12px 20px;
  font-family: var(--font-mono, monospace);
  font-size: 12px;
  line-height: 1.6;
}
.diff-line {
  display: flex;
  white-space: pre-wrap;
  word-break: break-all;
}
.diff-line--add { background: rgba(16, 185, 129, 0.1); }
.diff-line--del { background: rgba(220, 38, 38, 0.1); }
.diff-line__mark {
  width: 20px;
  flex-shrink: 0;
  color: var(--text-tertiary);
}
.diff-line--add .diff-line__mark { color: var(--success); }
.diff-line--del .diff-line__mark { color: var(--danger); }
.diff-line__text { flex: 1; }
</style>
