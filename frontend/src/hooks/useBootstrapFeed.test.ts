import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi, type Mock } from "vitest";

import type { LocalApi } from "../lib/api";
import type { BootstrapSnapshot } from "../lib/types";
import { BOOTSTRAP_TIMEOUT_MS, useBootstrapFeed } from "./useBootstrapFeed";

function createSnapshot(overrides: Partial<BootstrapSnapshot> = {}): BootstrapSnapshot {
  return {
    localDeviceName: "我的电脑",
    health: {
      status: "ok",
      discovery: "broadcast-ok",
      localAPIReady: true,
      agentPort: 19090,
    },
    peers: [],
    pairings: [],
    conversations: [],
    messages: [],
    transfers: [],
    eventSeq: 1,
    ...overrides,
  };
}

type FeedApi = {
  api: LocalApi;
  bootstrap: Mock;
  subscribeEvents: Mock;
  notifyUiReady: Mock;
  closeSubscription: Mock;
  capturedOptions: () => Parameters<LocalApi["subscribeEvents"]>[0] | undefined;
};

function createFeedApi(): FeedApi {
  const closeSubscription = vi.fn();
  const notifyUiReady = vi.fn().mockResolvedValue(undefined);
  let capturedOptions: Parameters<LocalApi["subscribeEvents"]>[0] | undefined;

  const bootstrap = vi.fn();
  const subscribeEvents = vi.fn(
    (options: Parameters<LocalApi["subscribeEvents"]>[0]) => {
      capturedOptions = options;
      return { close: closeSubscription, reconnect: vi.fn() };
    },
  );

  const api = {
    bootstrap,
    subscribeEvents,
    notifyUiReady,
  } as unknown as LocalApi;

  return {
    api,
    bootstrap,
    subscribeEvents,
    notifyUiReady,
    closeSubscription,
    capturedOptions: () => capturedOptions,
  };
}

async function flushAsync() {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
  });
}

describe("useBootstrapFeed", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("首载后订阅事件、轮询刷新快照且 notifyUiReady 仅调用一次", async () => {
    const feed = createFeedApi();
    feed.bootstrap
      .mockResolvedValueOnce(createSnapshot({ localDeviceName: "第一版", eventSeq: 5 }))
      .mockResolvedValueOnce(createSnapshot({ localDeviceName: "第二版", eventSeq: 6 }));

    const { result, rerender } = renderHook(() => useBootstrapFeed(feed.api));

    await flushAsync();
    expect(result.current.snapshot?.localDeviceName).toBe("第一版");
    expect(result.current.errorMessage).toBeUndefined();
    expect(feed.subscribeEvents).toHaveBeenCalledTimes(1);
    expect(feed.notifyUiReady).toHaveBeenCalledTimes(1);

    act(() => {
      feed.capturedOptions()?.onEvent({
        eventSeq: 6,
        kind: "peer.updated",
        payload: {
          deviceId: "peer-1",
          deviceName: "同事电脑",
          trusted: true,
          online: true,
          reachable: true,
        },
      });
    });

    expect(result.current.snapshot?.peers).toHaveLength(1);
    expect(result.current.snapshot?.eventSeq).toBe(6);

    await act(async () => {
      vi.advanceTimersByTime(3000);
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(result.current.snapshot?.localDeviceName).toBe("第二版");
    expect(feed.subscribeEvents).toHaveBeenCalledTimes(1);

    rerender();
    expect(feed.notifyUiReady).toHaveBeenCalledTimes(1);
  });

  it("首次加载失败时上报错误，轮询成功后清除错误", async () => {
    const feed = createFeedApi();
    feed.bootstrap
      .mockRejectedValueOnce(new Error("backend offline"))
      .mockResolvedValueOnce(createSnapshot({ localDeviceName: "恢复版", eventSeq: 2 }));

    const { result } = renderHook(() => useBootstrapFeed(feed.api));

    await flushAsync();
    expect(result.current.snapshot).toBeNull();
    expect(result.current.errorMessage).toBe("backend offline");
    expect(feed.notifyUiReady).not.toHaveBeenCalled();

    await act(async () => {
      vi.advanceTimersByTime(3000);
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(result.current.errorMessage).toBeUndefined();
    expect(result.current.snapshot?.localDeviceName).toBe("恢复版");
    expect(feed.notifyUiReady).toHaveBeenCalledTimes(1);
  });

  it("bootstrap 悬挂时超时降级为错误态并在恢复后轮询治愈", async () => {
    expect(BOOTSTRAP_TIMEOUT_MS).toBe(8000);

    const feed = createFeedApi();
    feed.bootstrap.mockReturnValueOnce(new Promise(() => {}));

    const { result } = renderHook(() => useBootstrapFeed(feed.api));

    await flushAsync();
    expect(feed.bootstrap).toHaveBeenCalledTimes(1);
    expect(result.current.snapshot).toBeNull();
    expect(result.current.errorMessage).toBeUndefined();

    // 悬挂期间轮询不并发发起新请求
    await act(async () => {
      vi.advanceTimersByTime(3000);
      await Promise.resolve();
    });
    expect(feed.bootstrap).toHaveBeenCalledTimes(1);

    // 累计 8000ms 到达超时，首载进入错误态且不误触发订阅
    await act(async () => {
      vi.advanceTimersByTime(5000);
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(result.current.errorMessage).toBe("连接本机 shareme 服务超时");
    expect(feed.subscribeEvents).not.toHaveBeenCalled();
    expect(feed.notifyUiReady).not.toHaveBeenCalled();

    // 超时后的下一轮轮询用新请求恢复快照并清除错误
    feed.bootstrap.mockResolvedValueOnce(createSnapshot({ localDeviceName: "恢复版", eventSeq: 2 }));
    await act(async () => {
      vi.advanceTimersByTime(3000);
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(result.current.errorMessage).toBeUndefined();
    expect(result.current.snapshot?.localDeviceName).toBe("恢复版");
    expect(feed.notifyUiReady).toHaveBeenCalledTimes(1);
  });

  it("轮询返回更旧的事件序号时保留当前快照", async () => {
    const feed = createFeedApi();
    feed.bootstrap
      .mockResolvedValueOnce(createSnapshot({ localDeviceName: "新版本", eventSeq: 10 }))
      .mockResolvedValueOnce(createSnapshot({ localDeviceName: "过期版本", eventSeq: 8 }));

    const { result } = renderHook(() => useBootstrapFeed(feed.api));
    await flushAsync();

    await act(async () => {
      vi.advanceTimersByTime(3000);
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(result.current.snapshot?.localDeviceName).toBe("新版本");
    expect(result.current.snapshot?.eventSeq).toBe(10);
  });

  it("updateSnapshot 供命令结果直接更新本地快照", async () => {
    const feed = createFeedApi();
    feed.bootstrap.mockResolvedValue(createSnapshot({ localDeviceName: "本地版", eventSeq: 1 }));

    const { result } = renderHook(() => useBootstrapFeed(feed.api));
    await flushAsync();
    expect(result.current.snapshot?.localDeviceName).toBe("本地版");

    act(() => {
      result.current.updateSnapshot((current) => ({
        ...current,
        localDeviceName: "命令后",
      }));
    });

    expect(result.current.snapshot?.localDeviceName).toBe("命令后");
  });

  it("卸载时关闭订阅并停止轮询", async () => {
    const feed = createFeedApi();
    feed.bootstrap.mockResolvedValue(createSnapshot());

    const { unmount } = renderHook(() => useBootstrapFeed(feed.api));
    await flushAsync();
    expect(feed.bootstrap).toHaveBeenCalledTimes(1);

    unmount();
    expect(feed.closeSubscription).toHaveBeenCalledTimes(1);

    await act(async () => {
      vi.advanceTimersByTime(9000);
      await Promise.resolve();
    });
    expect(feed.bootstrap).toHaveBeenCalledTimes(1);
  });
});
