/**
 * i18n-m-custom-fields — 工作项详情页「自定义字段（EAV）」分区文案。
 *
 * 覆盖文件：
 *   - views/project/IssueDetailView.vue
 *
 * 由 ../index.ts 的 import.meta.glob 自动收集并深度合并进基础语言包。
 * 三种语言 key 齐全；参数占位符保持一致。
 */
export default {
  "zh-CN": {
    customField: {
      sectionTitle: "自定义字段",
      required: "必填",
      yes: "是",
      no: "否",
      saveSuccess: "自定义字段已保存",
      saveFailed: "保存失败",
      loadFailed: "自定义字段加载失败",
      requiredMissing: "该字段为必填项",
    },
  },

  "en-US": {
    customField: {
      sectionTitle: "Custom fields",
      required: "Required",
      yes: "Yes",
      no: "No",
      saveSuccess: "Custom field saved",
      saveFailed: "Save failed",
      loadFailed: "Failed to load custom fields",
      requiredMissing: "This field is required",
    },
  },

  "ja-JP": {
    customField: {
      sectionTitle: "カスタムフィールド",
      required: "必須",
      yes: "はい",
      no: "いいえ",
      saveSuccess: "カスタムフィールドを保存しました",
      saveFailed: "保存に失敗しました",
      loadFailed: "カスタムフィールドの読み込みに失敗しました",
      requiredMissing: "この項目は必須です",
    },
  },
};
