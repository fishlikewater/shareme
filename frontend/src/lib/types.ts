type LooseString = string & {};

export type MessageDirection = "incoming" | "outgoing" | LooseString;
export type MessageKind = "text" | "file" | LooseString;
export type MessageStatus = "sending" | "sent" | "failed" | "done" | LooseString;
export type TransferState =
  | "preparing"
  | "sending"
  | "receiving"
  | "received"
  | "sent"
  | "done"
  | "failed"
  | "fallback_pending"
  | "fallback_transferring"
  | LooseString;

export type HealthSnapshot = {
  status: "ok" | "degraded" | "error" | string;
  discovery: string;
  localAPIReady: boolean;
  agentPort?: number;
  issues?: string[];
};

export type PeerSnapshot = {
  deviceId: string;
  deviceName: string;
  remarkName?: string;
  pinned?: boolean;
  trusted: boolean;
  online: boolean;
  reachable: boolean;
  agentTcpPort?: number;
  protocolVersion?: string;
  compatible?: boolean;
  lastKnownAddr?: string;
};

export type PairingSnapshot = {
  pairingId: string;
  peerDeviceId: string;
  peerDeviceName: string;
  shortCode: string;
  status: string;
  expiresAt?: string;
  initiator?: boolean;
  localAccepted?: boolean;
  peerFingerprint?: string;
  localFingerprint?: string;
};

export type ConversationSnapshot = {
  conversationId: string;
  peerDeviceId: string;
  peerDeviceName: string;
  name?: string;
  updatedAt?: string;
  unreadCount?: number;
  lastReadAt?: string;
  hasMoreHistory?: boolean;
  nextCursor?: string;
};

export type MessageSnapshot = {
  messageId: string;
  conversationId: string;
  peerDeviceId?: string;
  direction: MessageDirection;
  kind: MessageKind;
  body: string;
  status: MessageStatus;
  createdAt: string;
  filePath?: string;
  fileExists?: boolean;
};

export type TransferSnapshot = {
  transferId: string;
  messageId: string;
  fileName: string;
  fileSize: number;
  state: TransferState;
  createdAt: string;
  direction: MessageDirection;
  bytesTransferred: number;
  progressPercent: number;
  rateBytesPerSec: number;
  etaSeconds: number | null;
  active: boolean;
};

export type LocalFileSnapshot = {
  localFileId: string;
  displayName: string;
  size: number;
  acceleratedEligible: boolean;
};

export type SettingsSnapshot = {
  deviceName: string;
  downloadDir: string;
  maxAutoAcceptFileMB: number;
};

export type AppInfoSnapshot = {
  version: string;
};

export type UpdatePhase =
  | "idle"
  | "checking"
  | "up-to-date"
  | "available"
  | "downloading"
  | "ready"
  | "error"
  | "unsupported"
  | LooseString;

export type UpdateStatusSnapshot = {
  phase: UpdatePhase;
  currentVersion: string;
  latestVersion: string;
  releaseNotes: string;
  releaseUrl: string;
  progress: number;
  error: string;
  checkedAt: string;
};

export type BootstrapSnapshot = {
  localDeviceName: string;
  health: HealthSnapshot;
  peers: PeerSnapshot[];
  pairings: PairingSnapshot[];
  conversations: ConversationSnapshot[];
  messages: MessageSnapshot[];
  transfers: TransferSnapshot[];
  eventSeq?: number;
};

export type MessageHistoryPage = {
  conversationId: string;
  messages: MessageSnapshot[];
  hasMore: boolean;
  nextCursor?: string;
};

export type MessageSearchHit = {
  message: MessageSnapshot;
  cursor: string;
};

export type MessageSearchPage = {
  hits: MessageSearchHit[];
};

export type AgentEvent = {
  eventSeq: number;
  kind:
    | "health.updated"
    | "peer.updated"
    | "peer.removed"
    | "pairing.updated"
    | "message.upserted"
    | "transfer.updated"
    | "conversation.updated"
    | "conversation.removed"
    | string;
  payload: Record<string, unknown>;
};

export type PeerSummary = PeerSnapshot & {
  pairing?: PairingSnapshot;
  lastMessagePreview?: string;
  lastMessageAt?: string;
};

export type ConversationMessage = MessageSnapshot & {
  transfer?: TransferSnapshot;
};
