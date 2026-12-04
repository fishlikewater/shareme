import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi, type Mock } from "vitest";

import type { LocalApi } from "../lib/api";
import type {
  BootstrapSnapshot,
  ConversationSnapshot,
  MessageHistoryPage,
  MessageSnapshot,
} from "../lib/types";
import { useConversationHistory } from "./useConversationHistory";

function textMessage(
  messageId: string,
  conversationId: string,
  createdAt: string,
): MessageSnapshot {
  return {
    messageId,
    conversationId,
    direction: "incoming",
    kind: "text",
    body: `${messageId} body`,
    status: "sent",
    createdAt,
  };
}

function historyPage(
  conversationId: string,
  messages: MessageSnapshot[],
  hasMore: boolean,
  nextCursor?: string,
): MessageHistoryPage {
  return { conversationId, messages, hasMore, nextCursor };
}

function createConversation(
  overrides: Partial<ConversationSnapshot> = {},
): ConversationSnapshot {
  return {
    conversationId: "conv-peer-1",
    peerDeviceId: "peer-1",
    peerDeviceName: "同事电脑",
    hasMoreHistory: true,
    nextCursor: "cursor-1",
    ...overrides,
  };
}

function createSnapshot(conversation: ConversationSnapshot): BootstrapSnapshot {
  return {
    localDeviceName: "我的电脑",
    health: {
      status: "ok",
      discovery: "broadcast-ok",
      localAPIReady: true,
      agentPort: 19090,
    },
    peers: [
      {
        deviceId: "peer-1",
        deviceName: "同事电脑",
        trusted: true,
        online: true,
        reachable: true,
        agentTcpPort: 19090,
      },
    ],
    pairings: [],
    conversations: [conversation],
    messages: [textMessage("msg-100", "conv-peer-1", "2026-04-10T08:00:10Z")],
    transfers: [],
    eventSeq: 3,
  };
}

type HistoryApi = {
  api: LocalApi;
  listMessageHistory: Mock;
  listMessageHistoryEndingAt: Mock;
};

function createHistoryApi(): HistoryApi {
  const listMessageHistory = vi.fn();
  const listMessageHistoryEndingAt = vi.fn();
  const api = {
    listMessageHistory,
    listMessageHistoryEndingAt,
    searchMessages: vi.fn(),
  } as unknown as LocalApi;
  return { api, listMessageHistory, listMessageHistoryEndingAt };
}

describe("useConversationHistory", () => {
  it("loadOlder 按游标分页合并去重，无更多历史后停止请求", async () => {
    const conversation = createConversation();
    const snapshot = createSnapshot(conversation);
    const historyApi = createHistoryApi();
    historyApi.listMessageHistory
      .mockResolvedValueOnce(
        historyPage(
          "conv-peer-1",
          [
            textMessage("msg-002", "conv-peer-1", "2026-04-10T08:00:02Z"),
            textMessage("msg-003", "conv-peer-1", "2026-04-10T08:00:03Z"),
          ],
          true,
          "cursor-2",
        ),
      )
      .mockResolvedValueOnce(
        historyPage(
          "conv-peer-1",
          [
            textMessage("msg-001", "conv-peer-1", "2026-04-10T08:00:01Z"),
            textMessage("msg-002", "conv-peer-1", "2026-04-10T08:00:02Z"),
          ],
          false,
        ),
      );

    const { result } = renderHook(() =>
      useConversationHistory({ api: historyApi.api, conversation, snapshot }),
    );

    expect(result.current.hasMore).toBe(true);

    await act(async () => {
      await result.current.loadOlder();
    });

    expect(historyApi.listMessageHistory).toHaveBeenCalledWith("conv-peer-1", "cursor-1");
    expect(result.current.olderMessages.map((message) => message.messageId)).toEqual([
      "msg-002",
      "msg-003",
    ]);
    expect(result.current.hasMore).toBe(true);
    expect(result.current.nextCursor).toBe("cursor-2");
    expect(result.current.messages.map((message) => message.messageId)).toEqual([
      "msg-002",
      "msg-003",
      "msg-100",
    ]);

    await act(async () => {
      await result.current.loadOlder();
    });

    expect(historyApi.listMessageHistory).toHaveBeenLastCalledWith("conv-peer-1", "cursor-2");
    expect(result.current.olderMessages.map((message) => message.messageId)).toEqual([
      "msg-001",
      "msg-002",
      "msg-003",
    ]);
    expect(result.current.hasMore).toBe(false);
    expect(result.current.nextCursor).toBe("");

    await act(async () => {
      await result.current.loadOlder();
    });
    expect(historyApi.listMessageHistory).toHaveBeenCalledTimes(2);
  });

  it("jumpToMessage 使用命中游标替换窗口并高亮目标消息", async () => {
    const conversation = createConversation();
    const snapshot = createSnapshot(conversation);
    const historyApi = createHistoryApi();
    const hitMessage = textMessage("msg-006", "conv-peer-1", "2026-04-10T07:59:00Z");
    historyApi.listMessageHistoryEndingAt.mockResolvedValue(
      historyPage(
        "conv-peer-1",
        [
          textMessage("msg-005", "conv-peer-1", "2026-04-10T07:58:00Z"),
          hitMessage,
        ],
        true,
        "cursor-before",
      ),
    );

    const { result } = renderHook(() =>
      useConversationHistory({ api: historyApi.api, conversation, snapshot }),
    );

    await act(async () => {
      await result.current.jumpToMessage({ message: hitMessage, cursor: "cursor-hit" });
    });

    expect(historyApi.listMessageHistoryEndingAt).toHaveBeenCalledWith(
      "conv-peer-1",
      "cursor-hit",
    );
    expect(result.current.anchored).toBe(true);
    expect(result.current.highlightMessageId).toBe("msg-006");
    expect(result.current.olderMessages.map((message) => message.messageId)).toEqual([
      "msg-005",
      "msg-006",
    ]);
    expect(result.current.messages.map((message) => message.messageId)).toEqual([
      "msg-005",
      "msg-006",
    ]);
  });

  it("jumpToLatest 恢复最新页并清空锚定与高亮", async () => {
    const conversation = createConversation();
    const snapshot = createSnapshot(conversation);
    const historyApi = createHistoryApi();
    const hitMessage = textMessage("msg-005", "conv-peer-1", "2026-04-10T07:58:00Z");
    historyApi.listMessageHistoryEndingAt.mockResolvedValue(
      historyPage("conv-peer-1", [hitMessage], false),
    );
    historyApi.listMessageHistory.mockResolvedValue(
      historyPage(
        "conv-peer-1",
        [textMessage("msg-007", "conv-peer-1", "2026-04-10T08:00:07Z")],
        true,
        "cursor-latest",
      ),
    );

    const { result } = renderHook(() =>
      useConversationHistory({ api: historyApi.api, conversation, snapshot }),
    );

    await act(async () => {
      await result.current.jumpToMessage({ message: hitMessage, cursor: "cursor-hit" });
    });
    expect(result.current.anchored).toBe(true);

    await act(async () => {
      await result.current.jumpToLatest();
    });

    expect(historyApi.listMessageHistory).toHaveBeenCalledWith("conv-peer-1");
    expect(result.current.anchored).toBe(false);
    expect(result.current.highlightMessageId).toBeUndefined();
    expect(result.current.olderMessages.map((message) => message.messageId)).toEqual(["msg-007"]);
    expect(result.current.messages.map((message) => message.messageId)).toEqual([
      "msg-007",
      "msg-100",
    ]);
  });

  it("切换会话时重置历史窗口", async () => {
    const conversation = createConversation();
    const snapshot = createSnapshot(conversation);
    const historyApi = createHistoryApi();
    historyApi.listMessageHistory.mockResolvedValue(
      historyPage(
        "conv-peer-1",
        [textMessage("msg-002", "conv-peer-1", "2026-04-10T08:00:02Z")],
        true,
        "cursor-2",
      ),
    );

    const { result, rerender } = renderHook(
      ({ current }) => useConversationHistory({ api: historyApi.api, conversation: current, snapshot }),
      { initialProps: { current: conversation } },
    );

    await act(async () => {
      await result.current.loadOlder();
    });
    expect(result.current.olderMessages).toHaveLength(1);

    rerender({
      current: createConversation({
        conversationId: "conv-peer-2",
        peerDeviceId: "peer-2",
        peerDeviceName: "另一台电脑",
        hasMoreHistory: false,
        nextCursor: "",
      }),
    });

    expect(result.current.olderMessages).toEqual([]);
    expect(result.current.hasMore).toBe(false);
    expect(result.current.anchored).toBe(false);
    expect(result.current.highlightMessageId).toBeUndefined();
  });

  it("按 conversationId 组装消息，不串同设备其他会话", async () => {
    const conversation = createConversation();
    const snapshot: BootstrapSnapshot = {
      ...createSnapshot(conversation),
      conversations: [
        conversation,
        {
          conversationId: "conv-peer-1-other",
          peerDeviceId: "peer-1",
          peerDeviceName: "同事电脑",
          hasMoreHistory: false,
          nextCursor: "",
          unreadCount: 3,
        },
      ],
      messages: [
        textMessage("msg-100", "conv-peer-1", "2026-04-10T08:00:10Z"),
        textMessage("msg-200", "conv-peer-1-other", "2026-04-10T08:00:20Z"),
      ],
    };
    const historyApi = createHistoryApi();

    const { result } = renderHook(() =>
      useConversationHistory({ api: historyApi.api, conversation, snapshot }),
    );

    expect(result.current.messages.map((message) => message.messageId)).toEqual(["msg-100"]);
  });

  it("loadOlder 失败时上报错误并保留分页状态", async () => {
    const conversation = createConversation();
    const snapshot = createSnapshot(conversation);
    const historyApi = createHistoryApi();
    historyApi.listMessageHistory.mockRejectedValue(new Error("分页失败"));

    const { result } = renderHook(() =>
      useConversationHistory({ api: historyApi.api, conversation, snapshot }),
    );

    await act(async () => {
      await result.current.loadOlder();
    });

    expect(result.current.error).toBe("分页失败");
    expect(result.current.loading).toBe(false);
    expect(result.current.hasMore).toBe(true);
    expect(result.current.nextCursor).toBe("cursor-1");
  });

  it("removeMessage 从历史窗口中移除指定消息", async () => {
    const conversation = createConversation();
    const snapshot = createSnapshot(conversation);
    const historyApi = createHistoryApi();
    historyApi.listMessageHistory.mockResolvedValue(
      historyPage(
        "conv-peer-1",
        [
          textMessage("msg-002", "conv-peer-1", "2026-04-10T08:00:02Z"),
          textMessage("msg-003", "conv-peer-1", "2026-04-10T08:00:03Z"),
        ],
        false,
      ),
    );

    const { result } = renderHook(() =>
      useConversationHistory({ api: historyApi.api, conversation, snapshot }),
    );

    await act(async () => {
      await result.current.loadOlder();
    });

    act(() => {
      result.current.removeMessage("msg-002");
    });

    expect(result.current.olderMessages.map((message) => message.messageId)).toEqual(["msg-003"]);
    expect(result.current.messages.map((message) => message.messageId)).toEqual([
      "msg-003",
      "msg-100",
    ]);
  });
});
