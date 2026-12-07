import { waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { createWails3ApiClient, hasWails3Bindings, isAgentEvent } from "./wails3-api";
import type { AgentEvent } from "./types";

function createRuntime() {
  const callByName = vi.fn();
  const unsubscribe = vi.fn();
  let eventHandler: ((event: { data?: unknown }) => void) | undefined;
  const eventsOn = vi.fn((_eventName: string, callback: (event: { data?: unknown }) => void) => {
    eventHandler = callback;
    return unsubscribe;
  });
  const eventsOff = vi.fn();

  return {
    runtime: {
      Call: { ByName: callByName },
      Events: { On: eventsOn, Off: eventsOff },
    },
    callByName,
    eventsOn,
    eventsOff,
    unsubscribe,
    emit(data: unknown) {
      eventHandler?.({ data });
    },
  };
}

describe("createWails3ApiClient", () => {
  it("maps commands to desktopapp bindings", async () => {
    const { runtime, callByName } = createRuntime();
    callByName.mockImplementation((method: string) => {
      if (method === "shareme/backend/internal/desktopapp.DesktopApp.Bootstrap") {
        return Promise.resolve({ localDeviceName: "v3-pc", eventSeq: 3 });
      }
      if (method === "shareme/backend/internal/desktopapp.DesktopApp.ReplayEvents") {
        return Promise.resolve([]);
      }
      return Promise.resolve(undefined);
    });

    const api = createWails3ApiClient(runtime);

    const snapshot = await api.bootstrap();
    expect(snapshot.localDeviceName).toBe("v3-pc");
    expect(callByName).toHaveBeenCalledWith("shareme/backend/internal/desktopapp.DesktopApp.Bootstrap");

    await api.addPeerByAddress("192.168.1.30:19090");
    expect(callByName).toHaveBeenCalledWith("shareme/backend/internal/desktopapp.DesktopApp.AddPeerByAddress", "192.168.1.30:19090");

    await api.sendText("conv-1", "hello");
    expect(callByName).toHaveBeenCalledWith("shareme/backend/internal/desktopapp.DesktopApp.SendText", "conv-1", "hello");

    await api.sendFile("conv-1");
    expect(callByName).toHaveBeenCalledWith("shareme/backend/internal/desktopapp.DesktopApp.SendFile", "conv-1");

    await api.sendFilePath?.("conv-1", "C:\\tmp\\drop.txt");
    expect(callByName).toHaveBeenCalledWith("shareme/backend/internal/desktopapp.DesktopApp.SendFilePath", "conv-1", "C:\\tmp\\drop.txt");

    await api.createConversation("peer-1", "项目群");
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.CreateConversation",
      "peer-1",
      "项目群",
    );

    await api.setConversationName("conv-1", "重命名后");
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.SetConversationName",
      "conv-1",
      "重命名后",
    );

    await api.sendAcceleratedFile("conv-1", "lf-1");
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.SendAcceleratedFile",
      "conv-1",
      "lf-1",
    );

    await api.removeMessages("conv-1", ["msg-1", "msg-2"]);
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.RemoveMessages",
      "conv-1",
      ["msg-1", "msg-2"],
    );

    await api.getSettings();
    expect(callByName).toHaveBeenCalledWith("shareme/backend/internal/desktopapp.DesktopApp.GetSettings");

    await api.updateSettings({ deviceName: "新电脑", downloadDir: "D:/downloads", maxAutoAcceptFileMB: 512 });
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.UpdateSettings",
      expect.objectContaining({ deviceName: "新电脑", maxAutoAcceptFileMB: 512 }),
    );

    await api.getAppInfo?.();
    expect(callByName).toHaveBeenCalledWith("shareme/backend/internal/desktopapp.DesktopApp.GetAppInfo");

    await api.getUpdateStatus?.();
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.GetUpdateStatus",
    );

    await api.checkForUpdate?.();
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.CheckForUpdate",
    );

    await api.downloadUpdate?.();
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.DownloadUpdate",
    );

    await api.cancelUpdate?.();
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.CancelUpdate",
    );

    await api.applyUpdate?.();
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.ApplyUpdate",
    );

    await api.openReleasePage?.();
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.OpenReleasePage",
    );

    await api.removeMessage("msg-1");
    expect(callByName).toHaveBeenCalledWith("shareme/backend/internal/desktopapp.DesktopApp.RemoveMessage", "msg-1");

    await api.listMessageHistory("conv-1", "cursor-1");
    expect(callByName).toHaveBeenCalledWith("shareme/backend/internal/desktopapp.DesktopApp.ListMessageHistory", "conv-1", "cursor-1");

    await api.listMessageHistoryEndingAt("conv-1", "cursor-2");
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.ListMessageHistoryEndingAt",
      "conv-1",
      "cursor-2",
    );

    await api.searchMessages("conv-1", "hello");
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.SearchMessages",
      "conv-1",
      "hello",
    );

    await api.deletePeer("peer-1");
    expect(callByName).toHaveBeenCalledWith("shareme/backend/internal/desktopapp.DesktopApp.DeletePeer", "peer-1");

    await api.deleteConversation("conv-1");
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.DeleteConversation",
      "conv-1",
    );

    await api.setPeerRemark("peer-1", "老板");
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.SetPeerRemark",
      "peer-1",
      "老板",
    );

    await api.setPeerPinned("peer-1", true);
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.SetPeerPinned",
      "peer-1",
      true,
    );

    await api.markConversationRead("conv-1");
    expect(callByName).toHaveBeenCalledWith(
      "shareme/backend/internal/desktopapp.DesktopApp.MarkConversationRead",
      "conv-1",
    );

    await api.notifyUiReady?.();
    expect(callByName).toHaveBeenCalledWith("shareme/backend/internal/desktopapp.DesktopApp.UiReady");
  });

  it("unwraps shareme:event data and ignores malformed payloads", async () => {
    const { runtime, callByName, eventsOn, eventsOff, unsubscribe, emit } = createRuntime();
    callByName.mockImplementation((method: string) => {
      if (method === "shareme/backend/internal/desktopapp.DesktopApp.ReplayEvents") {
        return Promise.resolve([]);
      }
      return Promise.resolve(undefined);
    });

    const api = createWails3ApiClient(runtime);
    const received: AgentEvent[] = [];
    const subscription = api.subscribeEvents({
      lastEventSeq: 1,
      onEvent(event) {
        received.push(event);
      },
    });

    expect(eventsOn).toHaveBeenCalledWith("shareme:event", expect.any(Function));

    await waitFor(() => {
      emit({ eventSeq: 2, kind: "peer.updated", payload: { deviceId: "peer-1" } });
      expect(received.map((event) => event.eventSeq)).toEqual([2]);
    });

    emit({ name: "shareme:event", data: { eventSeq: 3 } });
    expect(received.map((event) => event.eventSeq)).toEqual([2]);

    emit({ eventSeq: 3, kind: "transfer.updated", payload: { transferId: "tx-1" } });
    expect(received.map((event) => event.eventSeq)).toEqual([2, 3]);

    subscription.close();
    expect(unsubscribe).toHaveBeenCalledTimes(1);
    expect(eventsOff).toHaveBeenCalledWith("shareme:event");
  });
});

describe("hasWails3Bindings", () => {
  const originalWindow = globalThis.window;

  afterEach(() => {
    Object.defineProperty(globalThis, "window", {
      configurable: true,
      value: originalWindow,
    });
  });

  it("requires the Wails v3 call and event bridges", () => {
    Object.defineProperty(globalThis, "window", {
      configurable: true,
      value: {},
    });
    expect(hasWails3Bindings()).toBe(false);

    Object.defineProperty(globalThis, "window", {
      configurable: true,
      value: { wails: {} },
    });
    expect(hasWails3Bindings()).toBe(false);

    Object.defineProperty(globalThis, "window", {
      configurable: true,
      value: {
        wails: {
          Call: { ByName: vi.fn() },
          Events: { On: vi.fn(), Off: vi.fn() },
        },
      },
    });
    expect(hasWails3Bindings()).toBe(true);
  });
});

describe("isAgentEvent", () => {
  it("accepts numeric sequence events and rejects other payloads", () => {
    expect(isAgentEvent({ eventSeq: 1, kind: "peer.updated", payload: {} })).toBe(true);
    expect(isAgentEvent({ eventSeq: "1", kind: "peer.updated" })).toBe(false);
    expect(isAgentEvent({ kind: "peer.updated" })).toBe(false);
    expect(isAgentEvent(null)).toBe(false);
  });
});
