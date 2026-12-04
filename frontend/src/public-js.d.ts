declare module "*/floatball-status.js" {
  export type BallConversationState = {
    conversationId: string;
    unreadCount?: number;
  };

  export type BallPeer = {
    deviceId: string;
    online?: boolean;
  };

  export type BallTransfer = {
    transferId: string;
    active?: boolean;
    progressPercent?: number;
    bytesTransferred?: number;
    fileSize?: number;
  };

  export type BallState = {
    peers: Map<string, BallPeer>;
    transfers: Map<string, BallTransfer>;
    conversations: Map<string, BallConversationState>;
    seenMessageIds: Set<string>;
  };

  export type BallStatus = {
    mode: "transfer" | "unread" | "online" | "idle";
    percent: number;
    onlineCount: number;
    unreadCount: number;
  };

  export function createBallState(): BallState;
  export function applyBallEvent(
    state: BallState,
    event: { kind?: string; payload?: Record<string, unknown> },
  ): void;
  export function resolveBallStatus(state: BallState): BallStatus;
}
