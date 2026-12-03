<script setup lang="ts">
/**
 * RichTextEditor — 基于 TipTap 3 的通用富文本编辑器组件 v3
 *
 * v3 增强：
 *   — 斜杠命令浮层（slash commands）
 *   — Callout 提示框工具
 *   — 表格插入 + 列/行操作工具栏
 *   — 颜色选择器（文本颜色 + 高亮）
 *
 * 特性：
 *   - v-model:contentHTML / v-model:contentJSON 双向绑定
 *   - 菜单栏（粗体/斜体/链接/图片/代码/标题/列表/表格/颜色/callout）
 *   - @提及 扩展（需传入 mentionSuggestions）
 *   - 图片粘贴回调 @paste-image
 */

import { useEditor, EditorContent } from "@tiptap/vue-3"
import {
  completeExtensions,
  commentExtensions,
  compactExtensions,
  slashItems,
  type SlashCommandItem,
  setAICommandContext,
} from "@/lib/editor/extensions"
import { computed, onBeforeUnmount, onMounted, onUnmounted, ref, watch } from "vue"
import Mention from "@tiptap/extension-mention"
import { aiApi } from "@/api/services/ai"
import { useYjsCollab } from "@/composables/useYjsCollab"
import { useAiStream } from "@/composables/useAiStream"
import { useTranslation } from "@/composables/useTranslation"
import { toast, dismiss } from "@/lib/toast"

const props = withDefaults(
  defineProps<{
    contentHtml?: string
    contentJson?: string
    placeholder?: string
    editable?: boolean
    mentionSuggestions?: Array<{ id: number | string; label: string }>
    minHeight?: string
    /** 编辑器变体 — full(默认) / comment / compact */
    variant?: "full" | "comment" | "compact"
    /** 精简模式：隐藏菜单栏（用于紧凑场景，已废弃，用 variant='compact' 替代） */
    compact?: boolean
    /** 工作空间 ID（AI 功能所需上下文） */
    workspaceId?: number | string
    /** 项目 ID（AI 功能所需上下文） */
    projectId?: number | string
    /** 远程协作者光标（0-1 相对位置） */
    remoteCursors?: Array<{ userId: number; name: string; color: string; anchorRatio: number; headRatio: number }>
    /** CRDT 协同文档 ID（设置后启用实时共编） */
    collabDocId?: string
    /** 当前用户（CRDT awareness） */
    collabUser?: { id: number; name: string; color: string }
  }>(),
  {
    contentHtml: "",
    contentJson: "",
    placeholder: "",
    editable: true,
    mentionSuggestions: () => [],
    minHeight: "120px",
    variant: "full",
    compact: false,
    workspaceId: undefined,
    projectId: undefined,
    remoteCursors: () => [],
    collabDocId: undefined,
    collabUser: undefined,
  },
)

const emit = defineEmits<{
  "update:contentHtml": [value: string]
  "update:contentJson": [value: string]
  "paste-image": [file: File]
  cursor: [anchorRatio: number, headRatio: number]
}>()

const { t } = useTranslation()

/* ---- 配置 mention 扩展的 suggestion ---- */
const mentionItems = computed(() => {
  const { mentionSuggestions } = props
  return ({ query }: { query: string }) => {
    if (!query) return mentionSuggestions.slice(0, 8)
    return mentionSuggestions
      .filter((i) => i.label.toLowerCase().includes(query.toLowerCase()))
      .slice(0, 8)
  }
})

/* ---- 根据 variant 选择扩展 ---- */
const editorExtensions = computed(() => {
  // 未显式传入 placeholder 时回退到 i18n 默认文案
  const ph = props.placeholder || t("richEditor.placeholder")
  let exts: any[]
  switch (props.variant) {
    case "comment":
      exts = commentExtensions(ph)
      break
    case "compact":
      exts = compactExtensions(ph)
      break
    case "full":
    default:
      exts = completeExtensions(ph)
  }
  // 注入 mention（如提供）
  if (props.mentionSuggestions.length > 0) {
    exts = [
      ...exts.filter((e) => e?.name !== "mention"),
      Mention.configure({ suggestion: { items: mentionItems.value } }),
    ]
  }
  return exts
})

/* ---- 初始化编辑器 ---- */
const editor = useEditor({
  content: props.contentHtml || props.contentJson || "",
  editable: props.editable,
  extensions: editorExtensions.value,
  editorProps: {
    handlePaste(_view, event) {
      const items = event.clipboardData?.items
      if (!items) return false
      for (const item of Array.from(items)) {
        if (item.type.startsWith("image/")) {
          const file = item.getAsFile()
          if (file) {
            emit("paste-image", file)
            return true
          }
        }
      }
      return false
    },
  },
  onUpdate({ editor: ed }) {
    const html = ed.getHTML()
    const json = ed.getJSON()
    emit("update:contentHtml", html)
    emit("update:contentJson", JSON.stringify(json))
  },
  onSelectionUpdate({ editor: ed }) {
    // 将光标位置归一化为 0-1（相对文档高度），便于跨分辨率对齐
    const { state } = ed
    const { from, to } = state.selection
    const docSize = state.doc.content.size || 1
    emit("cursor", from / docSize, to / docSize)
  },
})

/* ---- 外部内容变化时同步到编辑器 ---- */
watch(
  () => props.contentHtml,
  (val) => {
    if (!editor.value) return
    const current = editor.value.getHTML()
    if (val !== current) {
      editor.value.commands.setContent(val || "")
    }
  },
)

watch(
  () => props.editable,
  (val) => {
    editor.value?.setEditable(val)
  },
)

onBeforeUnmount(() => {
  editor.value?.destroy()
})

/* ---- 菜单命令 ---- */
function toggleBold() {
  editor.value?.chain().focus().toggleBold().run()
}
function toggleItalic() {
  editor.value?.chain().focus().toggleItalic().run()
}
function toggleUnderline() {
  editor.value?.chain().focus().toggleUnderline().run()
}
function toggleStrike() {
  editor.value?.chain().focus().toggleStrike().run()
}
function toggleCode() {
  editor.value?.chain().focus().toggleCode().run()
}
function setHeading(level: 2 | 3) {
  editor.value?.chain().focus().toggleHeading({ level }).run()
}
function toggleBulletList() {
  editor.value?.chain().focus().toggleBulletList().run()
}
function toggleOrderedList() {
  editor.value?.chain().focus().toggleOrderedList().run()
}
function toggleBlockquote() {
  editor.value?.chain().focus().toggleBlockquote().run()
}
function toggleTaskList() {
  editor.value?.chain().focus().toggleTaskList().run()
}
function toggleCodeBlock() {
  editor.value?.chain().focus().toggleCodeBlock().run()
}
function addLink() {
  const url = prompt(t("richEditor.prompt.link"))
  if (url) {
    editor.value?.chain().focus().setLink({ href: url }).run()
  }
}
function insertImage() {
  const url = prompt(t("richEditor.prompt.image"))
  if (url) {
    editor.value?.chain().focus().setImage({ src: url }).run()
  }
}

/* ---- 表格 ---- */
function insertTable() {
  editor.value?.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()
}
function addColumnBefore() {
  editor.value?.chain().focus().addColumnBefore().run()
}
function addColumnAfter() {
  editor.value?.chain().focus().addColumnAfter().run()
}
function deleteColumn() {
  editor.value?.chain().focus().deleteColumn().run()
}
function addRowBefore() {
  editor.value?.chain().focus().addRowBefore().run()
}
function addRowAfter() {
  editor.value?.chain().focus().addRowAfter().run()
}
function deleteRow() {
  editor.value?.chain().focus().deleteRow().run()
}
function deleteTable() {
  editor.value?.chain().focus().deleteTable().run()
}
function toggleHeaderColumn() {
  editor.value?.chain().focus().toggleHeaderColumn().run()
}
function toggleHeaderRow() {
  editor.value?.chain().focus().toggleHeaderRow().run()
}

/* ---- Callout ---- */
function toggleCallout(type: "info" | "warning" | "error" | "success" = "info") {
  editor.value?.chain().focus().toggleWrap("callout", { type }).run()
}

/* ---- Columns ---- */
function setColumns(count: 2 | 3) {
  editor.value?.chain().focus().setColumns(count).run()
}

/* ---- Tabs ---- */
function setTabs() {
  editor.value?.chain().focus().setTabs().run()
}

/* ---- Embed ---- */
function insertEmbed(type: "video" | "iframe", url: string) {
  if (!url) return
  editor.value?.chain().focus().setEmbed(type, url).run()
}

function onVideoClick() {
  const url = window.prompt(t("richEditor.prompt.video"))
  if (url) insertEmbed("video", url)
}

function onEmbedClick() {
  const url = window.prompt(t("richEditor.prompt.embed"))
  if (url) insertEmbed("iframe", url)
}

function onPageLinkClick() {
  const id = window.prompt(t("richEditor.prompt.pageId"))
  const title = window.prompt(t("richEditor.prompt.pageTitle")) || t("richEditor.pageDefaultTitle")
  if (id) {
    editor.value?.chain().focus().insertContent({
      type: "pageLink",
      attrs: { pageId: id, space: "project", title },
    }).run()
  }
}

function onWorkItemEmbedClick() {
  const id = window.prompt(t("richEditor.prompt.workItemId"))
  const title = window.prompt(t("richEditor.prompt.workItemTitle")) || t("richEditor.workItemDefaultTitle")
  if (id) {
    editor.value?.chain().focus().insertContent({
      type: "workItemEmbed",
      attrs: { issueId: id, issueType: "task", title },
    }).run()
  }
}

/* ---- 文本对齐 ---- */
function alignLeft() {
  editor.value?.chain().focus().setTextAlign("left").run()
}
function alignCenter() {
  editor.value?.chain().focus().setTextAlign("center").run()
}
function alignRight() {
  editor.value?.chain().focus().setTextAlign("right").run()
}

/* ---- 激活状态 ---- */
const isActiveBold = computed(() => editor.value?.isActive("bold") ?? false)
const isActiveItalic = computed(() => editor.value?.isActive("italic") ?? false)
const isActiveUnderline = computed(() => editor.value?.isActive("underline") ?? false)
const isActiveStrike = computed(() => editor.value?.isActive("strike") ?? false)
const isActiveCode = computed(() => editor.value?.isActive("code") ?? false)
const isActiveHeading2 = computed(() => editor.value?.isActive("heading", { level: 2 }) ?? false)
const isActiveHeading3 = computed(() => editor.value?.isActive("heading", { level: 3 }) ?? false)
const isActiveBulletList = computed(() => editor.value?.isActive("bulletList") ?? false)
const isActiveOrderedList = computed(() => editor.value?.isActive("orderedList") ?? false)
const isActiveTaskList = computed(() => editor.value?.isActive("taskList") ?? false)
const isActiveBlockquote = computed(() => editor.value?.isActive("blockquote") ?? false)
const isActiveCodeBlock = computed(() => editor.value?.isActive("codeBlock") ?? false)
const isActiveLink = computed(() => editor.value?.isActive("link") ?? false)
const isActiveTable = computed(() => editor.value?.isActive("table") ?? false)
const isActiveCallout = computed(() => editor.value?.isActive("callout") ?? false)
const isActiveColumns = computed(() => editor.value?.isActive("columns") ?? false)
const isActiveTabs = computed(() => editor.value?.isActive("tabs") ?? false)

/* ---- Emoji Picker ---- */
const emojiPickerOpen = ref(false)

const emojiCategories = computed<{ name: string; emojis: string[] }[]>(() => [
  { name: t("richEditor.emojiCategory.common"), emojis: ["😀", "😂", "😊", "🥰", "😎", "🤔", "👍", "👎", "❤️", "🔥", "✅", "❌", "⭐", "💡", "📝", "🚀"] },
  { name: t("richEditor.emojiCategory.work"), emojis: ["🐛", "✨", "🔧", "📋", "🎯", "📌", "🔴", "🟡", "🟢", "🔵", "⚫", "⚪", "🟣", "🟠", "📁", "📂"] },
  { name: t("richEditor.emojiCategory.symbols"), emojis: ["⭐", "💫", "💥", "💯", "❗", "❓", "⚠️", "⛔", "✅", "❌", "🔄", "➡️", "⬆️", "➕", "➖", "📎"] },
  { name: t("richEditor.emojiCategory.faces"), emojis: ["😀", "😃", "😄", "😁", "😆", "😅", "🤣", "😂", "🙂", "😉", "😊", "😇", "🥰", "😍", "🤩", "😘"] },
])

function toggleEmojiPicker() {
  emojiPickerOpen.value = !emojiPickerOpen.value
  if (emojiPickerOpen.value) slashMenuOpen.value = false
}

function insertEmoji(emoji: string) {
  if (!editor.value) return
  editor.value.chain().focus().insertContent(emoji).run()
  emojiPickerOpen.value = false
}

/* ---- 工具栏配置（按 variant） ---- */
const toolbarGroups = computed(() => {
  if (props.variant === "compact") return []
  if (props.variant === "comment") {
    return [
      ["bold", "italic", "underline", "strike", "code"],
      ["bulletList", "orderedList"],
      ["link"],
    ]
  }
  // full
  return [
    ["bold", "italic", "underline", "strike", "code"],
    ["heading2", "heading3"],
    ["bulletList", "orderedList", "taskList", "blockquote", "codeBlock"],
    ["emoji"],
    ["alignLeft", "alignCenter", "alignRight"],
    ["calloutInfo", "calloutWarning", "calloutError", "calloutSuccess"],
    ["link", "image", "table"],
    ["aiAssist", "aiRewrite", "aiGrammar"],
    ["columns2", "columns3", "tabs"],
    ["video", "embed", "pageLink", "workItemEmbed"],
  ]
})

/* ---- Slash Command 浮层 ---- */
const slashMenuOpen = ref(false)
const slashFilter = ref("")
const slashSelectedIdx = ref(0)

const filteredSlashItems = computed(() => {
  const q = slashFilter.value.trim().toLowerCase()
  if (!q) return slashItems
  return slashItems.filter(
    (item) =>
      item.label.toLowerCase().includes(q) ||
      item.description.toLowerCase().includes(q) ||
      item.id.toLowerCase().includes(q),
  )
})

function openSlashMenu() {
  slashMenuOpen.value = true
  slashFilter.value = ""
  slashSelectedIdx.value = 0
}

function closeSlashMenu() {
  slashMenuOpen.value = false
  slashFilter.value = ""
}

function executeSlashCommand(item: SlashCommandItem) {
  if (!editor.value) return
  item.execute(editor.value)
  closeSlashMenu()
}

function handleSlashKeydown(e: KeyboardEvent) {
  if (!slashMenuOpen.value) return
  const items = filteredSlashItems.value
  if (e.key === "ArrowDown") {
    e.preventDefault()
    slashSelectedIdx.value = (slashSelectedIdx.value + 1) % items.length
  } else if (e.key === "ArrowUp") {
    e.preventDefault()
    slashSelectedIdx.value = (slashSelectedIdx.value - 1 + items.length) % items.length
  } else if (e.key === "Enter") {
    e.preventDefault()
    if (items[slashSelectedIdx.value]) {
      executeSlashCommand(items[slashSelectedIdx.value])
    }
  } else if (e.key === "Escape") {
    closeSlashMenu()
  }
}

function handleEditorInput() {
  if (!editor.value) return
  const { from } = editor.value.state.selection
  const textBefore = editor.value.state.doc.textBetween(
    Math.max(0, from - 50),
    from,
    undefined,
    "\ufffc",
  )
  // 检测 "/" 前面是空格或段首
  const match = textBefore.match(/(?:^|\s)\/$/)
  if (match && !slashMenuOpen.value) {
    openSlashMenu()
  }
}

function onSlashCommandOpen() {
  openSlashMenu()
}

function onEmojiShortcutOpen() {
  toggleEmojiPicker()
}

/* ---- AI 命令处理 ---- */

/** 获取当前编辑器的纯文本 */
function getPlainText(): string {
  return editor.value?.getText() ?? ""
}

/** 获取光标之前的文本（作为续写上下文） */
function getContextBeforeCursor(): string {
  if (!editor.value) return ""
  const { from } = editor.value.state.selection
  const docSize = editor.value.state.doc.content.size
  const start = Math.max(0, from - 500)
  return editor.value.state.doc.textBetween(start, Math.min(from, docSize), " ")
}

/** 获取当前选中的文本 */
function getSelectedText(): string {
  if (!editor.value) return ""
  const { from, to, empty } = editor.value.state.selection
  if (empty) return ""
  return editor.value.state.doc.textBetween(from, to, "\n")
}

/** 检测当前文本语言 */
function detectLanguage(text: string): "zh" | "en" {
  if (!text) return "zh"
  let zh = 0
  let total = 0
  for (const ch of text) {
    if (ch >= "\u4e00" && ch <= "\u9fff") zh++
    if (/[一-龥a-zA-Z]/.test(ch)) total++
  }
  if (total === 0) return "zh"
  return zh / total > 0.3 ? "zh" : "en"
}

/** 插入文本到光标位置 */
function insertTextAtCursor(text: string) {
  if (!editor.value || !text) return
  editor.value.chain().focus().insertContent(text).run()
}


/** 替换选中内容 */
function replaceSelection(text: string) {
  if (!editor.value || !text) return
  const { from, to, empty } = editor.value.state.selection
  if (empty) {
    // 未选中则替换全文
    editor.value.chain().focus().setContent(text).run()
    return
  }
  // TipTap 3 无 insertText，使用 insertContentAt 替换指定范围
  editor.value.chain().focus().insertContentAt({ from, to }, text).run()
}

/** AI 续写处理 */
/** 流式 AI 实例 */
const aiStream = useAiStream()

async function onAIAssist() {
  if (!editor.value || !workspaceReady.value) {
    toast.warning(t("richEditor.ai.unavailable"))
    closeSlashMenu()
    return
  }
  const context = getContextBeforeCursor()
  const fullText = getPlainText()
  const lang = detectLanguage(fullText)

  closeSlashMenu()
  aiStreamStreaming.value = true
  let inserted = false

  try {
    await aiStream.start({
      task: "assist",
      context,
      full_text: fullText,
      language: lang,
      max_tokens: 512,
    }, {
      onDelta: (text) => {
        if (!inserted) {
          // 首个增量到达时插入光标位置，后续追加
          insertTextAtCursor(text)
          inserted = true
        } else {
          insertTextAtCursor(text)
        }
      },
      onDone: () => {
        aiStreamStreaming.value = false
        toast.success(t("richEditor.ai.continueDone"))
      },
      onError: () => {
        aiStreamStreaming.value = false
        toast.error(t("richEditor.ai.continueFailed"))
      },
    })
  } catch {
    aiStreamStreaming.value = false
    toast.error(t("richEditor.ai.continueFailed"))
  }
}

/** AI 改写处理 — 弹出风格选择 */
function onAIRewrite() {
  if (!editor.value || !workspaceReady.value) {
    toast.warning(t("richEditor.ai.unavailable"))
    closeSlashMenu()
    return
  }
  // 把当前选中/全文暂存到全局，打开风格选择器
  const selText = getSelectedText() || getPlainText()
  if (!selText.trim()) {
    toast.warning(t("richEditor.ai.rewriteNoText"))
    closeSlashMenu()
    return
  }
  pendingRewriteText.value = selText
  rewriteStylePickerOpen.value = true
  closeSlashMenu()
}

/** 执行改写（流式） */
async function executeRewrite(style: string) {
  if (!pendingRewriteText.value) return
  rewriteStylePickerOpen.value = false

  const source = pendingRewriteText.value
  rewriteOriginalText.value = source
  rewriteResultText.value = ""
  showRewriteResult.value = true
  aiStreamStreaming.value = true

  try {
    await aiStream.start({
      task: "rewrite",
      full_text: source,
      style: style as "formal" | "concise" | "fluent" | "expand",
      language: detectLanguage(source),
      max_tokens: 1024,
    }, {
      onDelta: (text) => { rewriteResultText.value += text },
      onDone: () => { aiStreamStreaming.value = false },
      onError: () => {
        aiStreamStreaming.value = false
        toast.error(t("richEditor.ai.rewriteFailed"))
      },
    })
  } catch {
    aiStreamStreaming.value = false
    toast.error(t("richEditor.ai.rewriteFailed"))
  }
  pendingRewriteText.value = null
}

/** 应用改写结果 */
function applyRewriteResult() {
  if (rewriteResultText.value) {
    replaceSelection(rewriteResultText.value)
    toast.success(t("richEditor.ai.rewriteApplied"))
  }
  showRewriteResult.value = false
  rewriteResultText.value = null
  rewriteOriginalText.value = null
}

/** AI 语法纠错处理 */
async function onAIFixGrammar() {
  if (!editor.value || !workspaceReady.value) {
    toast.warning(t("richEditor.ai.unavailable"))
    closeSlashMenu()
    return
  }
  const text = getSelectedText() || getPlainText()
  if (!text.trim()) {
    toast.warning(t("richEditor.ai.grammarNoText"))
    closeSlashMenu()
    return
  }

  const loadingToast = toast.loading(t("richEditor.ai.checking"))
  try {
    const result = await aiApi.fixGrammar(wsIdForAI.value!, projIdForAI.value!, {
      text, language: detectLanguage(text),
    })
    dismiss(loadingToast)
    if (result.issues.length === 0) {
      toast.success(t("richEditor.ai.noIssues"))
    } else {
      showGrammarResult.value = true
      grammarIssues.value = result.issues
      grammarFixedText.value = result.fixed_text
      toast.info(t("richEditor.ai.foundIssues", { count: result.issues.length }))
    }
  } catch {
    dismiss(loadingToast)
    toast.error(t("richEditor.ai.grammarFailed"))
  }
  closeSlashMenu()
}

/** 应用纠错结果 */
function applyGrammarFix() {
  if (grammarFixedText.value) {
    replaceSelection(grammarFixedText.value)
    toast.success(t("richEditor.ai.fixed"))
  }
  showGrammarResult.value = false
  grammarIssues.value = []
  grammarFixedText.value = null
}

const workspaceReady = computed(() => !!props.workspaceId && !!props.projectId)
const wsIdForAI = computed(() => props.workspaceId)
const projIdForAI = computed(() => props.projectId)

/* ---- AI 浮层状态 ---- */
const rewriteStylePickerOpen = ref(false)
/** AI 流式生成中 */
const aiStreamStreaming = ref(false)
const pendingRewriteText = ref<string | null>(null)
const showRewriteResult = ref(false)
const rewriteOriginalText = ref<string | null>(null)
const rewriteResultText = ref<string | null>(null)
const showGrammarResult = ref(false)
const grammarIssues = ref<Awaited<ReturnType<typeof aiApi.fixGrammar>>["issues"]>([])
const grammarFixedText = ref<string | null>(null)

/** 触发 AI 续写 */
function triggerAIAssist() {
  window.dispatchEvent(new CustomEvent("rich-editor:ai-assist"))
}

/** 触发 AI 语法校对 */
function triggerAIGrammar() {
  window.dispatchEvent(new CustomEvent("rich-editor:ai-fix-grammar"))
}

/** AI 改写点击：选中内容或提示 */
function onAIRewriteClick() {
  const ed = editor.value
  if (!ed) return
  const { from, to } = ed.state.selection
  const selected = ed.state.doc.textBetween(from, to, "\n")
  if (selected.trim()) {
    pendingRewriteText.value = selected
    rewriteStylePickerOpen.value = true
  } else {
    window.dispatchEvent(new CustomEvent("rich-editor:ai-rewrite"))
  }
}

onMounted(() => {
  // slash-command 插件派发 window 级事件
  window.addEventListener("slash-command:open", onSlashCommandOpen)
  window.addEventListener("slash-command:close", closeSlashMenu)
  window.addEventListener("rich-editor:open-emoji", onEmojiShortcutOpen)
  // AI 命令事件
  window.addEventListener("rich-editor:ai-assist", onAIAssist)
  window.addEventListener("rich-editor:ai-rewrite", onAIRewrite)
  window.addEventListener("rich-editor:ai-fix-grammar", onAIFixGrammar)
  // 设置 AI 上下文
  updateAIContext()
})

onUnmounted(() => {
  window.removeEventListener("slash-command:open", onSlashCommandOpen)
  window.removeEventListener("slash-command:close", closeSlashMenu)
  window.removeEventListener("rich-editor:open-emoji", onEmojiShortcutOpen)
  window.removeEventListener("rich-editor:ai-assist", onAIAssist)
  window.removeEventListener("rich-editor:ai-rewrite", onAIRewrite)
  window.removeEventListener("rich-editor:ai-fix-grammar", onAIFixGrammar)
})

/** 监听 workspace/project 变化时更新 AI 上下文 */
function updateAIContext() {
  if (props.workspaceId && props.projectId) {
    setAICommandContext({ wsId: Number(props.workspaceId), projectId: Number(props.projectId) })
  }
}

watch(() => [props.workspaceId, props.projectId], updateAIContext)

/** CRDT 实时共编（可选） */
const crdt = props.collabDocId && props.collabUser
  ? useYjsCollab({
      docID: props.collabDocId,
      getEditor: () => editor.value,
      user: props.collabUser,
      enabled: true,
    })
  : null

defineExpose({ editor, crdt })
</script>

<template>
  <div
    class="rich-editor"
    :class="{
      'rich-editor--compact': variant === 'compact' || compact,
      'rich-editor--comment': variant === 'comment',
      'rich-editor--readonly': !editable,
    }"
  >
    <!-- 菜单栏 -->
    <div v-if="editable && variant !== 'compact' && !compact" class="rich-editor__toolbar">
      <template v-for="(group, gi) in toolbarGroups" :key="gi">
        <template v-for="action in group" :key="action">
          <!-- 格式按钮 (bold/italic/underline/strike/code) -->
          <button
            v-if="action === 'bold'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveBold }"
            :title="t('richEditor.toolbar.bold')"
            @click="toggleBold"
          >
            <strong>B</strong>
          </button>
          <button
            v-else-if="action === 'italic'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveItalic }"
            :title="t('richEditor.toolbar.italic')"
            @click="toggleItalic"
          >
            <em>I</em>
          </button>
          <button
            v-else-if="action === 'underline'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveUnderline }"
            :title="t('richEditor.toolbar.underline')"
            @click="toggleUnderline"
          >
            <u>U</u>
          </button>
          <button
            v-else-if="action === 'strike'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveStrike }"
            :title="t('richEditor.toolbar.strike')"
            @click="toggleStrike"
          >
            <s>S</s>
          </button>
          <button
            v-else-if="action === 'code'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveCode }"
            :title="t('richEditor.toolbar.code')"
            @click="toggleCode"
          >
            {"{ }"}
          </button>

          <!-- 标题 -->
          <button
            v-else-if="action === 'heading2'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveHeading2 }"
            :title="t('richEditor.toolbar.heading2')"
            @click="setHeading(2)"
          >
            H2
          </button>
          <button
            v-else-if="action === 'heading3'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveHeading3 }"
            :title="t('richEditor.toolbar.heading3')"
            @click="setHeading(3)"
          >
            H3
          </button>

          <!-- 列表 -->
          <button
            v-else-if="action === 'bulletList'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveBulletList }"
            :title="t('richEditor.toolbar.bulletList')"
            @click="toggleBulletList"
          >
            •≡
          </button>
          <button
            v-else-if="action === 'orderedList'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveOrderedList }"
            :title="t('richEditor.toolbar.orderedList')"
            @click="toggleOrderedList"
          >
            1≡
          </button>
          <button
            v-else-if="action === 'taskList'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveTaskList }"
            :title="t('richEditor.toolbar.taskList')"
            @click="toggleTaskList"
          >
            ☑
          </button>
          <button
            v-else-if="action === 'blockquote'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveBlockquote }"
            :title="t('richEditor.toolbar.blockquote')"
            @click="toggleBlockquote"
          >
            ❝
          </button>
          <button
            v-else-if="action === 'codeBlock'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveCodeBlock }"
            :title="t('richEditor.toolbar.codeBlock')"
            @click="toggleCodeBlock"
          >
            &lt;/&gt;
          </button>

          <!-- Emoji -->
          <button
            v-else-if="action === 'emoji'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': emojiPickerOpen }"
            :title="t('richEditor.toolbar.emoji')"
            @click="toggleEmojiPicker"
          >
            😊
          </button>

          <!-- 对齐 -->
          <button
            v-else-if="action === 'alignLeft'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.alignLeft')"
            @click="alignLeft"
          >
            ≡‹
          </button>
          <button
            v-else-if="action === 'alignCenter'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.alignCenter')"
            @click="alignCenter"
          >
            ≡≡
          </button>
          <button
            v-else-if="action === 'alignRight'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.alignRight')"
            @click="alignRight"
          >
            ›≡
          </button>

          <!-- Callout 提示框 -->
          <button
            v-else-if="action === 'calloutInfo'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveCallout }"
            :title="t('richEditor.toolbar.calloutInfo')"
            @click="toggleCallout('info')"
          >
            💡
          </button>
          <button
            v-else-if="action === 'calloutWarning'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.calloutWarning')"
            @click="toggleCallout('warning')"
          >
            ⚠
          </button>
          <button
            v-else-if="action === 'calloutError'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.calloutError')"
            @click="toggleCallout('error')"
          >
            🚫
          </button>
          <button
            v-else-if="action === 'calloutSuccess'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.calloutSuccess')"
            @click="toggleCallout('success')"
          >
            ✅
          </button>

          <!-- 链接/图片 -->
          <button
            v-else-if="action === 'link'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveLink }"
            :title="t('richEditor.toolbar.link')"
            @click="addLink"
          >
            🔗
          </button>
          <button
            v-else-if="action === 'image'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.image')"
            @click="insertImage"
          >
            🖼
          </button>

          <!-- 表格 -->
          <button
            v-else-if="action === 'table'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveTable }"
            :title="t('richEditor.toolbar.table')"
            @click="insertTable"
          >
            ⊞
          </button>

          <!-- AI 写作 -->
          <button
            v-else-if="action === 'aiAssist'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.aiAssist')"
            @click="triggerAIAssist"
          >
            ✦
          </button>
          <button
            v-else-if="action === 'aiRewrite'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.aiRewrite')"
            @click="onAIRewriteClick"
          >
            ⟳
          </button>
          <button
            v-else-if="action === 'aiGrammar'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.aiGrammar')"
            @click="triggerAIGrammar"
          >
            ✓
          </button>

          <!-- 布局: 列/标签页 -->
          <button
            v-else-if="action === 'columns2'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveColumns }"
            :title="t('richEditor.toolbar.columns2')"
            @click="setColumns(2)"
          >
            ▐▌
          </button>
          <button
            v-else-if="action === 'columns3'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveColumns }"
            :title="t('richEditor.toolbar.columns3')"
            @click="setColumns(3)"
          >
            ▌▐▌
          </button>
          <button
            v-else-if="action === 'tabs'"
            class="rich-editor__btn"
            :class="{ 'rich-editor__btn--active': isActiveTabs }"
            :title="t('richEditor.toolbar.tabs')"
            @click="setTabs"
          >
            ⊞
          </button>

          <!-- 嵌入: 视频/网页/页面链接/工作项 -->
          <button
            v-else-if="action === 'video'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.video')"
            @click="onVideoClick"
          >
            ▶
          </button>
          <button
            v-else-if="action === 'embed'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.embed')"
            @click="onEmbedClick"
          >
            🔲
          </button>
          <button
            v-else-if="action === 'pageLink'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.pageLink')"
            @click="onPageLinkClick"
          >
            📄
          </button>
          <button
            v-else-if="action === 'workItemEmbed'"
            class="rich-editor__btn"
            :title="t('richEditor.toolbar.workItemEmbed')"
            @click="onWorkItemEmbedClick"
          >
            📋
          </button>
        </template>

        <span v-if="gi < toolbarGroups.length - 1" class="rich-editor__divider"></span>
      </template>

      <!-- Table operations dropdown (shown when in table) -->
      <template v-if="editable && isActiveTable">
        <span class="rich-editor__divider"></span>
        <span class="rich-editor__btn-group">
          <button class="rich-editor__btn" :title="t('richEditor.table.addColumnBefore')" @click="addColumnBefore">+←</button>
          <button class="rich-editor__btn" :title="t('richEditor.table.addColumnAfter')" @click="addColumnAfter">+→</button>
          <button class="rich-editor__btn" :title="t('richEditor.table.deleteColumn')" @click="deleteColumn">−⊞</button>
          <button class="rich-editor__btn" :title="t('richEditor.table.addRowBefore')" @click="addRowBefore">+↑</button>
          <button class="rich-editor__btn" :title="t('richEditor.table.addRowAfter')" @click="addRowAfter">+↓</button>
          <button class="rich-editor__btn" :title="t('richEditor.table.deleteRow')" @click="deleteRow">−≡</button>
          <button class="rich-editor__btn" :title="t('richEditor.table.headerRow')" @click="toggleHeaderRow">H≡</button>
          <button class="rich-editor__btn" :title="t('richEditor.table.headerColumn')" @click="toggleHeaderColumn">V≡</button>
          <button class="rich-editor__btn rich-editor__btn--danger" :title="t('richEditor.table.deleteTable')" @click="deleteTable">🗑⊞</button>
        </span>
      </template>
    </div>

    <!-- Slash 命令浮层 -->
    <div v-if="slashMenuOpen" class="rich-editor__slash-menu" @keydown="handleSlashKeydown">
      <div class="rich-editor__slash-header">{{ t('richEditor.slash.header') }}</div>
      <div
        v-for="(item, idx) in filteredSlashItems"
        :key="item.id"
        class="rich-editor__slash-item"
        :class="{ 'rich-editor__slash-item--selected': idx === slashSelectedIdx }"
        @click="executeSlashCommand(item)"
        @mouseenter="slashSelectedIdx = idx"
      >
        <span class="rich-editor__slash-icon">{{ item.icon }}</span>
        <div class="rich-editor__slash-info">
          <span class="rich-editor__slash-label">{{ item.label }}</span>
          <span class="rich-editor__slash-desc">{{ item.description }}</span>
        </div>
        <span class="rich-editor__slash-cat">{{ item.category }}</span>
      </div>
      <div v-if="filteredSlashItems.length === 0" class="rich-editor__slash-empty">
        {{ t('richEditor.slash.empty') }}
      </div>
    </div>

    <!-- Emoji 选择面板 -->
    <div v-if="emojiPickerOpen" class="rich-editor__emoji-panel">
      <div
        v-for="cat in emojiCategories"
        :key="cat.name"
        class="rich-editor__emoji-cat"
      >
        <div class="rich-editor__emoji-cat-name">{{ cat.name }}</div>
        <div class="rich-editor__emoji-grid">
          <button
            v-for="e in cat.emojis"
            :key="e"
            class="rich-editor__emoji-item"
            @click="insertEmoji(e)"
          >
            {{ e }}
          </button>
        </div>
      </div>
    </div>

    <!-- 编辑区域（含远程协作者光标） -->
    <div class="rich-editor__content-wrap">
      <EditorContent
        :editor="editor"
        class="rich-editor__content"
        :style="{ minHeight: variant === 'compact' ? '40px' : variant === 'comment' ? '80px' : minHeight }"
        @input="handleEditorInput"
        @selectionupdate="emit('cursor', $event.detail?.state ? $event.detail.state.selection.from / ($event.detail.state.doc.content.size || 1) : 0, 0)"
      />
      <!-- 远程协作者光标 -->
      <div
        v-for="c in remoteCursors"
        :key="c.userId"
        class="rich-editor__remote-cursor"
        :style="{ top: (c.headRatio * 100) + '%', borderLeftColor: c.color }"
      >
        <span class="rich-editor__remote-cursor-label" :style="{ background: c.color }">
          {{ c.name }}
        </span>
      </div>
    </div>
    <!-- AI 改写风格选择 -->
    <div v-if="rewriteStylePickerOpen" class="rich-editor__ai-modal">
      <div class="rich-editor__ai-modal-backdrop" @click="rewriteStylePickerOpen = false" />
      <div class="rich-editor__ai-modal-card">
        <h4>{{ t('richEditor.modal.rewriteStyleTitle') }}</h4>
        <div class="rich-editor__ai-style-grid">
          <button class="rich-editor__ai-style-btn" @click="executeRewrite('formal')">
            <strong>{{ t('richEditor.style.formal') }}</strong>
            <span>{{ t('richEditor.style.formalDesc') }}</span>
          </button>
          <button class="rich-editor__ai-style-btn" @click="executeRewrite('concise')">
            <strong>{{ t('richEditor.style.concise') }}</strong>
            <span>{{ t('richEditor.style.conciseDesc') }}</span>
          </button>
          <button class="rich-editor__ai-style-btn" @click="executeRewrite('fluent')">
            <strong>{{ t('richEditor.style.fluent') }}</strong>
            <span>{{ t('richEditor.style.fluentDesc') }}</span>
          </button>
          <button class="rich-editor__ai-style-btn" @click="executeRewrite('expand')">
            <strong>{{ t('richEditor.style.expand') }}</strong>
            <span>{{ t('richEditor.style.expandDesc') }}</span>
          </button>
        </div>
        <button class="rich-editor__ai-cancel" @click="rewriteStylePickerOpen = false; pendingRewriteText = null">{{ t('richEditor.modal.cancel') }}</button>
      </div>
    </div>
    <!-- AI 改写结果预览 -->
    <div v-if="showRewriteResult" class="rich-editor__ai-modal">
      <div class="rich-editor__ai-modal-backdrop" @click="showRewriteResult = false" />
      <div class="rich-editor__ai-modal-card rich-editor__ai-modal-card--wide">
        <h4>{{ t('richEditor.modal.rewritePreviewTitle') }}</h4>
        <div class="rich-editor__ai-diff">
          <div class="rich-editor__ai-diff-col">
            <label>{{ t('richEditor.modal.original') }}</label>
            <pre>{{ rewriteOriginalText }}</pre>
          </div>
          <div class="rich-editor__ai-diff-col">
            <label>{{ t('richEditor.modal.rewritten') }}</label>
            <pre>{{ rewriteResultText }}</pre>
          </div>
        </div>
        <div class="rich-editor__ai-actions">
          <button class="rich-editor__ai-btn" @click="showRewriteResult = false; rewriteOriginalText = null; rewriteResultText = null">{{ t('richEditor.modal.cancel') }}</button>
          <button class="rich-editor__ai-btn rich-editor__ai-btn--primary" @click="applyRewriteResult">{{ t('richEditor.modal.replaceOriginal') }}</button>
        </div>
      </div>
    </div>
    <!-- AI 纠错结果 -->
    <div v-if="showGrammarResult" class="rich-editor__ai-modal">
      <div class="rich-editor__ai-modal-backdrop" @click="showGrammarResult = false" />
      <div class="rich-editor__ai-modal-card rich-editor__ai-modal-card--wide">
        <h4>{{ t('richEditor.ai.foundIssues', { count: grammarIssues.length }) }}</h4>
        <ul class="rich-editor__ai-issue-list">
          <li v-for="(issue, i) in grammarIssues" :key="i" class="rich-editor__ai-issue" :class="`--${issue.severity}`">
            <span class="rich-editor__ai-issue-badge">{{ issue.severity }}</span>
            <span class="rich-editor__ai-issue-text">"{{ issue.original }}" → "{{ issue.replacement }}"</span>
            <span class="rich-editor__ai-issue-reason">{{ issue.reason }}</span>
          </li>
        </ul>
        <details v-if="grammarFixedText" class="rich-editor__ai-fixed-preview">
          <summary>{{ t('richEditor.modal.viewFixed') }}</summary>
          <pre>{{ grammarFixedText }}</pre>
        </details>
        <div class="rich-editor__ai-actions">
          <button class="rich-editor__ai-btn" @click="showGrammarResult = false">{{ t('richEditor.modal.close') }}</button>
          <button class="rich-editor__ai-btn rich-editor__ai-btn--primary" @click="applyGrammarFix">{{ t('richEditor.modal.applyFix') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.rich-editor {
  border: 1px solid var(--border-default);
  border-radius: var(--radius-md, 8px);
  background: var(--bg-surface-1, var(--surface-1));
  overflow: hidden;
  position: relative;
  transition: border-color 0.15s;
}

.rich-editor:focus-within {
  border-color: var(--border-accent-strong, var(--brand-500));
  box-shadow: 0 0 0 3px var(--bg-accent-subtle, var(--brand-50, rgba(59, 130, 246, 0.1)));
}

.rich-editor--readonly {
  border: none;
  background: transparent;
}

.rich-editor--readonly:focus-within {
  box-shadow: none;
}

.rich-editor--comment {
  border-radius: 8px;
}

.rich-editor--comment .rich-editor__content-wrap {
  position: relative;
}

.rich-editor__remote-cursor {
  position: absolute;
  left: 0;
  right: 0;
  height: 2px;
  border-left: 2px solid var(--accent);
  pointer-events: none;
  z-index: 5;
  transition: top 0.12s ease-out;
}

.rich-editor__remote-cursor-label {
  position: absolute;
  top: -18px;
  left: 0;
  padding: 1px 6px;
  font-size: 10px;
  color: var(--text-on-color);
  border-radius: 3px;
  white-space: nowrap;
}

.rich-editor__content {
  padding: 10px 12px;
}

.rich-editor--compact {
  border: none;
  border-bottom: 1px solid var(--border-subtle);
  border-radius: 0 0 var(--radius-sm, 4px) var(--radius-sm, 4px);
  box-shadow: none;
}

.rich-editor--compact .rich-editor__content-wrap {
  position: relative;
}

.rich-editor__remote-cursor {
  position: absolute;
  left: 0;
  right: 0;
  height: 2px;
  border-left: 2px solid var(--accent);
  pointer-events: none;
  z-index: 5;
  transition: top 0.12s ease-out;
}

.rich-editor__remote-cursor-label {
  position: absolute;
  top: -18px;
  left: 0;
  padding: 1px 6px;
  font-size: 10px;
  color: var(--text-on-color);
  border-radius: 3px;
  white-space: nowrap;
}

.rich-editor__content {
  padding: 6px 0;
}

.rich-editor--compact.rich-editor:focus-within {
  border-color: var(--border-accent-strong, var(--brand-500));
  box-shadow: none;
}

/* ---- Toolbar ---- */
.rich-editor__toolbar {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 6px 8px;
  background: var(--bg-surface-2, var(--surface-2));
  border-bottom: 1px solid var(--border-subtle);
  flex-wrap: wrap;
}

.rich-editor--comment .rich-editor__toolbar {
  padding: 4px 6px;
  background: var(--bg-layer-transparent);
  border-bottom-style: dashed;
}

.rich-editor__btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 26px;
  height: 26px;
  padding: 0 5px;
  font-size: 12px;
  font-weight: 600;
  color: var(--txt-secondary, var(--text-secondary));
  background: none;
  border: 1px solid transparent;
  border-radius: var(--radius-sm, 4px);
  cursor: pointer;
  font-family: inherit;
  transition: all 0.1s;
}

.rich-editor__btn:hover {
  background: var(--bg-layer-3-hover, var(--surface-3));
  border-color: var(--border-default);
}

.rich-editor__btn--active {
  background: var(--bg-accent-subtle, var(--brand-50, rgba(59, 130, 246, 0.08)));
  color: var(--txt-accent-primary, var(--brand-500));
  border-color: var(--border-accent-subtle, var(--brand-200));
}

.rich-editor__btn--danger {
  color: var(--danger-500);
}

.rich-editor__btn--danger:hover {
  background: var(--bg-danger-subtle, var(--danger-50));
  border-color: var(--border-danger-subtle);
}

.rich-editor__divider {
  width: 1px;
  height: 18px;
  background: var(--border-subtle);
  margin: 0 4px;
}

.rich-editor__btn-group {
  display: inline-flex;
  gap: 1px;
}

/* ---- Slash Command Menu ---- */
.rich-editor__slash-menu {
  position: absolute;
  top: 40px;
  left: 8px;
  right: 8px;
  max-height: 300px;
  overflow-y: auto;
  background: var(--bg-surface-1);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md, 8px);
  box-shadow: var(--shadow-overlay-100);
  z-index: 100;
  padding: 4px;
}

.rich-editor__slash-header {
  padding: 6px 10px;
  font-size: 11px;
  font-weight: 600;
  color: var(--txt-tertiary);
  text-transform: uppercase;
  letter-spacing: 0.5px;
}

.rich-editor__slash-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: var(--radius-sm, 6px);
  cursor: pointer;
  transition: background 0.1s;
}

.rich-editor__slash-item:hover,
.rich-editor__slash-item--selected {
  background: var(--bg-accent-subtle, var(--brand-50));
}

.rich-editor__slash-icon {
  width: 32px;
  height: 32px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 14px;
  background: var(--bg-surface-2);
  border: 1px solid var(--border-subtle);
  flex-shrink: 0;
}

.rich-editor__slash-info {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.rich-editor__slash-label {
  font-size: 13px;
  font-weight: 500;
  color: var(--txt-primary);
}

.rich-editor__slash-desc {
  font-size: 11px;
  color: var(--txt-tertiary);
}

.rich-editor__slash-cat {
  font-size: 10px;
  color: var(--txt-tertiary);
  text-transform: uppercase;
  letter-spacing: 0.3px;
  background: var(--bg-layer-1);
  padding: 2px 6px;
  border-radius: 3px;
}

.rich-editor__slash-empty {
  padding: 16px;
  text-align: center;
  font-size: 13px;
  color: var(--txt-tertiary);
}

/* ---- Content ---- */
.rich-editor__content-wrap {
  position: relative;
}

.rich-editor__remote-cursor {
  position: absolute;
  left: 0;
  right: 0;
  height: 2px;
  border-left: 2px solid var(--accent);
  pointer-events: none;
  z-index: 5;
  transition: top 0.12s ease-out;
}

.rich-editor__remote-cursor-label {
  position: absolute;
  top: -18px;
  left: 0;
  padding: 1px 6px;
  font-size: 10px;
  color: var(--text-on-color);
  border-radius: 3px;
  white-space: nowrap;
}

.rich-editor__content {
  padding: 12px;
}

.rich-editor__content :deep(.ProseMirror) {
  outline: none;
  font-size: 14px;
  line-height: 1.6;
  color: var(--txt-primary, var(--text-primary));
}

.rich-editor--readonly .rich-editor__content-wrap {
  position: relative;
}

.rich-editor__remote-cursor {
  position: absolute;
  left: 0;
  right: 0;
  height: 2px;
  border-left: 2px solid var(--accent);
  pointer-events: none;
  z-index: 5;
  transition: top 0.12s ease-out;
}

.rich-editor__remote-cursor-label {
  position: absolute;
  top: -18px;
  left: 0;
  padding: 1px 6px;
  font-size: 10px;
  color: var(--text-on-color);
  border-radius: 3px;
  white-space: nowrap;
}

.rich-editor__content {
  padding: 0;
}

.rich-editor--readonly .rich-editor__content :deep(.ProseMirror) {
  padding: 0;
}

.rich-editor__content :deep(.ProseMirror p) {
  margin: 0 0 8px;
}

.rich-editor__content :deep(.ProseMirror p:last-child) {
  margin-bottom: 0;
}

.rich-editor__content :deep(.ProseMirror h2) {
  font-size: 18px;
  font-weight: 600;
  margin: 16px 0 8px;
  color: var(--txt-primary);
}

.rich-editor__content :deep(.ProseMirror h3) {
  font-size: 16px;
  font-weight: 600;
  margin: 12px 0 6px;
}

.rich-editor__content :deep(.ProseMirror ul),
.rich-editor__content :deep(.ProseMirror ol) {
  padding-left: 24px;
  margin: 4px 0 8px;
}

.rich-editor__content :deep(.ProseMirror li) {
  margin-bottom: 4px;
}

.rich-editor__content :deep(.ProseMirror blockquote) {
  border-left: 3px solid var(--border-accent-subtle, var(--brand-200));
  padding-left: 12px;
  margin: 8px 0;
  color: var(--txt-secondary);
}

.rich-editor__content :deep(.ProseMirror code) {
  background: var(--bg-layer-3, var(--surface-3));
  padding: 2px 6px;
  border-radius: 4px;
  font-size: 13px;
  font-family: var(--font-mono, 'Consolas', monospace);
}

.rich-editor__content :deep(.ProseMirror pre) {
  background: var(--bg-layer-2);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm, 6px);
  padding: 12px;
  margin: 8px 0;
  overflow-x: auto;
}

.rich-editor__content :deep(.ProseMirror pre code) {
  background: none;
  padding: 0;
  border-radius: 0;
  font-size: 13px;
}

.rich-editor__content :deep(.ProseMirror a) {
  color: var(--txt-accent-primary, var(--brand-500));
  text-decoration: underline;
}

.rich-editor__content :deep(.ProseMirror img) {
  max-width: 100%;
  border-radius: var(--radius-sm, 4px);
  margin: 8px 0;
}

.rich-editor__content :deep(.ProseMirror ul[data-type="taskList"]) {
  list-style: none;
  padding-left: 0;
}

.rich-editor__content :deep(.ProseMirror ul[data-type="taskList"] li) {
  display: flex;
  gap: 6px;
  align-items: flex-start;
}

.rich-editor__content :deep(.ProseMirror ul[data-type="taskList"] li input[type="checkbox"]) {
  margin-top: 3px;
  accent-color: var(--brand-default, var(--brand-500));
}

.rich-editor__content :deep(.ProseMirror p.is-editor-empty:first-child::before) {
  content: attr(data-placeholder);
  float: left;
  color: var(--txt-placeholder, var(--text-tertiary));
  pointer-events: none;
  height: 0;
}

/* Mention */
.rich-editor__content :deep(.ProseMirror .mention) {
  background: var(--bg-accent-subtle, var(--brand-50));
  color: var(--txt-accent-secondary, var(--brand-600));
  padding: 1px 4px;
  border-radius: 3px;
  font-weight: 500;
  font-size: 13px;
}

/* Highlight */
.rich-editor__content :deep(.ProseMirror mark) {
  background: var(--bg-warning-subtle, var(--amber-50));
  color: var(--txt-warning-primary);
  padding: 1px 3px;
  border-radius: 3px;
}

/* Callout */
.rich-editor__content :deep(.ProseMirror div[data-type="callout"]) {
  border-radius: var(--radius-md, 8px);
  padding: 12px 16px;
  margin: 8px 0;
  border-left: 3px solid;
  display: flex;
  gap: 8px;
}

.rich-editor__content :deep(.ProseMirror div[data-type="callout"][data-callout-type="info"]) {
  background: var(--brand-50);
  border-color: var(--brand-default);
}

.rich-editor__content :deep(.ProseMirror div[data-type="callout"][data-callout-type="warning"]) {
  background: var(--warning-50);
  border-color: var(--warning-500);
}

.rich-editor__content :deep(.ProseMirror div[data-type="callout"][data-callout-type="error"]) {
  background: var(--danger-50);
  border-color: var(--danger-500);
}

.rich-editor__content :deep(.ProseMirror div[data-type="callout"][data-callout-type="success"]) {
  background: var(--success-50);
  border-color: var(--success-500);
}

/* Columns */
.rich-editor__content :deep(.ProseMirror div[data-type="columns"]) {
  display: flex;
  gap: 16px;
  margin: 8px 0;
}

.rich-editor__content :deep(.ProseMirror div[data-type="columns"] div[data-type="column"]) {
  flex: 1;
  min-width: 0;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm, 6px);
  padding: 12px;
  background: var(--bg-surface-2);
}

.rich-editor__content :deep(.ProseMirror div[data-type="columns"] div[data-type="column"]:focus-within) {
  border-color: var(--border-accent-subtle, var(--brand-200));
  box-shadow: 0 0 0 2px var(--bg-accent-subtle, rgba(59, 130, 246, 0.08));
}

/* Tabs */
.rich-editor__content :deep(.ProseMirror div[data-type="tabs"]) {
  margin: 8px 0;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md, 8px);
  overflow: hidden;
}

.rich-editor__content :deep(.ProseMirror div[data-type="tab"]) {
  border-bottom: 1px solid var(--border-subtle);
}

.rich-editor__content :deep(.ProseMirror div[data-type="tab"]:last-child) {
  border-bottom: none;
}

.rich-editor__content :deep(.ProseMirror div[data-type="tab"][data-tab-active="true"]) {
  background: var(--bg-accent-subtle, var(--brand-50, rgba(59, 130, 246, 0.05)));
}

/* Embed */
.rich-editor__content :deep(.ProseMirror div[data-type="embed"]) {
  margin: 8px 0;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md, 8px);
  overflow: hidden;
  background: var(--bg-surface-2);
}

.rich-editor__content :deep(.ProseMirror div[data-type="embed"][data-embed-type="video"]) {
  aspect-ratio: 16 / 9;
}

.rich-editor__content :deep(.ProseMirror div[data-type="embed"] iframe),
.rich-editor__content :deep(.ProseMirror div[data-type="embed"] video) {
  width: 100%;
  height: 100%;
  border: none;
}

/* Work Item Embed */
.rich-editor__content :deep(.ProseMirror div[data-type="work-item-embed"]) {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  margin: 4px 0;
  background: var(--bg-surface-2);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm, 6px);
  cursor: pointer;
}

.rich-editor__content :deep(.ProseMirror div[data-type="work-item-embed"]:hover) {
  background: var(--bg-accent-subtle, var(--brand-50));
  border-color: var(--border-accent-subtle);
}

/* Page Link */
.rich-editor__content :deep(.ProseMirror div[data-type="page-link"]) {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  margin: 4px 0;
  background: var(--bg-surface-2);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm, 6px);
  color: var(--txt-accent-primary, var(--brand-500));
  cursor: pointer;
}

.rich-editor__content :deep(.ProseMirror div[data-type="page-link"]:hover) {
  background: var(--bg-accent-subtle, var(--brand-50));
  border-color: var(--border-accent-subtle);
}

/* draw.io */
.rich-editor__content :deep(.ProseMirror div[data-type="drawio"]) {
  margin: 8px 0;
  border: 1px dashed var(--border-accent-subtle, var(--brand-200));
  border-radius: var(--radius-md, 8px);
  background: var(--bg-surface-2);
  padding: 20px;
  text-align: center;
  color: var(--txt-tertiary);
  font-size: 13px;
}

.rich-editor__content :deep(.ProseMirror div[data-type="drawio"] iframe) {
  width: 100%;
  height: 420px;
  border: none;
  border-radius: var(--radius-sm, 6px);
}

/* Database */
.rich-editor__content :deep(.ProseMirror div[data-type="database"]) {
  margin: 8px 0;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md, 8px);
  overflow: hidden;
  background: var(--bg-surface);
}

.rich-editor__content :deep(.ProseMirror div[data-type="database"] table) {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.rich-editor__content :deep(.ProseMirror div[data-type="database"] th),
.rich-editor__content :deep(.ProseMirror div[data-type="database"] td) {
  padding: 8px 10px;
  border-bottom: 1px solid var(--border-subtle);
  border-right: 1px solid var(--border-subtle);
  text-align: left;
}

.rich-editor__content :deep(.ProseMirror div[data-type="database"] th) {
  background: var(--bg-surface-2);
  font-weight: 600;
}

/* Drag Indicator */
.rich-editor__content :deep(.ProseMirror .drag-indicator) {
  height: 2px;
  background: var(--brand-500);
  margin: 0;
  border-radius: 1px;
}

.rich-editor__content :deep(.ProseMirror .block-dragging) {
  opacity: 0.5;
}

/* Table */
.rich-editor__content :deep(.ProseMirror table) {
  border-collapse: collapse;
  width: 100%;
  margin: 8px 0;
  table-layout: fixed;
}

.rich-editor__content :deep(.ProseMirror th),
.rich-editor__content :deep(.ProseMirror td) {
  border: 1px solid var(--border-subtle);
  padding: 8px 12px;
  position: relative;
  vertical-align: top;
  min-width: 60px;
}

.rich-editor__content :deep(.ProseMirror th) {
  background: var(--bg-surface-2);
  font-weight: 600;
  text-align: left;
}

.rich-editor__content :deep(.ProseMirror .selectedCell:after) {
  content: "";
  position: absolute;
  inset: 0;
  background: var(--bg-accent-subtle);
  pointer-events: none;
  z-index: 2;
}

.rich-editor__content :deep(.ProseMirror .column-resize-handle) {
  position: absolute;
  top: 0;
  bottom: 0;
  right: -2px;
  width: 4px;
  background: var(--brand-default);
  pointer-events: none;
}

/* Text align */
.rich-editor__content :deep(.ProseMirror .is-editor-empty):first-child::before {
  color: var(--txt-placeholder);
}

/* Text color (TipTap Color extension uses mark) */
.rich-editor__content :deep(.ProseMirror span[style*="color"]) {
  display: inline;
}

/* ---- Emoji Picker ---- */
.rich-editor__emoji-panel {
  position: absolute;
  top: 40px;
  right: 8px;
  width: 280px;
  max-height: 200px;
  overflow-y: auto;
  background: var(--bg-surface-1);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md, 8px);
  box-shadow: var(--shadow-overlay-100);
  z-index: 100;
  padding: 8px;
}

.rich-editor__emoji-cat {
  margin-bottom: 6px;
}

.rich-editor__emoji-cat-name {
  font-size: 10px;
  font-weight: 600;
  color: var(--txt-tertiary);
  text-transform: uppercase;
  letter-spacing: 0.3px;
  margin-bottom: 4px;
  padding: 0 2px;
}

.rich-editor__emoji-grid {
  display: grid;
  grid-template-columns: repeat(8, 1fr);
  gap: 2px;
}

.rich-editor__emoji-item {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  aspect-ratio: 1;
  font-size: 16px;
  background: none;
  border: none;
  border-radius: var(--radius-sm, 4px);
  cursor: pointer;
  transition: background 0.1s;
  padding: 0;
}

.rich-editor__emoji-item:hover {
  background: var(--bg-surface-3, var(--surface-3));
}

/* ---- AI Modals ---- */
.rich-editor__ai-modal {
  position: fixed;
  inset: 0;
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
}
.rich-editor__ai-modal-backdrop {
  position: absolute;
  inset: 0;
  background: rgba(0,0,0,0.4);
}
.rich-editor__ai-modal-card {
  position: relative;
  background: var(--bg-surface-1);
  border-radius: var(--radius-md);
  padding: 20px;
  max-width: 420px;
  width: calc(100% - 40px);
  box-shadow: var(--shadow-overlay-100);
  z-index: 1;
}
.rich-editor__ai-modal-card--wide {
  max-width: 640px;
}
.rich-editor__ai-modal-card h4 {
  margin: 0 0 14px;
  font-size: 15px;
}
.rich-editor__ai-style-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
  margin-bottom: 12px;
}
.rich-editor__ai-style-btn {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 10px;
  text-align: left;
  background: var(--bg-surface-2);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  cursor: pointer;
  font-size: 13px;
  font-family: inherit;
  transition: all 0.1s;
}
.rich-editor__ai-style-btn:hover {
  background: var(--bg-accent-subtle);
  border-color: var(--border-accent-subtle);
}
.rich-editor__ai-style-btn span {
  font-size: 11px;
  color: var(--txt-tertiary);
}
.rich-editor__ai-cancel {
  padding: 6px 16px;
  background: none;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  cursor: pointer;
  font-size: 13px;
  font-family: inherit;
}
.rich-editor__ai-diff {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
  margin-bottom: 12px;
}
.rich-editor__ai-diff-col label {
  font-size: 11px;
  font-weight: 600;
  color: var(--txt-tertiary);
}
.rich-editor__ai-diff-col pre {
  max-height: 180px;
  overflow-y: auto;
  padding: 8px;
  background: var(--bg-surface-2);
  border-radius: var(--radius-sm);
  font-size: 12px;
  white-space: pre-wrap;
  word-break: break-word;
  margin: 4px 0 0;
}
.rich-editor__ai-issue-list {
  list-style: none;
  padding: 0;
  margin: 0 0 12px;
  max-height: 200px;
  overflow-y: auto;
}
.rich-editor__ai-issue {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 8px;
  border-bottom: 1px solid var(--border-subtle);
}
.rich-editor__ai-issue:last-child {
  border-bottom: none;
}
.rich-editor__ai-issue-badge {
  align-self: flex-start;
  font-size: 10px;
  padding: 1px 6px;
  border-radius: 3px;
  font-weight: 600;
  text-transform: uppercase;
}
.rich-editor__ai-issue.--error .rich-editor__ai-issue-badge {
  background: var(--danger-50);
  color: var(--danger-600);
}
.rich-editor__ai-issue.--warning .rich-editor__ai-issue-badge {
  background: var(--warning-50);
  color: var(--warning-600);
}
.rich-editor__ai-issue.--style .rich-editor__ai-issue-badge {
  background: var(--surface-3);
  color: var(--text-tertiary);
}
.rich-editor__ai-issue-text {
  font-size: 13px;
}
.rich-editor__ai-issue-reason {
  font-size: 11px;
  color: var(--txt-tertiary);
}
.rich-editor__ai-fixed-preview {
  margin-bottom: 12px;
}
.rich-editor__ai-fixed-preview summary {
  cursor: pointer;
  font-size: 12px;
  color: var(--txt-secondary);
  margin-bottom: 6px;
}
.rich-editor__ai-fixed-preview pre {
  max-height: 120px;
  overflow-y: auto;
  padding: 8px;
  background: var(--bg-surface-2);
  border-radius: var(--radius-sm);
  font-size: 12px;
  white-space: pre-wrap;
}
.rich-editor__ai-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
.rich-editor__ai-btn {
  padding: 6px 16px;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  cursor: pointer;
  font-size: 13px;
  font-family: inherit;
  background: var(--bg-surface-1);
}
.rich-editor__ai-btn--primary {
  background: var(--brand-500);
  color: var(--text-on-color);
  border-color: var(--brand-500);
}
.rich-editor__ai-btn--primary:hover {
  background: var(--brand-600);
}
</style>
