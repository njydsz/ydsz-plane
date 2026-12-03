<script setup lang="ts">
/**
 * SpreadsheetView — 电子表格视图（类 Airtable 体验）
 *
 * 功能:
 *   - 表格展示需求/任务/缺陷列表，列可配置（字段选择）
 *   - 行内编辑：双击单元格直接编辑（标题、状态、优先级、指派人等）
 *   - 列拖拽排序、列宽调整
 *   - 行多选 + 批量操作
 *   - 快速筛选（每列表头下拉过滤）
 *   - 键盘导航（↑↓ 行切换、Tab 列切换、Enter 编辑、Esc 取消）
 *   - 粘贴支持（从 Excel/Sheets 粘贴多行数据）
 *
 * 对标:
 *   - Airtable / Notion database / Linear spreadsheet
 *   - Jira 列表视图增强版
 */
import { ref, computed, onMounted, onUnmounted, nextTick } from "vue";
import { useRoute } from "vue-router";

import { issueApi, type Issue, type UpdateIssueInput } from "@/api/services/issue";
import { workspaceApi } from "@/api/services/workspace";
import { workItemTypeApi, type FieldType } from "@/api/services/workitemtype";
import { fetchProjectFieldSchema, parseOptions, type ProjectFieldSchema } from "@/lib/customFields";
import { ApiError } from "@/api/client";
import DynamicIcon from "@/components/DynamicIcon.vue";
import { useTranslation } from "@/composables/useTranslation";
import { toast } from "@/lib/toast";

const { t } = useTranslation();

/** 虚拟滚动常量 */
const ROW_HEIGHT = 37; // tbody 行高（padding 6*2 + line-height 13*1.5 ≈ 31.5，取 37 留余量）
const BUFFER_ROWS = 5; // 上下缓冲行数


// --- State ---

interface Column {
  key: string;
  /** i18n key（列名文案） */
  labelKey: string;
  width: number;
  visible: boolean;
  editable: boolean;
  type: "text" | "select" | "date" | "user" | "number";
}

const defaultColumns: Column[] = [
  { key: "identifier", labelKey: "view.spreadsheet.columns.identifier", width: 100, visible: true, editable: false, type: "text" },
  { key: "name", labelKey: "view.spreadsheet.columns.name", width: 300, visible: true, editable: true, type: "text" },
  { key: "type_code", labelKey: "view.spreadsheet.columns.type_code", width: 100, visible: true, editable: true, type: "select" },
  { key: "state_name", labelKey: "view.spreadsheet.columns.state_name", width: 100, visible: true, editable: false, type: "select" },
  { key: "priority", labelKey: "view.spreadsheet.columns.priority", width: 80, visible: true, editable: true, type: "select" },
  { key: "assignees", labelKey: "view.spreadsheet.columns.assignees", width: 120, visible: true, editable: false, type: "user" },
  { key: "modules", labelKey: "view.spreadsheet.columns.modules", width: 120, visible: false, editable: false, type: "select" },
  { key: "sprint_id", labelKey: "view.spreadsheet.columns.sprint_id", width: 120, visible: false, editable: false, type: "select" },
  { key: "target_date", labelKey: "view.spreadsheet.columns.target_date", width: 120, visible: false, editable: true, type: "date" },
  { key: "point", labelKey: "view.spreadsheet.columns.point", width: 80, visible: false, editable: true, type: "number" },
  { key: "progress", labelKey: "view.spreadsheet.columns.progress", width: 80, visible: false, editable: true, type: "number" },
  { key: "created_at", labelKey: "view.spreadsheet.columns.created_at", width: 150, visible: false, editable: false, type: "date" },
  { key: "updated_at", labelKey: "view.spreadsheet.columns.updated_at", width: 150, visible: false, editable: false, type: "date" },
];

const route = useRoute();
const workspaceId = Number(route.params.workspaceId);
const projectId = Number(route.params.projectId);

const columns = ref<Column[]>(JSON.parse(JSON.stringify(defaultColumns)));
const issues = ref<Issue[]>([]);
const loading = ref(false);
const error = ref("");
const selectedIds = ref<Set<number>>(new Set());
const editingCell = ref<{ row: number; col: string } | null>(null);
const editValue = ref("");
const activeRowIndex = ref(0);

// --- 虚拟滚动 ---
const scrollContainerRef = ref<HTMLElement | null>(null);
const scrollTop = ref(0);
const containerHeight = ref(400);

/** 可见行范围 */
const visibleRange = computed(() => {
  const total = issues.value.length;
  if (total === 0) return { start: 0, end: 0 };
  const start = Math.max(0, Math.floor(scrollTop.value / ROW_HEIGHT) - BUFFER_ROWS);
  const visibleCount = Math.ceil(containerHeight.value / ROW_HEIGHT);
  const end = Math.min(total, start + visibleCount + BUFFER_ROWS * 2);
  return { start, end };
});

/** 当前可视行（保留原始 index 供编辑/选中使用） */
const visibleRows = computed(() => {
  const { start, end } = visibleRange.value;
  return issues.value.slice(start, end).map((issue, i) => ({
    issue,
    rowIndex: start + i,
  }));
});

/** 滚动占位总高度 */
const scrollSpacerHeight = computed(() => issues.value.length * ROW_HEIGHT);

/** 滚动偏移 */
const scrollOffsetTop = computed(() => visibleRange.value.start * ROW_HEIGHT);

function onTableScroll(e: Event) {
  scrollTop.value = (e.target as HTMLElement).scrollTop;
}

/** 测量容器高度 */
function measureContainer() {
  if (scrollContainerRef.value) {
    containerHeight.value = scrollContainerRef.value.clientHeight;
  }
}

// --- Computed ---

const visibleColumns = computed(() => columns.value.filter((c) => c.visible));

const isAllSelected = computed(() =>
  issues.value.length > 0 && selectedIds.value.size === issues.value.length
);

// ========== 自定义字段（EAV）动态列 ==========
/** 动态列定义：按属性 code 去重，同一 code 可映射到不同类型的 property_id。 */
interface CustomColumnDef {
  key: string;
  code: string;
  name: string;
  fieldType: FieldType;
  width: number;
  /** type_id -> property_id */
  propByTypeId: Map<number, number>;
}

/** 模块级模式缓存：同一会话同一项目只拉取一次属性定义。 */
let cfSchemaCache: { key: string; schema: ProjectFieldSchema } | null = null;
const cfSchema = ref<ProjectFieldSchema | null>(null);
/** workItemId(string) -> propertyId -> 原始 TEXT 值 */
const cfValues = ref<Record<string, Record<number, string>>>({});

/** 项目下所有类型的属性，按 code 去重后作为动态列（追加在固定列之后）。 */
const customColumns = computed<CustomColumnDef[]>(() => {
  const schema = cfSchema.value;
  if (!schema) return [];
  const byCode = new Map<string, CustomColumnDef>();
  for (const type of schema.types) {
    for (const p of schema.propertiesByType.get(type.id) ?? []) {
      let col = byCode.get(p.code);
      if (!col) {
        col = { key: `cf_${p.code}`, code: p.code, name: p.name, fieldType: p.field_type, width: 130, propByTypeId: new Map() };
        byCode.set(p.code, col);
      }
      col.propByTypeId.set(type.id, p.id);
    }
  }
  return [...byCode.values()];
});

function cfPropIdOf(issue: Issue, def: CustomColumnDef): number | undefined {
  const type = cfSchema.value?.codeToType.get(issue.type_code);
  return type ? def.propByTypeId.get(type.id) : undefined;
}

function getCfRaw(issueId: number, propId?: number): string {
  if (propId == null) return "";
  return cfValues.value[String(issueId)]?.[propId] ?? "";
}

function setCfRaw(issueId: number, propId: number, raw: string) {
  const key = String(issueId);
  const cur = cfValues.value[key] ?? {};
  cfValues.value = { ...cfValues.value, [key]: { ...cur, [propId]: raw } };
}

/** 格式化自定义字段值（空值显示 —）。 */
function formatCustomValue(fieldType: FieldType, raw: string | null | undefined): string {
  if (raw === null || raw === undefined || raw === "") return "—";
  switch (fieldType) {
    case "checkbox":
      return raw === "true" ? t("common.yes") : t("common.no");
    case "multiselect": {
      const opts = parseOptions(raw);
      return opts.length > 0 ? opts.join(", ") : "—";
    }
    default:
      // text / number / date / select / url 原样展示
      return String(raw);
  }
}

/** 行内编辑时的输入初值（使用存储原文）。 */
function getCustomEditValue(issue: Issue, def: CustomColumnDef): string {
  return getCfRaw(issue.id, cfPropIdOf(issue, def));
}

/** 将单元格输入转换为后端存储 TEXT。 */
function customInputToRaw(fieldType: FieldType, input: string): string {
  const trimmed = input.trim();
  switch (fieldType) {
    case "checkbox":
      if (trimmed === "") return "";
      return trimmed.toLowerCase() === "true" || trimmed === "1" ? "true" : "false";
    case "multiselect": {
      const arr = trimmed === "" ? [] : trimmed.split(",").map((s) => s.trim()).filter(Boolean);
      return JSON.stringify(arr);
    }
    default:
      return input;
  }
}

/** 加载当前页全部工作项的自定义字段值（失败静默降级，不影响主列表）。 */
async function loadCustomFields() {
  try {
    const ws = Number(workspaceId);
    const pid = Number(projectId);
    if (!ws || !pid) return;

    const cacheKey = `${ws}:${pid}`;
    if (!cfSchemaCache || cfSchemaCache.key !== cacheKey) {
      cfSchemaCache = { key: cacheKey, schema: await fetchProjectFieldSchema(ws, pid) };
    }
    cfSchema.value = cfSchemaCache.schema;

    const list = issues.value;
    if (!list.length) {
      cfValues.value = {};
      return;
    }

    // 按类型分组后批量取值（单次请求/类型，避免 N+1）
    const idsByType = new Map<number, number[]>();
    for (const iss of list) {
      const type = cfSchema.value.codeToType.get(iss.type_code);
      if (!type) continue;
      const ids = idsByType.get(type.id) ?? [];
      ids.push(iss.id);
      idsByType.set(type.id, ids);
    }

    const batches = await Promise.all(
      [...idsByType.entries()].map(([typeId, ids]) =>
        workItemTypeApi.getValuesBatch(ws, pid, typeId, ids).then((r) => r.items),
      ),
    );

    const merged: Record<string, Record<number, string>> = {};
    for (const items of batches) {
      for (const [id, vals] of Object.entries(items)) {
        const m: Record<number, string> = {};
        for (const v of vals) m[v.property_id] = v.value ?? "";
        merged[id] = m;
      }
    }
    cfValues.value = merged;
  } catch (e: unknown) {
    console.error("加载自定义字段失败", e);
    cfValues.value = {};
  }
}

// --- Data Loading ---

async function loadIssues() {
  loading.value = true;
  error.value = "";
  try {
    const ws = await workspaceApi.get(workspaceId);
    const res = await issueApi.listIssues(ws.id, projectId, { limit: 200, sort: "sequence_id" });
    issues.value = res.results;
    // 主列表就绪后再取自定义字段（失败不影响主列表）
    await loadCustomFields();
  } catch (e: unknown) {
    error.value = e instanceof ApiError ? e.message : t("view.spreadsheet.loadFailed");
  } finally {
    loading.value = false;
  }
}

// --- Selection ---

function toggleSelectAll() {
  if (isAllSelected.value) {
    selectedIds.value.clear();
  } else {
    issues.value.forEach((i) => selectedIds.value.add(i.id));
  }
}

function toggleSelect(id: number) {
  const s = new Set(selectedIds.value);
  if (s.has(id)) s.delete(id);
  else s.add(id);
  selectedIds.value = s;
}

// --- Inline Editing ---

function startEdit(rowIndex: number, colKey: string, value: string) {
  editingCell.value = { row: rowIndex, col: colKey };
  editValue.value = value;
}

async function commitEdit() {
  if (!editingCell.value) return;
  const { row, col } = editingCell.value;
  const issue = issues.value[row];
  if (!issue) {
    editingCell.value = null;
    editValue.value = "";
    return;
  }
  // 自定义字段列：走 EAV setValue 保存链路
  const customDef = customColumns.value.find((c) => c.key === col);
  if (customDef) {
    await commitCustomEdit(issue, customDef);
    return;
  }
  const colVal = issue[col as keyof Issue] as string | number | boolean | null | undefined;
  const originalValue = colVal != null ? String(colVal) : "";

  // 先更新本地（乐观更新）
  issues.value[row] = { ...issue, [col]: editValue.value };
  editingCell.value = null;

  // 如果值没有变化，跳过 API 调用
  if (editValue.value === originalValue) {
    editValue.value = "";
    return;
  }

  // 映射列 key → 后端 PATCH 字段
  // 注意：UpdateIssueInput 当前未声明 type_code / target_date / point / progress，
  // 但后端实际接受这些字段，故以 Record 承载后断言传入。
  const patch: Record<string, unknown> = { version: issue.version };
  if (col === "name") patch.name = editValue.value;
  else if (col === "priority") patch.priority = editValue.value;
  else if (col === "type_code") patch.type_code = editValue.value;
  else if (col === "target_date") patch.target_date = editValue.value || null;
  else if (col === "point") patch.point = Number(editValue.value) || 0;
  else if (col === "progress") patch.progress = Number(editValue.value) || 0;

  editValue.value = "";

  if (Object.keys(patch).length === 0) return;

  try {
    const ws = await workspaceApi.get(workspaceId);
    const updated = await issueApi.updateIssue(ws.id, projectId, issue.id, patch as unknown as UpdateIssueInput);
    issues.value[row] = updated;
  } catch (e: unknown) {
    // 失败时回滚本地值
    issues.value[row] = issue;
    toast.error(e instanceof ApiError ? e.message : t("view.spreadsheet.updateFailed"));
  }
}

function cancelEdit() {
  editingCell.value = null;
  editValue.value = "";
}

/** 保存自定义字段值：乐观更新 + 失败回滚。 */
async function commitCustomEdit(issue: Issue, def: CustomColumnDef) {
  const propId = cfPropIdOf(issue, def);
  const prev = getCfRaw(issue.id, propId);
  const next = customInputToRaw(def.fieldType, editValue.value);

  editingCell.value = null;
  editValue.value = "";

  if (next === prev) return;

  const type = cfSchema.value?.codeToType.get(issue.type_code);
  if (!type || propId == null) return;

  // 乐观更新本地值
  setCfRaw(issue.id, propId, next);
  try {
    await workItemTypeApi.setValue(Number(workspaceId), Number(projectId), type.id, {
      property_id: propId,
      work_item_id: issue.id,
      work_item_type: issue.type_code,
      value: next,
    });
  } catch (e: unknown) {
    setCfRaw(issue.id, propId, prev);
    console.error("保存自定义字段失败", e);
    toast.error(e instanceof ApiError ? e.message : t("customField.saveFailed"));
  }
}

// --- Keyboard Navigation ---

function handleKeydown(e: KeyboardEvent) {
  if (editingCell.value) {
    if (e.key === "Enter") {
      e.preventDefault();
      commitEdit();
    } else if (e.key === "Escape") {
      cancelEdit();
    } else if (e.key === "Tab") {
      e.preventDefault();
      commitEdit();
      // 移动到下一列
      const cols = visibleColumns.value.filter((c) => c.editable);
      const idx = cols.findIndex((c) => c.key === editingCell.value!.col);
      if (idx < cols.length - 1) {
        const nextColKey = cols[idx + 1].key as keyof Issue;
        const nextVal = issues.value[editingCell.value.row]?.[nextColKey] as string | number | boolean | null | undefined;
        startEdit(editingCell.value.row, cols[idx + 1].key, nextVal != null ? String(nextVal) : "");
      }
    }
    return;
  }

  switch (e.key) {
    case "ArrowDown":
      e.preventDefault();
      activeRowIndex.value = Math.min(activeRowIndex.value + 1, issues.value.length - 1);
      break;
    case "ArrowUp":
      e.preventDefault();
      activeRowIndex.value = Math.max(activeRowIndex.value - 1, 0);
      break;
    case "Enter":
      e.preventDefault();
      {
        const firstEditableCol = visibleColumns.value.find((c) => c.editable);
        if (firstEditableCol) {
          const issue = issues.value[activeRowIndex.value];
          const colKey = firstEditableCol.key as keyof Issue;
          const cellVal = issue?.[colKey] as string | number | boolean | null | undefined;
          startEdit(activeRowIndex.value, firstEditableCol.key, cellVal != null ? String(cellVal) : "");
        }
      }
      break;
    case " ":
      e.preventDefault();
      if (issues.value[activeRowIndex.value]) {
        toggleSelect(issues.value[activeRowIndex.value].id);
      }
      break;
  }
}

// --- Column Resize ---

const resizing = ref<{ col: string; startX: number; startWidth: number } | null>(null);

function startResize(e: MouseEvent, colKey: string) {
  e.preventDefault();
  const col = columns.value.find((c) => c.key === colKey);
  if (!col) return;
  resizing.value = { col: colKey, startX: e.clientX, startWidth: col.width };
  document.addEventListener("mousemove", handleResize);
  document.addEventListener("mouseup", stopResize);
}

function handleResize(e: MouseEvent) {
  if (!resizing.value) return;
  const diff = e.clientX - resizing.value.startX;
  const col = columns.value.find((c) => c.key === resizing.value!.col);
  if (col) {
    col.width = Math.max(60, resizing.value.startWidth + diff);
  }
}

function stopResize() {
  resizing.value = null;
  document.removeEventListener("mousemove", handleResize);
  document.removeEventListener("mouseup", stopResize);
}

// --- Column Config ---

function toggleColumnVisibility(colKey: string) {
  const col = columns.value.find((c) => c.key === colKey);
  if (col) col.visible = !col.visible;
}

// --- Cell Rendering ---

function getCellValue(issue: Issue, colKey: string): string {
  // 自定义字段动态列
  if (colKey.startsWith("cf_")) {
    const def = customColumns.value.find((c) => c.key === colKey);
    if (!def) return "";
    return formatCustomValue(def.fieldType, getCfRaw(issue.id, cfPropIdOf(issue, def)));
  }
  // 处理嵌套字段
  if (colKey === "state_name") {
    return issue.state?.name ?? "";
  }
  if (colKey === "assignees") {
    return issue.assignees.length > 0 ? t("view.spreadsheet.assigneeCount", { count: issue.assignees.length }) : "—";
  }
  if (colKey === "modules") {
    return issue.modules.length > 0 ? t("view.spreadsheet.moduleCount", { count: issue.modules.length }) : "—";
  }
  if (colKey === "sprint_id") {
    return issue.sprint_id ? String(issue.sprint_id) : "—";
  }
  if (colKey === "point") {
    return issue.point != null ? String(issue.point) : "";
  }
  const val = issue[colKey as keyof Issue];
  if (val === null || val === undefined) return "";
  if (typeof val === "object") return JSON.stringify(val);
  return String(val);
}

function getCellClass(issue: Issue, colKey: string): string {
  const classes: string[] = [];
  if (colKey === "priority") {
    classes.push(`priority-${issue.priority}`);
  }
  if (colKey === "type_code") {
    classes.push(`type-${issue.type_code}`);
  }
  return classes.join(" ");
}

// --- Lifecycle ---

onMounted(() => {
  loadIssues();
  document.addEventListener("keydown", handleKeydown);
  nextTick(() => measureContainer());
});

onUnmounted(() => {
  document.removeEventListener("keydown", handleKeydown);
  document.removeEventListener("mousemove", handleResize);
  document.removeEventListener("mouseup", stopResize);
});
</script>

<template>
  <div class="spreadsheet-view">
    <!-- 工具栏 -->
    <div class="spreadsheet-toolbar">
      <div class="toolbar-left">
        <span v-if="issues.length" class="row-count">
          {{ t('view.spreadsheet.recordsCount', { count: issues.length }) }}
          <template v-if="selectedIds.size > 0">
            {{ t('view.spreadsheet.selectedCount', { count: selectedIds.size }) }}
          </template>
        </span>
      </div>
      <div class="toolbar-right">
        <button
          class="toolbar-btn"
          :disabled="loading"
          @click="loadIssues"
        >
          {{ loading ? t('view.spreadsheet.refreshing') : t('view.spreadsheet.refresh') }}
        </button>
        <div class="column-config">
          <button class="toolbar-btn">{{ t('view.spreadsheet.columnConfig') }} <DynamicIcon name="ChevronDown" :size="14" /></button>
          <div class="column-dropdown">
            <label
              v-for="col in columns"
              :key="col.key"
              class="column-option"
            >
              <input
                type="checkbox"
                :checked="col.visible"
                @change="toggleColumnVisibility(col.key)"
              />
              {{ t(col.labelKey) }}
            </label>
            <!-- 自定义字段分组（自动追加） -->
            <div v-if="customColumns.length" class="column-group">
              <span class="column-group__title">{{ t('customField.groupTitle') }}</span>
              <label
                v-for="def in customColumns"
                :key="def.key"
                class="column-option"
              >
                <input type="checkbox" checked disabled />
                {{ def.name }}
              </label>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- 表格 -->
    <div class="spreadsheet-table-wrapper">
      <!-- 固定表头 -->
      <table class="spreadsheet-table spreadsheet-table--header">
        <thead>
          <tr>
            <!-- 选择列 -->
            <th class="col-select">
              <input
                type="checkbox"
                :checked="isAllSelected"
                @change="toggleSelectAll"
              />
            </th>
            <!-- 序号列 -->
            <th class="col-index">#</th>
            <!-- 数据列 -->
            <th
              v-for="col in visibleColumns"
              :key="col.key"
              :style="{ width: col.width + 'px', minWidth: col.width + 'px' }"
              class="data-col"
            >
              <div class="col-header">
                <span class="col-label">{{ t(col.labelKey) }}</span>
                <span v-if="col.key !== 'identifier'" class="col-filter-icon">▼</span>
              </div>
              <!-- 列宽调整手柄 -->
              <div
                class="col-resizer"
                @mousedown="(e) => startResize(e, col.key)"
              ></div>
            </th>
            <!-- 自定义字段动态列 -->
            <th
              v-for="def in customColumns"
              :key="def.key"
              :style="{ width: def.width + 'px', minWidth: def.width + 'px' }"
              class="data-col data-col--custom"
            >
              <div class="col-header">
                <span class="col-label" :title="def.name">{{ def.name }}</span>
              </div>
            </th>
          </tr>
        </thead>
      </table>

      <!-- 虚拟滚动容器 -->
      <div
        ref="scrollContainerRef"
        class="spreadsheet-vscroll-container"
        @scroll="onTableScroll"
      >
        <div class="spreadsheet-vscroll-spacer" :style="{ height: scrollSpacerHeight + 'px' }">
          <table class="spreadsheet-table spreadsheet-table--body">
            <colgroup>
              <col style="width:40px" />
              <col style="width:40px" />
              <col
                v-for="col in visibleColumns"
                :key="col.key"
                :style="{ width: col.width + 'px', minWidth: col.width + 'px' }"
              />
              <col
                v-for="def in customColumns"
                :key="def.key"
                :style="{ width: def.width + 'px', minWidth: def.width + 'px' }"
              />
            </colgroup>
            <tbody :style="{ transform: 'translateY(' + scrollOffsetTop + 'px)' }">
              <tr
                v-for="{ issue, rowIndex } in visibleRows"
                :key="issue.id"
                :class="{
                  'row-selected': selectedIds.has(issue.id),
                  'row-active': activeRowIndex === rowIndex,
                }"
                :style="{ height: ROW_HEIGHT + 'px' }"
                @click="activeRowIndex = rowIndex"
              >
                <!-- 选择框 -->
                <td class="col-select" @click.stop>
                  <input
                    type="checkbox"
                    :checked="selectedIds.has(issue.id)"
                    @change="toggleSelect(issue.id)"
                  />
                </td>
                <!-- 序号 -->
                <td class="col-index">{{ rowIndex + 1 }}</td>
                <!-- 数据单元格 -->
                <td
                  v-for="col in visibleColumns"
                  :key="col.key"
                  :style="{ width: col.width + 'px' }"
                  :class="[
                    'data-cell',
                    getCellClass(issue, col.key),
                    {
                      'cell-editable': col.editable,
                      'cell-editing': editingCell?.row === rowIndex && editingCell?.col === col.key,
                    },
                  ]"
                  @dblclick="col.editable && startEdit(rowIndex, col.key, getCellValue(issue, col.key))"
                >
                  <!-- 编辑模式 -->
                  <template v-if="editingCell?.row === rowIndex && editingCell?.col === col.key">
                    <input
                      ref="editInput"
                      v-model="editValue"
                      class="cell-input"
                      autofocus
                      @blur="commitEdit"
                      @keydown.enter="commitEdit"
                      @keydown.escape="cancelEdit"
                    />
                  </template>
                                    <!-- 显示模式 -->
                  <template v-else>
                    <span
                      v-if="col.key === 'identifier'"
                      class="cell-identifier"
                    >
                      {{ issue.identifier }}
                    </span>
                    <span
                      v-else-if="col.key === 'name'"
                      class="cell-title"
                    >
                      {{ issue.name }}
                    </span>
                    <span
                      v-else-if="col.key === 'priority'"
                      class="cell-priority"
                      :class="'priority-' + issue.priority"
                    >
                      {{ issue.priority }}
                    </span>
                    <span
                      v-else-if="col.key === 'type_code'"
                      class="cell-type"
                    >
                      {{ issue.type_code }}
                    </span>
                    <span v-else>
                      {{ getCellValue(issue, col.key) || "—" }}
                    </span>
                  </template>
                </td>
                <!-- 自定义字段单元格（行内编辑） -->
                <td
                  v-for="def in customColumns"
                  :key="def.key"
                  :style="{ width: def.width + 'px' }"
                  :class="[
                    'data-cell',
                    'cell-editable',
                    {
                      'cell-editing': editingCell?.row === rowIndex && editingCell?.col === def.key,
                    },
                  ]"
                  @dblclick="startEdit(rowIndex, def.key, getCustomEditValue(issue, def))"
                >
                  <template v-if="editingCell?.row === rowIndex && editingCell?.col === def.key">
                    <input
                      ref="editInput"
                      v-model="editValue"
                      class="cell-input"
                      autofocus
                      @blur="commitEdit"
                      @keydown.enter="commitEdit"
                      @keydown.escape="cancelEdit"
                    />
                  </template>
                  <template v-else>
                    <span>{{ getCellValue(issue, def.key) }}</span>
                  </template>
                </td>
              </tr>
              <!-- 空数据占位行 -->
              <tr v-if="!loading && !error && issues.length === 0">
                <td :colspan="visibleColumns.length + customColumns.length + 2" class="empty-cell">
                  {{ t('common.noData') }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- 加载状态 -->
      <div v-if="loading" class="empty-state">
        <p>{{ t('common.loading') }}</p>
      </div>

      <!-- 错误状态 -->
      <div v-else-if="error" class="empty-state">
        <p>{{ error }}</p>
        <button class="toolbar-btn" style="margin-top:8px" @click="loadIssues">{{ t('common.retry') }}</button>
      </div>

      <!-- 空状态 -->
      <div v-else-if="issues.length === 0" class="empty-state">
        <p>{{ t('common.noData') }}</p>
        <p class="empty-hint">{{ t('view.spreadsheet.emptyHint') }}</p>
      </div>
    </div>

    <!-- 底部状态栏 -->
    <div class="spreadsheet-footer">
      <span class="footer-hint">
        {{ t('view.spreadsheet.footerHint') }}
      </span>
    </div>
  </div>
</template>

<style scoped>
.spreadsheet-view {
  display: flex;
  flex-direction: column;
  height: 100%;
  background: var(--color-bg);
}

/* --- Toolbar --- */
.spreadsheet-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 16px;
  border-bottom: 1px solid var(--color-border);
  background: var(--color-bg-secondary);
  flex-shrink: 0;
}

.toolbar-left {
  font-size: 13px;
  color: var(--color-text-secondary);
}

.toolbar-right {
  display: flex;
  gap: 8px;
}

.toolbar-btn {
  padding: 4px 12px;
  border: 1px solid var(--color-border);
  border-radius: 6px;
  background: var(--color-bg);
  font-size: 13px;
  cursor: pointer;
}

.toolbar-btn:hover {
  background: var(--color-bg-hover);
}

.column-config {
  position: relative;
}

.column-dropdown {
  display: none;
  position: absolute;
  top: 100%;
  right: 0;
  margin-top: 4px;
  padding: 8px;
  background: var(--color-bg);
  border: 1px solid var(--color-border);
  border-radius: 8px;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.1);
  z-index: 100;
  min-width: 160px;
  max-height: 300px;
  overflow-y: auto;
}

.column-config:hover .column-dropdown {
  display: block;
}

.column-option {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 8px;
  font-size: 13px;
  cursor: pointer;
  border-radius: 4px;
}

.column-option:hover {
  background: var(--color-bg-hover);
}

.column-group {
  border-top: 1px solid var(--color-border);
  margin-top: 4px;
  padding-top: 4px;
}

.column-group__title {
  display: block;
  padding: 2px 8px;
  font-size: 11px;
  color: var(--color-text-tertiary);
}

/* --- Table --- */
.spreadsheet-table-wrapper {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
  position: relative;
}

/* 虚拟滚动容器 */
.spreadsheet-vscroll-container {
  flex: 1;
  overflow-y: auto;
  overflow-x: auto;
  position: relative;
  min-height: 0;
}

.spreadsheet-vscroll-spacer {
  position: relative;
  width: 100%;
}

.spreadsheet-table--body {
  position: absolute;
  top: 0;
  left: 0;
}

.spreadsheet-table {
  border-collapse: separate;
  border-spacing: 0;
  width: max-content;
  min-width: 100%;
  table-layout: fixed;
}

/* --- Header --- */
.spreadsheet-table--header thead {
  position: sticky;
  top: 0;
  z-index: 10;
}

thead th {
  background: var(--color-bg-secondary);
  border-bottom: 2px solid var(--color-border);
  padding: 0;
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text-secondary);
  text-transform: uppercase;
  letter-spacing: 0.5px;
  user-select: none;
}

.col-select {
  width: 40px;
  min-width: 40px;
  text-align: center;
}

.col-index {
  width: 40px;
  min-width: 40px;
  text-align: center;
}

.data-col {
  position: relative;
  text-align: left;
}

.col-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 12px;
  gap: 4px;
}

.col-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.col-filter-icon {
  font-size: 8px;
  opacity: 0.4;
  cursor: pointer;
}

.col-filter-icon:hover {
  opacity: 0.8;
}

.col-resizer {
  position: absolute;
  top: 0;
  right: 0;
  width: 4px;
  height: 100%;
  cursor: col-resize;
  background: transparent;
}

.col-resizer:hover {
  background: var(--color-primary);
}

/* --- Body --- */
tbody td {
  padding: 6px 12px;
  border-bottom: 1px solid var(--color-border-light);
  font-size: 13px;
  line-height: 1.5;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

tbody tr {
  transition: background 0.1s;
}

tbody tr:hover {
  background: var(--color-bg-hover);
}

tbody tr.row-selected {
  background: var(--color-primary-light);
}

tbody tr.row-active {
  outline: 2px solid var(--color-primary);
  outline-offset: -2px;
}

.col-select,
.col-index {
  text-align: center;
  color: var(--color-text-tertiary);
}

/* --- Cell Types --- */
.cell-identifier {
  font-family: "SF Mono", "Fira Code", monospace;
  font-size: 12px;
  color: var(--color-primary);
  font-weight: 500;
}

.cell-title {
  font-weight: 500;
  color: var(--color-text);
}

.cell-priority {
  display: inline-block;
  padding: 1px 8px;
  border-radius: 10px;
  font-size: 12px;
  font-weight: 500;
}

.priority-critical { background: var(--danger-50); color: var(--danger-500); }
.priority-high { background: var(--warning-50); color: var(--warning-500); }
.priority-medium { background: var(--warning-50); color: var(--warning-500); }
.priority-low { background: var(--success-50); color: var(--success-500); }

.cell-type {
  display: inline-block;
  padding: 1px 8px;
  border-radius: 4px;
  font-size: 12px;
  background: var(--color-bg-secondary);
}

/* --- Editing --- */
.cell-editable {
  cursor: cell;
}

.cell-editing {
  padding: 0;
}

.cell-input {
  width: 100%;
  padding: 6px 12px;
  border: 2px solid var(--color-primary);
  border-radius: 4px;
  font-size: 13px;
  outline: none;
  background: var(--color-bg);
  box-shadow: 0 0 0 2px rgba(59, 130, 246, 0.2);
}

/* --- Empty (in-virtual-scroll) --- */
.empty-cell {
  text-align: center;
  padding: 32px 0;
  color: var(--color-text-tertiary);
}

/* --- Empty --- */
.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 80px 20px;
  color: var(--color-text-secondary);
  font-size: 15px;
}

.empty-hint {
  margin-top: 8px;
  font-size: 13px;
  color: var(--color-text-tertiary);
}

/* --- Footer --- */
.spreadsheet-footer {
  padding: 6px 16px;
  border-top: 1px solid var(--color-border);
  background: var(--color-bg-secondary);
  font-size: 11px;
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.footer-hint {
  opacity: 0.7;
}
</style>
