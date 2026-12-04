import type { LocalApi } from "./api";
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

const DESKTOP_EVENT_NAME = "shareme:event";

export type DesktopCommands = {
  Bootstrap: () => Promise<BootstrapSnapshot>;
  StartPairing: (peerDeviceId: string) => Promise<PairingSnapshot>;
  ConfirmPairing: (pairingId: string) => Promise<PairingSnapshot>;
  AcceptPairing: (pairingId: string) => Promise<PairingSnapshot>;
  RejectPairing: (pairingId: string) => Promise<PairingSnapshot>;
  AddPeerByAddress: (address: string) => Promise<PeerSnapshot>;
  CreateConversation: (peerDeviceId: string, name: string) => Promise<ConversationSnapshot>;
  SetConversationName: (conversationId: string, name: string) => Promise<ConversationSnapshot>;
  SendText: (conversationId: string, body: string) => Promise<MessageSnapshot>;
  SendFile: (conversationId: string) => Promise<TransferSnapshot>;
  SendFilePath?: (conversationId: string, path: string) => Promise<TransferSnapshot>;
  PickLocalFile: () => Promise<LocalFileSnapshot>;
  SendAcceleratedFile: (conversationId: string, localFileId: string) => Promise<TransferSnapshot>;
  RemoveMessage: (messageId: string) => Promise<void>;
  RemoveMessages: (conversationId: string, messageIds: string[]) => Promise<ConversationSnapshot>;
  ListMessageHistory: (conversationId: string, beforeCursor?: string) => Promise<MessageHistoryPage>;
  ListMessageHistoryEndingAt: (conversationId: string, endingAtCursor: string) => Promise<MessageHistoryPage>;
  SearchMessages: (conversationId: string, query: string) => Promise<MessageSearchPage>;
  DeletePeer: (deviceId: string) => Promise<void>;
  DeleteConversation: (conversationId: string) => Promise<void>;
  SetPeerRemark: (deviceId: string, remarkName: string) => Promise<PeerSnapshot>;
  SetPeerPinned: (deviceId: string, pinned: boolean) => Promise<PeerSnapshot>;
  MarkConversationRead: (conversationId: string) => Promise<ConversationSnapshot>;
  GetSettings: () => Promise<SettingsSnapshot>;
  UpdateSettings: (settings: SettingsSnapshot) => Promise<SettingsSnapshot>;
  GetAppInfo?: () => Promise<AppInfoSnapshot>;
  GetUpdateStatus?: () => Promise<UpdateStatusSnapshot>;
  CheckForUpdate?: () => Promise<UpdateStatusSnapshot>;
  DownloadUpdate?: () => Promise<UpdateStatusSnapshot>;
  ApplyUpdate?: () => Promise<void>;
  CancelUpdate?: () => Promise<boolean>;
  OpenReleasePage?: () => Promise<void>;
  ReplayEvents?: (afterSeq: number) => Promise<AgentEvent[]>;
  UiReady?: () => Promise<void>;
};

type EventsOn = (eventName: string, callback: (event: AgentEvent) => void) => (() => void) | void;
type EventsOff = (eventName: string) => void;

type DesktopApiDependencies = {
  commands?: DesktopCommands;
  eventsOn?: EventsOn;
  eventsOff?: EventsOff;
};

type DesktopWindow = Window & {
  go?: {
    main?: {
      DesktopApp?: DesktopCommands;
    };
  };
  runtime?: {
    EventsOn?: EventsOn;
    EventsOff?: EventsOff;
  };
};

export function createDesktopApiClient(dependencies: DesktopApiDependencies = {}): LocalApi {
  const commands = dependencies.commands ?? resolveDesktopCommands();
  const eventsOn = dependencies.eventsOn ?? resolveDesktopEventsOn();
  const eventsOff = dependencies.eventsOff ?? resolveDesktopEventsOff();

  return {
    bootstrap: () => commands.Bootstrap(),
    startPairing: (peerDeviceId) => commands.StartPairing(peerDeviceId),
    confirmPairing: (pairingId) => commands.ConfirmPairing(pairingId),
    acceptPairing: (pairingId) => commands.AcceptPairing(pairingId),
    rejectPairing: (pairingId) => commands.RejectPairing(pairingId),
    addPeerByAddress: (address) => commands.AddPeerByAddress(address),
    createConversation: (peerDeviceId, name) => commands.CreateConversation(peerDeviceId, name),
    setConversationName: (conversationId, name) => commands.SetConversationName(conversationId, name),
    sendText: (conversationId, body) => commands.SendText(conversationId, body),
    sendFile: (conversationId) => commands.SendFile(conversationId),
    sendFilePath: commands.SendFilePath
      ? (conversationId, path) => commands.SendFilePath!(conversationId, path)
      : undefined,
    pickLocalFile: () => commands.PickLocalFile(),
    sendAcceleratedFile: (conversationId, localFileId) =>
      commands.SendAcceleratedFile(conversationId, localFileId),
    removeMessage: (messageId) => commands.RemoveMessage(messageId),
    removeMessages: (conversationId, messageIds) => commands.RemoveMessages(conversationId, messageIds),
    listMessageHistory: (conversationId, beforeCursor) => commands.ListMessageHistory(conversationId, beforeCursor),
    listMessageHistoryEndingAt: (conversationId, endingAtCursor) =>
      commands.ListMessageHistoryEndingAt(conversationId, endingAtCursor),
    searchMessages: (conversationId, query) => commands.SearchMessages(conversationId, query),
    deletePeer: (deviceId) => commands.DeletePeer(deviceId),
    deleteConversation: (conversationId) => commands.DeleteConversation(conversationId),
    setPeerRemark: (deviceId, remarkName) => commands.SetPeerRemark(deviceId, remarkName),
    setPeerPinned: (deviceId, pinned) => commands.SetPeerPinned(deviceId, pinned),
    markConversationRead: (conversationId) => commands.MarkConversationRead(conversationId),
    getSettings: () => commands.GetSettings(),
    updateSettings: (settings) => commands.UpdateSettings(settings),
    getAppInfo: commands.GetAppInfo ? () => commands.GetAppInfo!() : undefined,
    getUpdateStatus: commands.GetUpdateStatus ? () => commands.GetUpdateStatus!() : undefined,
    checkForUpdate: commands.CheckForUpdate ? () => commands.CheckForUpdate!() : undefined,
    downloadUpdate: commands.DownloadUpdate ? () => commands.DownloadUpdate!() : undefined,
    applyUpdate: commands.ApplyUpdate ? () => commands.ApplyUpdate!() : undefined,
    cancelUpdate: commands.CancelUpdate ? () => commands.CancelUpdate!() : undefined,
    openReleasePage: commands.OpenReleasePage ? () => commands.OpenReleasePage!() : undefined,
    notifyUiReady: commands.UiReady ? () => commands.UiReady!() : undefined,
    subscribeEvents({ lastEventSeq = 0, onEvent }) {
      let cursor = lastEventSeq;
      let closed = false;
      let liveMode = false;
      const queuedEvents: AgentEvent[] = [];
      const unsubscribe = eventsOn(DESKTOP_EVENT_NAME, (event) => {
        if (closed) {
          return;
        }
        if (!liveMode) {
          queuedEvents.push(event);
          return;
        }
        deliverEvent(event);
      });

      void replayDesktopEvents(commands, cursor)
        .then((events) => {
          if (closed) {
            return;
          }
          for (const event of sortEvents(events)) {
            deliverEvent(event);
          }
        })
        .finally(() => {
          if (closed) {
            return;
          }
          liveMode = true;
          for (const event of sortEvents(queuedEvents.splice(0))) {
            deliverEvent(event);
          }
        });

      function deliverEvent(event: AgentEvent) {
        if (event.eventSeq <= cursor) {
          return;
        }
        cursor = event.eventSeq;
        onEvent(event);
      }

      return {
        close() {
          closed = true;
          if (typeof unsubscribe === "function") {
            unsubscribe();
          }
          eventsOff(DESKTOP_EVENT_NAME);
        },
        reconnect() {},
      };
    },
  };
}

export function hasDesktopApiBindings(): boolean {
  return tryResolveDesktopCommands() !== undefined && tryResolveDesktopEventsOn() !== undefined;
}

async function replayDesktopEvents(commands: DesktopCommands, afterSeq: number): Promise<AgentEvent[]> {
  if (typeof commands.ReplayEvents !== "function") {
    return [];
  }
  return commands.ReplayEvents(afterSeq);
}

function sortEvents(events: AgentEvent[]): AgentEvent[] {
  return [...events].sort((left, right) => left.eventSeq - right.eventSeq);
}

function resolveDesktopCommands(): DesktopCommands {
  const commands = tryResolveDesktopCommands();
  if (!commands) {
    throw new Error("desktop api commands not available");
  }
  return commands;
}

function resolveDesktopEventsOn(): EventsOn {
  const eventsOn = tryResolveDesktopEventsOn();
  if (!eventsOn) {
    throw new Error("desktop event bridge not available");
  }
  return eventsOn;
}

function resolveDesktopEventsOff(): EventsOff {
  return tryResolveDesktopEventsOff() ?? (() => {});
}

function tryResolveDesktopCommands(): DesktopCommands | undefined {
  const desktopWindow = readDesktopWindow();
  return desktopWindow?.go?.main?.DesktopApp;
}

function tryResolveDesktopEventsOn(): EventsOn | undefined {
  const desktopWindow = readDesktopWindow();
  return desktopWindow?.runtime?.EventsOn;
}

function tryResolveDesktopEventsOff(): EventsOff | undefined {
  const desktopWindow = readDesktopWindow();
  return desktopWindow?.runtime?.EventsOff;
}

function readDesktopWindow(): DesktopWindow | undefined {
  if (typeof window === "undefined") {
    return undefined;
  }
  return window as DesktopWindow;
}
