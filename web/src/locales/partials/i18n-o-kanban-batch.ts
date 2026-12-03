/**
 * 看板视图批量操作增量文案。
 *
 * key 约定：kanban.selection.* / kanban.batch.*
 */
export default {
  "zh-CN": {
    kanban: {
      selection: {
        select: "选择该卡片",
        selectAll: "全选本列",
        clear: "清除选择",
        count: "已选 {count} 项",
      },
      batch: {
        title: "批量操作",
        transition: "变更状态",
        priority: "改优先级",
        assign: "指派",
        clearAssign: "清空指派",
        delete: "删除",
        processing: "批量处理中...",
        doneOk: "已完成 {ok} 条",
        doneFail: "成功 {ok} 条，失败 {fail} 条（失败条目保持选中）",
        deleteConfirm: "确定要删除选中的 {count} 项吗？此操作不可撤销。",
        noMembers: "暂无可选成员",
        skipSameState: "已跳过 {count} 项（已在目标状态）",
      },
    },
  },
  "en-US": {
    kanban: {
      selection: {
        select: "Select this card",
        selectAll: "Select all in column",
        clear: "Clear selection",
        count: "{count} selected",
      },
      batch: {
        title: "Bulk actions",
        transition: "Change state",
        priority: "Priority",
        assign: "Assign",
        clearAssign: "Unassign",
        delete: "Delete",
        processing: "Processing in bulk...",
        doneOk: "{ok} item(s) updated",
        doneFail: "{ok} succeeded, {fail} failed. Failed items stay selected.",
        deleteConfirm: "Delete the {count} selected item(s)? This cannot be undone.",
        noMembers: "No members available",
        skipSameState: "Skipped {count} item(s) already in the target state",
      },
    },
  },
  "ja-JP": {
    kanban: {
      selection: {
        select: "このカードを選択",
        selectAll: "この列をすべて選択",
        clear: "選択を解除",
        count: "{count} 件選択中",
      },
      batch: {
        title: "一括操作",
        transition: "ステータス変更",
        priority: "優先度",
        assign: "担当者",
        clearAssign: "担当を外す",
        delete: "削除",
        processing: "一括処理中...",
        doneOk: "{ok} 件完了しました",
        doneFail: "{ok} 件成功、{fail} 件失敗（失敗した項目は選択を維持します）",
        deleteConfirm: "選択中の {count} 件を削除しますか？この操作は取り消せません。",
        noMembers: "選択可能なメンバーがいません",
        skipSameState: "対象ステータスに既にある {count} 件をスキップしました",
      },
    },
  },
};
