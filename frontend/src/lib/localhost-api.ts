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

type LocalhostApiDependencies = {
  origin?: string;
  fetchFn?: typeof fetch;
  createEventSource?: (url: string) => EventSource;
  pickFile?: () => Promise<File>;
};

export function createLocalhostApiClient(dependencies: LocalhostApiDependencies = {}): LocalApi {
  const origin = resolveOrigin(dependencies.origin);
  const fetchFn = dependencies.fetchFn ?? fetch;
  const createEventSource = dependencies.createEventSource ?? ((url) => new EventSource(url));
  const pickFile = dependencies.pickFile ?? pickBrowserFile;

  return {
    bootstrap: () => requestJson<BootstrapSnapshot>(fetchFn, origin, "/api/bootstrap"),
    startPairing: (peerDeviceId) =>
      requestJson<PairingSnapshot>(fetchFn, origin, "/api/pairings", {
        method: "POST",
        body: JSON.stringify({ peerDeviceId }),
      }),
    confirmPairing: (pairingId) =>
      requestJson<PairingSnapshot>(fetchFn, origin, `/api/pairings/${pairingId}/confirm`, {
        method: "POST",
      }),
    addPeerByAddress: (address) =>
      requestJson<PeerSnapshot>(fetchFn, origin, "/api/peers/manual", {
        method: "POST",
        body: JSON.stringify({ address }),
      }),
    acceptPairing: (pairingId) =>
      requestJson<PairingSnapshot>(fetchFn, origin, `/api/pairings/${pairingId}/accept`, {
        method: "POST",
      }),
    rejectPairing: (pairingId) =>
      requestJson<PairingSnapshot>(fetchFn, origin, `/api/pairings/${pairingId}/reject`, {
        method: "POST",
      }),
    createConversation: (peerDeviceId, name) =>
      requestJson<ConversationSnapshot>(fetchFn, origin, "/api/conversations", {
        method: "POST",
        body: JSON.stringify({ peerDeviceId, name }),
      }),
    setConversationName: (conversationId, name) =>
      requestJson<ConversationSnapshot>(fetchFn, origin, `/api/conversations/${conversationId}/name`, {
        method: "POST",
        body: JSON.stringify({ name }),
      }),
    sendText: (conversationId, body) =>
      requestJson<MessageSnapshot>(fetchFn, origin, `/api/conversations/${conversationId}/messages/text`, {
        method: "POST",
        body: JSON.stringify({ body }),
      }),
    async sendFile(conversationId, file) {
      const selectedFile = file ?? (await pickFile());
      const form = new FormData();
      form.set("fileSize", String(selectedFile.size));
      form.set("file", selectedFile, selectedFile.name);
      return requestForm<TransferSnapshot>(
        fetchFn,
        origin,
        `/api/conversations/${conversationId}/transfers/browser-upload`,
        form,
      );
    },
    pickLocalFile: () =>
      requestJson<LocalFileSnapshot>(fetchFn, origin, "/api/local-files/pick", {
        method: "POST",
      }),
    sendAcceleratedFile: (conversationId, localFileId) =>
      requestJson<TransferSnapshot>(
        fetchFn,
        origin,
        `/api/conversations/${conversationId}/transfers/accelerated`,
        {
          method: "POST",
          body: JSON.stringify({ localFileId }),
        },
      ),
    removeMessage: (messageId) =>
      fetchFn(joinURL(origin, `/api/messages/${messageId}`), { method: "DELETE" }).then((r) => {
        if (!r.ok) {
          throw new Error(`delete failed: ${r.status}`);
        }
      }),
    removeMessages: (conversationId, messageIds) =>
      requestJson<ConversationSnapshot>(
        fetchFn,
        origin,
        `/api/conversations/${conversationId}/messages/delete`,
        {
          method: "POST",
          body: JSON.stringify({ messageIds }),
        },
      ),
    deletePeer: (deviceId) =>
      requestNoContent(fetchFn, origin, `/api/peers/${deviceId}`, { method: "DELETE" }),
    deleteConversation: (conversationId) =>
      requestNoContent(fetchFn, origin, `/api/conversations/${conversationId}`, { method: "DELETE" }),
    setPeerRemark: (deviceId, remarkName) =>
      requestJson<PeerSnapshot>(fetchFn, origin, `/api/peers/${deviceId}/remark`, {
        method: "POST",
        body: JSON.stringify({ remarkName }),
      }),
    setPeerPinned: (deviceId, pinned) =>
      requestJson<PeerSnapshot>(fetchFn, origin, `/api/peers/${deviceId}/pinned`, {
        method: "POST",
        body: JSON.stringify({ pinned }),
      }),
    markConversationRead: (conversationId) =>
      requestJson<ConversationSnapshot>(fetchFn, origin, `/api/conversations/${conversationId}/read`, {
        method: "POST",
      }),
    getSettings: () => requestJson<SettingsSnapshot>(fetchFn, origin, "/api/settings"),
    updateSettings: (settings) =>
      requestJson<SettingsSnapshot>(fetchFn, origin, "/api/settings", {
        method: "POST",
        body: JSON.stringify(settings),
      }),
    getAppInfo: () => Promise.resolve<AppInfoSnapshot>({ version: "web" }),
    getUpdateStatus: () => Promise.resolve(unsupportedUpdateStatus()),
    checkForUpdate: () => Promise.resolve(unsupportedUpdateStatus()),
    downloadUpdate: () => Promise.resolve(unsupportedUpdateStatus()),
    applyUpdate: () => Promise.reject(new Error("在线更新仅在桌面版可用")),
    cancelUpdate: () => Promise.resolve(false),
    openReleasePage: () => Promise.reject(new Error("在线更新仅在桌面版可用")),
    searchMessages: (conversationId, query) =>
      requestJson<MessageSearchPage>(
        fetchFn,
        origin,
        `/api/conversations/${conversationId}/messages/search?q=${encodeURIComponent(query)}`,
      ),
    listMessageHistoryEndingAt: (conversationId, endingAtCursor) =>
      requestJson<MessageHistoryPage>(
        fetchFn,
        origin,
        `/api/conversations/${conversationId}/messages?endingAtCursor=${encodeURIComponent(endingAtCursor)}`,
      ),
    listMessageHistory: (conversationId, beforeCursor) =>
      requestJson<MessageHistoryPage>(
        fetchFn,
        origin,
        beforeCursor
          ? `/api/conversations/${conversationId}/messages?beforeCursor=${encodeURIComponent(beforeCursor)}`
          : `/api/conversations/${conversationId}/messages`,
      ),
    subscribeEvents({ lastEventSeq = 0, onEvent }) {
      let cursor = lastEventSeq;
      let closed = false;
      let source = open(cursor);

      function open(afterSeq: number): EventSource {
        const url = new URL("/api/events/stream", origin);
        url.searchParams.set("afterSeq", String(afterSeq));

        const nextSource = createEventSource(url.toString());
        nextSource.onmessage = (event) => {
          const payload = JSON.parse(event.data) as AgentEvent;
          if (payload.eventSeq <= cursor) {
            return;
          }
          cursor = payload.eventSeq;
          onEvent(payload);
        };
        return nextSource;
      }

      return {
        close() {
          closed = true;
          source.close();
        },
        reconnect() {
          if (closed) {
            return;
          }
          source.close();
          source = open(cursor);
        },
      };
    },
  };
}

function resolveOrigin(origin?: string): string {
  if (origin) {
    return origin;
  }
  if (typeof window === "undefined") {
    throw new Error("localhost api origin not available");
  }
  return window.location.origin;
}

function unsupportedUpdateStatus(): UpdateStatusSnapshot {
  return {
    phase: "unsupported",
    currentVersion: "",
    latestVersion: "",
    releaseNotes: "",
    releaseUrl: "",
    progress: 0,
    error: "",
    checkedAt: "",
  };
}

async function requestJson<T>(
  fetchFn: typeof fetch,
  origin: string,
  path: string,
  init: RequestInit = {},
): Promise<T> {
  const response = await fetchFn(joinURL(origin, path), {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...(init.headers ?? {}),
    },
  });
  if (!response.ok) {
    throw new Error(await response.text());
  }
  return (await response.json()) as T;
}

async function requestForm<T>(fetchFn: typeof fetch, origin: string, path: string, body: FormData): Promise<T> {
  const response = await fetchFn(joinURL(origin, path), {
    method: "POST",
    body,
  });
  if (!response.ok) {
    throw new Error(await response.text());
  }
  return (await response.json()) as T;
}

async function requestNoContent(
  fetchFn: typeof fetch,
  origin: string,
  path: string,
  init: RequestInit,
): Promise<void> {
  const response = await fetchFn(joinURL(origin, path), init);
  if (!response.ok) {
    throw new Error(await response.text());
  }
}

function joinURL(origin: string, path: string): string {
  return new URL(path, ensureTrailingSlash(origin)).toString();
}

function ensureTrailingSlash(value: string): string {
  return value.endsWith("/") ? value : `${value}/`;
}

async function pickBrowserFile(): Promise<File> {
  if (typeof document === "undefined") {
    throw new Error("browser file picker not available");
  }

  const input = document.createElement("input");
  input.type = "file";
  input.multiple = false;

  return new Promise<File>((resolve, reject) => {
    input.addEventListener(
      "change",
      () => {
        const file = input.files?.[0];
        if (!file) {
          reject(new Error("file selection cancelled"));
          return;
        }
        resolve(file);
      },
      { once: true },
    );
    input.click();
  });
}
