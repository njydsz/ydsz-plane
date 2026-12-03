/**
 * CommandPalette 组件单元测试。
 *
 * 覆盖：命令模式渲染、输入关键字切换搜索模式并触发防抖搜索、
 *       回车执行选中命令（跳转/关闭）、Esc 关闭、搜索结果键盘导航。
 *
 * 依赖处理：mock 三个 Pinia store 与 vue-router；真实注入 i18n。
 * 组件通过 Teleport 挂到 body，断言基于 document 查询。
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import { nextTick } from "vue";

import { i18n, setLocale } from "@/locales";

const m = vi.hoisted(() => ({
  search: null as Record<string, unknown> | null,
  workspace: { currentId: 7, current: { id: 7 } },
  recent: { getByWorkspace: vi.fn(() => []), add: vi.fn() },
  router: { push: vi.fn(), replace: vi.fn() },
  route: { params: {} as Record<string, string>, path: "/", query: {} },
}));

vi.mock("@/stores/search", async () => {
  // 用 reactive 让 results/open 等变化能驱动组件重渲染
  const { reactive } = await import("vue");
  m.search = reactive({
    open: true,
    loading: false,
    results: null as unknown,
    clear: vi.fn(),
    toggle: vi.fn(),
    search: vi.fn(),
  });
  return { useSearchStore: () => m.search };
});
vi.mock("@/stores/workspace", () => ({ useWorkspaceStore: () => m.workspace }));
vi.mock("@/stores/recent-visited", () => ({ useRecentVisitedStore: () => m.recent }));
vi.mock("vue-router", () => ({ useRouter: () => m.router, useRoute: () => m.route }));

import CommandPalette from "../CommandPalette.vue";

const searchMock = () => m.search!;

async function mountPalette() {
  const wrapper = mount(CommandPalette, {
    attachTo: document.body,
    global: {
      plugins: [i18n],
      stubs: { DynamicIcon: true },
    },
  });
  await nextTick();
  const dialog = document.querySelector(".cp-dialog");
  const input = document.querySelector<HTMLInputElement>(".cp-input");
  return { wrapper, dialog: dialog!, input: input! };
}

function typeQuery(input: HTMLInputElement, q: string) {
  input.value = q;
  input.dispatchEvent(new Event("input"));
}

function keydown(input: HTMLInputElement, key: string) {
  input.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
}

beforeEach(() => {
  setLocale("zh-CN");
  localStorage.clear();
  document.body.innerHTML = "";
  m.router.push.mockClear();
  m.recent.add.mockClear();
  m.workspace.currentId = 7;
  m.workspace.current = { id: 7 };
  m.route.params = {};
});

afterEach(() => {
  vi.useRealTimers();
  document.body.innerHTML = "";
});

describe("CommandPalette 渲染", () => {
  it("打开时渲染命令分组与命令项（文案来自 i18n）", async () => {
    const t = i18n.global.t;
    const { dialog } = await mountPalette();

    expect(dialog.textContent).toContain(t("commandPalette.group.jump"));
    expect(dialog.textContent).toContain(t("commandPalette.cmd.home"));
    expect(dialog.textContent).toContain(t("commandPalette.cmd.projects"));
    expect(dialog.textContent).toContain(t("commandPalette.group.create"));
    expect(dialog.textContent).toContain(t("commandPalette.cmd.createIssue"));
    // 页脚快捷键提示
    expect(dialog.textContent).toContain(t("commandPalette.footerClose"));
  });

  it("命令项渲染默认选中态从第一项开始（初始未选中）", async () => {
    const { dialog } = await mountPalette();
    expect(dialog.querySelectorAll(".cp-item--selected")).toHaveLength(0);
  });
});

describe("输入与模式切换", () => {
  it("输入关键字切换到搜索模式：placeholder 变化、显示搜索提示并防抖调用搜索", async () => {
    vi.useFakeTimers();
    const t = i18n.global.t;
    const { input, dialog } = await mountPalette();

    expect(input.placeholder).toBe(t("commandPalette.placeholderCommand"));

    typeQuery(input, "登录");
    await nextTick();

    expect(input.placeholder).toBe(t("commandPalette.placeholderSearch"));
    expect(dialog.textContent).toContain(t("commandPalette.searchHint"));

    // 200ms 防抖后调用 store.search(wsId, query)
    vi.advanceTimersByTime(200);
    expect(searchMock()!.search).toHaveBeenCalledWith(7, "登录");
  });

  it("清空输入回到命令模式并调用 clear", async () => {
    const t = i18n.global.t;
    const { input, dialog } = await mountPalette();

    typeQuery(input, "abc");
    await nextTick();
    typeQuery(input, "");
    await nextTick();

    expect(input.placeholder).toBe(t("commandPalette.placeholderCommand"));
    expect(dialog.textContent).toContain(t("commandPalette.cmd.home"));
    expect(searchMock()!.clear).toHaveBeenCalled();
  });
});

describe("键盘交互", () => {
  it("ArrowDown 选中后按 Enter 执行命令（跳转 + 关闭）", async () => {
    const { input } = await mountPalette();

    keydown(input, "ArrowDown");
    await nextTick();
    keydown(input, "Enter");
    await nextTick();

    // 默认第一组第一项是「首页」-> /{wsId}
    expect(m.router.push).toHaveBeenCalledWith("/7");
    expect(searchMock()!.clear).toHaveBeenCalled();
    expect(input.value).toBe("");
  });

  it("Esc 关闭面板：清空查询并重置为命令模式", async () => {
    const t = i18n.global.t;
    const { input, dialog } = await mountPalette();

    typeQuery(input, "test");
    await nextTick();
    keydown(input, "Escape");
    await nextTick();

    expect(searchMock()!.clear).toHaveBeenCalled();
    expect(input.value).toBe("");
    expect(input.placeholder).toBe(t("commandPalette.placeholderCommand"));
    expect(dialog.textContent).toContain(t("commandPalette.cmd.home"));
  });

  it("搜索模式下渲染结果并可用键盘导航跳转 issue", async () => {
    vi.useFakeTimers();
    searchMock()!.results = {
      query: "bug",
      total: 1,
      time_ms: 1,
      suggestions: [],
      results: {
        issues: [{ id: 5, name: "登录 bug", project_id: 3, project_name: "官网项目", highlight: null }],
        sprints: [],
        versions: [],
        projects: [],
      },
    };

    const { input, dialog } = await mountPalette();
    typeQuery(input, "bug");
    await nextTick();
    vi.advanceTimersByTime(200);

    expect(dialog.textContent).toContain("登录 bug");

    keydown(input, "ArrowDown");
    await nextTick();
    keydown(input, "Enter");
    await nextTick();

    expect(m.router.push).toHaveBeenCalledWith("/7/projects/3/issues/5");
    expect(m.recent.add).toHaveBeenCalledWith(
      expect.objectContaining({ id: 5, type: "issue", name: "登录 bug", workspaceId: 7 }),
    );
  });
});

describe("最近使用命令", () => {
  it("无最近记录时不渲染最近分组", async () => {
    const t = i18n.global.t;
    const { dialog } = await mountPalette();
    expect(dialog.textContent).not.toContain(t("commandPalette.recentCommandsGroup"));
  });

  it("执行命令后写入 localStorage 最近使用（去重、FIFO）", async () => {
    const { input } = await mountPalette();

    keydown(input, "ArrowDown");
    await nextTick();
    keydown(input, "Enter");
    await nextTick();

    const stored = JSON.parse(localStorage.getItem("command-palette-recent") ?? "[]");
    expect(stored).toHaveLength(1);
    expect(stored[0].id).toBe("go-home");
    // action 为函数，JSON 序列化时被丢弃
    expect(stored[0].action).toBeUndefined();
  });
});
