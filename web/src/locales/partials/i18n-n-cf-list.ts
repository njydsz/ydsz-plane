/**
 * 自定义字段（EAV）列表/电子表格视图增量文案。
 *
 * key 约定：customField.*
 */
export default {
  "zh-CN": {
    customField: {
      groupTitle: "自定义字段",
      readonlyHint: "由项目属性自动同步，暂不支持单独配置显示",
      // 与 i18n-m-custom-fields 的既有取值保持一致，避免深度合并后改变详情页文案
      saveFailed: "保存失败",
    },
  },
  "en-US": {
    customField: {
      groupTitle: "Custom fields",
      readonlyHint: "Synced automatically from project properties; display cannot be configured yet.",
      saveFailed: "Save failed",
    },
  },
  "ja-JP": {
    customField: {
      groupTitle: "カスタムフィールド",
      readonlyHint: "プロジェクトのプロパティから自動同期されます。表示設定はまだできません。",
      saveFailed: "保存に失敗しました",
    },
  },
};
