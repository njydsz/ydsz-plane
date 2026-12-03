/**
 * i18n 国际化配置
 *
 * 设计参考:
 *   - vue-i18n v10 组合式 API
 *   - 字节跳动国际化最佳实践（语言包按模块拆分、懒加载）
 *   - 语言检测: localStorage > navigator.language > 默认 zh-CN
 *
 * 使用方式:
 *   - 模板: {{ $t('common.save') }}
 *   - 脚本: const { t } = useI18n(); t('auth.login.title')
 *   - 参数化: t('workspace.list.members', { count: 5 })
 *
 * S13-P2: 新增 ja-JP 日文支持
 */
import { createI18n } from "vue-i18n";
import zhCN from "./zh-CN";
import enUS from "./en-US";
import jaJP from "./ja-JP";

/** 支持的语言列表 */
export const SUPPORTED_LOCALES = [
  { code: "zh-CN", name: "简体中文", flag: "🇨🇳" },
  { code: "en-US", name: "English", flag: "🇺🇸" },
  { code: "ja-JP", name: "日本語", flag: "🇯🇵" },
] as const;

/** 支持的语言代码类型（与 SUPPORTED_LOCALES 的 code 字段对齐）。 */
export type SupportedLocale = (typeof SUPPORTED_LOCALES)[number]["code"];

/** 从 localStorage 或浏览器检测用户语言 */
function detectLocale(): SupportedLocale {
  // 1. 用户手动选择的语言
  const stored = localStorage.getItem("ydsz-locale");
  if (stored === "zh-CN" || stored === "en-US" || stored === "ja-JP") {
    return stored;
  }

  // 2. 浏览器首选语言
  const navLang = navigator.language;
  if (navLang.startsWith("zh")) return "zh-CN";
  if (navLang.startsWith("ja")) return "ja-JP";
  if (navLang.startsWith("en")) return "en-US";

  // 3. 默认中文
  return "zh-CN";
}

/** 可用语言列表（LocaleSwitcher 等组件用）— 含友好显示名，不含 flag */
export const availableLocales: { code: SupportedLocale; name: string }[] = [
  { code: "zh-CN", name: "简体中文" },
  { code: "en-US", name: "English" },
  { code: "ja-JP", name: "日本語" },
];

/**
 * 深度合并翻译对象（partials 机制）。
 *
 * 约定：新增文案统一写入 `locales/partials/*.ts`（默认导出 { "zh-CN": {...}, "en-US": {...}, "ja-JP": {...} }），
 * 由 Vite import.meta.glob 自动收集并深度合并进基础语言包——支持多人/多批次并行补充文案而不冲突。
 * - 数组视为整体替换；
 * - 对象递归合并；
 * - 其余类型直接覆盖。
 */
function deepMerge<T>(base: T, patch: unknown): T {
  if (typeof patch !== "object" || patch === null || Array.isArray(patch)) return patch as T;
  if (typeof base !== "object" || base === null || Array.isArray(base)) return patch as T;
  const out: Record<string, unknown> = { ...(base as Record<string, unknown>) };
  for (const [k, v] of Object.entries(patch as Record<string, unknown>)) {
    out[k] = k in out ? deepMerge(out[k], v) : v;
  }
  return out as T;
}

/**
 * 自动收集所有 partials（每个文件默认导出一种或多种语言的增量文案）。
 * 注意：必须用 `import: "default"` 取出默认导出，否则拿到的是模块命名空间 `{ default: {...} }`，
 * 合并会静默失效。
 */
const partials = import.meta.glob("./partials/*.ts", {
  eager: true,
  import: "default",
}) as Record<string, Partial<Record<SupportedLocale, Record<string, unknown>>>>;

/** 合并基础语言包 + partials，得到最终 messages */
function buildMessages(): Record<SupportedLocale, Record<string, unknown>> {
  const base: Record<SupportedLocale, Record<string, unknown>> = {
    "zh-CN": zhCN as Record<string, unknown>,
    "en-US": enUS as Record<string, unknown>,
    "ja-JP": jaJP as Record<string, unknown>,
  };
  for (const mod of Object.values(partials)) {
    for (const loc of Object.keys(base) as SupportedLocale[]) {
      const patch = mod[loc];
      if (patch && typeof patch === "object") base[loc] = deepMerge(base[loc], patch);
    }
  }
  return base;
}

/** 创建 i18n 实例 */
export const i18n = createI18n({
  legacy: false, // 使用 Composition API 模式
  locale: detectLocale(),
  fallbackLocale: "zh-CN",
  // partials 动态合并后类型宽松，显式断言以匹配 vue-i18n 的 LocaleMessage 重载
  messages: buildMessages() as any,
  // 全球配置
  silentTranslationWarn: import.meta.env.PROD, // 生产环境静默缺失翻译警告
  missingWarn: import.meta.env.DEV, // 开发环境显示缺失翻译警告
  fallbackWarn: import.meta.env.DEV,
});

/**
 * 切换语言
 * 同时持久化到 localStorage 和设置 html[lang] 属性
 */
export function setLocale(locale: SupportedLocale): void {
  i18n.global.locale.value = locale;
  localStorage.setItem("ydsz-locale", locale);
  document.documentElement.setAttribute("lang", locale);
}

/** 获取当前语言 */
export function getLocale(): SupportedLocale {
  return i18n.global.locale.value as SupportedLocale;
}
