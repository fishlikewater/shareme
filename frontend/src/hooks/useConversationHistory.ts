import { useCallback, useEffect, useMemo, useState } from "react";

import type { LocalApi } from "../lib/api";
import { buildConversationMessages, mergeOlderMessages } from "../lib/snapshot-store";
import type {
  BootstrapSnapshot,
  ConversationMessage,
  ConversationSnapshot,
  MessageSearchHit,
  MessageSnapshot,
} from "../lib/types";

export type UseConversationHistoryOptions = {
  api: LocalApi;
  conversation?: ConversationSnapshot;
  snapshot: BootstrapSnapshot | null;
};

export type ConversationHistoryState = {
  olderMessages: MessageSnapshot[];
  messages: ConversationMessage[];
  hasMore: boolean;
  nextCursor: string;
  loading: boolean;
  error?: string;
  anchored: boolean;
  highlightMessageId?: string;
  loadOlder: () => Promise<void>;
  jumpToMessage: (hit: MessageSearchHit) => Promise<void>;
  jumpToLatest: () => Promise<void>;
  removeMessage: (messageId: string) => void;
  removeMessages: (messageIds: string[]) => void;
};

type HistoryWindow = {
  conversationId: string;
  olderMessages: MessageSnapshot[];
  hasMore: boolean;
  nextCursor: string;
  loading: boolean;
  error?: string;
  anchored: boolean;
  highlightMessageId?: string;
};

export function useConversationHistory({
  api,
  conversation,
  snapshot,
}: UseConversationHistoryOptions): ConversationHistoryState {
  const conversationId = conversation?.conversationId ?? "";
  const [windowState, setWindowState] = useState<HistoryWindow>(() => createWindow(conversation));

  useEffect(() => {
    setWindowState((current) =>
      current.conversationId === conversationId ? current : createWindow(conversation),
    );
  }, [conversation, conversationId]);

  const loadOlder = useCallback(async () => {
    if (
      !conversationId ||
      windowState.conversationId !== conversationId ||
      windowState.loading ||
      !windowState.hasMore ||
      !windowState.nextCursor
    ) {
      return;
    }

    const requestConversationId = conversationId;
    const cursor = windowState.nextCursor;
    setWindowState((current) =>
      current.conversationId === requestConversationId
        ? { ...current, loading: true, error: undefined }
        : current,
    );

    try {
      const page = await api.listMessageHistory(requestConversationId, cursor);
      setWindowState((current) => {
        if (current.conversationId !== requestConversationId) {
          return current;
        }
        return {
          ...current,
          olderMessages: mergeOlderMessages(current.olderMessages, page.messages),
          hasMore: page.hasMore,
          nextCursor: page.nextCursor ?? "",
          loading: false,
        };
      });
    } catch (error) {
      setWindowState((current) =>
        current.conversationId !== requestConversationId
          ? current
          : { ...current, loading: false, error: toErrorMessage(error) },
      );
    }
  }, [api, conversationId, windowState]);

  const jumpToMessage = useCallback(
    async (hit: MessageSearchHit) => {
      if (!conversationId) {
        return;
      }

      const requestConversationId = conversationId;
      setWindowState((current) =>
        current.conversationId === requestConversationId
          ? { ...current, loading: true, error: undefined }
          : current,
      );

      try {
        const page = await api.listMessageHistoryEndingAt(requestConversationId, hit.cursor);
        setWindowState((current) => {
          if (current.conversationId !== requestConversationId) {
            return current;
          }
          return {
            ...current,
            olderMessages: page.messages,
            hasMore: page.hasMore,
            nextCursor: page.nextCursor ?? "",
            loading: false,
            anchored: true,
            highlightMessageId: hit.message.messageId,
          };
        });
      } catch (error) {
        setWindowState((current) =>
          current.conversationId !== requestConversationId
            ? current
            : { ...current, loading: false, error: toErrorMessage(error) },
        );
      }
    },
    [api, conversationId],
  );

  const jumpToLatest = useCallback(async () => {
    if (!conversationId) {
      return;
    }

    const requestConversationId = conversationId;
    setWindowState((current) =>
      current.conversationId === requestConversationId
        ? { ...current, loading: true, error: undefined }
        : current,
    );

    try {
      const page = await api.listMessageHistory(requestConversationId);
      setWindowState((current) => {
        if (current.conversationId !== requestConversationId) {
          return current;
        }
        return {
          ...current,
          olderMessages: page.messages,
          hasMore: page.hasMore,
          nextCursor: page.nextCursor ?? "",
          loading: false,
          anchored: false,
          highlightMessageId: undefined,
        };
      });
    } catch (error) {
      setWindowState((current) =>
        current.conversationId !== requestConversationId
          ? current
          : { ...current, loading: false, error: toErrorMessage(error) },
      );
    }
  }, [api, conversationId]);

  const removeMessages = useCallback((messageIds: string[]) => {
    if (messageIds.length === 0) {
      return;
    }
    const ids = new Set(messageIds);
    setWindowState((current) => {
      const olderMessages = current.olderMessages.filter(
        (message) => !ids.has(message.messageId),
      );
      return olderMessages.length === current.olderMessages.length
        ? current
        : { ...current, olderMessages };
    });
  }, []);

  const removeMessage = useCallback(
    (messageId: string) => {
      removeMessages([messageId]);
    },
    [removeMessages],
  );

  const messages = useMemo(() => {
    if (windowState.conversationId !== conversationId) {
      return [];
    }
    if (windowState.anchored) {
      return composeWindowMessages(snapshot, windowState.olderMessages);
    }
    if (!snapshot || !conversation) {
      return [];
    }
    return buildConversationMessages(snapshot, conversation.conversationId, windowState.olderMessages);
  }, [
    conversation,
    conversationId,
    snapshot,
    windowState.anchored,
    windowState.conversationId,
    windowState.olderMessages,
  ]);

  return {
    olderMessages: windowState.olderMessages,
    messages,
    hasMore: windowState.hasMore,
    nextCursor: windowState.nextCursor,
    loading: windowState.loading,
    error: windowState.error,
    anchored: windowState.anchored,
    highlightMessageId: windowState.highlightMessageId,
    loadOlder,
    jumpToMessage,
    jumpToLatest,
    removeMessage,
    removeMessages,
  };
}

function createWindow(conversation?: ConversationSnapshot): HistoryWindow {
  return {
    conversationId: conversation?.conversationId ?? "",
    olderMessages: [],
    hasMore: conversation?.hasMoreHistory ?? false,
    nextCursor: conversation?.nextCursor ?? "",
    loading: false,
    anchored: false,
  };
}

function composeWindowMessages(
  snapshot: BootstrapSnapshot | null,
  windowMessages: MessageSnapshot[],
): ConversationMessage[] {
  const transfersByMessageId = new Map(
    (snapshot?.transfers ?? []).map((transfer) => [transfer.messageId, transfer]),
  );
  return mergeOlderMessages([], windowMessages).map((message) => ({
    ...message,
    transfer: transfersByMessageId.get(message.messageId),
  }));
}

function toErrorMessage(error: unknown): string {
  return error instanceof Error ? error.message : "unknown error";
}
