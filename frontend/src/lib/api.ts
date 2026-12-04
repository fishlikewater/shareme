import { createDesktopApiClient, hasDesktopApiBindings } from "./desktop-api";
import { createLocalhostApiClient } from "./localhost-api";
import { createWails3ApiClient, hasWails3Bindings } from "./wails3-api";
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

export interface EventSubscription {
  close: () => void;
  reconnect: () => void;
}

export interface LocalApi {
  bootstrap: () => Promise<BootstrapSnapshot>;
  startPairing: (peerDeviceId: string) => Promise<PairingSnapshot>;
  confirmPairing: (pairingId: string) => Promise<PairingSnapshot>;
  acceptPairing: (pairingId: string) => Promise<PairingSnapshot>;
  rejectPairing: (pairingId: string) => Promise<PairingSnapshot>;
  addPeerByAddress: (address: string) => Promise<PeerSnapshot>;
  createConversation: (peerDeviceId: string, name: string) => Promise<ConversationSnapshot>;
  setConversationName: (conversationId: string, name: string) => Promise<ConversationSnapshot>;
  sendText: (conversationId: string, body: string) => Promise<MessageSnapshot>;
  sendFile: (conversationId: string, file?: File) => Promise<TransferSnapshot>;
  sendFilePath?: (conversationId: string, path: string) => Promise<TransferSnapshot>;
  pickLocalFile: () => Promise<LocalFileSnapshot>;
  sendAcceleratedFile: (conversationId: string, localFileId: string) => Promise<TransferSnapshot>;
  listMessageHistory: (conversationId: string, beforeCursor?: string) => Promise<MessageHistoryPage>;
  listMessageHistoryEndingAt: (conversationId: string, endingAtCursor: string) => Promise<MessageHistoryPage>;
  searchMessages: (conversationId: string, query: string) => Promise<MessageSearchPage>;
  removeMessage: (messageId: string) => Promise<void>;
  removeMessages: (conversationId: string, messageIds: string[]) => Promise<ConversationSnapshot>;
  deletePeer: (deviceId: string) => Promise<void>;
  deleteConversation: (conversationId: string) => Promise<void>;
  setPeerRemark: (deviceId: string, remarkName: string) => Promise<PeerSnapshot>;
  setPeerPinned: (deviceId: string, pinned: boolean) => Promise<PeerSnapshot>;
  markConversationRead: (conversationId: string) => Promise<ConversationSnapshot>;
  getSettings: () => Promise<SettingsSnapshot>;
  updateSettings: (settings: SettingsSnapshot) => Promise<SettingsSnapshot>;
  getAppInfo?: () => Promise<AppInfoSnapshot>;
  getUpdateStatus?: () => Promise<UpdateStatusSnapshot>;
  checkForUpdate?: () => Promise<UpdateStatusSnapshot>;
  downloadUpdate?: () => Promise<UpdateStatusSnapshot>;
  applyUpdate?: () => Promise<void>;
  cancelUpdate?: () => Promise<boolean>;
  openReleasePage?: () => Promise<void>;
  subscribeEvents: (options: {
    lastEventSeq?: number;
    onEvent: (event: AgentEvent) => void;
  }) => EventSubscription;
  notifyUiReady?: () => Promise<void>;
}

export function createDefaultLocalApi(): LocalApi {
  if (hasWails3Bindings()) {
    return createWails3ApiClient();
  }
  if (hasDesktopApiBindings()) {
    return createDesktopApiClient();
  }
  if (isLoopbackBrowser()) {
    return createLocalhostApiClient({
      origin: window.location.origin,
    });
  }
  throw new Error("local api bindings not available");
}

function isLoopbackBrowser(): boolean {
  if (typeof window === "undefined") {
    return false;
  }

  return new Set(["localhost", "127.0.0.1", "[::1]"]).has(window.location.hostname);
}
