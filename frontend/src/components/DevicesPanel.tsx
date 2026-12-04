import { useState } from "react";

import { useMenuDismiss } from "../hooks/useMenuDismiss";
import type { ConversationListItem, PeerListItem } from "../lib/snapshot-store";
import {
  formatConversationTime,
  resolveDisplayName,
  resolveSessionLabel,
} from "./SessionsPanel";

type DevicesPanelProps = {
  peers: PeerListItem[];
  sessions: ConversationListItem[];
  selectedDeviceId?: string;
  onSelectDevice: (peer: PeerListItem) => void;
  onRenamePeer: (peer: PeerListItem) => void;
  onTogglePinPeer: (peer: PeerListItem) => void;
  onDeletePeer: (peer: PeerListItem) => void;
};

export function DevicesPanel({
  peers,
  sessions,
  selectedDeviceId,
  onSelectDevice,
  onRenamePeer,
  onTogglePinPeer,
  onDeletePeer,
}: DevicesPanelProps) {
  const [menuDeviceId, setMenuDeviceId] = useState<string>();
  const devices = peers.filter((peer) => peer.trusted);
  useMenuDismiss(menuDeviceId !== undefined, () => setMenuDeviceId(undefined));

  return (
    <aside className="ms-conversation-panel" aria-label="设备侧栏">
      <div className="ms-conversation-list__header">
        <span className="ms-conversation-list__title">设备</span>
        <span className="ms-conversation-list__count">已配对 {devices.length} 台</span>
      </div>

      <nav className="ms-device-grid-wrap" aria-label="设备列表">
        <div aria-label="已配对设备" className="ms-device-grid" role="list">
          {devices.length === 0 ? (
            <div className="ms-empty-card">还没有已配对设备，去“添加”页配对一台。</div>
          ) : (
            devices.map((device) => {
              const displayName = resolveDisplayName(device);
              const sessionCount = sessions.filter(
                (session) => session.peerDeviceId === device.deviceId,
              ).length;
              const selected = device.deviceId === selectedDeviceId;
              const menuOpen = menuDeviceId === device.deviceId;

              return (
                <article
                  className={`ms-device-card${selected ? " is-active" : ""}`}
                  key={device.deviceId}
                  onContextMenu={(event) => {
                    event.preventDefault();
                    setMenuDeviceId(device.deviceId);
                  }}
                  role="listitem"
                >
                  <button
                    aria-label={`${displayName}，已配对，${sessionCount} 个会话`}
                    aria-pressed={selected}
                    className="ms-device-card__main"
                    onClick={() => {
                      setMenuDeviceId(undefined);
                      onSelectDevice(device);
                    }}
                    type="button"
                  >
                    <span className="ms-device-card__avatar" aria-hidden="true">
                      {buildShortName(displayName)}
                      <span className={`ms-status-dot ${resolveStatusClass(device)}`} />
                    </span>
                    {device.pinned ? (
                      <span className="ms-device-card__pin" title="已置顶">
                        置顶
                      </span>
                    ) : null}
                    <span className="ms-device-card__name">{displayName}</span>
                    <span className="ms-device-card__meta">
                      <span className="ms-device-card__count">{sessionCount} 个会话</span>
                      <span className="ms-device-card__reach">
                        {device.reachable ? "可连接" : "连接受限"}
                      </span>
                    </span>
                  </button>

                  <button
                    aria-expanded={menuOpen}
                    aria-haspopup="menu"
                    aria-label="设备操作"
                    className="ms-icon-button ms-item-menu__trigger"
                    data-menu-root=""
                    onClick={() =>
                      setMenuDeviceId((current) =>
                        current === device.deviceId ? undefined : device.deviceId,
                      )
                    }
                    title="设备操作"
                    type="button"
                  >
                    ···
                  </button>

                  {menuOpen ? (
                    <div
                      aria-label={`${displayName} 操作`}
                      className="ms-item-menu"
                      data-menu-root=""
                      role="menu"
                    >
                      <button
                        className="ms-menu-item"
                        onClick={() => {
                          setMenuDeviceId(undefined);
                          onRenamePeer(device);
                        }}
                        role="menuitem"
                        type="button"
                      >
                        备注
                      </button>
                      <button
                        className="ms-menu-item"
                        onClick={() => {
                          setMenuDeviceId(undefined);
                          onTogglePinPeer(device);
                        }}
                        role="menuitem"
                        type="button"
                      >
                        {device.pinned ? "取消置顶" : "置顶"}
                      </button>
                      <button
                        className="ms-menu-item ms-menu-item--danger"
                        onClick={() => {
                          setMenuDeviceId(undefined);
                          onDeletePeer(device);
                        }}
                        role="menuitem"
                        type="button"
                      >
                        解除配对
                      </button>
                    </div>
                  ) : null}
                </article>
              );
            })
          )}
        </div>
      </nav>
    </aside>
  );
}

type DeviceWorkspaceProps = {
  device?: PeerListItem;
  sessions: ConversationListItem[];
  onOpenConversation: (conversation: ConversationListItem) => void;
  onCreateConversation: (peerDeviceId: string) => void;
};

export function DeviceWorkspace({
  device,
  sessions,
  onOpenConversation,
  onCreateConversation,
}: DeviceWorkspaceProps) {
  if (!device) {
    return (
      <section className="ms-device-workspace" aria-label="设备详情">
        <header className="ms-settings-panel__header">
          <span className="ms-eyebrow">Devices</span>
          <h2 className="ms-settings-panel__title">设备</h2>
        </header>
        <div className="ms-empty-card">选择左侧设备查看备注、会话与配对操作。</div>
      </section>
    );
  }

  const displayName = resolveDisplayName(device);

  return (
    <section className="ms-device-workspace" aria-label="设备详情">
      <header className="ms-device-workspace__header">
        <span className="ms-settings-card__avatar" aria-hidden="true">
          {buildShortName(displayName)}
        </span>
        <div>
          <span className="ms-eyebrow">已配对设备</span>
          <h2 className="ms-settings-panel__title">{displayName}</h2>
          <p className="ms-chat-copy">
            {device.online ? "设备在线，可随时开启新会话。" : "设备当前离线，历史会话仍可查看。"}
          </p>
        </div>
        <div className="ms-badge-row" aria-label="设备状态">
          <span className="ms-badge ms-badge--ok">已配对</span>
          <span className={`ms-badge ${device.reachable ? "ms-badge--neutral" : "ms-badge--ghost"}`}>
            {device.reachable ? "可连接" : "连接受限"}
          </span>
        </div>
      </header>

      <section className="ms-settings-card" aria-label="设备会话">
        <div className="ms-device-session-header">
          <span className="ms-settings-card__title">该设备的会话</span>
          <button
            className="ms-button ms-button--secondary"
            onClick={() => onCreateConversation(device.deviceId)}
            type="button"
          >
            新建会话
          </button>
        </div>
        {sessions.length === 0 ? (
          <p className="ms-manual-peer-hint">该设备还没有会话，点击“新建会话”开始。</p>
        ) : (
          <ul className="ms-device-session-list">
            {sessions.map((session) => {
              const label = resolveSessionLabel(session);
              const time = formatConversationTime(session.lastMessageAt ?? session.updatedAt ?? "");
              return (
                <li key={session.conversationId}>
                  <button
                    aria-label={`打开会话 ${label}`}
                    className="ms-device-session"
                    onClick={() => onOpenConversation(session)}
                    type="button"
                  >
                    <span className="ms-device-session__name">{label}</span>
                    <span className="ms-device-session__preview">
                      {session.lastMessagePreview ?? "暂无消息"}
                    </span>
                    {time ? <time className="ms-device-session__time">{time}</time> : null}
                  </button>
                </li>
              );
            })}
          </ul>
        )}
      </section>
    </section>
  );
}

function resolveStatusClass(peer: PeerListItem): string {
  if (peer.trusted && peer.reachable) {
    return "ms-status-dot--ok";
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
