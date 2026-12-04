import {
  useEffect,
  useRef,
  useState,
  type DragEvent,
  type FormEvent,
  type KeyboardEvent,
  type ReactNode,
} from "react";

import { ChatMessageList } from "./ChatMessageList";
import { ConfirmDialog } from "./ConfirmDialog";
import { MessageSearchPanel } from "./MessageSearchPanel";
import type {
  ConversationMessage,
  LocalFileSnapshot,
  MessageSearchHit,
  MessageSearchPage,
  PeerSummary,
} from "../lib/types";

type ChatPaneProps = {
  peer?: PeerSummary;
  conversationId?: string;
  messages: ConversationMessage[];
  sendingText: boolean;
  sendingFile: boolean;
  pickingLocalFile: boolean;
  sendingAcceleratedFile: boolean;
  pickedLocalFile: LocalFileSnapshot | null;
  historyHasMore: boolean;
  historyLoading: boolean;
  historyError?: string;
  serviceNotice?: string;
  unreadBoundaryAt?: string;
  highlightMessageId?: string;
  anchored?: boolean;
  onSendText: (body: string) => Promise<void>;
  onSendFile: (file?: File) => Promise<void>;
  onPickLocalFile: () => Promise<void>;
  onSendAcceleratedFile: () => Promise<void>;
  onClearPickedLocalFile: () => void;
  onLoadOlderMessages: () => Promise<void>;
  onDeleteMessage?: (messageId: string) => Promise<void>;
  onDeleteMessages?: (messageIds: string[]) => Promise<void>;
  onSearchMessages?: (query: string) => Promise<MessageSearchPage>;
  onSelectSearchHit?: (hit: MessageSearchHit) => void;
  onJumpToLatest?: () => Promise<void>;
};

export function ChatPane({
  peer,
  conversationId,
  messages,
  sendingText,
  sendingFile,
  pickingLocalFile,
  sendingAcceleratedFile,
  pickedLocalFile,
  historyHasMore,
  historyLoading,
  historyError,
  serviceNotice,
  unreadBoundaryAt,
  highlightMessageId,
  anchored,
  onSendText,
  onSendFile,
  onPickLocalFile,
  onSendAcceleratedFile,
  onClearPickedLocalFile,
  onLoadOlderMessages,
  onDeleteMessage,
  onDeleteMessages,
  onSearchMessages,
  onSelectSearchHit,
  onJumpToLatest,
}: ChatPaneProps) {
  const [draft, setDraft] = useState("");
  const [copiedMessageId, setCopiedMessageId] = useState<string>();
  const [searchOpen, setSearchOpen] = useState(false);
  const [selectionMode, setSelectionMode] = useState(false);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(() => new Set());
  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false);
  const copyTipTimerRef = useRef<number>();

  useEffect(() => {
    setSearchOpen(false);
    setSelectionMode(false);
    setSelectedIds(new Set());
    setDeleteConfirmOpen(false);
  }, [conversationId]);

  function toggleMessageSelection(messageId: string) {
    setSelectedIds((current) => {
      const next = new Set(current);
      if (next.has(messageId)) {
        next.delete(messageId);
      } else {
        next.add(messageId);
      }
      return next;
    });
  }

  function exitSelectionMode() {
    setSelectionMode(false);
    setSelectedIds(new Set());
    setDeleteConfirmOpen(false);
  }

  async function handleConfirmDeleteSelected() {
    if (!onDeleteMessages || selectedIds.size === 0) {
      return;
    }
    await onDeleteMessages([...selectedIds]);
    exitSelectionMode();
  }

  async function sendDraft() {
    const body = draft.trim();
    if (!body) {
      return;
    }

    await onSendText(body);
    setDraft("");
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    await sendDraft();
  }

  async function handleTextareaKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key !== "Enter" || event.shiftKey || event.nativeEvent.isComposing) {
      return;
    }
    event.preventDefault();
    await sendDraft();
  }

  async function handlePickFile() {
    if (sendingFile || pickingLocalFile || sendingAcceleratedFile) {
      return;
    }
    await onSendFile();
  }

  async function handleDropFile(event: DragEvent<HTMLTextAreaElement>) {
    if (hasWailsFileDropRuntime()) {
      return;
    }

    const files = event.dataTransfer.files;
    const file = typeof files.item === "function" ? files.item(0) : files[0];
    if (!file) {
      return;
    }
    event.preventDefault();
    if (sendingFile || pickingLocalFile || sendingAcceleratedFile) {
      return;
    }
    await onSendFile(file);
  }

  function handleDragOverFile(event: DragEvent<HTMLTextAreaElement>) {
    if (!Array.from(event.dataTransfer.types).includes("Files")) {
      return;
    }
    event.preventDefault();
    event.dataTransfer.dropEffect = "copy";
  }

  async function handleCopyText(messageId: string, body: string) {
    await writeClipboardText(body);
    setCopiedMessageId(messageId);
    if (copyTipTimerRef.current !== undefined) {
      window.clearTimeout(copyTipTimerRef.current);
    }
    copyTipTimerRef.current = window.setTimeout(() => {
      setCopiedMessageId(undefined);
      copyTipTimerRef.current = undefined;
    }, 1800);
  }

  async function handlePickLocalFile() {
    if (sendingFile || pickingLocalFile || sendingAcceleratedFile) {
      return;
    }
    await onPickLocalFile();
  }

  async function handleSendPickedLocalFile() {
    if (!pickedLocalFile || sendingAcceleratedFile) {
      return;
    }
    await onSendAcceleratedFile();
  }

  useEffect(() => {
    return () => {
      if (copyTipTimerRef.current !== undefined) {
        window.clearTimeout(copyTipTimerRef.current);
      }
    };
  }, []);

  const canSend = Boolean(peer?.trusted && peer.reachable);
  const canSearch = Boolean(peer && onSearchMessages);
  const batchAvailable = canSend && messages.length > 0;

  const headerActions = peer ? (
    <>
      <div className="ms-badge-row" aria-label="当前设备状态">
        <span className={`ms-badge ${peer.trusted ? "ms-badge--ok" : "ms-badge--warn"}`}>
          {peer.trusted ? "已信任" : "未信任"}
        </span>
        <span className={`ms-badge ${peer.reachable ? "ms-badge--neutral" : "ms-badge--ghost"}`}>
          {peer.reachable ? "可连接" : "连接受限"}
        </span>
      </div>
      {canSearch ? (
        <button
          aria-label={searchOpen ? "关闭搜索" : "搜索消息"}
          aria-pressed={searchOpen}
          className="ms-icon-button"
          onClick={() => {
            setSearchOpen((current) => !current);
          }}
          title={searchOpen ? "关闭搜索" : "搜索消息"}
          type="button"
        >
          <svg
            aria-hidden="true"
            fill="none"
            focusable="false"
            height="15"
            strokeLinecap="round"
            strokeLinejoin="round"
            viewBox="0 0 16 16"
            width="15"
          >
            <circle cx="7" cy="7" r="4.5" stroke="currentColor" strokeWidth="1.4" />
            <path d="M10.4 10.4 14 14" stroke="currentColor" strokeWidth="1.4" />
          </svg>
        </button>
      ) : null}
      {batchAvailable ? (
        <button
          aria-label="批量管理"
          aria-pressed={selectionMode}
          className="ms-icon-button"
          onClick={() => {
            if (selectionMode) {
              exitSelectionMode();
            } else {
              setSelectionMode(true);
            }
          }}
          title={selectionMode ? "退出批量管理" : "批量管理"}
          type="button"
        >
          <svg
            aria-hidden="true"
            fill="none"
            focusable="false"
            height="15"
            strokeLinecap="round"
            strokeLinejoin="round"
            viewBox="0 0 16 16"
            width="15"
          >
            <path d="M2.5 4.2 4 5.7l2.4-2.6" stroke="currentColor" strokeWidth="1.4" />
            <path d="M2.5 10.2 4 11.7l2.4-2.6" stroke="currentColor" strokeWidth="1.4" />
            <path d="M8.5 4.5h5M8.5 10.5h5" stroke="currentColor" strokeWidth="1.4" />
          </svg>
        </button>
      ) : null}
    </>
  ) : null;

  return (
    <section className="ms-chat-panel" aria-label={peer ? `${peer.deviceName} 会话` : "会话工作区"}>
      <ChatHeader actions={headerActions} peer={peer} />

      {serviceNotice ? (
        <div className="ms-chat-notice" role="status">
          {serviceNotice}
        </div>
      ) : null}

      {!peer ? (
        <section className="ms-chat-empty">
          <strong className="ms-chat-empty__title">选择一个设备开始聊天</strong>
          <p className="ms-chat-empty__copy">从左侧选择设备，完成配对后即可互传文字与文件。</p>
        </section>
      ) : null}

      {peer && !peer.trusted ? <div className="ms-chat-blocker">尚未完成信任，暂不可发送内容。</div> : null}
      {peer && peer.trusted && !peer.reachable ? (
        <div className="ms-chat-blocker">当前设备暂时不可达，请稍后重试。</div>
      ) : null}

      {searchOpen && onSearchMessages ? (
        <MessageSearchPanel
          onClose={() => setSearchOpen(false)}
          onSearch={onSearchMessages}
          onSelectHit={(hit) => onSelectSearchHit?.(hit)}
        />
      ) : null}

      {canSend ? (
        <>
          <ChatMessageList
            anchored={anchored}
            key={conversationId ?? "no-conversation"}
            copiedMessageId={copiedMessageId}
            historyError={historyError}
            historyHasMore={historyHasMore}
            historyLoading={historyLoading}
            highlightMessageId={highlightMessageId}
            messages={messages}
            onCopyText={handleCopyText}
            onDeleteMessage={onDeleteMessage}
            onJumpToLatest={onJumpToLatest}
            onLoadOlder={onLoadOlderMessages}
            onToggleMessageSelection={toggleMessageSelection}
            selectionMode={selectionMode}
            selectedMessageIds={selectedIds}
            unreadBoundaryAt={unreadBoundaryAt}
          />

          {selectionMode && deleteConfirmOpen ? (
            <ConfirmDialog
              confirmLabel="删除"
              description={`将删除选中的 ${selectedIds.size} 条消息，删除后无法恢复。`}
              onCancel={() => setDeleteConfirmOpen(false)}
              onConfirm={() => {
                void handleConfirmDeleteSelected();
              }}
              title="删除所选消息"
              tone="danger"
            />
          ) : null}

          {pickedLocalFile ? (
            <PendingAttachment
              pickedLocalFile={pickedLocalFile}
              sendingAcceleratedFile={sendingAcceleratedFile}
              onClear={onClearPickedLocalFile}
              onSend={() => {
                void handleSendPickedLocalFile();
              }}
            />
          ) : null}

          <div className="ms-chat-composer-dock">
            {selectionMode ? (
              <MessageSelectionToolbar
                selectedCount={selectedIds.size}
                totalCount={messages.length}
                onExit={exitSelectionMode}
                onRequestDelete={() => setDeleteConfirmOpen(true)}
                onSelectAll={() =>
                  setSelectedIds(new Set(messages.map((message) => message.messageId)))
                }
              />
            ) : null}
            <MessageComposer
              draft={draft}
              pickingLocalFile={pickingLocalFile}
              sendingAcceleratedFile={sendingAcceleratedFile}
              sendingFile={sendingFile}
              sendingText={sendingText}
              onDraftChange={setDraft}
              onDragOver={handleDragOverFile}
              onDrop={(event) => {
                void handleDropFile(event);
              }}
              onKeyDown={(event) => {
                void handleTextareaKeyDown(event);
              }}
              onPickFile={handlePickFile}
              onPickLocalFile={handlePickLocalFile}
              onSubmit={handleSubmit}
            />
          </div>
        </>
      ) : null}
    </section>
  );
}

type ChatHeaderProps = {
  peer?: PeerSummary;
  actions?: ReactNode;
};

function ChatHeader({ peer, actions }: ChatHeaderProps) {
  return (
    <header className="ms-chat-header">
      <div className="ms-chat-header__identity">
        {peer ? (
          <span className="ms-chat-header__avatar" aria-hidden="true">
            {buildAvatarLabel(peer.deviceName)}
          </span>
        ) : null}
        <div>
          <span className="ms-eyebrow">当前会话</span>
          <h2 className="ms-chat-title">{peer ? peer.deviceName : "选择设备开始聊天"}</h2>
          <p className="ms-chat-copy">{resolveChatCopy(peer)}</p>
        </div>
      </div>
      {actions ? <div className="ms-chat-header__actions">{actions}</div> : null}
    </header>
  );
}

type MessageSelectionToolbarProps = {
  selectedCount: number;
  totalCount: number;
  onExit: () => void;
  onSelectAll: () => void;
  onRequestDelete: () => void;
};

function MessageSelectionToolbar({
  selectedCount,
  totalCount,
  onExit,
  onSelectAll,
  onRequestDelete,
}: MessageSelectionToolbarProps) {
  return (
    <div aria-label="消息选择工具栏" className="ms-selection-toolbar" role="toolbar">
      <span className="ms-selection-toolbar__count">已选 {selectedCount} 条</span>
      <button
        className="ms-button ms-button--secondary"
        disabled={selectedCount >= totalCount}
        onClick={onSelectAll}
        type="button"
      >
        全选
      </button>
      <button
        className="ms-button ms-button--danger"
        disabled={selectedCount === 0}
        onClick={onRequestDelete}
        type="button"
      >
        删除所选({selectedCount})
      </button>
      <button className="ms-button ms-button--secondary" onClick={onExit} type="button">
        取消
      </button>
    </div>
  );
}

type PendingAttachmentProps = {
  pickedLocalFile: LocalFileSnapshot;
  sendingAcceleratedFile: boolean;
  onSend: () => void;
  onClear: () => void;
};

function PendingAttachment({
  pickedLocalFile,
  sendingAcceleratedFile,
  onSend,
  onClear,
}: PendingAttachmentProps) {
  return (
    <section className="ms-pending-attachment" aria-label="待发送文件">
      <div className="ms-pending-attachment__main">
        <span className="ms-pending-attachment__label">已选本地文件</span>
        <strong className="ms-pending-attachment__name">{pickedLocalFile.displayName}</strong>
        <span
          className={`ms-badge ${
            pickedLocalFile.acceleratedEligible ? "ms-badge--ok" : "ms-badge--warn"
          }`}
        >
          {pickedLocalFile.acceleratedEligible ? "满足极速条件" : "不满足极速条件"}
        </span>
        <span className="ms-pending-attachment__meta">{formatFileSize(pickedLocalFile.size)}</span>
        <span className="ms-pending-attachment__copy">
          {pickedLocalFile.acceleratedEligible
            ? "将优先走高速数据面"
            : "当前文件会继续走普通文件传输"}
        </span>
      </div>
      <div className="ms-pending-attachment__actions">
        <button
          className="ms-button ms-button--primary"
          disabled={sendingAcceleratedFile}
          onClick={onSend}
          type="button"
        >
          {sendingAcceleratedFile
            ? "发送中..."
            : pickedLocalFile.acceleratedEligible
              ? "发送已选大文件"
              : "发送已选文件"}
        </button>
        <button
          aria-label="取消已选文件"
          className="ms-icon-button ms-pending-attachment__clear"
          disabled={sendingAcceleratedFile}
          onClick={onClear}
          title="取消已选文件"
          type="button"
        >
          取消
        </button>
      </div>
    </section>
  );
}

type MessageComposerProps = {
  draft: string;
  sendingText: boolean;
  sendingFile: boolean;
  pickingLocalFile: boolean;
  sendingAcceleratedFile: boolean;
  onDraftChange: (value: string) => void;
  onSubmit: (event: FormEvent<HTMLFormElement>) => Promise<void>;
  onKeyDown: (event: KeyboardEvent<HTMLTextAreaElement>) => void;
  onDrop: (event: DragEvent<HTMLTextAreaElement>) => void;
  onDragOver: (event: DragEvent<HTMLTextAreaElement>) => void;
  onPickFile: () => Promise<void>;
  onPickLocalFile: () => Promise<void>;
};

function MessageComposer({
  draft,
  sendingText,
  sendingFile,
  pickingLocalFile,
  sendingAcceleratedFile,
  onDraftChange,
  onSubmit,
  onKeyDown,
  onDrop,
  onDragOver,
  onPickFile,
  onPickLocalFile,
}: MessageComposerProps) {
  const [attachMenuOpen, setAttachMenuOpen] = useState(false);
  const attachBusy = sendingFile || pickingLocalFile || sendingAcceleratedFile;

  return (
    <form className="ms-composer" onSubmit={onSubmit}>
      {attachMenuOpen ? (
        <div className="ms-attach-menu">
          <button
            className="ms-attach-menu__item"
            disabled={attachBusy}
            onClick={() => {
              setAttachMenuOpen(false);
              void onPickFile();
            }}
            type="button"
          >
            选择文件
          </button>
          <button
            className="ms-attach-menu__item"
            disabled={attachBusy}
            onClick={() => {
              setAttachMenuOpen(false);
              void onPickLocalFile();
            }}
            type="button"
          >
            极速发送大文件
          </button>
        </div>
      ) : null}

      <div className="ms-composer__bar">
        <button
          aria-expanded={attachMenuOpen}
          aria-label="更多发送方式"
          className="ms-icon-button ms-composer__attach"
          onClick={() => setAttachMenuOpen((current) => !current)}
          title="更多发送方式"
          type="button"
        >
          +
        </button>
        <textarea
          aria-label="消息输入框"
          className="ms-textarea"
          disabled={sendingText}
          onChange={(event) => onDraftChange(event.target.value)}
          onDragOver={onDragOver}
          onDrop={onDrop}
          onKeyDown={onKeyDown}
          placeholder="输入消息，Enter 发送"
          rows={1}
          value={draft}
        />
        <button
          aria-label="发送文字"
          className="ms-button ms-button--primary ms-composer__send"
          disabled={sendingText || draft.trim() === ""}
          type="submit"
        >
          {sendingText ? "发送中..." : "发送"}
        </button>
      </div>
    </form>
  );
}

function buildAvatarLabel(deviceName: string): string {
  const compact = deviceName.trim();
  if (compact.length <= 2) {
    return compact || "?";
  }
  return compact.slice(0, 2);
}

function resolveChatCopy(peer?: PeerSummary): string {
  if (!peer) {
    return "从左侧选择设备，完成配对后即可互传文字与文件。";
  }
  if (!peer.trusted) {
    return "完成配对后即可安全通讯。";
  }
  if (!peer.reachable) {
    return "设备已信任，但当前不可达，请稍后重试。";
  }
  return "可以开始发送文字、图片以外的任意文件";
}

function formatFileSize(fileSize: number): string {
  if (fileSize >= 1024 * 1024 * 1024) {
    return `${Math.max(1, Math.round((fileSize / (1024 * 1024 * 1024)) * 10) / 10)} GB`;
  }
  if (fileSize >= 1024 * 1024) {
    return `${Math.max(1, Math.round(fileSize / (1024 * 1024)))} MB`;
  }
  if (fileSize >= 1024) {
    return `${Math.max(1, Math.round(fileSize / 1024))} KB`;
  }
  return `${fileSize} B`;
}

type DesktopClipboardRuntime = {
  ClipboardSetText?: (text: string) => Promise<void>;
  OnFileDrop?: unknown;
};

function hasWailsFileDropRuntime(): boolean {
  if (typeof window === "undefined") {
    return false;
  }
  return typeof (window as Window & { runtime?: DesktopClipboardRuntime }).runtime?.OnFileDrop === "function";
}

async function writeClipboardText(body: string): Promise<void> {
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(body);
    return;
  }

  const runtime = (window as Window & { runtime?: DesktopClipboardRuntime }).runtime;
  if (runtime?.ClipboardSetText) {
    await runtime.ClipboardSetText(body);
  }
}
