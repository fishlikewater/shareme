import type {
  AgentEvent,
  BootstrapSnapshot,
  ConversationMessage,
  ConversationSnapshot,
  MessageSnapshot,
  PairingSnapshot,
  PeerSnapshot,
  PeerSummary,
  TransferSnapshot,
} from "./types";

export type PeerListItem = PeerSummary & {
  unreadCount: number;
  lastReadAt?: string;
};

export type ConversationListItem = ConversationSnapshot & {
  peer?: PeerSnapshot;
  lastMessagePreview?: string;
  lastMessageAt?: string;
};

export function applyAgentEvent(
  current: BootstrapSnapshot | null,
  event: AgentEvent,
): BootstrapSnapshot | null {
  if (!current) {
    return current;
  }

  if (event.kind === "health.updated") {
    return {
      ...current,
      health: {
        ...current.health,
        ...(event.payload as Partial<BootstrapSnapshot["health"]>),
      },
      eventSeq: event.eventSeq,
    };
  }

  if (event.kind === "peer.updated") {
    return {
      ...upsertPeer(current, event.payload as Partial<PeerSnapshot> & { deviceId: string }),
      eventSeq: event.eventSeq,
    };
  }

  if (event.kind === "peer.removed") {
    const { deviceId } = event.payload as { deviceId?: string };
    if (!deviceId) {
      return withEventSeq(current, event.eventSeq);
    }
    return { ...removePeerFromSnapshot(current, deviceId), eventSeq: event.eventSeq };
  }

  if (event.kind === "pairing.updated") {
    return {
      ...upsertPairing(current, event.payload as PairingSnapshot),
      eventSeq: event.eventSeq,
    };
  }

  if (event.kind === "message.upserted") {
    const message = event.payload as MessageSnapshot;
    const isNewMessage = !current.messages.some((item) => item.messageId === message.messageId);
    let next = current;
    const conversationKnown = current.conversations.some(
      (conversation) => conversation.conversationId === message.conversationId,
    );
    if (!conversationKnown && message.peerDeviceId) {
      next = ensureConversation(next, message.peerDeviceId, message.conversationId);
    }
    if (isNewMessage && message.direction === "incoming") {
      next = incrementUnread(next, message.conversationId);
    }
    next = upsertMessage(next, message);
    return { ...next, eventSeq: event.eventSeq };
  }

  if (event.kind === "conversation.updated") {
    const conversation = event.payload as ConversationSnapshot;
    if (!conversation.conversationId) {
      return withEventSeq(current, event.eventSeq);
    }
    return { ...upsertConversation(current, conversation), eventSeq: event.eventSeq };
  }

  if (event.kind === "conversation.removed") {
    const { conversationId } = event.payload as { conversationId?: string };
    if (!conversationId) {
      return withEventSeq(current, event.eventSeq);
    }
    return { ...removeConversationFromSnapshot(current, conversationId), eventSeq: event.eventSeq };
  }

  if (event.kind === "transfer.updated") {
    return {
      ...upsertTransfer(current, event.payload as TransferSnapshot),
      eventSeq: event.eventSeq,
    };
  }

  return withEventSeq(current, event.eventSeq);
}

export function buildPeerSummaries(snapshot: BootstrapSnapshot): PeerListItem[] {
  const latestMessages = latestMessageByConversation(snapshot.messages);

  const conversationsByPeer = new Map<string, ConversationSnapshot[]>();
  for (const conversation of snapshot.conversations) {
    const current = conversationsByPeer.get(conversation.peerDeviceId) ?? [];
    current.push(conversation);
    conversationsByPeer.set(conversation.peerDeviceId, current);
  }

  const pairingsByPeer = new Map<string, PairingSnapshot>();
  for (const pairing of snapshot.pairings) {
    const current = pairingsByPeer.get(pairing.peerDeviceId);
    if (!current || pairingPriority(pairing.status) > pairingPriority(current.status)) {
      pairingsByPeer.set(pairing.peerDeviceId, pairing);
    }
  }

  return [...snapshot.peers]
    .map((peer) => {
      const conversations = conversationsByPeer.get(peer.deviceId) ?? [];
      let latestMessage: MessageSnapshot | undefined;
      let unreadCount = 0;
      let lastReadAt: string | undefined;
      for (const conversation of conversations) {
        unreadCount += conversation.unreadCount ?? 0;
        if (
          conversation.lastReadAt &&
          (!lastReadAt || compareCreatedAt(conversation.lastReadAt, lastReadAt) > 0)
        ) {
          lastReadAt = conversation.lastReadAt;
        }
        const message = latestMessages.get(conversation.conversationId);
        if (message && (!latestMessage || compareConversationMessage(latestMessage, message) < 0)) {
          latestMessage = message;
        }
      }

      return {
        ...peer,
        pairing: pairingsByPeer.get(peer.deviceId),
        lastMessagePreview: formatPeerPreview(latestMessage),
        lastMessageAt: latestMessage?.createdAt,
        unreadCount,
        lastReadAt,
      };
    })
    .sort((left, right) => {
      const pinnedGap = Number(Boolean(right.pinned)) - Number(Boolean(left.pinned));
      if (pinnedGap !== 0) {
        return pinnedGap;
      }
      const priorityGap = peerPriority(left) - peerPriority(right);
      if (priorityGap !== 0) {
        return priorityGap;
      }
      const nameGap = left.deviceName.localeCompare(right.deviceName, "zh-CN");
      if (nameGap !== 0) {
        return nameGap;
      }
      return left.deviceId.localeCompare(right.deviceId, "en");
    });
}

export function buildConversationSummaries(snapshot: BootstrapSnapshot): ConversationListItem[] {
  const latestMessages = latestMessageByConversation(snapshot.messages);
  const peersById = new Map(snapshot.peers.map((peer) => [peer.deviceId, peer]));

  return snapshot.conversations
    .map((conversation) => {
      const latestMessage = latestMessages.get(conversation.conversationId);
      return {
        ...conversation,
        peer: peersById.get(conversation.peerDeviceId),
        lastMessagePreview: formatPeerPreview(latestMessage),
        lastMessageAt: latestMessage?.createdAt,
      };
    })
    .sort((left, right) => {
      const pinnedGap =
        Number(Boolean(right.peer?.pinned)) - Number(Boolean(left.peer?.pinned));
      if (pinnedGap !== 0) {
        return pinnedGap;
      }
      const messageGap = compareRecencyDesc(left.lastMessageAt, right.lastMessageAt);
      if (messageGap !== 0) {
        return messageGap;
      }
      const updatedGap = compareRecencyDesc(left.updatedAt, right.updatedAt);
      if (updatedGap !== 0) {
        return updatedGap;
      }
      return left.conversationId.localeCompare(right.conversationId, "en");
    });
}

export function buildConversationMessages(
  snapshot: BootstrapSnapshot,
  conversationId: string,
  olderMessages: MessageSnapshot[] = [],
): ConversationMessage[] {
  if (!conversationId) {
    return [];
  }

  const transfersByMessageId = new Map<string, TransferSnapshot>();
  for (const transfer of snapshot.transfers) {
    transfersByMessageId.set(transfer.messageId, transfer);
  }

  const messagesByID = new Map<string, MessageSnapshot>();
  for (const message of olderMessages) {
    if (message.conversationId === conversationId) {
      messagesByID.set(message.messageId, message);
    }
  }
  for (const message of snapshot.messages) {
    if (message.conversationId === conversationId) {
      messagesByID.set(message.messageId, message);
    }
  }

  return [...messagesByID.values()]
    .sort(compareConversationMessage)
    .map((message) => ({
      ...message,
      transfer: transfersByMessageId.get(message.messageId),
    }));
}

export function mergeOlderMessages(
  current: MessageSnapshot[],
  incoming: MessageSnapshot[],
): MessageSnapshot[] {
  const messagesByID = new Map<string, MessageSnapshot>();
  for (const message of current) {
    messagesByID.set(message.messageId, message);
  }
  for (const message of incoming) {
    if (!messagesByID.has(message.messageId)) {
      messagesByID.set(message.messageId, message);
    }
  }
  return [...messagesByID.values()].sort(compareConversationMessage);
}

export function removeMessageFromSnapshot(snapshot: BootstrapSnapshot, messageId: string): BootstrapSnapshot {
  return removeMessagesFromSnapshot(snapshot, [messageId]);
}

export function removeMessagesFromSnapshot(
  snapshot: BootstrapSnapshot,
  messageIds: string[],
): BootstrapSnapshot {
  if (messageIds.length === 0) {
    return snapshot;
  }

  const removed = new Set(messageIds);
  const messages = snapshot.messages.filter((message) => !removed.has(message.messageId));
  const transfers = snapshot.transfers.filter((transfer) => !removed.has(transfer.messageId));

  if (messages.length === snapshot.messages.length && transfers.length === snapshot.transfers.length) {
    return snapshot;
  }

  return {
    ...snapshot,
    messages,
    transfers,
  };
}

export function removePeerFromSnapshot(snapshot: BootstrapSnapshot, deviceId: string): BootstrapSnapshot {
  const peers = snapshot.peers.filter((peer) => peer.deviceId !== deviceId);
  if (peers.length === snapshot.peers.length) {
    return snapshot;
  }

  const conversationIds = snapshot.conversations
    .filter((conversation) => conversation.peerDeviceId === deviceId)
    .map((conversation) => conversation.conversationId);

  let next: BootstrapSnapshot = { ...snapshot, peers };
  for (const conversationId of conversationIds) {
    next = removeConversationFromSnapshot(next, conversationId);
  }
  return next;
}

export function removeConversationFromSnapshot(
  snapshot: BootstrapSnapshot,
  conversationId: string,
): BootstrapSnapshot {
  const conversationExists = snapshot.conversations.some(
    (conversation) => conversation.conversationId === conversationId,
  );
  const removedMessageIds = new Set(
    snapshot.messages
      .filter((message) => message.conversationId === conversationId)
      .map((message) => message.messageId),
  );
  const messages = snapshot.messages.filter((message) => message.conversationId !== conversationId);
  const transfers = snapshot.transfers.filter((transfer) => !removedMessageIds.has(transfer.messageId));

  if (
    !conversationExists &&
    messages.length === snapshot.messages.length &&
    transfers.length === snapshot.transfers.length
  ) {
    return snapshot;
  }

  return {
    ...snapshot,
    conversations: snapshot.conversations.filter(
      (conversation) => conversation.conversationId !== conversationId,
    ),
    messages,
    transfers,
  };
}

function withEventSeq(snapshot: BootstrapSnapshot, eventSeq: number): BootstrapSnapshot {
  return {
    ...snapshot,
    eventSeq: Math.max(snapshot.eventSeq ?? 0, eventSeq),
  };
}

function incrementUnread(snapshot: BootstrapSnapshot, conversationId: string): BootstrapSnapshot {
  let changed = false;
  const conversations = snapshot.conversations.map((conversation) => {
    if (conversation.conversationId !== conversationId) {
      return conversation;
    }
    changed = true;
    return {
      ...conversation,
      unreadCount: (conversation.unreadCount ?? 0) + 1,
    };
  });

  return changed ? { ...snapshot, conversations } : snapshot;
}

function formatPeerPreview(message?: MessageSnapshot): string | undefined {
  if (!message) {
    return undefined;
  }
  if (message.kind === "file") {
    return message.direction === "incoming" ? "收到一个文件" : "发送了一个文件";
  }
  return message.body;
}

function pairingPriority(status: string): number {
  if (status === "confirmed") {
    return 3;
  }
  if (status === "pending") {
    return 2;
  }
  if (status === "failed") {
    return 1;
  }
  return 0;
}

function peerPriority(peer: PeerSummary): number {
  if (peer.trusted && peer.reachable) {
    return 0;
  }
  if (!peer.trusted && peer.reachable) {
    return 1;
  }
  if (peer.trusted) {
    return 2;
  }
  return 3;
}

function ensureConversation(
  snapshot: BootstrapSnapshot,
  peerDeviceId: string,
  conversationId: string,
): BootstrapSnapshot {
  if (
    !conversationId ||
    snapshot.conversations.some((conversation) => conversation.conversationId === conversationId)
  ) {
    return snapshot;
  }

  return {
    ...snapshot,
    conversations: [
      ...snapshot.conversations,
      {
        conversationId,
        peerDeviceId,
        peerDeviceName:
          snapshot.peers.find((peer) => peer.deviceId === peerDeviceId)?.deviceName ?? peerDeviceId,
        hasMoreHistory: false,
        nextCursor: "",
      },
    ],
  };
}

function upsertPeer(
  snapshot: BootstrapSnapshot,
  nextPeer: Partial<PeerSnapshot> & { deviceId: string },
): BootstrapSnapshot {
  const existing = snapshot.peers.find((peer) => peer.deviceId === nextPeer.deviceId);
  const peers = existing
    ? snapshot.peers.map((peer) =>
        peer.deviceId === nextPeer.deviceId ? { ...peer, ...nextPeer } : peer,
      )
    : [
        ...snapshot.peers,
        {
          deviceId: nextPeer.deviceId,
          deviceName: nextPeer.deviceName ?? nextPeer.deviceId,
          trusted: nextPeer.trusted ?? false,
          online: nextPeer.online ?? false,
          reachable: nextPeer.reachable ?? false,
          agentTcpPort: nextPeer.agentTcpPort,
          lastKnownAddr: nextPeer.lastKnownAddr,
        },
      ];

  return {
    ...snapshot,
    peers,
  };
}

function upsertPairing(snapshot: BootstrapSnapshot, pairing: PairingSnapshot): BootstrapSnapshot {
  const pairings = snapshot.pairings.some((current) => current.pairingId === pairing.pairingId)
    ? snapshot.pairings.map((current) =>
        current.pairingId === pairing.pairingId ? pairing : current,
      )
    : [...snapshot.pairings, pairing];

  return {
    ...snapshot,
    pairings,
  };
}

function upsertConversation(
  snapshot: BootstrapSnapshot,
  conversation: ConversationSnapshot,
): BootstrapSnapshot {
  const conversations = snapshot.conversations.some(
    (current) => current.conversationId === conversation.conversationId,
  )
    ? snapshot.conversations.map((current) =>
        current.conversationId === conversation.conversationId ? conversation : current,
      )
    : [...snapshot.conversations, conversation];

  return {
    ...snapshot,
    conversations,
  };
}

function upsertMessage(snapshot: BootstrapSnapshot, message: MessageSnapshot): BootstrapSnapshot {
  const messages = snapshot.messages.some((current) => current.messageId === message.messageId)
    ? snapshot.messages.map((current) =>
        current.messageId === message.messageId ? message : current,
      )
    : [...snapshot.messages, message];

  return {
    ...snapshot,
    messages,
  };
}

function upsertTransfer(snapshot: BootstrapSnapshot, transfer: TransferSnapshot): BootstrapSnapshot {
  const transfers = snapshot.transfers.some((current) => current.transferId === transfer.transferId)
    ? snapshot.transfers.map((current) =>
        current.transferId === transfer.transferId ? transfer : current,
      )
    : [...snapshot.transfers, transfer];

  return {
    ...snapshot,
    transfers,
  };
}

function latestMessageByConversation(messages: MessageSnapshot[]): Map<string, MessageSnapshot> {
  const latestMessages = new Map<string, MessageSnapshot>();
  for (const message of messages) {
    const current = latestMessages.get(message.conversationId);
    if (!current || compareConversationMessage(current, message) < 0) {
      latestMessages.set(message.conversationId, message);
    }
  }
  return latestMessages;
}

function compareRecencyDesc(left?: string, right?: string): number {
  if (left && right) {
    return compareCreatedAt(right, left);
  }
  if (left) {
    return -1;
  }
  if (right) {
    return 1;
  }
  return 0;
}

function compareCreatedAt(left: string, right: string): number {
  const leftValue = Date.parse(left);
  const rightValue = Date.parse(right);

  const leftValid = Number.isFinite(leftValue);
  const rightValid = Number.isFinite(rightValue);
  if (leftValid && rightValid) {
    return leftValue - rightValue;
  }
  return left.localeCompare(right);
}

function compareConversationMessage(left: MessageSnapshot, right: MessageSnapshot): number {
  const createdAtGap = compareCreatedAt(left.createdAt, right.createdAt);
  if (createdAtGap !== 0) {
    return createdAtGap;
  }
  return left.messageId.localeCompare(right.messageId, "en");
}
