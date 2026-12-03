/**
 * i18n partial — k2 批次：组件与项目视图补漏。
 *
 * 覆盖范围：
 *   - components/PwaPrompts.vue          PWA 安装 / 离线 / 更新提示
 *   - components/AttachmentUploader.vue  附件上传组件
 *   - components/OnboardingTour.vue     新用户引导
 *   - components/AppSkeleton.vue        骨架屏 aria-label
 *   - views/project/ImporterView.vue     Linear/Asana 团队 ID 输入占位
 *   - views/project/WorkItemTypesView.vue 归档确认标题
 *
 * key 沿用既有前缀（pwa.* / attachmentUploader.* / onboardingTour.* /
 * appSkeleton.* / importer.* / workItemType.*），由 ../index.ts 的
 * import.meta.glob 自动收集并深度合并进基础语言包。三语齐全。
 */
export default {
  "zh-CN": {
    pwa: {
      installBanner: "安装应用到桌面，获得更接近原生的体验",
      installAction: "安装",
      dismissAction: "暂不",
      offlineBanner: "当前处于离线状态，部分功能可能不可用",
      updateBanner: "新版本已就绪，刷新即可升级",
      refreshAction: "刷新",
    },

    attachmentUploader: {
      loadFailed: "加载附件失败",
      sizeExceeded: "文件超过 {size} 限制：{name}",
      uploadFailed: "上传失败",
      uploadFailedStatus: "上传失败 ({status})",
      networkError: "网络错误，上传中断",
      uploaded: "已上传 {name}",
      deleteTitle: "删除附件",
      deleteConfirm: "确定删除附件「{name}」？",
      deleted: "已删除 {name}",
      deleteFailed: "删除失败",
      uploading: "上传中 {percent}%",
      dropHint: "📎 点击或拖拽上传附件（≤20MB）",
      empty: "暂无附件",
    },

    onboardingTour: {
      welcomeTitle: "欢迎来到「{name}」",
      defaultWorkspaceName: "新工作空间",
      welcomeSubtitle: "让我们花一分钟快速了解核心功能，助您高效启动项目管理。",
      startAction: "开始使用",
      step1Title: "第一步：创建您的第一个项目",
      step1Subtitle: "项目是需求/任务/缺陷的容器。建议按产品或团队维度创建，如「移动端 App」「后端服务」。",
      createProjectAction: "创建项目",
      step2Title: "第二步：创建第一个需求/任务/缺陷",
      step2Subtitle: "在看板或列表页点击「+ 创建需求/任务/缺陷」。您可以选择需求、任务或缺陷类型来启动工作流。",
      learnBoardAction: "了解看板",
      step3Title: "第三步：邀请团队成员（可选）",
      step3Subtitle: "通过工作空间设置 → 成员管理邀请团队协作。支持链接邀请和邮件邀请。",
      inviteAction: "前往邀请",
      readyTitle: "准备就绪！",
      readySubtitle: "您已掌握基础操作。如需更深入了解，可查阅帮助文档或随时打开引导再次回顾。",
      finishAction: "完成",
      skipTitle: "跳过引导",
      prevAction: "上一步",
      nextAction: "下一步",
    },

    appSkeleton: {
      loading: "加载中",
    },

    importer: {
      fieldTeamIdOptional: "可选，留空导入全部团队",
      sampleRow1: "EXT-1001,登录页支持手机号验证码登录,用户在登录页输入手机号并获取验证码完成登录,requirement,high,进行中,zhangsan@company.com,lisi@company.com,登录,认证,2025-06-30,,5",
      sampleRow2: "EXT-1002,修复支付回调重复扣款缺陷,支付回调幂等处理缺陷,task,urgent,待处理,wangwu@company.com,zhangsan@company.com,支付,缺陷,,EXT-1001,3",
    },

    workItemType: {
      archiveTypeTitle: "归档类型",
    },
  },

  "en-US": {
    pwa: {
      installBanner: "Install the app to your desktop for a more native experience",
      installAction: "Install",
      dismissAction: "Not now",
      offlineBanner: "You are currently offline. Some features may be unavailable.",
      updateBanner: "A new version is ready. Refresh to upgrade.",
      refreshAction: "Refresh",
    },

    attachmentUploader: {
      loadFailed: "Failed to load attachments",
      sizeExceeded: "File exceeds the {size} limit: {name}",
      uploadFailed: "Upload failed",
      uploadFailedStatus: "Upload failed ({status})",
      networkError: "Network error, upload interrupted",
      uploaded: "Uploaded {name}",
      deleteTitle: "Delete attachment",
      deleteConfirm: 'Delete attachment "{name}"?',
      deleted: "Deleted {name}",
      deleteFailed: "Failed to delete",
      uploading: "Uploading {percent}%",
      dropHint: "📎 Click or drag to upload attachments (≤20MB)",
      empty: "No attachments yet",
    },

    onboardingTour: {
      welcomeTitle: 'Welcome to "{name}"',
      defaultWorkspaceName: "New workspace",
      welcomeSubtitle: "Take a minute to learn the core features and get your project management up and running quickly.",
      startAction: "Get started",
      step1Title: "Step 1: Create your first project",
      step1Subtitle: 'Projects hold requirements, tasks, and defects. We recommend creating them by product or team, e.g. "Mobile App" or "Backend Service".',
      createProjectAction: "Create project",
      step2Title: "Step 2: Create your first requirement, task, or defect",
      step2Subtitle: 'Click "+ Create requirement/task/defect" on the board or list page. You can choose a type to start the workflow.',
      learnBoardAction: "Learn about the board",
      step3Title: "Step 3: Invite team members (optional)",
      step3Subtitle: "Invite collaborators from Workspace settings → Member management. Link and email invitations are supported.",
      inviteAction: "Go to invites",
      readyTitle: "All set!",
      readySubtitle: "You know the basics. For a deeper dive, check the help docs or reopen this tour anytime.",
      finishAction: "Finish",
      skipTitle: "Skip tour",
      prevAction: "Previous",
      nextAction: "Next",
    },

    appSkeleton: {
      loading: "Loading",
    },

    importer: {
      fieldTeamIdOptional: "Optional. Leave blank to import all teams",
      sampleRow1: "EXT-1001,Login page supports phone number verification code login,User enters phone number on the login page and completes login with the verification code,requirement,high,In Progress,zhangsan@company.com,lisi@company.com,Login,Auth,2025-06-30,,5",
      sampleRow2: "EXT-1002,Fix duplicate charge defect in payment callback,Payment callback idempotency handling defect,task,urgent,To Do,wangwu@company.com,zhangsan@company.com,Payment,Defect,,EXT-1001,3",
    },

    workItemType: {
      archiveTypeTitle: "Archive type",
    },
  },

  "ja-JP": {
    pwa: {
      installBanner: "アプリをデスクトップにインストールして、よりネイティブな体験を得ましょう",
      installAction: "インストール",
      dismissAction: "後で",
      offlineBanner: "現在オフラインです。一部の機能が利用できない場合があります。",
      updateBanner: "新しいバージョンが準備できました。リフレッシュしてアップグレードしてください。",
      refreshAction: "リフレッシュ",
    },

    attachmentUploader: {
      loadFailed: "添付ファイルの読み込みに失敗しました",
      sizeExceeded: "ファイルが {size} の制限を超えています：{name}",
      uploadFailed: "アップロードに失敗しました",
      uploadFailedStatus: "アップロードに失敗しました（{status}）",
      networkError: "ネットワークエラーによりアップロードが中断されました",
      uploaded: "{name} をアップロードしました",
      deleteTitle: "添付ファイルを削除",
      deleteConfirm: "添付ファイル「{name}」を削除しますか？",
      deleted: "{name} を削除しました",
      deleteFailed: "削除に失敗しました",
      uploading: "アップロード中 {percent}%",
      dropHint: "📎 クリックまたはドラッグで添付ファイルをアップロード（≤20MB）",
      empty: "添付ファイルはありません",
    },

    onboardingTour: {
      welcomeTitle: "「{name}」へようこそ",
      defaultWorkspaceName: "新しいワークスペース",
      welcomeSubtitle: "少しお時間をいただき、コア機能を簡単にご説明します。",
      startAction: "始める",
      step1Title: "ステップ1：最初のプロジェクトを作成",
      step1Subtitle: "プロジェクトは要件・タスク・不具合をまとめる容器です。製品別やチーム別での作成をおすすめします（例：「モバイルアプリ」「バックエンドサービス」）。",
      createProjectAction: "プロジェクトを作成",
      step2Title: "ステップ2：最初の要件・タスク・不具合を作成",
      step2Subtitle: "ボードまたはリストページで「+ 要件/タスク/不具合を作成」をクリックします。タイプを選択してワークフローを開始できます。",
      learnBoardAction: "ボードについて見る",
      step3Title: "ステップ3：チームメンバーを招待（任意）",
      step3Subtitle: "ワークスペース設定 → メンバー管理からチームを招待できます。リンク招待とメール招待に対応しています。",
      inviteAction: "招待へ移動",
      readyTitle: "準備完了！",
      readySubtitle: "基本操作はおわかりいただけたかと思います。詳しくはヘルプドキュメントをご覧になるか、いつでもガイドを開き直せます。",
      finishAction: "完了",
      skipTitle: "ガイドをスキップ",
      prevAction: "前へ",
      nextAction: "次へ",
    },

    appSkeleton: {
      loading: "読み込み中",
    },

    importer: {
      fieldTeamIdOptional: "任意。空欄の場合、すべてのチームをインポートします",
      sampleRow1: "EXT-1001,ログインページが電話番号認証コードに対応,ユーザーをログインページで電話番号を入力し認証コードでログイン,requirement,high,進行中,zhangsan@company.com,lisi@company.com,ログイン,認証,2025-06-30,,5",
      sampleRow2: "EXT-1002,支払いコールバックの重複課金不具合を修正,支払いコールバックの冪等性処理不具合,task,urgent,未処理,wangwu@company.com,zhangsan@company.com,支払い,不具合,,EXT-1001,3",
    },

    workItemType: {
      archiveTypeTitle: "タイプをアーカイブ",
    },
  },
};
