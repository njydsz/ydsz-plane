/**
 * ws-client 单元测试（fake timers + WebSocket stub）。
 *
 * 覆盖：连接 URL、心跳 ping 调度、pong 忽略与事件分发、
 *       非主动断开的指数退避重连、最大重连次数上限、主动 disconnect 清理。
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

/** 最小 WebSocket stub，记录实例供测试驱动 open/close/message */
class FakeWebSocket {
  static CONNECTING = 0;
  static OPEN = 1;
  static CLOSING = 2;
  static CLOSED = 3;
  static instances: FakeWebSocket[] = [];

  url: string;
  readyState = FakeWebSocket.CONNECTING;
  sent: string[] = [];
  onopen: (() => void) | null = null;
  onclose: (() => void) | null = null;
  onmessage: ((ev: { data: string }) => void) | null = null;
  onerror: (() => void) | null = null;

  constructor(url: string) {
    this.url = url;
    FakeWebSocket.instances.push(this);
  }

  send(data: string) {
    this.sent.push(data);
  }

  close() {
    this.readyState = FakeWebSocket.CLOSED;
    this.onclose?.();
  }

  /** 模拟连接建立完成：readyState=OPEN 后触发 onopen */
  open() {
    this.readyState = FakeWebSocket.OPEN;
    this.onopen?.();
  }

  /** 模拟服务端/网络断开（非客户端主动关闭） */
  drop() {
    this.readyState = FakeWebSocket.CLOSED;
    this.onclose?.();
  }

  /** 模拟服务端推来一条消息 */
  receive(raw: string) {
    this.onmessage?.({ data: raw });
  }

  static last(): FakeWebSocket {
    return FakeWebSocket.instances[FakeWebSocket.instances.length - 1];
  }
}

let wsClient: typeof import("../ws-client")["wsClient"];

beforeEach(async () => {
  vi.useFakeTimers();
  FakeWebSocket.instances = [];
  vi.stubGlobal("WebSocket", FakeWebSocket);
  // 每个用例重置模块，拿到全新的单例
  vi.resetModules();
  ({ wsClient } = await import("../ws-client"));
});

afterEach(() => {
  wsClient?.disconnect();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("connect", () => {
  it("按 location 协议/host 生成 ws URL，并记录 workspace/user", () => {
    wsClient.connect(7, 42);

    const sock = FakeWebSocket.last();
    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    expect(sock.url).toBe(`${proto}//${location.host}/ws/7`);
    expect(wsClient.currentWorkspaceId).toBe(7);
    expect(wsClient.currentUserId).toBe(42);
  });

  it("onopen 后启动 25s 心跳并发送 ping", () => {
    wsClient.connect(1);
    const sock = FakeWebSocket.last();

    sock.open();
    expect(sock.sent).toEqual([]);

    vi.advanceTimersByTime(25_000);
    expect(sock.sent).toEqual([JSON.stringify({ type: "ping" })]);

    vi.advanceTimersByTime(25_000);
    expect(sock.sent.filter((s) => s.includes("ping"))).toHaveLength(2);
  });
});

describe("消息处理", () => {
  it("pong 被忽略，其它 type 分发给订阅者", () => {
    wsClient.connect(1);
    const sock = FakeWebSocket.last();
    sock.open();

    const pongListener = vi.fn();
    const issueListener = vi.fn();
    wsClient.on("pong", pongListener);
    wsClient.on("issue.updated", issueListener);

    sock.receive(JSON.stringify({ type: "pong" }));
    sock.receive(JSON.stringify({ type: "issue.updated", data: { id: 1 } }));

    expect(pongListener).not.toHaveBeenCalled();
    expect(issueListener).toHaveBeenCalledWith({ id: 1 });
  });

  it("非法 JSON 消息被静默忽略，不影响后续消息", () => {
    wsClient.connect(1);
    const sock = FakeWebSocket.last();
    sock.open();
    const listener = vi.fn();
    wsClient.on("x", listener);

    expect(() => sock.receive("{bad json")).not.toThrow();
    sock.receive(JSON.stringify({ type: "x", data: 1 }));
    expect(listener).toHaveBeenCalledWith(1);
  });

  it("off 后不再收到事件", () => {
    wsClient.connect(1);
    const sock = FakeWebSocket.last();
    sock.open();
    const listener = vi.fn();
    wsClient.on("x", listener);
    wsClient.off("x", listener);

    sock.receive(JSON.stringify({ type: "x", data: 1 }));
    expect(listener).not.toHaveBeenCalled();
  });
});

describe("重连", () => {
  it("连续断开未成功：首次 1s、第二次 2s、第三次 4s 指数退避", () => {
    wsClient.connect(1);
    const first = FakeWebSocket.last();
    first.open();

    first.drop();
    expect(wsClient.lastDisconnectTimestamp).toBeGreaterThan(0);

    expect(FakeWebSocket.instances).toHaveLength(1);
    vi.advanceTimersByTime(999);
    expect(FakeWebSocket.instances).toHaveLength(1);
    vi.advanceTimersByTime(1);
    expect(FakeWebSocket.instances).toHaveLength(2);

    // 不触发 onopen（连接再次失败），退避继续按 2s → 4s 增长
    FakeWebSocket.last().drop();
    vi.advanceTimersByTime(1999);
    expect(FakeWebSocket.instances).toHaveLength(2);
    vi.advanceTimersByTime(1);
    expect(FakeWebSocket.instances).toHaveLength(3);

    FakeWebSocket.last().drop();
    vi.advanceTimersByTime(3999);
    expect(FakeWebSocket.instances).toHaveLength(3);
    vi.advanceTimersByTime(1);
    expect(FakeWebSocket.instances).toHaveLength(4);
  });

  it("重连成功后再次断开，退避重置回 1s", () => {
    wsClient.connect(1);
    const first = FakeWebSocket.last();
    first.open();

    first.drop();
    vi.advanceTimersByTime(1000);
    const second = FakeWebSocket.last();
    second.open(); // onopen 将 reconnectAttempts 归零

    second.drop();
    vi.advanceTimersByTime(999);
    expect(FakeWebSocket.instances).toHaveLength(2);
    vi.advanceTimersByTime(1);
    expect(FakeWebSocket.instances).toHaveLength(3);
  });

  it("重连成功后触发 onReconnect 补偿回调；首次连接不触发", () => {
    const cb = vi.fn();
    wsClient.onReconnect(cb);

    wsClient.connect(1);
    const first = FakeWebSocket.last();
    first.open();
    expect(cb).not.toHaveBeenCalled();

    first.drop();
    vi.advanceTimersByTime(1000);
    const second = FakeWebSocket.last();
    second.open();
    expect(cb).toHaveBeenCalledTimes(1);

    // 第二次断开的退避同样从 1s 起算
    second.drop();
    vi.advanceTimersByTime(1000);
    FakeWebSocket.last().open();
    expect(cb).toHaveBeenCalledTimes(2);
  });

  it("达到最大重连次数（10）后停止调度", () => {
    wsClient.connect(1);
    FakeWebSocket.last().open();

    // 每次断开 → 退避 1s,2s,4s,...,第 10 次；之后不再创建新 socket
    let delay = 1000;
    for (let i = 0; i < 10; i++) {
      FakeWebSocket.last().drop();
      vi.advanceTimersByTime(delay);
      delay = Math.min(delay * 2, 30_000);
    }
    expect(FakeWebSocket.instances).toHaveLength(11);

    // 第 11 次断开：已达上限，不再排程
    FakeWebSocket.last().drop();
    vi.advanceTimersByTime(60_000);
    expect(FakeWebSocket.instances).toHaveLength(11);
  });
});

describe("disconnect", () => {
  it("主动断开不再重连，并清空监听/补偿回调/断线时间戳", () => {
    const cb = vi.fn();
    wsClient.onReconnect(cb);
    wsClient.connect(1);
    const sock = FakeWebSocket.last();
    sock.open();
    sock.drop();
    expect(wsClient.lastDisconnectTimestamp).toBeGreaterThan(0);

    wsClient.disconnect();
    expect(wsClient.currentWorkspaceId).toBe(1);
    expect(wsClient.lastDisconnectTimestamp).toBe(0);

    vi.advanceTimersByTime(60_000);
    expect(FakeWebSocket.instances).toHaveLength(1);
  });

  it("主动断开时进行中的心跳定时器被清除", () => {
    wsClient.connect(1);
    const sock = FakeWebSocket.last();
    sock.open();

    wsClient.disconnect();
    vi.advanceTimersByTime(120_000);
    expect(sock.sent).toEqual([]);
  });
});
