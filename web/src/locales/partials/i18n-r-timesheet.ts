/**
 * i18n 增量文案 — r 批次：工时汇总/负载报表（P2）。
 *
 * 覆盖页面：
 *   - web/src/views/project/TimesheetView.vue
 *   - 项目侧边栏入口（WorkspaceLayout.vue，与测试管理两项并列）
 *
 * key 前缀：
 *   - menu.timesheet（项目侧边栏入口）
 *   - view.timesheet.*（时间范围 / 维度切换 / 汇总卡片 / 表格 / 条形图 / 空态）
 *
 * 复用既有 key：common.loading / common.retry（见视图代码），此处只补增量。
 * 三语齐全，参数占位符保持一致。
 */
export default {
  "zh-CN": {
    menu: {
      timesheet: "工时汇总",
    },
    view: {
      timesheet: {
        title: "工时汇总",
        subtitle: "按成员或工作项查看项目工时投入与负载分布",
        dateRange: "时间范围",
        to: "至",
        last7Days: "近 7 天",
        last30Days: "近 30 天",
        dimension: "汇总维度",
        groupByMember: "按成员",
        groupByWorkItem: "按工作项",
        totalHours: "总工时",
        totalRecords: "工时记录",
        memberCount: "参与成员",
        workItemCount: "涉及工作项",
        currentRange: "当前范围",
        loadFailed: "加载工时汇总失败",
        emptyTitle: "该时间范围内暂无工时记录",
        emptyHint: "切换时间范围或等待团队成员登记工时后再来查看",
        nameColumn: "名称",
        keyColumn: "标识",
        hoursColumn: "工时",
        countColumn: "记录数",
        chartByMember: "成员工时分布",
        chartByWorkItem: "工作项工时分布",
        hourUnit: "小时",
        minuteUnit: "分钟",
      },
    },
  },

  "en-US": {
    menu: {
      timesheet: "Timesheet",
    },
    view: {
      timesheet: {
        title: "Timesheet Summary",
        subtitle: "Review project effort and workload distribution by member or work item",
        dateRange: "Date range",
        to: "to",
        last7Days: "Last 7 days",
        last30Days: "Last 30 days",
        dimension: "Group by",
        groupByMember: "By member",
        groupByWorkItem: "By work item",
        totalHours: "Total hours",
        totalRecords: "Time logs",
        memberCount: "Members",
        workItemCount: "Work items",
        currentRange: "Current range",
        loadFailed: "Failed to load timesheet summary",
        emptyTitle: "No time logs in this range",
        emptyHint: "Try another date range, or check back after the team logs work",
        nameColumn: "Name",
        keyColumn: "Key",
        hoursColumn: "Hours",
        countColumn: "Logs",
        chartByMember: "Hours by member",
        chartByWorkItem: "Hours by work item",
        hourUnit: "h",
        minuteUnit: "min",
      },
    },
  },

  "ja-JP": {
    menu: {
      timesheet: "工数集計",
    },
    view: {
      timesheet: {
        title: "工数集計",
        subtitle: "メンバーまたは作業項目ごとにプロジェクトの工数と負荷分布を確認",
        dateRange: "期間",
        to: "〜",
        last7Days: "過去 7 日間",
        last30Days: "過去 30 日間",
        dimension: "集計軸",
        groupByMember: "メンバー別",
        groupByWorkItem: "作業項目別",
        totalHours: "総工数",
        totalRecords: "工数記録",
        memberCount: "参加メンバー",
        workItemCount: "対象作業項目",
        currentRange: "現在の期間",
        loadFailed: "工数集計の読み込みに失敗しました",
        emptyTitle: "この期間に工数記録がありません",
        emptyHint: "期間を変更するか、チームが工数を入力してからご確認ください",
        nameColumn: "名前",
        keyColumn: "キー",
        hoursColumn: "工数",
        countColumn: "記録数",
        chartByMember: "メンバー別工数分布",
        chartByWorkItem: "作業項目別工数分布",
        hourUnit: "時間",
        minuteUnit: "分",
      },
    },
  },
};
