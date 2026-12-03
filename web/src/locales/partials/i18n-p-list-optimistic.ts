/**
 * 列表/电子表格快速操作（乐观更新）增量文案。
 *
 * key 约定：view.list.* / view.spreadsheet.*
 * 说明：电子表格复用既有 view.spreadsheet.updateFailed；此处仅补充列表视图缺失的失败兜底与行内指派占位文案。
 */
export default {
  "zh-CN": {
    view: {
      list: {
        // 行内编辑（状态流转 / 优先级 / 名称 / 指派人）失败时的兜底提示
        updateFailed: "更新失败",
        unsetAssignee: "未指派",
      },
    },
  },
  "en-US": {
    view: {
      list: {
        updateFailed: "Update failed",
        unsetAssignee: "Unassigned",
      },
    },
  },
  "ja-JP": {
    view: {
      list: {
        updateFailed: "更新に失敗しました",
        unsetAssignee: "未割当",
      },
    },
  },
};
