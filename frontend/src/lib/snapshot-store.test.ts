import { describe, expect, it } from "vitest";

import {
  applyAgentEvent,
  buildConversationMessages,
  buildConversationSummaries,
  buildPeerSummaries,
  mergeOlderMessages,
  removeMessageFromSnapshot,
  removeMessagesFromSnapshot,
} from "./snapshot-store";
import type {
  BootstrapSnapshot,
  MessageDirection,
  MessageSnapshot,
  TransferSnapshot,
} from "./types";

function textMessage(
  messageId: string,
  conversationId: string,
  direction: MessageDirection = "incoming",
  createdAt = "2026-04-10T08:00:00Z",
  peerDeviceId?: string,
): MessageSnapshot {
  return {
    messageId,
    conversationId,
    peerDeviceId,
    direction,
    kind: "text",
    body: `${messageId} body`,
    status: "sent",
    createdAt,
  };
}

function transfer(transferId: string, messageId: string): TransferSnapshot {
  return {
    transferId,
    messageId,
    fileName: `${messageId}.bin`,
    fileSize: 1024,
    state: "done",
    createdAt: "2026-04-10T08:00:00Z",
    direction: "incoming",
    bytesTransferred: 1024,
    progressPercent: 100,
    rateBytesPerSec: 0,
    etaSeconds: null,
    active: false,
  };
}

function createSnapshot(): BootstrapSnapshot {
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
        deviceId: "peer-a",
        deviceName: "Zulu 未连通",
        pinned: true,
        trusted: false,
        online: false,
        reachable: false,
        agentTcpPort: 19090,
      },
      {
        deviceId: "peer-b",
        deviceName: "Beta",
        trusted: true,
        online: true,
        reachable: true,
        agentTcpPort: 19090,
      },
      {
        deviceId: "peer-c",
        deviceName: "Alpha",
        trusted: true,
        online: true,
        reachable: true,
        agentTcpPort: 19090,
      },
    ],
    pairings: [],
    conversations: [
      {
        conversationId: "conv-peer-a",
        peerDeviceId: "peer-a",
        peerDeviceName: "Zulu 未连通",
        unreadCount: 0,
      },
      {
        conversationId: "conv-peer-b",
        peerDeviceId: "peer-b",
        peerDeviceName: "Beta",
        unreadCount: 2,
        lastReadAt: "2026-04-09T08:00:00Z",
      },
      {
        conversationId: "conv-peer-c",
        peerDeviceId: "peer-c",
        peerDeviceName: "Alpha",
        unreadCount: 0,
      },
    ],
    messages: [
      textMessage("msg-a1", "conv-peer-a"),
      textMessage("msg-b1", "conv-peer-b"),
      textMessage("msg-c1", "conv-peer-c"),
    ],
    transfers: [transfer("tr-b1", "msg-b1")],
    eventSeq: 4,
  };
}

function createSnapshotWithSecondConversation(): BootstrapSnapshot {
  const base = createSnapshot();
  return {
    ...base,
    conversations: [
      ...base.conversations,
      {
        conversationId: "conv-peer-b-2",
        peerDeviceId: "peer-b",
        peerDeviceName: "Beta",
        name: "工作群",
        unreadCount: 5,
        updatedAt: "2026-04-11T08:00:00Z",
      },
    ],
    messages: [
      ...base.messages,
      textMessage("msg-b2", "conv-peer-b-2", "incoming", "2026-04-11T08:00:00Z", "peer-b"),
    ],
  };
}

describe("snapshot-store", () => {
  it("TestApplyAgentEventRemovesConversationAndPeerData", () => {
    const initial = createSnapshot();

    const afterConversationRemoval = applyAgentEvent(initial, {
      eventSeq: 10,
      kind: "conversation.removed",
      payload: { conversationId: "conv-peer-b" },
    });

    expect(afterConversationRemoval?.eventSeq).toBe(10);
    expect(
      afterConversationRemoval?.conversations.some(
        (conversation) => conversation.conversationId === "conv-peer-b",
      ),
    ).toBe(false);
    expect(
      afterConversationRemoval?.messages.some((message) => message.messageId === "msg-b1"),
    ).toBe(false);
    expect(
      afterConversationRemoval?.transfers.some((item) => item.transferId === "tr-b1"),
    ).toBe(false);
    expect(
      afterConversationRemoval?.peers.some((peer) => peer.deviceId === "peer-b"),
    ).toBe(true);
    expect(
      afterConversationRemoval?.conversations.some(
        (conversation) => conversation.conversationId === "conv-peer-a",
      ),
    ).toBe(true);

    const afterPeerRemoval = applyAgentEvent(afterConversationRemoval, {
      eventSeq: 11,
      kind: "peer.removed",
      payload: { deviceId: "peer-a" },
    });

    expect(
      afterPeerRemoval?.peers.some((peer) => peer.deviceId === "peer-a"),
    ).toBe(false);
    expect(
      afterPeerRemoval?.conversations.some(
        (conversation) => conversation.peerDeviceId === "peer-a",
      ),
    ).toBe(false);
    expect(
      afterPeerRemoval?.messages.some((message) => message.messageId === "msg-a1"),
    ).toBe(false);
    expect(
      afterPeerRemoval?.messages.some((message) => message.messageId === "msg-c1"),
    ).toBe(true);
  });

  it("TestApplyAgentEventIncrementsUnreadOnlyForNewIncoming", () => {
    const initial = createSnapshot();

    const afterNewIncoming = applyAgentEvent(initial, {
      eventSeq: 5,
      kind: "message.upserted",
      payload: textMessage("msg-b2", "conv-peer-b", "incoming"),
    });
    const unreadOf = (snapshot: BootstrapSnapshot | null, conversationId: string) =>
      snapshot?.conversations.find(
        (conversation) => conversation.conversationId === conversationId,
      )?.unreadCount ?? 0;

    expect(unreadOf(afterNewIncoming, "conv-peer-b")).toBe(3);

    const afterDuplicate = applyAgentEvent(afterNewIncoming, {
      eventSeq: 6,
      kind: "message.upserted",
      payload: textMessage("msg-b2", "conv-peer-b", "incoming"),
    });
    expect(unreadOf(afterDuplicate, "conv-peer-b")).toBe(3);

    const afterOutgoing = applyAgentEvent(afterDuplicate, {
      eventSeq: 7,
      kind: "message.upserted",
      payload: textMessage("msg-b3", "conv-peer-b", "outgoing"),
    });
    expect(unreadOf(afterOutgoing, "conv-peer-b")).toBe(3);

    const afterUnknownConversation = applyAgentEvent(afterOutgoing, {
      eventSeq: 8,
      kind: "message.upserted",
      payload: textMessage("msg-d1", "conv-peer-d", "incoming", "2026-04-10T08:00:00Z", "peer-d"),
    });
    expect(unreadOf(afterUnknownConversation, "conv-peer-d")).toBe(1);

    const afterMarkRead = applyAgentEvent(afterUnknownConversation, {
      eventSeq: 9,
      kind: "conversation.updated",
      payload: {
        conversationId: "conv-peer-b",
        peerDeviceId: "peer-b",
        peerDeviceName: "Beta",
        unreadCount: 0,
        lastReadAt: "2026-04-10T09:00:00Z",
      },
    });
    expect(unreadOf(afterMarkRead, "conv-peer-b")).toBe(0);
    expect(
      afterMarkRead?.conversations.find(
        (conversation) => conversation.conversationId === "conv-peer-b",
      )?.lastReadAt,
    ).toBe("2026-04-10T09:00:00Z");
  });

  it("applyAgentEvent 为未知会话用 peerDeviceId 建档", () => {
    const next = applyAgentEvent(createSnapshot(), {
      eventSeq: 12,
      kind: "message.upserted",
      payload: textMessage("msg-new", "conv-new", "incoming", "2026-04-10T09:00:00Z", "peer-b"),
    });

    const conversation = next?.conversations.find((item) => item.conversationId === "conv-new");
    expect(conversation?.peerDeviceId).toBe("peer-b");
    expect(conversation?.peerDeviceName).toBe("Beta");
    expect(conversation?.unreadCount).toBe(1);
    expect(next?.conversations.some((item) => item.conversationId === "conv-peer-b")).toBe(true);
    expect(next?.messages.some((item) => item.messageId === "msg-new")).toBe(true);
  });

  it("applyAgentEvent 无 peerDeviceId 时不凭空创建会话", () => {
    const next = applyAgentEvent(createSnapshot(), {
      eventSeq: 13,
      kind: "message.upserted",
      payload: textMessage("msg-x", "conv-x", "incoming"),
    });

    expect(next?.conversations.some((item) => item.conversationId === "conv-x")).toBe(false);
    expect(next?.messages.some((item) => item.messageId === "msg-x")).toBe(true);
  });

  it("TestBuildPeerSummariesSortsPinnedFirst", () => {
    const summaries = buildPeerSummaries(createSnapshot());

    expect(summaries.map((peer) => peer.deviceId)).toEqual(["peer-a", "peer-c", "peer-b"]);

    const pinned = summaries[0];
    expect(pinned.pinned).toBe(true);

    const beta = summaries.find((peer) => peer.deviceId === "peer-b");
    expect(beta?.unreadCount).toBe(2);
    expect(beta?.lastReadAt).toBe("2026-04-09T08:00:00Z");
    expect(beta?.lastMessagePreview).toBe("msg-b1 body");
  });

  it("buildConversationSummaries 区分同设备多会话并按置顶与最近消息排序", () => {
    const summaries = buildConversationSummaries(createSnapshotWithSecondConversation());

    expect(summaries.map((item) => item.conversationId)).toEqual([
      "conv-peer-a",
      "conv-peer-b-2",
      "conv-peer-b",
      "conv-peer-c",
    ]);

    const betaSessions = summaries.filter((item) => item.peerDeviceId === "peer-b");
    expect(betaSessions.map((item) => item.conversationId).sort()).toEqual([
      "conv-peer-b",
      "conv-peer-b-2",
    ]);
    const first = betaSessions.find((item) => item.conversationId === "conv-peer-b");
    const second = betaSessions.find((item) => item.conversationId === "conv-peer-b-2");
    expect(first?.unreadCount).toBe(2);
    expect(second?.unreadCount).toBe(5);
    expect(second?.name).toBe("工作群");
    expect(second?.peer?.deviceName).toBe("Beta");
    expect(second?.lastMessagePreview).toBe("msg-b2 body");
    expect(second?.lastMessageAt).toBe("2026-04-11T08:00:00Z");
  });

  it("buildPeerSummaries 跨会话聚合未读与最新消息", () => {
    const summaries = buildPeerSummaries(createSnapshotWithSecondConversation());
    const beta = summaries.find((peer) => peer.deviceId === "peer-b");

    expect(beta?.unreadCount).toBe(7);
    expect(beta?.lastMessagePreview).toBe("msg-b2 body");
    expect(beta?.lastMessageAt).toBe("2026-04-11T08:00:00Z");
  });

  it("mergeOlderMessages 去重并按创建时间升序合并", () => {
    const older = textMessage("msg-2", "conv-1", "incoming", "2026-04-10T08:00:02Z");
    const duplicated = textMessage("msg-2", "conv-1", "incoming", "2026-04-10T08:00:02Z");
    const newer = textMessage("msg-3", "conv-1", "incoming", "2026-04-10T08:00:03Z");
    const earliest = textMessage("msg-1", "conv-1", "incoming", "2026-04-10T08:00:01Z");

    const merged = mergeOlderMessages([older], [duplicated, newer, earliest]);

    expect(merged.map((message) => message.messageId)).toEqual(["msg-1", "msg-2", "msg-3"]);
  });

  it("removeMessageFromSnapshot 同时清理关联传输记录", () => {
    const snapshot = createSnapshot();
    const next = removeMessageFromSnapshot(snapshot, "msg-b1");

    expect(next.messages.some((message) => message.messageId === "msg-b1")).toBe(false);
    expect(next.transfers.some((item) => item.messageId === "msg-b1")).toBe(false);
    expect(next.messages).toHaveLength(snapshot.messages.length - 1);

    const untouched = removeMessageFromSnapshot(snapshot, "msg-missing");
    expect(untouched).toBe(snapshot);
  });

  it("removeMessagesFromSnapshot 一次删除多条并清理关联传输", () => {
    const snapshot = createSnapshotWithSecondConversation();
    const next = removeMessagesFromSnapshot(snapshot, ["msg-b1", "msg-b2", "msg-missing"]);

    expect(next.messages.map((message) => message.messageId)).toEqual(["msg-a1", "msg-c1"]);
    expect(next.transfers.some((item) => item.messageId === "msg-b1")).toBe(false);

    const noop = removeMessagesFromSnapshot(next, []);
    expect(noop).toBe(next);
  });

  it("buildConversationMessages 合并更早分页并附加传输信息", () => {
    const snapshot = createSnapshot();
    const older = textMessage("msg-b0", "conv-peer-b", "incoming", "2026-04-10T07:59:00Z");

    const messages = buildConversationMessages(snapshot, "conv-peer-b", [older]);

    expect(messages.map((message) => message.messageId)).toEqual(["msg-b0", "msg-b1"]);
    expect(messages[1].transfer?.transferId).toBe("tr-b1");
    expect(messages[0].transfer).toBeUndefined();
  });

  it("applyAgentEvent 在空快照上保持为空", () => {
    const result = applyAgentEvent(null, {
      eventSeq: 1,
      kind: "health.updated",
      payload: {},
    });
    expect(result).toBeNull();
  });
});
