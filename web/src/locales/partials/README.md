# locales/partials — 增量文案区

并行补充文案时，**不要修改** `../zh-CN.ts` / `../en-US.ts` / `../ja-JP.ts` 基础语言包，
改为在本目录新建 `<批次名>.ts`，由 `../index.ts` 的 `import.meta.glob` 自动收集并深度合并。

## 文件约定

```ts
export default {
  "zh-CN": { view: { xxx: { title: "标题" } } },
  "en-US": { view: { xxx: { title: "Title" } } },
  "ja-JP": { view: { xxx: { title: "タイトル" } } },
};
```

- 每个 key 必须在三种语言中同时给出（不允许缺项，避免"虚假多语"）；
- 命名空间沿用基础包既有前缀（`common.` / `issue.` / `view.` / `workspace.` …），新页面建议 `view.<page>.*`；
- 参数用 `{name}` 占位符，三种语言保持参数一致；
- 深度合并：对象递归合并、数组整体替换、其余覆盖——因此 partial 只需写增量路径。
