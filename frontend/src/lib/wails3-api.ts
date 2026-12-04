import type { LocalApi } from "./api";
import { createDesktopApiClient } from "./desktop-api";
import type {
  AgentEvent,
  AppInfoSnapshot,
  BootstrapSnapshot,
  ConversationSnapshot,
  LocalFileSnapshot,
  MessageHistoryPage,
  MessageSearchPage,
  MessageSnapshot,
  PairingSnapshot,
  PeerSnapshot,
  SettingsSnapshot,
  TransferSnapshot,
  UpdateStatusSnapshot,
} from "./types";

// Wails v3 以 "<Go 包导入路径>.<类型名>.<方法名>" 注册绑定方法。
const SERVICE_NAME = "shareme/backend/internal/desktopapp.DesktopApp";

type Wails3Event = {
  data?: unknown;
};

type Wails3Runtime = {
  Call: {
    ByName: (methodName: string, ...args: unknown[]) => Promise<unknown>;
  };
  Events: {
    On: (eventName: string, callback: (event: Wails3Event) => void) => (() => void) | void;
    Off: (eventName: string) => void;
  };
};

type Wails3Window = Window & {
  wails?: Wails3Runtime;
};

export function hasWails3Bindings(): boolean {
  return readWails3Runtime() !== undefined;
}

export function createWails3ApiClient(runtime: Wails3Runtime = requireWails3Runtime()): LocalApi {
  function call<T>(method: string, ...args: unknown[]): Promise<T> {
    return runtime.Call.ByName(`${SERVICE_NAME}.${method}`, ...args) as Promise<T>;
  }

  return createDesktopApiClient({
    commands: {
      Bootstrap: () => call<BootstrapSnapshot>("Bootstrap"),
      StartPairing: (peerDeviceId) => call<PairingSnapshot>("StartPairing", peerDeviceId),
      ConfirmPairing: (pairingId) => call<PairingSnapshot>("ConfirmPairing", pairingId),
      AcceptPairing: (pairingId) => call<PairingSnapshot>("AcceptPairing", pairingId),
      RejectPairing: (pairingId) => call<PairingSnapshot>("RejectPairing", pairingId),
      AddPeerByAddress: (address) => call<PeerSnapshot>("AddPeerByAddress", address),
      CreateConversation: (peerDeviceId, name) =>
        call<ConversationSnapshot>("CreateConversation", peerDeviceId, name),
      SetConversationName: (conversationId, name) =>
        call<ConversationSnapshot>("SetConversationName", conversationId, name),
      SendText: (conversationId, body) => call<MessageSnapshot>("SendText", conversationId, body),
      SendFile: (conversationId) => call<TransferSnapshot>("SendFile", conversationId),
      SendFilePath: (conversationId, path) =>
        call<TransferSnapshot>("SendFilePath", conversationId, path),
      PickLocalFile: () => call<LocalFileSnapshot>("PickLocalFile"),
      SendAcceleratedFile: (conversationId, localFileId) =>
        call<TransferSnapshot>("SendAcceleratedFile", conversationId, localFileId),
      RemoveMessage: (messageId) => call<void>("RemoveMessage", messageId),
      RemoveMessages: (conversationId, messageIds) =>
        call<ConversationSnapshot>("RemoveMessages", conversationId, messageIds),
      ListMessageHistory: (conversationId, beforeCursor) =>
        call<MessageHistoryPage>("ListMessageHistory", conversationId, beforeCursor),
      ListMessageHistoryEndingAt: (conversationId, endingAtCursor) =>
        call<MessageHistoryPage>("ListMessageHistoryEndingAt", conversationId, endingAtCursor),
      SearchMessages: (conversationId, query) =>
        call<MessageSearchPage>("SearchMessages", conversationId, query),
      DeletePeer: (deviceId) => call<void>("DeletePeer", deviceId),
      DeleteConversation: (conversationId) => call<void>("DeleteConversation", conversationId),
      SetPeerRemark: (deviceId, remarkName) => call<PeerSnapshot>("SetPeerRemark", deviceId, remarkName),
      SetPeerPinned: (deviceId, pinned) => call<PeerSnapshot>("SetPeerPinned", deviceId, pinned),
      MarkConversationRead: (conversationId) =>
        call<ConversationSnapshot>("MarkConversationRead", conversationId),
      GetSettings: () => call<SettingsSnapshot>("GetSettings"),
      UpdateSettings: (settings) => call<SettingsSnapshot>("UpdateSettings", settings),
      GetAppInfo: () => call<AppInfoSnapshot>("GetAppInfo"),
      GetUpdateStatus: () => call<UpdateStatusSnapshot>("GetUpdateStatus"),
      CheckForUpdate: () => call<UpdateStatusSnapshot>("CheckForUpdate"),
      DownloadUpdate: () => call<UpdateStatusSnapshot>("DownloadUpdate"),
      ApplyUpdate: () => call<void>("ApplyUpdate"),
      CancelUpdate: () => call<boolean>("CancelUpdate"),
      OpenReleasePage: () => call<void>("OpenReleasePage"),
      ReplayEvents: (afterSeq) => call<AgentEvent[]>("ReplayEvents", afterSeq),
      UiReady: () => call<void>("UiReady"),
    },
    eventsOn: (eventName, callback) =>
      runtime.Events.On(eventName, (event) => {
        if (isAgentEvent(event.data)) {
          callback(event.data);
        }
      }),
    eventsOff: (eventName) => runtime.Events.Off(eventName),
  });
}

export function isAgentEvent(value: unknown): value is AgentEvent {
  if (!value || typeof value !== "object") {
    return false;
  }
  const event = value as { eventSeq?: unknown; kind?: unknown };
  return typeof event.eventSeq === "number" && typeof event.kind === "string";
}

function requireWails3Runtime(): Wails3Runtime {
  const runtime = readWails3Runtime();
  if (!runtime) {
    throw new Error("wails3 bindings not available");
  }
  return runtime;
}

function readWails3Runtime(): Wails3Runtime | undefined {
  if (typeof window === "undefined") {
    return undefined;
  }
  const runtime = (window as Wails3Window).wails;
  if (!runtime || typeof runtime.Call?.ByName !== "function" || typeof runtime.Events?.On !== "function") {
    return undefined;
  }
  return runtime;
}
