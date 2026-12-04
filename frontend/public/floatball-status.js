export function createBallState() {
  return {
    peers: new Map(),
    transfers: new Map(),
    conversations: new Map(),
    seenMessageIds: new Set(),
  };
}

export function applyBallEvent(state, event) {
  if (!state || !event || typeof event !== 'object' || typeof event.kind !== 'string') {
    return;
  }
  const payload = event.payload;
  if (!payload || typeof payload !== 'object') {
    return;
  }

  switch (event.kind) {
    case 'peer.updated':
      state.peers.set(payload.deviceId, payload);
      break;
    case 'peer.removed':
      state.peers.delete(payload.deviceId);
      break;
    case 'transfer.updated':
      state.transfers.set(payload.transferId, payload);
      break;
    case 'message.upserted': {
      if (payload.direction !== 'incoming' || !payload.messageId || !payload.conversationId) {
        break;
      }
      if (state.seenMessageIds.has(payload.messageId)) {
        break;
      }
      state.seenMessageIds.add(payload.messageId);
      const conversation = state.conversations.get(payload.conversationId) || {
        conversationId: payload.conversationId,
      };
      conversation.unreadCount = (conversation.unreadCount || 0) + 1;
      state.conversations.set(payload.conversationId, conversation);
      break;
    }
    case 'conversation.updated':
      state.conversations.set(payload.conversationId, payload);
      break;
    case 'conversation.removed':
      state.conversations.delete(payload.conversationId);
      break;
    default:
      break;
  }
}

export function resolveBallStatus(state) {
  let onlineCount = 0;
  for (const peer of state.peers.values()) {
    if (peer && peer.online) {
      onlineCount += 1;
    }
  }

  let unreadCount = 0;
  for (const conversation of state.conversations.values()) {
    const count = conversation && conversation.unreadCount;
    if (typeof count === 'number' && count > 0) {
      unreadCount += count;
    }
  }

  let hasActiveTransfer = false;
  let percent = 0;
  for (const transfer of state.transfers.values()) {
    if (!transfer || !transfer.active) {
      continue;
    }
    hasActiveTransfer = true;
    const current = resolveTransferPercent(transfer);
    if (current > percent) {
      percent = current;
    }
  }
  if (hasActiveTransfer) {
    return {
      mode: 'transfer',
      percent: Math.min(99, Math.round(percent)),
      onlineCount,
      unreadCount,
    };
  }

  if (unreadCount > 0) {
    return { mode: 'unread', percent: 0, onlineCount, unreadCount };
  }

  if (onlineCount > 0) {
    return { mode: 'online', percent: 0, onlineCount, unreadCount };
  }
  return { mode: 'idle', percent: 0, onlineCount, unreadCount };
}

function resolveTransferPercent(transfer) {
  if (typeof transfer.progressPercent === 'number' && Number.isFinite(transfer.progressPercent)) {
    return transfer.progressPercent;
  }
  if (transfer.fileSize > 0 && Number.isFinite(transfer.bytesTransferred)) {
    return (transfer.bytesTransferred / transfer.fileSize) * 100;
  }
  return 0;
}
