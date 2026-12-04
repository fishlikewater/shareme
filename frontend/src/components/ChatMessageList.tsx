import { Fragment, useEffect, useLayoutEffect, useRef, useState } from "react";

import { FileMessageCard } from "./FileMessageCard";
import type { ConversationMessage } from "../lib/types";

type ChatMessageListProps = {
  messages: ConversationMessage[];
  historyHasMore: boolean;
  historyLoading: boolean;
  historyError?: string;
  unreadBoundaryAt?: string;
  highlightMessageId?: string;
  anchored?: boolean;
  copiedMessageId?: string;
  selectionMode?: boolean;
  selectedMessageIds?: ReadonlySet<string>;
  onToggleMessageSelection?: (messageId: string) => void;
  onCopyText: (messageId: string, body: string) => Promise<void>;
  onDeleteMessage?: (messageId: string) => Promise<void>;
  onLoadOlder: () => Promise<void>;
  onJumpToLatest?: () => Promise<void>;
};

export function ChatMessageList({
  messages,
  historyHasMore,
  historyLoading,
  historyError,
  unreadBoundaryAt,
  highlightMessageId,
  anchored = false,
  copiedMessageId,
  selectionMode = false,
  selectedMessageIds,
  onToggleMessageSelection,
  onCopyText,
  onDeleteMessage,
  onLoadOlder,
  onJumpToLatest,
}: ChatMessageListProps) {
  const listRef = useRef<HTMLDivElement>(null);
  const prependAnchorHeightRef = useRef<number | null>(null);
  const tailMessageIdRef = useRef<string>();
  const [nearBottom, setNearBottom] = useState(true);

  async function handleScroll() {
    const container = listRef.current;
    if (!container) {
      return;
    }

    const distanceToBottom =
      container.scrollHeight - container.scrollTop - container.clientHeight;
    setNearBottom(distanceToBottom <= 48);

    if (container.scrollTop > 48 || !historyHasMore || historyLoading) {
      return;
    }
    prependAnchorHeightRef.current = container.scrollHeight;
    await onLoadOlder();
  }

  useLayoutEffect(() => {
    const container = listRef.current;
    if (container) {
      container.scrollTop = container.scrollHeight;
    }
  }, []);

  useLayoutEffect(() => {
    const container = listRef.current;
    if (!container || prependAnchorHeightRef.current === null) {
      return;
    }
    const delta = container.scrollHeight - prependAnchorHeightRef.current;
    container.scrollTop += Math.max(delta, 0);
    prependAnchorHeightRef.current = null;
  }, [messages.length]);

  useLayoutEffect(() => {
    const container = listRef.current;
    if (!container || !nearBottom || prependAnchorHeightRef.current !== null) {
      return;
    }
    container.scrollTop = container.scrollHeight;
  }, [messages, nearBottom]);

  useEffect(() => {
    if (!nearBottom) {
      return;
    }
    const lastMessage = messages[messages.length - 1];
    tailMessageIdRef.current = lastMessage?.messageId;
  }, [messages, nearBottom]);

  useLayoutEffect(() => {
    if (!highlightMessageId) {
      return;
    }
    const target = listRef.current?.querySelector<HTMLElement>(
      `[data-message-id="${highlightMessageId}"]`,
    );
    target?.scrollIntoView?.({ behavior: "smooth", block: "center" });
  }, [highlightMessageId]);

  async function handleJumpToLatest() {
    setNearBottom(true);
    if (anchored && onJumpToLatest) {
      await onJumpToLatest();
    }
  }

  const tailIndex = tailMessageIdRef.current
    ? messages.findIndex((message) => message.messageId === tailMessageIdRef.current)
    : -1;
  const newMessageCount = nearBottom || tailIndex < 0 ? 0 : messages.length - tailIndex - 1;
  const showJumpButton = !nearBottom || anchored;
  const dividerIndex = findUnreadDividerIndex(messages, unreadBoundaryAt);

  return (
    <div
      ref={listRef}
      aria-label="消息列表"
      className="ms-message-list"
      data-testid="message-list"
      onScroll={() => {
        void handleScroll();
      }}
    >
      <div className="ms-message-list__status" role="status">
        {historyLoading
          ? "正在加载更早消息..."
          : historyError
            ? historyError
            : historyHasMore
              ? "继续上滑可加载更早消息"
              : messages.length > 0
                ? "已显示全部历史消息"
                : ""}
      </div>
      {messages.length === 0 ? <div className="ms-empty-card">还没有消息，先发一条试试看。</div> : null}

      {messages.map((message, index) => {
        const outgoing = message.direction === "outgoing";
        const directionLabel = outgoing ? "我发出的消息" : "收到的消息";
        const rowClass = `ms-message-row${outgoing ? " ms-message-row--outgoing" : " ms-message-row--incoming"}`;
        const highlighted = message.messageId === highlightMessageId;
        const selected = selectionMode && (selectedMessageIds?.has(message.messageId) ?? false);
        const divider =
          index === dividerIndex ? (
            <div className="ms-unread-divider" role="separator" aria-label="以下为新消息">
              以下为新消息
            </div>
          ) : null;

        if (message.kind === "file") {
          return (
            <Fragment key={message.messageId}>
              {divider}
              <div
                aria-label={directionLabel}
                className={`${rowClass}${highlighted ? " ms-message-row--highlight" : ""}`}
                data-message-id={message.messageId}
                role="group"
              >
                {selectionMode ? (
                  <MessageSelectToggle
                    messageId={message.messageId}
                    onToggle={onToggleMessageSelection}
                    selected={selected}
                  />
                ) : null}
                <FileMessageCard
                  message={message}
                  onDelete={selectionMode ? undefined : onDeleteMessage}
                  transfer={message.transfer}
                />
              </div>
            </Fragment>
          );
        }

        return (
          <Fragment key={message.messageId}>
            {divider}
            <article
              aria-label={directionLabel}
              className={`ms-message-card ${
                outgoing ? "ms-message-card--outgoing" : "ms-message-card--incoming"
              }${highlighted ? " ms-message-card--highlight" : ""}`}
              data-message-id={message.messageId}
            >
              {selectionMode ? (
                <MessageSelectToggle
                  messageId={message.messageId}
                  onToggle={onToggleMessageSelection}
                  selected={selected}
                />
              ) : null}
              <div className="ms-message-bubble">
                <p className="ms-message-body">{message.body}</p>
              </div>
              <div className="ms-message-foot">
                <span className="ms-message-time">{formatMessageTime(message.createdAt)}</span>
                {outgoing ? (
                  <span className="ms-message-state">{formatMessageState(message.status)}</span>
                ) : null}
                {selectionMode ? null : (
                  <div className="ms-message-actions">
                  <button
                    aria-label="复制消息文本"
                    className="ms-icon-button ms-message-copy-button"
                    onClick={() => {
                      void onCopyText(message.messageId, message.body);
                    }}
                    title="复制消息文本"
                    type="button"
                  >
                    <svg
                      aria-hidden="true"
                      className="ms-copy-icon"
                      fill="none"
                      focusable="false"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      viewBox="0 0 16 16"
                    >
                      <rect height="8" rx="1.5" stroke="currentColor" strokeWidth="1.4" width="8" x="3" y="5" />
                      <rect height="8" rx="1.5" stroke="currentColor" strokeWidth="1.4" width="8" x="6" y="2" />
                    </svg>
                  </button>
                  {onDeleteMessage ? (
                    <button
                      aria-label="删除消息"
                      className="ms-icon-button ms-message-delete-button"
                      onClick={() => {
                        void onDeleteMessage(message.messageId);
                      }}
                      title="删除消息"
                      type="button"
                    >
                      <svg
                        aria-hidden="true"
                        fill="none"
                        focusable="false"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        viewBox="0 0 16 16"
                        width="14"
                        height="14"
                      >
                        <path d="M2 4h12" stroke="currentColor" strokeWidth="1.4" />
                        <path
                          d="M5.333 4V2.667a1.333 1.333 0 0 1 1.334-1.334h2.666a1.333 1.333 0 0 1 1.334 1.334V4"
                          stroke="currentColor"
                          strokeWidth="1.4"
                        />
                        <path
                          d="M3.333 4v9.333a1.333 1.333 0 0 0 1.334 1.334h6.666a1.333 1.333 0 0 0 1.334-1.334V4"
                          stroke="currentColor"
                          strokeWidth="1.4"
                        />
                      </svg>
                    </button>
                  ) : null}
                  {copiedMessageId === message.messageId ? (
                    <span aria-label="复制结果" className="ms-message-copy-tip" role="status">
                      已复制
                    </span>
                  ) : null}
                  </div>
                )}
              </div>
            </article>
          </Fragment>
        );
      })}

      {showJumpButton ? (
        <div className="ms-jump-latest-wrap">
          <button
            aria-label={newMessageCount > 0 ? `回到底部，${newMessageCount} 条新消息` : "回到底部"}
            className="ms-jump-latest"
            onClick={() => {
              void handleJumpToLatest();
            }}
            type="button"
          >
            回到底部
            {newMessageCount > 0 ? (
              <span className="ms-jump-latest__count">{newMessageCount}</span>
            ) : null}
          </button>
        </div>
      ) : null}
    </div>
  );
}

type MessageSelectToggleProps = {
  messageId: string;
  selected: boolean;
  onToggle?: (messageId: string) => void;
};

function MessageSelectToggle({ messageId, selected, onToggle }: MessageSelectToggleProps) {
  return (
    <button
      aria-label={`选择消息 ${messageId}`}
      aria-pressed={selected}
      className={`ms-message-select${selected ? " is-selected" : ""}`}
      onClick={() => onToggle?.(messageId)}
      type="button"
    >
      {selected ? "✓" : null}
    </button>
  );
}

function findUnreadDividerIndex(
  messages: ConversationMessage[],
  unreadBoundaryAt?: string,
): number {
  if (!unreadBoundaryAt) {
    return -1;
  }
  return messages.findIndex(
    (message) =>
      message.direction === "incoming" && isCreatedAfter(message.createdAt, unreadBoundaryAt),
  );
}

function isCreatedAfter(value: string, boundary: string): boolean {
  const timestamp = Date.parse(value);
  const boundaryTimestamp = Date.parse(boundary);
  return Number.isFinite(timestamp) && Number.isFinite(boundaryTimestamp) && timestamp > boundaryTimestamp;
}

function formatMessageState(status: string): string {
  if (status === "sent") {
    return "已发送";
  }
  if (status === "sending") {
    return "发送中";
  }
  return status;
}

function formatMessageTime(value: string): string {
  const timestamp = Date.parse(value);
  if (!Number.isFinite(timestamp)) {
    return value;
  }

  return new Intl.DateTimeFormat("zh-CN", {
    hour: "2-digit",
    minute: "2-digit",
    month: "numeric",
    day: "numeric",
  }).format(new Date(timestamp));
}
