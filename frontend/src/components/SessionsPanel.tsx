import { useState, type FormEvent } from "react";

import { useMenuDismiss } from "../hooks/useMenuDismiss";
import type { ConversationListItem, PeerListItem } from "../lib/snapshot-store";
import type { PeerSnapshot } from "../lib/types";

type SessionsPanelProps = {
  sessions: ConversationListItem[];
  devices: PeerListItem[];
  selectedConversationId?: string;
  onSelectConversation: (conversation: ConversationListItem) => void;
  onCreateConversation: (peerDeviceId: string, name: string) => Promise<void>;
  onRenameConversation: (conversation: ConversationListItem) => void;
  onDeleteConversation: (conversation: ConversationListItem) => void;
};

export function SessionsPanel({
  sessions,
  devices,
  selectedConversationId,
  onSelectConversation,
  onCreateConversation,
  onRenameConversation,
  onDeleteConversation,
}: SessionsPanelProps) {
  const [menuConversationId, setMenuConversationId] = useState<string>();
  const [creating, setCreating] = useState(false);
  const [draftPeerId, setDraftPeerId] = useState("");
  const [draftName, setDraftName] = useState("");
  const [creatingBusy, setCreatingBusy] = useState(false);
  const pairedDevices = devices.filter((device) => device.trusted);
  useMenuDismiss(menuConversationId !== undefined, () => setMenuConversationId(undefined));

  async function handleCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!draftPeerId || creatingBusy) {
      return;
    }
    setCreatingBusy(true);
    try {
      await onCreateConversation(draftPeerId, draftName.trim());
      setDraftName("");
      setDraftPeerId("");
      setCreating(false);
    } catch {
      // AppShell 已通过全局提示反馈失败，这里保留表单以便重试。
    } finally {
      setCreatingBusy(false);
    }
  }

  function toggleCreating() {
    setCreating((current) => {
      const next = !current;
      if (next) {
        setDraftPeerId((peerId) => peerId || pairedDevices[0]?.deviceId || "");
      }
      return next;
    });
  }

  return (
    <aside className="ms-conversation-panel" aria-label="会话侧栏">
      <div className="ms-conversation-list__header">
        <span className="ms-conversation-list__title">会话</span>
        <span className="ms-conversation-list__count">共 {sessions.length} 个会话</span>
      </div>

      <div className="ms-session-create">
        <button
          className="ms-button ms-button--secondary ms-session-create__toggle"
          disabled={pairedDevices.length === 0}
          onClick={toggleCreating}
          type="button"
        >
          {creating ? "收起新建" : "新建会话"}
        </button>
        {pairedDevices.length === 0 ? (
          <span className="ms-manual-peer-hint">先配对一台设备后再新建会话。</span>
        ) : null}
        {creating ? (
          <form aria-label="新建会话" className="ms-session-create__form" onSubmit={handleCreate}>
            <select
              aria-label="选择设备"
              className="ms-manual-peer-form__input"
              disabled={creatingBusy}
              onChange={(event) => setDraftPeerId(event.target.value)}
              value={draftPeerId}
            >
              {pairedDevices.map((device) => (
                <option key={device.deviceId} value={device.deviceId}>
                  {resolveDisplayName(device)}
                </option>
              ))}
            </select>
            <input
              aria-label="会话名称"
              className="ms-manual-peer-form__input"
              disabled={creatingBusy}
              maxLength={32}
              onChange={(event) => setDraftName(event.target.value)}
              placeholder="会话名称（可选）"
              type="text"
              value={draftName}
            />
            <button className="ms-button ms-button--primary" disabled={creatingBusy} type="submit">
              {creatingBusy ? "创建中…" : "创建"}
            </button>
          </form>
        ) : null}
      </div>

      <nav className="ms-session-list" aria-label="会话列表">
        <div aria-label="会话条目" className="ms-session-list__items" role="list">
          {sessions.length === 0 ? (
            <div className="ms-empty-card">还没有会话，选择已配对设备新建一个。</div>
          ) : (
            sessions.map((session) => {
              const label = resolveSessionLabel(session);
              const stateLabel = resolveSessionStateLabel(session.peer);
              const selected = session.conversationId === selectedConversationId;
              const menuOpen = menuConversationId === session.conversationId;
              const messageTime = formatConversationTime(
                session.lastMessageAt ?? session.updatedAt ?? "",
              );

              return (
                <div
                  className={`ms-session-row${selected ? " is-active" : ""}`}
                  key={session.conversationId}
                  onContextMenu={(event) => {
                    event.preventDefault();
                    setMenuConversationId(session.conversationId);
                  }}
                  role="listitem"
                >
                  <button
                    aria-label={`${label}，${stateLabel}`}
                    aria-pressed={selected}
                    className="ms-session-row__main"
                    onClick={() => {
                      setMenuConversationId(undefined);
                      onSelectConversation(session);
                    }}
                    type="button"
                  >
                    <span className="ms-session-row__avatar" aria-hidden="true">
                      {buildShortName(label)}
                      <span className={`ms-status-dot ${resolveStatusClass(session.peer)}`} />
                    </span>
                    <span className="ms-session-row__body">
                      <span className="ms-session-row__topline">
                        <span className="ms-session-row__name">{label}</span>
                        {session.peer?.pinned ? (
                          <span className="ms-pin-marker" title="设备已置顶">
                            置顶
                          </span>
                        ) : null}
                        {messageTime ? (
                          <time
                            className="ms-session-row__time"
                            dateTime={session.lastMessageAt ?? session.updatedAt}
                          >
                            {messageTime}
                          </time>
                        ) : null}
                      </span>
                      <span className="ms-session-row__bottomline">
                        <span className="ms-session-row__preview">
                          {session.lastMessagePreview ?? describeSession(session)}
                        </span>
                        {(session.unreadCount ?? 0) > 0 ? (
                          <span
                            aria-label={`${session.unreadCount} 条未读`}
                            className="ms-unread-badge"
                          >
                            {(session.unreadCount ?? 0) > 99 ? "99+" : session.unreadCount}
                          </span>
                        ) : null}
                      </span>
                    </span>
                  </button>

                  <button
                    aria-expanded={menuOpen}
                    aria-haspopup="menu"
                    aria-label="会话操作"
                    className="ms-icon-button ms-item-menu__trigger"
                    data-menu-root=""
                    onClick={() =>
                      setMenuConversationId((current) =>
                        current === session.conversationId ? undefined : session.conversationId,
                      )
                    }
                    title="会话操作"
                    type="button"
                  >
                    ···
                  </button>

                  {menuOpen ? (
                    <div
                      aria-label={`${label} 操作`}
                      className="ms-item-menu"
                      data-menu-root=""
                      role="menu"
                    >
                      <button
                        className="ms-menu-item"
                        onClick={() => {
                          setMenuConversationId(undefined);
                          onRenameConversation(session);
                        }}
                        role="menuitem"
                        type="button"
                      >
                        重命名会话
                      </button>
                      <button
                        className="ms-menu-item ms-menu-item--danger"
                        onClick={() => {
                          setMenuConversationId(undefined);
                          onDeleteConversation(session);
                        }}
                        role="menuitem"
                        type="button"
                      >
                        删除会话
                      </button>
                    </div>
                  ) : null}
                </div>
              );
            })
          )}
        </div>
      </nav>
    </aside>
  );
}

export function resolveDisplayName(peer: { deviceName: string; remarkName?: string }): string {
  return peer.remarkName?.trim() || peer.deviceName;
}

export function resolveSessionLabel(session: {
  name?: string;
  peer?: { deviceName: string; remarkName?: string };
  peerDeviceName: string;
}): string {
  const customName = session.name?.trim();
  if (customName) {
    return customName;
  }
  if (session.peer) {
    return resolveDisplayName(session.peer);
  }
  return session.peerDeviceName;
}

export function formatConversationTime(
  value: string,
  now: number = Date.now(),
): string | undefined {
  if (!value) {
    return undefined;
  }
  const timestamp = Date.parse(value);
  if (!Number.isFinite(timestamp)) {
    return undefined;
  }

  const date = new Date(timestamp);
  const today = new Date(now);
  const sameDay =
    date.getFullYear() === today.getFullYear() &&
    date.getMonth() === today.getMonth() &&
    date.getDate() === today.getDate();

  if (sameDay) {
    const hours = String(date.getHours()).padStart(2, "0");
    const minutes = String(date.getMinutes()).padStart(2, "0");
    return `${hours}:${minutes}`;
  }

  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${month}-${day}`;
}

function describeSession(session: ConversationListItem): string {
  if (session.name?.trim()) {
    return `与 ${session.peerDeviceName} 的会话`;
  }
  if (!session.peer) {
    return "会话";
  }
  if (!session.peer.reachable) {
    return "设备暂时无法直连";
  }
  return session.peer.online ? "已配对，可立即发送" : "已配对，可继续直连";
}

function resolveSessionStateLabel(peer?: PeerSnapshot): string {
  if (!peer) {
    return "会话";
  }
  if (peer.compatible === false) {
    return "版本不兼容";
  }
  if (peer.trusted && peer.reachable) {
    return "已配对，可立即发送";
  }
  if (peer.trusted && !peer.reachable) {
    return "已配对，不可达";
  }
  return "待配对";
}

function resolveStatusClass(peer?: PeerSnapshot): string {
  if (peer?.trusted && peer.reachable) {
    return "ms-status-dot--ok";
  }
  if (peer && !peer.trusted && peer.reachable) {
    return "ms-status-dot--warn";
  }
  return "ms-status-dot--muted";
}

function buildShortName(label: string): string {
  const compact = label.trim();
  if (compact.length <= 2) {
    return compact || "?";
  }
  return compact.slice(0, 2);
}
