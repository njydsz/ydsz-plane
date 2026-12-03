/**
 * locales/partials 三语一致性校验。
 *
 * 覆盖：
 *   1. import.meta.glob 能收集全部 partial，且每个文件都包含 zh/en/ja 三个语种块；
 *   2. 基于真实合并结果（基础包 + partials，即 index.ts buildMessages 的产物），
 *      三语叶子键集合一致；
 *   3. 每个 partial 引入的 key 在最终合并结果中三语均可解析
 *      （允许「某语言在 partial 补一个基础包里已有的 key」这类定向补偿）；
 *   4. 抽样若干视图实际引用的 key，经 i18n 在三语均命中且非空。
 */
import { describe, expect, it } from "vitest";

import { i18n, SUPPORTED_LOCALES } from "../index";
import type { SupportedLocale } from "../index";

const partials = import.meta.glob("../partials/*.ts", {
  eager: true,
  import: "default",
}) as Record<string, Partial<Record<SupportedLocale, Record<string, unknown>>>>;

/** 收集对象的全部叶子键路径（数组视为叶子值，不展开） */
function leafKeys(node: unknown, prefix = ""): Set<string> {
  const out = new Set<string>();
  if (typeof node !== "object" || node === null || Array.isArray(node)) {
    if (prefix) out.add(prefix);
    return out;
  }
  for (const [k, v] of Object.entries(node as Record<string, unknown>)) {
    const path = prefix ? `${prefix}.${k}` : k;
    if (typeof v === "object" && v !== null && !Array.isArray(v)) {
      for (const p of leafKeys(v, path)) out.add(p);
    } else {
      out.add(path);
    }
  }
  return out;
}

function diff(a: Set<string>, b: Set<string>): string[] {
  const onlyA = [...a].filter((k) => !b.has(k));
  const onlyB = [...b].filter((k) => !a.has(k));
  return [...onlyA.map((k) => `仅 A 有: ${k}`), ...onlyB.map((k) => `仅 B 有: ${k}`)];
}

/** i18n 实例中某语种的最终合并消息（buildMessages 的真实产物） */
function mergedMessages(loc: SupportedLocale): Record<string, unknown> {
  return i18n.global.getLocaleMessage(loc) as Record<string, unknown>;
}

const files = Object.entries(partials);

describe("partials 加载", () => {
  it("glob 收集到 partial 文件", () => {
    expect(files.length).toBeGreaterThan(0);
  });

  it.each(files.map(([path, mod]) => [path.split("/").pop()!, mod] as const))(
    "%s：包含 zh-CN / en-US / ja-JP 三个语种块",
    (_name, mod) => {
      for (const loc of SUPPORTED_LOCALES) {
        expect(typeof mod[loc.code], `${loc.code} 缺块`).toBe("object");
        expect(mod[loc.code]).not.toBeNull();
        expect(Object.keys(mod[loc.code]!).length).toBeGreaterThan(0);
      }
    },
  );
});

describe("合并后三语一致性（base + partials 真实产物）", () => {
  it("三语叶子键集合一致", () => {
    const [zh, en, ja] = SUPPORTED_LOCALES.map((l) => leafKeys(mergedMessages(l.code)));
    expect(diff(zh, en), "zh vs en").toEqual([]);
    expect(diff(zh, ja), "zh vs ja").toEqual([]);
    // 下限，避免空实现恒真
    expect(zh.size).toBeGreaterThan(500);
  });

  it.each(files.map(([path, mod]) => [path.split("/").pop()!, mod] as const))(
    "%s 引入的 key 在合并结果中三语均可解析",
    (_name, mod) => {
      const introduced = leafKeys(mod["zh-CN"]);
      for (const loc of SUPPORTED_LOCALES) {
        const merged = leafKeys(mergedMessages(loc.code));
        const missing = [...introduced].filter((k) => !merged.has(k));
        expect(missing, `${loc.code} 缺失: ${missing.join(", ")}`).toEqual([]);
      }
    },
  );
});

describe("视图引用 key 抽样命中", () => {
  // 抽自 src/views 中实际的 t('customField.*') 引用（IssueDetailView / 列表视图等）
  const sampleKeys = [
    "customField.sectionTitle",
    "customField.required",
    "customField.yes",
    "customField.no",
    "customField.saveSuccess",
    "customField.saveFailed",
    "customField.loadFailed",
    "customField.requiredMissing",
    "customField.groupTitle",
    "customField.readonlyHint",
  ];

  it.each(sampleKeys)("%s 三语可解析且非空", (key) => {
    for (const loc of SUPPORTED_LOCALES) {
      i18n.global.locale.value = loc.code;
      const text = i18n.global.t(key);
      expect(text, `${loc.code}:${key} 未命中`).not.toBe(key);
      expect(text.trim().length, `${loc.code}:${key} 为空`).toBeGreaterThan(0);
    }
  });
});
