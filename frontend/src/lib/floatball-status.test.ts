import { describe, expect, it } from "vitest";

import {
  applyBallEvent,
  createBallState,
  resolveBallStatus,
} from "../../public/floatball-status.js";

function incomingMessage(messageId: string, conversationId: string) {
  return {
    kind: "message.upserted",
    payload: { messageId, conversationId, direction: "incoming" },
  };
}

describe("floatball status", () => {
  it("活动传输优先于未读并取最高进度", () => {
    const state = createBallState();
    applyBallEvent(state, {
      kind: "conversation.updated",
      payload: { conversationId: "conv-1", unreadCount: 3 },
    });
    applyBallEvent(state, {
      kind: "transfer.updated",
      payload: { transferId: "t-1", active: true, progressPercent: 41.6 },
    });
    applyBallEvent(state, {
      kind: "transfer.updated",
      payload: { transferId: "t-2", active: true, progressPercent: 72.2 },
    });
    applyBallEvent(state, {
      kind: "transfer.updated",
      payload: { transferId: "t-3", active: false, progressPercent: 100 },
    });

    expect(resolveBallStatus(state)).toEqual({
      mode: "transfer",
      percent: 72,
      onlineCount: 0,
      unreadCount: 3,
    });
  });

  it("传输进行中同时返回未读与在线计数", () => {
    const state = createBallState();
    applyBallEvent(state, {
      kind: "peer.updated",
      payload: { deviceId: "peer-1", online: true },
    });
    applyBallEvent(state, {
      kind: "conversation.updated",
      payload: { conversationId: "conv-1", unreadCount: 2 },
    });
    applyBallEvent(state, {
      kind: "transfer.updated",
      payload: { transferId: "t-1", active: true, progressPercent: 50 },
    });

    expect(resolveBallStatus(state)).toEqual({
      mode: "transfer",
      percent: 50,
      onlineCount: 1,
      unreadCount: 2,
    });
  });

  it("进行中传输的百分比封顶 99", () => {
    const state = createBallState();
    applyBallEvent(state, {
      kind: "transfer.updated",
      payload: { transferId: "t-1", active: true, progressPercent: 100 },
    });

    expect(resolveBallStatus(state)).toEqual({
      mode: "transfer",
      percent: 99,
      onlineCount: 0,
      unreadCount: 0,
    });
  });

  it("消息重放不重复计未读，发出的消息不计未读", () => {
    const state = createBallState();
    const event = incomingMessage("msg-1", "conv-1");

    applyBallEvent(state, event);
    applyBallEvent(state, event);
    applyBallEvent(state, {
      kind: "message.upserted",
      payload: { messageId: "msg-2", conversationId: "conv-1", direction: "outgoing" },
    });

    expect(resolveBallStatus(state)).toEqual({
      mode: "unread",
      percent: 0,
      onlineCount: 0,
      unreadCount: 1,
    });
  });

  it("未读数按会话累加", () => {
    const state = createBallState();
    applyBallEvent(state, incomingMessage("msg-1", "conv-1"));
    applyBallEvent(state, incomingMessage("msg-2", "conv-2"));
    applyBallEvent(state, incomingMessage("msg-3", "conv-2"));

    expect(resolveBallStatus(state)).toEqual({
      mode: "unread",
      percent: 0,
      onlineCount: 0,
      unreadCount: 3,
    });
  });

  it("标记已读后回落到在线态", () => {
    const state = createBallState();
    applyBallEvent(state, {
      kind: "conversation.updated",
      payload: { conversationId: "conv-1", unreadCount: 2 },
    });
    expect(resolveBallStatus(state)).toEqual({
      mode: "unread",
      percent: 0,
      onlineCount: 0,
      unreadCount: 2,
    });

    applyBallEvent(state, {
      kind: "peer.updated",
      payload: { deviceId: "peer-1", online: true },
    });
    applyBallEvent(state, {
      kind: "conversation.updated",
      payload: { conversationId: "conv-1", unreadCount: 0 },
    });

    expect(resolveBallStatus(state)).toEqual({
      mode: "online",
      percent: 0,
      onlineCount: 1,
      unreadCount: 0,
    });
  });

  it("无在线设备且无提醒时回到空闲态", () => {
    const state = createBallState();
    applyBallEvent(state, {
      kind: "peer.updated",
      payload: { deviceId: "peer-1", online: false },
    });

    expect(resolveBallStatus(state)).toEqual({
      mode: "idle",
      percent: 0,
      onlineCount: 0,
      unreadCount: 0,
    });
  });
});
