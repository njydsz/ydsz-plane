/**
 * shortcut 全局快捷键管理器单元测试。
 *
 * 覆盖：单键/修饰键匹配、input-excluded vs global 作用域、
 *       序列键（chord）的 pending/触发/超时清空、ESC 广播。
 *
 * 说明：组件内通过 document 委托监听，测试直接调用 shortcuts.handle(event)，
 *       事件派发在游离 DOM 上以保证 e.target 正确且不触发 document 级监听。
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { shortcuts } from "../shortcut";

function press(el: HTMLElement, init: KeyboardEventInit): KeyboardEvent {
  const e = new KeyboardEvent("keydown", { bubbles: false, cancelable: true, ...init });
  // 派发期间 e.target 才是该元素（dispatch 结束后会被重置为 null），
  // 因此用一次性监听器在派发过程中调用 shortcuts.handle（等价于真实 document 委托路径）
  el.addEventListener(
    "keydown",
    (ev) => shortcuts.handle(ev as KeyboardEvent),
    { once: true },
  );
  el.dispatchEvent(e);
  return e;
}

/** 游离容器：dispatch 后 e.target 为该元素，且不会冒泡到 document */
let host: HTMLElement;

beforeEach(() => {
  shortcuts.reset();
  host = document.createElement("div");
});

afterEach(() => {
  vi.useRealTimers();
  shortcuts.reset();
});

describe("单键 / 修饰键", () => {
  it("命中注册的单键并 preventDefault", () => {
    const handler = vi.fn();
    shortcuts.register({ key: "s", scope: "global", handler });

    const e = press(host, { key: "s" });
    expect(handler).toHaveBeenCalledTimes(1);
    expect(e.defaultPrevented).toBe(true);
  });

  it("普通单键在按住 Ctrl/Meta 时不触发", () => {
    const handler = vi.fn();
    shortcuts.register({ key: "s", scope: "global", handler });

    press(host, { key: "s", ctrlKey: true });
    expect(handler).not.toHaveBeenCalled();
  });

  it("ctrlKey 注册项在 Ctrl 或 Meta 按下时均触发（ctrlMatch 合并判定）", () => {
    const handler = vi.fn();
    shortcuts.register({ key: "k", ctrlKey: true, scope: "global", handler });

    press(host, { key: "k", ctrlKey: true });
    press(host, { key: "k", metaKey: true });
    expect(handler).toHaveBeenCalledTimes(2);
  });

  it("仅注册 metaKey 的项当前不会匹配（已知实现缺陷，见测试报告）", () => {
    // shortcut.ts 中 ctrlMatch = !!def.ctrlKey === (e.ctrlKey || e.metaKey)，
    // 从未读取 def.metaKey：单独注册 metaKey 时恒不命中。此处记录现状，勿改生产代码。
    const handler = vi.fn();
    shortcuts.register({ key: "k", metaKey: true, scope: "global", handler });

    press(host, { key: "k", metaKey: true });
    expect(handler).not.toHaveBeenCalled();
  });

  it("shiftKey 必须精确匹配", () => {
    const handler = vi.fn();
    shortcuts.register({ key: "s", shiftKey: true, scope: "global", handler });

    press(host, { key: "s" });
    expect(handler).not.toHaveBeenCalled();

    press(host, { key: "S", shiftKey: true });
    expect(handler).toHaveBeenCalledTimes(1);
  });

  it("大小写不敏感", () => {
    const handler = vi.fn();
    shortcuts.register({ key: "s", scope: "global", handler });

    press(host, { key: "S" });
    expect(handler).toHaveBeenCalledTimes(1);
  });
});

describe("scope 作用域", () => {
  it("input-excluded 在 INPUT / TEXTAREA 中不触发", () => {
    const handler = vi.fn();
    shortcuts.register({ key: "s", scope: "input-excluded", handler });

    press(document.createElement("input"), { key: "s" });
    press(document.createElement("textarea"), { key: "s" });
    expect(handler).not.toHaveBeenCalled();
    // 注：contenteditable 分支无法覆盖——happy-dom 未实现 isContentEditable（恒为 false）
  });

  it("global 在输入框中仍触发", () => {
    const handler = vi.fn();
    shortcuts.register({ key: "s", scope: "global", handler });

    press(document.createElement("input"), { key: "s" });
    expect(handler).toHaveBeenCalledTimes(1);
  });

  it("未注册任何处理函数时按键不影响其它逻辑（无异常）", () => {
    expect(() => press(host, { key: "z" })).not.toThrow();
  });
});

describe("序列键 chord", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  it("前缀键进入 pending，随后命中第二段触发一次", () => {
    const prefixHandler = vi.fn();
    const chordHandler = vi.fn();
    // 前缀需作为普通键注册才会进入 pending（与 useKeyboardShortcuts 的用法一致）
    shortcuts.register({ key: "g", scope: "global", handler: prefixHandler });
    shortcuts.registerChord({ prefix: "g", key: "h", handler: chordHandler, scope: "global" });

    press(host, { key: "g" });
    expect(prefixHandler).not.toHaveBeenCalled();

    press(host, { key: "h" });
    expect(chordHandler).toHaveBeenCalledTimes(1);

    // 已清空 pending，再次按 h 不再触发
    press(host, { key: "h" });
    expect(chordHandler).toHaveBeenCalledTimes(1);
  });

  it("超时（800ms）未按第二段则清空 pending，之后按第二段不触发", () => {
    const chordHandler = vi.fn();
    shortcuts.register({ key: "g", scope: "global", handler: () => {} });
    shortcuts.registerChord({ prefix: "g", key: "x", handler: chordHandler, scope: "global" });

    press(host, { key: "g" });
    vi.advanceTimersByTime(801);

    press(host, { key: "x" });
    expect(chordHandler).not.toHaveBeenCalled();
  });

  it("超时前命中第二段时清空定时器（不产生额外副作用）", () => {
    const chordHandler = vi.fn();
    shortcuts.register({ key: "g", scope: "global", handler: () => {} });
    shortcuts.registerChord({ prefix: "g", key: "y", handler: chordHandler, scope: "global" });

    press(host, { key: "g" });
    vi.advanceTimersByTime(500);
    press(host, { key: "y" });
    expect(chordHandler).toHaveBeenCalledTimes(1);

    vi.advanceTimersByTime(5000);
    expect(chordHandler).toHaveBeenCalledTimes(1);
  });

  it("pending 期间按 Esc 清空 pending", () => {
    const escapeEvents: string[] = [];
    const onEscape = () => escapeEvents.push("esc");
    window.addEventListener("shortcut:escape", onEscape);

    const chordHandler = vi.fn();
    shortcuts.register({ key: "g", scope: "global", handler: () => {} });
    shortcuts.registerChord({ prefix: "g", key: "v", handler: chordHandler, scope: "global" });

    press(host, { key: "g" });
    press(host, { key: "Escape" });
    expect(escapeEvents).toEqual(["esc"]);

    press(host, { key: "v" });
    expect(chordHandler).not.toHaveBeenCalled();

    window.removeEventListener("shortcut:escape", onEscape);
  });

  it("input-excluded 的前缀在输入框中不进入 pending", () => {
    const chordHandler = vi.fn();
    shortcuts.register({ key: "g", scope: "input-excluded", handler: () => {} });
    shortcuts.registerChord({ prefix: "g", key: "i", handler: chordHandler, scope: "input-excluded" });

    const input = document.createElement("input");
    press(input, { key: "g" });
    press(input, { key: "i" });
    expect(chordHandler).not.toHaveBeenCalled();
  });
});

describe("unregister", () => {
  it("注销后不再触发", () => {
    const handler = vi.fn();
    shortcuts.register({ key: "d", scope: "global", handler });
    shortcuts.unregister("d");

    press(host, { key: "d" });
    expect(handler).not.toHaveBeenCalled();
  });

  it("unregisterChord 注销序列键", () => {
    const chordHandler = vi.fn();
    shortcuts.register({ key: "g", scope: "global", handler: () => {} });
    shortcuts.registerChord({ prefix: "g", key: "b", handler: chordHandler, scope: "global" });
    shortcuts.unregisterChord("g", "b");

    press(host, { key: "g" });
    press(host, { key: "b" });
    expect(chordHandler).not.toHaveBeenCalled();
  });
});
