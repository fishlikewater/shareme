import { waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { createDesktopApiClient } from "./desktop-api";
import type { AgentEvent } from "./types";

describe("createDesktopApiClient", () => {
  it("replays backlog before switching to live desktop events", async () => {
    const unsubscribe = vi.fn();
    const commands = {
      Bootstrap: vi.fn().mockResolvedValue({
        localDeviceName: "desk-a",
        health: { status: "ok", discovery: "broadcast-ok", localAPIReady: true },
        peers: [],
        pairings: [],
        conversations: [],
        messages: [],
        transfers: [],
        eventSeq: 3,
      }),
      StartPairing: vi.fn().mockResolvedValue({ pairingId: "pair-1" }),
      AddPeerByAddress: vi.fn().mockResolvedValue({
        deviceId: "manual-peer",
        deviceName: "manual",
        trusted: false,
        online: true,
        reachable: true,
        compatible: true,
      }),
      AcceptPairing: vi.fn().mockResolvedValue({ pairingId: "pair-1", status: "pending" }),
      RejectPairing: vi.fn().mockResolvedValue({ pairingId: "pair-1", status: "rejected" }),
      ConfirmPairing: vi.fn().mockResolvedValue({ pairingId: "pair-1", status: "confirmed" }),
      CreateConversation: vi.fn().mockResolvedValue({
        conversationId: "conv-2",
        peerDeviceId: "peer-1",
        peerDeviceName: "办公室副机",
        name: "项目群",
      }),
      SetConversationName: vi.fn().mockResolvedValue({
        conversationId: "conv-2",
        peerDeviceId: "peer-1",
        peerDeviceName: "办公室副机",
        name: "重命名后",
      }),
      SendText: vi.fn().mockResolvedValue({ messageId: "msg-1", body: "hello" }),
      SendFile: vi.fn().mockResolvedValue({
        transferId: "tx-1",
        messageId: "msg-1",
        fileName: "demo.txt",
        fileSize: 5,
        state: "sending",
        direction: "outgoing",
        bytesTransferred: 0,
        progressPercent: 0,
        rateBytesPerSec: 0,
        etaSeconds: null,
        active: true,
        createdAt: new Date().toISOString(),
      }),
      SendFilePath: vi.fn().mockResolvedValue({
        transferId: "tx-path-1",
        messageId: "msg-path-1",
        fileName: "drop.txt",
        fileSize: 5,
        state: "sending",
        direction: "outgoing",
        bytesTransferred: 0,
        progressPercent: 0,
        rateBytesPerSec: 0,
        etaSeconds: null,
        active: true,
        createdAt: new Date().toISOString(),
      }),
      PickLocalFile: vi.fn().mockResolvedValue({
        localFileId: "lf-1",
        displayName: "demo.txt",
        size: 5,
        acceleratedEligible: false,
      }),
      SendAcceleratedFile: vi.fn().mockResolvedValue({ transferId: "tx-2" }),
      RemoveMessage: vi.fn().mockResolvedValue(undefined),
      RemoveMessages: vi.fn().mockResolvedValue({
        conversationId: "conv-2",
        peerDeviceId: "peer-1",
        peerDeviceName: "办公室副机",
        unreadCount: 0,
      }),
      ListMessageHistory: vi.fn().mockResolvedValue({
        conversationId: "conv-1",
        messages: [],
        hasMore: false,
      }),
      ListMessageHistoryEndingAt: vi.fn().mockResolvedValue({
        conversationId: "conv-1",
        messages: [],
        hasMore: false,
      }),
      SearchMessages: vi.fn().mockResolvedValue({ hits: [] }),
      DeletePeer: vi.fn().mockResolvedValue(undefined),
      DeleteConversation: vi.fn().mockResolvedValue(undefined),
      SetPeerRemark: vi.fn().mockResolvedValue({
        deviceId: "peer-1",
        deviceName: "老板",
        remarkName: "老板",
        trusted: true,
        online: true,
        reachable: true,
      }),
      SetPeerPinned: vi.fn().mockResolvedValue({
        deviceId: "peer-1",
        deviceName: "办公室副机",
        pinned: true,
        trusted: true,
        online: true,
        reachable: true,
      }),
      MarkConversationRead: vi.fn().mockResolvedValue({
        conversationId: "conv-1",
        peerDeviceId: "peer-1",
        peerDeviceName: "办公室副机",
        unreadCount: 0,
      }),
      GetSettings: vi.fn().mockResolvedValue({
        deviceName: "desk-a",
        downloadDir: "D:/downloads",
        maxAutoAcceptFileMB: 100,
      }),
      UpdateSettings: vi.fn().mockImplementation((settings) => Promise.resolve(settings)),
      ReplayEvents: vi.fn().mockResolvedValue([
        { eventSeq: 4, kind: "peer.updated", payload: { deviceId: "peer-1" } },
      ]),
    };
    let eventHandler: ((event: AgentEvent) => void) | undefined;
    const eventsOn = vi.fn((_eventName: string, handler: (event: AgentEvent) => void) => {
      eventHandler = handler;
      handler({ eventSeq: 5, kind: "transfer.updated", payload: { transferId: "tx-1" } });
      return unsubscribe;
    });
    const eventsOff = vi.fn();

    const api = createDesktopApiClient({
      commands,
      eventsOn,
      eventsOff,
    });

    const snapshot = await api.bootstrap();
    expect(snapshot.localDeviceName).toBe("desk-a");

    await api.sendText("conv-1", "hello");
    expect(commands.SendText).toHaveBeenCalledWith("conv-1", "hello");
    await api.sendFile("conv-1");
    const manualPeer = await api.addPeerByAddress("192.168.1.30:19090");
    expect(manualPeer.deviceId).toBe("manual-peer");
    expect(commands.AddPeerByAddress).toHaveBeenCalledWith("192.168.1.30:19090");
    expect(commands.SendFile).toHaveBeenCalledWith("conv-1");
    await api.sendFilePath?.("conv-1", "C:\\tmp\\drop.txt");
    expect(commands.SendFilePath).toHaveBeenCalledWith("conv-1", "C:\\tmp\\drop.txt");
    await api.sendAcceleratedFile("conv-1", "lf-1");
    expect(commands.SendAcceleratedFile).toHaveBeenCalledWith("conv-1", "lf-1");

    await api.listMessageHistoryEndingAt("conv-1", "cursor-2");
    expect(commands.ListMessageHistoryEndingAt).toHaveBeenCalledWith("conv-1", "cursor-2");
    const searchPage = await api.searchMessages("conv-1", "hello");
    expect(searchPage.hits).toEqual([]);
    expect(commands.SearchMessages).toHaveBeenCalledWith("conv-1", "hello");
    await api.deletePeer("peer-1");
    expect(commands.DeletePeer).toHaveBeenCalledWith("peer-1");
    await api.deleteConversation("conv-1");
    expect(commands.DeleteConversation).toHaveBeenCalledWith("conv-1");
    const renamedPeer = await api.setPeerRemark("peer-1", "老板");
    expect(renamedPeer.remarkName).toBe("老板");
    expect(commands.SetPeerRemark).toHaveBeenCalledWith("peer-1", "老板");
    const pinnedPeer = await api.setPeerPinned("peer-1", true);
    expect(pinnedPeer.pinned).toBe(true);
    expect(commands.SetPeerPinned).toHaveBeenCalledWith("peer-1", true);
    const readSnapshot = await api.markConversationRead("conv-1");
    expect(readSnapshot.unreadCount).toBe(0);
    expect(commands.MarkConversationRead).toHaveBeenCalledWith("conv-1");

    const createdConversation = await api.createConversation("peer-1", "项目群");
    expect(createdConversation.conversationId).toBe("conv-2");
    expect(commands.CreateConversation).toHaveBeenCalledWith("peer-1", "项目群");
    const renamedConversation = await api.setConversationName("conv-2", "重命名后");
    expect(renamedConversation.name).toBe("重命名后");
    expect(commands.SetConversationName).toHaveBeenCalledWith("conv-2", "重命名后");
    const afterBatchDelete = await api.removeMessages("conv-2", ["msg-1", "msg-2"]);
    expect(afterBatchDelete.conversationId).toBe("conv-2");
    expect(commands.RemoveMessages).toHaveBeenCalledWith("conv-2", ["msg-1", "msg-2"]);
    const settings = await api.getSettings();
    expect(settings.maxAutoAcceptFileMB).toBe(100);
    expect(commands.GetSettings).toHaveBeenCalledTimes(1);
    const updatedSettings = await api.updateSettings({ ...settings, deviceName: "新电脑" });
    expect(updatedSettings.deviceName).toBe("新电脑");
    expect(commands.UpdateSettings).toHaveBeenCalledWith(
      expect.objectContaining({ deviceName: "新电脑", maxAutoAcceptFileMB: 100 }),
    );

    const received: AgentEvent[] = [];
    const subscription = api.subscribeEvents({
      lastEventSeq: 3,
      onEvent(event) {
        received.push(event);
      },
    });

    expect(eventsOn).toHaveBeenCalledWith("shareme:event", expect.any(Function));
    expect(commands.ReplayEvents).toHaveBeenCalledWith(3);
    await waitFor(() => {
      expect(received.map((event) => event.eventSeq)).toEqual([4, 5]);
      expect(received.map((event) => event.kind)).toEqual(["peer.updated", "transfer.updated"]);
    });

    eventHandler?.({ eventSeq: 6, kind: "health.updated", payload: { status: "ok" } });
    expect(received[2]).toEqual({ eventSeq: 6, kind: "health.updated", payload: { status: "ok" } });

    subscription.close();
    expect(unsubscribe).toHaveBeenCalledTimes(1);
    expect(eventsOff).toHaveBeenCalledWith("shareme:event");
  });
});

describe("desktop ui ready", () => {
  it("exposes the injected ui ready hook through the api", async () => {
    const uiReady = vi.fn().mockResolvedValue(undefined);
    const api = createDesktopApiClient({
      commands: {
        Bootstrap: vi.fn(),
        StartPairing: vi.fn(),
        ConfirmPairing: vi.fn(),
        AcceptPairing: vi.fn(),
        RejectPairing: vi.fn(),
        AddPeerByAddress: vi.fn(),
        SendText: vi.fn(),
        SendFile: vi.fn(),
        PickLocalFile: vi.fn(),
        SendAcceleratedFile: vi.fn(),
        RemoveMessage: vi.fn(),
        ListMessageHistory: vi.fn(),
        ListMessageHistoryEndingAt: vi.fn(),
        SearchMessages: vi.fn(),
        DeletePeer: vi.fn(),
        DeleteConversation: vi.fn(),
        SetPeerRemark: vi.fn(),
        SetPeerPinned: vi.fn(),
        MarkConversationRead: vi.fn(),
        CreateConversation: vi.fn(),
        SetConversationName: vi.fn(),
        RemoveMessages: vi.fn(),
        GetSettings: vi.fn(),
        UpdateSettings: vi.fn(),
        UiReady: uiReady,
      },
      eventsOn: vi.fn(),
      eventsOff: vi.fn(),
    });

    await api.notifyUiReady?.();
    expect(uiReady).toHaveBeenCalledTimes(1);
  });

  it("leaves ui ready unset when the host does not provide it", () => {
    const api = createDesktopApiClient({
      commands: {
        Bootstrap: vi.fn(),
        StartPairing: vi.fn(),
        ConfirmPairing: vi.fn(),
        AcceptPairing: vi.fn(),
        RejectPairing: vi.fn(),
        AddPeerByAddress: vi.fn(),
        SendText: vi.fn(),
        SendFile: vi.fn(),
        PickLocalFile: vi.fn(),
        SendAcceleratedFile: vi.fn(),
        RemoveMessage: vi.fn(),
        ListMessageHistory: vi.fn(),
        ListMessageHistoryEndingAt: vi.fn(),
        SearchMessages: vi.fn(),
        DeletePeer: vi.fn(),
        DeleteConversation: vi.fn(),
        SetPeerRemark: vi.fn(),
        SetPeerPinned: vi.fn(),
        MarkConversationRead: vi.fn(),
        CreateConversation: vi.fn(),
        SetConversationName: vi.fn(),
        RemoveMessages: vi.fn(),
        GetSettings: vi.fn(),
        UpdateSettings: vi.fn(),
      },
      eventsOn: vi.fn(),
      eventsOff: vi.fn(),
    });

    expect(api.notifyUiReady).toBeUndefined();
  });
});
