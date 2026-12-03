/**
 * i18n-l-misc — 收尾批：审计日志 / DLQ / 工作空间自动化 / 邀请预览 / 通知 /
 * 个人资料 / SSO 回调 / 403 / 404，以及通用组件与仪表盘 widget 文案。
 *
 * 覆盖文件：
 *   - views/workspace/AuditReportView.vue
 *   - views/workspace/DLQMonitoringView.vue
 *   - views/workspace/WorkspaceAutomationView.vue
 *   - views/workspace/InvitePreview.vue
 *   - views/workspace/NotificationsView.vue
 *   - views/settings/ProfileView.vue
 *   - views/auth/SSOCallbackView.vue
 *   - views/ForbiddenView.vue
 *   - views/NotFoundView.vue
 *   - components/dashboard/*（Dora / ListTable / ProgressOverview / DashWidgetCard /
 *     RiskAlert / EmptyState / LineChart / ActivityTimeline / ModuleDistribution /
 *     PieChart / ProjectCompare / VersionBurndown）
 *   - components/CommentForm.vue
 *   - components/KeyboardHelpPanel.vue
 *   - components/SidebarUserMenu.vue
 *   - components/PresenceBar.vue
 *   - components/AppToast.vue
 *   - components/IssueSocialBar.vue
 *   - components/MiniGantt.vue
 *   - components/sprint/SprintProgressBar.vue
 *   - components/LocaleSwitcher.vue
 *
 * 复用既有 key（common.* / pageComment.* / view.pages.* / issue.type* /
 * notificationBell.* / time 语义由 pageComment.time.* 承载），本文件只登记新增增量。
 * 由 ../index.ts 的 import.meta.glob 自动收集并深度合并进基础语言包。
 * 三种语言 key 齐全；参数占位符保持一致。
 */
export default {
  "zh-CN": {
    view: {
      // ---- 审计日志 ----
      auditLog: {
        title: "审计日志",
        refresh: "刷新",
        emptyTitle: "暂无审计记录",
        emptyDesc: "工作空间内的关键操作将被记录在此。",
        colAction: "操作",
        colActor: "操作人",
        colTarget: "对象",
        colIp: "IP",
        colTime: "时间",
        action: {
          workspaceCreate: "创建工作空间",
          workspaceUpdate: "更新工作空间",
          memberInvite: "邀请成员",
          memberRemove: "移除成员",
          memberRoleChange: "变更角色",
          projectCreate: "创建项目",
          projectArchive: "归档项目",
        },
      },

      // ---- 死信队列监控 ----
      dlq: {
        title: "死信队列",
        refresh: "刷新",
        unresolvedCount: "共 {count} 条未解决消息",
        retry: "重试",
        purge: "清理",
        retrySuccess: "已重新投递",
        retryFailed: "重试失败",
        purgeFailed: "清理失败",
        emptyTitle: "死信队列为空",
        emptyDesc: "领域事件消费失败的消息会进入死信队列。",
      },

      // ---- 工作空间自动化跳板 ----
      workspaceAutomation: {
        title: "自动化",
        desc: "本页面汇总工作空间下所有项目的自动化信息。点击项目卡片进入详细视图。",
        refresh: "刷新",
        emptyTitle: "工作空间下暂无项目",
        emptyDesc: "请先创建一个项目，再来配置自动化规则。",
        projectsHeading: "项目（按创建顺序，共 {count} 个）",
        ruleAction: "自动化规则",
      },

      // ---- 邀请预览 ----
      invitePreview: {
        invalidOrExpired: "邀请无效或已过期",
        joined: "已加入工作空间",
        acceptFailed: "接受失败",
        joinTitle: "加入「{name}」",
        inviteBefore: "{name} 邀请你以",
        inviteAfter: "角色加入该工作空间",
        accepting: "接受中…",
        accept: "接受邀请",
        loginToAccept: "登录后接受邀请",
      },

      // ---- 通知中心 ----
      notifications: {
        title: "通知",
        markAllRead: "全部已读（{count}）",
        emptyTitle: "暂无通知",
        emptyDesc: "当有新的需求/任务/缺陷动态时，通知会显示在这里。",
        event: {
          issueCreated: "新建需求/任务/缺陷",
          issueUpdated: "更新需求/任务/缺陷",
          issueDeleted: "删除需求/任务/缺陷",
          issueCommented: "评论",
          issueAssigned: "指派",
          issueStatusChanged: "状态流转",
          sprintStarted: "迭代启动",
          sprintCompleted: "迭代完成",
        },
      },

      // ---- 个人资料 ----
      profile: {
        title: "个人资料",
        desc: "您的个人资料信息。这些信息将显示在系统各处。",
        currentWorkspace: "当前工作空间：",
        editPending: "资料编辑功能即将上线。",
      },

      // ---- SSO 回调 ----
      ssoCallback: {
        verifying: "SSO 登录验证失败，请重试",
        signingIn: "SSO 登录中…",
        loginFailed: "登录失败",
        backToLogin: "返回登录页",
      },

      // ---- 403 ----
      forbidden: {
        title: "没有权限",
        desc: "您没有访问该页面的工作空间权限。如需访问，请联系空间管理员或系统管理员。",
        back: "返回上一页",
      },

      // ---- 404 ----
      notFound: {
        title: "页面不存在",
        backHome: "返回工作台",
      },
    },

    dashboard: {
      widget: {
        // ---- DORA 指标 ----
        dora: {
          levelLabel: "效能等级",
          level: {
            elite: "精英",
            high: "高",
            medium: "中",
            low: "低",
          },
          deploymentFreq: "部署频率",
          freqUnit: "次/天",
          leadTime: "变更前置时间",
          hourUnit: "h",
          failureRate: "变更失败率",
          percentUnit: "%",
          mttr: "故障恢复时间",
          empty: "暂无 DORA 数据",
        },

        // ---- 逾期/阻塞列表表格 ----
        listTable: {
          summaryPrefix: "共",
          summarySuffix: "条记录",
          colId: "ID",
          colTitle: "标题",
          colOverdueDays: "逾期天数",
          colBlockedCount: "阻塞数",
          colExtra: "负责人 / 阻塞项",
          daysUnit: "{count}天",
          empty: "暂无记录",
        },

        // ---- 进度总览 ----
        progressOverview: {
          total: "总数",
          done: "已完成",
          inProgress: "进行中",
          completionRate: "完成率",
          overdueBadge: "逾期 {count}",
          blockedBadge: "阻塞 {count}",
          activeSprints: "活跃迭代 {count}",
        },

        // ---- Widget 外壳 ----
        card: {
          dragHandle: "拖拽手柄",
          dragHint: "拖拽以重新排列",
          removeWidget: "删除 widget",
          resize: "调整大小",
          resizeHint: "拖拽右下角以调整大小",
        },

        // ---- 风险告警 ----
        riskAlert: {
          severity: {
            critical: "紧急",
            high: "高",
            medium: "中",
            low: "低",
            info: "提示",
          },
          resolveTitle: "标记为已处理",
          resolve: "解决",
          resolved: "已处理",
          empty: "暂无告警",
        },

        // ---- 仪表盘空态 ----
        emptyState: {
          title: "暂无仪表盘",
          hint: "添加 widget 来追踪项目进度、迭代燃尽与风险告警",
          addFirst: "添加第一个 Widget",
        },

        // ---- 燃尽折线图 ----
        lineChart: {
          legendIdeal: "理想线",
          legendActual: "实际线",
          sprintLabel: "迭代: ",
          remainingDays: "剩余天数: ",
        },

        // ---- 最近活动时间线 ----
        activityTimeline: {
          verb: {
            created: "创建了",
            updated: "更新了",
            transitioned: "流转了",
            commented: "评论了",
            assigned: "指派了",
            unassigned: "取消指派了",
          },
          empty: "暂无动态",
        },

        // ---- 模块分布 ----
        moduleDistribution: {
          other: "其他 ({count})",
          empty: "暂无模块数据",
        },

        // ---- 优先级环形图 ----
        pieChart: {
          total: "总计",
        },

        // ---- 多项目对比 ----
        projectCompare: {
          empty: "暂无项目数据",
          axisCompletionRate: "完成率",
          axisDefects: "缺陷数",
          seriesCompletionRate: "需求完成率",
          seriesDefects: "缺陷数",
          tooltipColon: "：",
          tooltipIssues: "需求",
          tooltipActiveSprints: "活跃迭代",
        },

        // ---- 版本燃尽 ----
        versionBurndown: {
          legendDone: "已完成",
          legendRemaining: "剩余",
        },
      },
    },

    comment: {
      form: {
        placeholderEdit: "编辑评论...",
        placeholderReply: "输入回复...",
        placeholderNew: "添加评论... 支持富文本格式",
        hintEscCancel: "Esc 取消 · ",
        hintSubmit: "Ctrl+Enter 提交",
        submitting: "提交中...",
        commentAction: "评论",
      },
    },

    keyboardHelp: {
      ariaLabel: "键盘快捷键帮助",
      title: "键盘快捷键",
      groupGeneral: "通用",
      groupNav: "导航（G 前缀）",
      groupCreate: "创建（N 前缀）",
      groupWorkItem: "工作项操作",
      tipPrefix: "按",
      tipSuffix: "随时打开此面板",
    },

    sidebar: {
      userMenu: {
        profile: "个人设置",
        apiTokens: "访问令牌",
        theme: "外观主题",
        logout: "退出登录",
      },
    },

    presence: {
      connected: "协作已连接",
      disconnected: "协作未连接",
      meSuffix: "（我）",
      unknownUser: "用户 #{id}",
      onlyYou: "仅你一人",
    },

    toast: {
      ariaLabel: "通知",
      labelSuccess: "成功",
      labelError: "错误",
      labelInfo: "提示",
      labelWarning: "警告",
      labelLoading: "处理中",
    },

    issue: {
      socialBar: {
        ariaLabel: "关注",
        watching: "已关注",
        watch: "关注",
        unwatchLoading: "取消关注...",
        unwatchSuccess: "已取消关注",
        watchLoading: "关注中...",
        watchSuccess: "已关注，变更将通知你",
        actionFailed: "操作失败",
      },
    },

    miniGantt: {
      empty: "暂无关联迭代日期数据，无法展示甘特图",
      target: "目标 {date}",
    },

    sprint: {
      progressBar: {
        points: "{done}/{total} 故事点",
        ariaLabel: "迭代进度 {percent}%",
      },
    },

    localeSwitcher: {
      labelZh: "中",
      labelEn: "EN",
    },
  },

  "en-US": {
    view: {
      auditLog: {
        title: "Audit log",
        refresh: "Refresh",
        emptyTitle: "No audit records yet",
        emptyDesc: "Key actions in the workspace will be recorded here.",
        colAction: "Action",
        colActor: "Actor",
        colTarget: "Target",
        colIp: "IP",
        colTime: "Time",
        action: {
          workspaceCreate: "Create workspace",
          workspaceUpdate: "Update workspace",
          memberInvite: "Invite member",
          memberRemove: "Remove member",
          memberRoleChange: "Change role",
          projectCreate: "Create project",
          projectArchive: "Archive project",
        },
      },

      dlq: {
        title: "Dead-letter queue",
        refresh: "Refresh",
        unresolvedCount: "{count} unresolved message(s)",
        retry: "Retry",
        purge: "Purge",
        retrySuccess: "Re-delivered",
        retryFailed: "Retry failed",
        purgeFailed: "Purge failed",
        emptyTitle: "Dead-letter queue is empty",
        emptyDesc:
          "Messages that fail domain-event consumption are moved to the dead-letter queue.",
      },

      workspaceAutomation: {
        title: "Automations",
        desc: "This page summarizes automation information for all projects in the workspace. Click a project card to open the detailed view.",
        refresh: "Refresh",
        emptyTitle: "No projects in this workspace yet",
        emptyDesc: "Create a project first, then come back to configure automation rules.",
        projectsHeading: "Projects ({count}, in creation order)",
        ruleAction: "Automation rules",
      },

      invitePreview: {
        invalidOrExpired: "This invitation is invalid or has expired",
        joined: "Joined the workspace",
        acceptFailed: "Failed to accept",
        joinTitle: 'Join "{name}"',
        inviteBefore: "{name} invited you to join as",
        inviteAfter: "in this workspace",
        accepting: "Accepting…",
        accept: "Accept invitation",
        loginToAccept: "Sign in to accept the invitation",
      },

      notifications: {
        title: "Notifications",
        markAllRead: "Mark all read ({count})",
        emptyTitle: "No notifications yet",
        emptyDesc:
          "Notifications appear here when there is new activity on requirements, tasks, or defects.",
        event: {
          issueCreated: "Created requirement/task/defect",
          issueUpdated: "Updated requirement/task/defect",
          issueDeleted: "Deleted requirement/task/defect",
          issueCommented: "Comment",
          issueAssigned: "Assigned",
          issueStatusChanged: "Status changed",
          sprintStarted: "Sprint started",
          sprintCompleted: "Sprint completed",
        },
      },

      profile: {
        title: "Profile",
        desc: "Your profile information. It is displayed throughout the system.",
        currentWorkspace: "Current workspace:",
        editPending: "Profile editing is coming soon.",
      },

      ssoCallback: {
        verifying: "SSO sign-in verification failed. Please try again.",
        signingIn: "Signing in with SSO…",
        loginFailed: "Sign-in failed",
        backToLogin: "Back to sign in",
      },

      forbidden: {
        title: "No permission",
        desc: "You don't have permission to access this page in the workspace. Contact your workspace or system administrator for access.",
        back: "Go back",
      },

      notFound: {
        title: "Page not found",
        backHome: "Back to workbench",
      },
    },

    dashboard: {
      widget: {
        dora: {
          levelLabel: "Performance level",
          level: {
            elite: "Elite",
            high: "High",
            medium: "Medium",
            low: "Low",
          },
          deploymentFreq: "Deployment frequency",
          freqUnit: "deploys/day",
          leadTime: "Lead time for changes",
          hourUnit: "h",
          failureRate: "Change failure rate",
          percentUnit: "%",
          mttr: "Time to restore",
          empty: "No DORA data yet",
        },

        listTable: {
          summaryPrefix: "",
          summarySuffix: "record(s) total",
          colId: "ID",
          colTitle: "Title",
          colOverdueDays: "Days overdue",
          colBlockedCount: "Blocked",
          colExtra: "Assignee / Blocker",
          daysUnit: "{count}d",
          empty: "No records",
        },

        progressOverview: {
          total: "Total",
          done: "Done",
          inProgress: "In progress",
          completionRate: "Completion rate",
          overdueBadge: "Overdue {count}",
          blockedBadge: "Blocked {count}",
          activeSprints: "Active sprints {count}",
        },

        card: {
          dragHandle: "Drag handle",
          dragHint: "Drag to rearrange",
          removeWidget: "Remove widget",
          resize: "Resize",
          resizeHint: "Drag the bottom-right corner to resize",
        },

        riskAlert: {
          severity: {
            critical: "Critical",
            high: "High",
            medium: "Medium",
            low: "Low",
            info: "Info",
          },
          resolveTitle: "Mark as resolved",
          resolve: "Resolve",
          resolved: "Resolved",
          empty: "No alerts",
        },

        emptyState: {
          title: "No dashboard yet",
          hint: "Add widgets to track project progress, sprint burndown, and risk alerts",
          addFirst: "Add your first widget",
        },

        lineChart: {
          legendIdeal: "Ideal",
          legendActual: "Actual",
          sprintLabel: "Sprint: ",
          remainingDays: "Days remaining: ",
        },

        activityTimeline: {
          verb: {
            created: "created",
            updated: "updated",
            transitioned: "transitioned",
            commented: "commented",
            assigned: "assigned",
            unassigned: "unassigned",
          },
          empty: "No activity yet",
        },

        moduleDistribution: {
          other: "Other ({count})",
          empty: "No module data yet",
        },

        pieChart: {
          total: "Total",
        },

        projectCompare: {
          empty: "No project data yet",
          axisCompletionRate: "Completion rate",
          axisDefects: "Defects",
          seriesCompletionRate: "Requirement completion rate",
          seriesDefects: "Defects",
          tooltipColon: ": ",
          tooltipIssues: "Issues",
          tooltipActiveSprints: "Active sprints",
        },

        versionBurndown: {
          legendDone: "Done",
          legendRemaining: "Remaining",
        },
      },
    },

    comment: {
      form: {
        placeholderEdit: "Edit comment...",
        placeholderReply: "Write a reply...",
        placeholderNew: "Add a comment... rich-text formatting supported",
        hintEscCancel: "Esc to cancel · ",
        hintSubmit: "Ctrl+Enter to submit",
        submitting: "Submitting...",
        commentAction: "Comment",
      },
    },

    keyboardHelp: {
      ariaLabel: "Keyboard shortcuts help",
      title: "Keyboard shortcuts",
      groupGeneral: "General",
      groupNav: "Navigation (G prefix)",
      groupCreate: "Create (N prefix)",
      groupWorkItem: "Work item actions",
      tipPrefix: "Press",
      tipSuffix: "anytime to open this panel",
    },

    sidebar: {
      userMenu: {
        profile: "Profile settings",
        apiTokens: "Access tokens",
        theme: "Appearance",
        logout: "Sign out",
      },
    },

    presence: {
      connected: "Collaboration connected",
      disconnected: "Collaboration disconnected",
      meSuffix: "(you)",
      unknownUser: "User #{id}",
      onlyYou: "Only you",
    },

    toast: {
      ariaLabel: "Notifications",
      labelSuccess: "Success",
      labelError: "Error",
      labelInfo: "Info",
      labelWarning: "Warning",
      labelLoading: "Processing",
    },

    issue: {
      socialBar: {
        ariaLabel: "Watch",
        watching: "Watching",
        watch: "Watch",
        unwatchLoading: "Unwatching...",
        unwatchSuccess: "Unwatched",
        watchLoading: "Watching...",
        watchSuccess: "Watching — you'll be notified of changes",
        actionFailed: "Action failed",
      },
    },

    miniGantt: {
      empty: "No linked sprint dates — Gantt chart unavailable",
      target: "Target {date}",
    },

    sprint: {
      progressBar: {
        points: "{done}/{total} story points",
        ariaLabel: "Sprint progress {percent}%",
      },
    },

    localeSwitcher: {
      labelZh: "中",
      labelEn: "EN",
    },
  },

  "ja-JP": {
    view: {
      auditLog: {
        title: "監査ログ",
        refresh: "更新",
        emptyTitle: "監査記録はまだありません",
        emptyDesc: "ワークスペース内の主要な操作がここに記録されます。",
        colAction: "操作",
        colActor: "実行者",
        colTarget: "対象",
        colIp: "IP",
        colTime: "日時",
        action: {
          workspaceCreate: "ワークスペースを作成",
          workspaceUpdate: "ワークスペースを更新",
          memberInvite: "メンバーを招待",
          memberRemove: "メンバーを削除",
          memberRoleChange: "役割を変更",
          projectCreate: "プロジェクトを作成",
          projectArchive: "プロジェクトをアーカイブ",
        },
      },

      dlq: {
        title: "デッドレターキュー",
        refresh: "更新",
        unresolvedCount: "未解決メッセージ {count} 件",
        retry: "再試行",
        purge: "破棄",
        retrySuccess: "再配送しました",
        retryFailed: "再試行に失敗しました",
        purgeFailed: "破棄に失敗しました",
        emptyTitle: "デッドレターキューは空です",
        emptyDesc:
          "ドメインイベントの消費に失敗したメッセージがデッドレターキューに格納されます。",
      },

      workspaceAutomation: {
        title: "自動化",
        desc: "このページはワークスペース内のすべてのプロジェクトの自動化情報を要約します。プロジェクトカードをクリックすると詳細ビューが開きます。",
        refresh: "更新",
        emptyTitle: "このワークスペースにはまだプロジェクトがありません",
        emptyDesc: "先にプロジェクトを作成してから、自動化ルールを設定してください。",
        projectsHeading: "プロジェクト（作成順、全 {count} 件）",
        ruleAction: "自動化ルール",
      },

      invitePreview: {
        invalidOrExpired: "招待は無効か期限切れです",
        joined: "ワークスペースに参加しました",
        acceptFailed: "受諾に失敗しました",
        joinTitle: "「{name}」に参加",
        inviteBefore: "{name} さんから",
        inviteAfter: "の役割でこのワークスペースに招待されています",
        accepting: "受諾中…",
        accept: "招待を受諾",
        loginToAccept: "ログインして招待を受諾",
      },

      notifications: {
        title: "通知",
        markAllRead: "すべて既読（{count}）",
        emptyTitle: "通知はまだありません",
        emptyDesc:
          "要件・タスク・不具合に新しい動きがあると、通知がここに表示されます。",
        event: {
          issueCreated: "要件/タスク/不具合を作成",
          issueUpdated: "要件/タスク/不具合を更新",
          issueDeleted: "要件/タスク/不具合を削除",
          issueCommented: "コメント",
          issueAssigned: "割り当て",
          issueStatusChanged: "ステータス遷移",
          sprintStarted: "スプリント開始",
          sprintCompleted: "スプリント完了",
        },
      },

      profile: {
        title: "プロフィール",
        desc: "あなたのプロフィール情報です。この情報はシステム全体に表示されます。",
        currentWorkspace: "現在のワークスペース：",
        editPending: "プロフィール編集機能は近日公開予定です。",
      },

      ssoCallback: {
        verifying: "SSO ログインの検証に失敗しました。もう一度お試しください。",
        signingIn: "SSO でログイン中…",
        loginFailed: "ログインに失敗しました",
        backToLogin: "ログインページに戻る",
      },

      forbidden: {
        title: "権限がありません",
        desc: "このページにアクセスするワークスペース権限がありません。アクセスするには、ワークスペース管理者またはシステム管理者に連絡してください。",
        back: "前のページに戻る",
      },

      notFound: {
        title: "ページが見つかりません",
        backHome: "ワークベンチに戻る",
      },
    },

    dashboard: {
      widget: {
        dora: {
          levelLabel: "パフォーマンスレベル",
          level: {
            elite: "エリート",
            high: "高",
            medium: "中",
            low: "低",
          },
          deploymentFreq: "デプロイ頻度",
          freqUnit: "回/日",
          leadTime: "変更リードタイム",
          hourUnit: "h",
          failureRate: "変更失敗率",
          percentUnit: "%",
          mttr: "復旧時間",
          empty: "DORA データはまだありません",
        },

        listTable: {
          summaryPrefix: "",
          summarySuffix: "件の記録",
          colId: "ID",
          colTitle: "タイトル",
          colOverdueDays: "延滞日数",
          colBlockedCount: "ブロック数",
          colExtra: "担当者 / ブロッカー",
          daysUnit: "{count}日",
          empty: "記録はありません",
        },

        progressOverview: {
          total: "合計",
          done: "完了",
          inProgress: "進行中",
          completionRate: "完了率",
          overdueBadge: "期限超過 {count}",
          blockedBadge: "ブロック {count}",
          activeSprints: "稼働中のスプリント {count}",
        },

        card: {
          dragHandle: "ドラッグハンドル",
          dragHint: "ドラッグして並べ替え",
          removeWidget: "ウィジェットを削除",
          resize: "サイズを変更",
          resizeHint: "右下をドラッグしてサイズを変更",
        },

        riskAlert: {
          severity: {
            critical: "重大",
            high: "高",
            medium: "中",
            low: "低",
            info: "情報",
          },
          resolveTitle: "解決済みとしてマーク",
          resolve: "解決",
          resolved: "処理済み",
          empty: "アラートはありません",
        },

        emptyState: {
          title: "ダッシュボードはまだありません",
          hint: "ウィジェットを追加して、プロジェクトの進捗・スプリントのバーンダウン・リスクアラートを追跡します",
          addFirst: "最初のウィジェットを追加",
        },

        lineChart: {
          legendIdeal: "理想線",
          legendActual: "実績線",
          sprintLabel: "スプリント: ",
          remainingDays: "残り日数: ",
        },

        activityTimeline: {
          verb: {
            created: "作成しました",
            updated: "更新しました",
            transitioned: "移行しました",
            commented: "コメントしました",
            assigned: "割り当てました",
            unassigned: "割り当て解除しました",
          },
          empty: "動的はまだありません",
        },

        moduleDistribution: {
          other: "その他 ({count})",
          empty: "モジュールデータはまだありません",
        },

        pieChart: {
          total: "合計",
        },

        projectCompare: {
          empty: "プロジェクトデータはまだありません",
          axisCompletionRate: "完了率",
          axisDefects: "欠陥数",
          seriesCompletionRate: "要件完了率",
          seriesDefects: "欠陥数",
          tooltipColon: "：",
          tooltipIssues: "課題",
          tooltipActiveSprints: "稼働中のスプリント",
        },

        versionBurndown: {
          legendDone: "完了",
          legendRemaining: "残り",
        },
      },
    },

    comment: {
      form: {
        placeholderEdit: "コメントを編集...",
        placeholderReply: "返信を入力...",
        placeholderNew: "コメントを追加... リッチテキスト形式に対応",
        hintEscCancel: "Esc でキャンセル · ",
        hintSubmit: "Ctrl+Enter で送信",
        submitting: "送信中...",
        commentAction: "コメント",
      },
    },

    keyboardHelp: {
      ariaLabel: "キーボードショートカットヘルプ",
      title: "キーボードショートカット",
      groupGeneral: "一般",
      groupNav: "ナビゲーション（G プレフィックス）",
      groupCreate: "作成（N プレフィックス）",
      groupWorkItem: "作業項目の操作",
      tipPrefix: "「",
      tipSuffix: "」を押すといつでもこのパネルを開けます",
    },

    sidebar: {
      userMenu: {
        profile: "個人設定",
        apiTokens: "アクセストークン",
        theme: "外観テーマ",
        logout: "ログアウト",
      },
    },

    presence: {
      connected: "共同編集が接続されました",
      disconnected: "共同編集が未接続です",
      meSuffix: "（自分）",
      unknownUser: "ユーザー #{id}",
      onlyYou: "自分だけ",
    },

    toast: {
      ariaLabel: "通知",
      labelSuccess: "成功",
      labelError: "エラー",
      labelInfo: "情報",
      labelWarning: "警告",
      labelLoading: "処理中",
    },

    issue: {
      socialBar: {
        ariaLabel: "ウォッチ",
        watching: "ウォッチ中",
        watch: "ウォッチ",
        unwatchLoading: "ウォッチ解除中...",
        unwatchSuccess: "ウォッチを解除しました",
        watchLoading: "ウォッチ中...",
        watchSuccess: "ウォッチしました。変更時に通知されます",
        actionFailed: "操作に失敗しました",
      },
    },

    miniGantt: {
      empty: "関連するスプリントの日付データがないため、ガントチャートを表示できません",
      target: "目標 {date}",
    },

    sprint: {
      progressBar: {
        points: "{done}/{total} ストーリーポイント",
        ariaLabel: "スプリント進捗 {percent}%",
      },
    },

    localeSwitcher: {
      labelZh: "中",
      labelEn: "EN",
    },
  },
};
