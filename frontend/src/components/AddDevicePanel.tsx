import { useState, type FormEvent } from "react";

import type { PeerListItem } from "../lib/snapshot-store";
import { PairCodeDialog } from "./PairCodeDialog";
import { resolveDisplayName } from "./SessionsPanel";

type AddDevicePanelProps = {
  peers: PeerListItem[];
  selectedPeerId?: string;
  onSelectPeer: (peer: PeerListItem) => void;
  onAddPeerByAddress: (address: string) => Promise<void>;
};

export function AddDevicePanel({
  peers,
  selectedPeerId,
  onSelectPeer,
  onAddPeerByAddress,
}: AddDevicePanelProps) {
  const [address, setAddress] = useState("");
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState<string>();
  const [notice, setNotice] = useState<string>();
  const waitingPeers = peers.filter((peer) => !peer.trusted);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const value = address.trim();
    if (!value) {
      setError("请输入 IP 或 IP:端口");
      setNotice(undefined);
      return;
    }

    setAdding(true);
    setError(undefined);
    setNotice(undefined);
    try {
      await onAddPeerByAddress(value);
      setNotice("已添加设备");
      setAddress("");
    } catch (submitError) {
      setError(submitError instanceof Error ? submitError.message : "添加设备失败");
    } finally {
      setAdding(false);
    }
  }

  return (
    <aside className="ms-conversation-panel" aria-label="添加设备侧栏">
      <div className="ms-conversation-list__header">
        <span className="ms-conversation-list__title">添加</span>
        <span className="ms-conversation-list__count">待配对 {waitingPeers.length} 台</span>
      </div>

      <div className="ms-add-device__manual">
        <span className="ms-settings-card__title">手动添加设备</span>
        <form aria-label="手动添加设备" className="ms-manual-peer-form" onSubmit={handleSubmit}>
          <input
            aria-label="设备地址"
            className="ms-manual-peer-form__input"
            disabled={adding}
            onChange={(event) => setAddress(event.target.value)}
            placeholder="192.168.1.20:19090"
            type="text"
            value={address}
          />
          <button className="ms-button ms-button--primary" disabled={adding} type="submit">
            {adding ? "添加中…" : "添加设备"}
          </button>
        </form>
        {notice ? (
          <p className="ms-manual-peer-hint" role="status">
            {notice}
          </p>
        ) : null}
        {error ? (
          <p className="ms-manual-peer-error" role="alert">
            {error}
          </p>
        ) : null}
        <p className="ms-manual-peer-hint">广播无法覆盖时，可直接输入对方的 IP 和端口。</p>
      </div>

      <nav className="ms-conversation-list" aria-label="待配对设备列表">
        <div aria-label="待配对设备" className="ms-conversation-list__items" role="list">
          {waitingPeers.length === 0 ? (
            <div className="ms-empty-card">暂时没有待配对设备。</div>
          ) : (
            waitingPeers.map((peer) => {
              const displayName = resolveDisplayName(peer);
              const selected = peer.deviceId === selectedPeerId;
              return (
                <div
                  className={`ms-conversation${selected ? " is-active" : ""}`}
                  key={peer.deviceId}
                  role="listitem"
                >
                  <button
                    aria-label={`${displayName}，待配对，可建立信任`}
                    aria-pressed={selected}
                    className="ms-conversation__main"
                    onClick={() => onSelectPeer(peer)}
                    type="button"
                  >
                    <span className="ms-conversation__avatar" aria-hidden="true">
                      {buildShortName(displayName)}
                      <span className="ms-status-dot ms-status-dot--warn" />
                    </span>
                    <span className="ms-conversation__content">
                      <span className="ms-conversation__topline">
                        <span className="ms-conversation__name">{displayName}</span>
                      </span>
                      <span className="ms-conversation__bottomline">
                        <span className="ms-conversation__preview">
                          {peer.reachable ? "点击开始配对" : "当前不可达"}
                        </span>
                      </span>
                    </span>
                  </button>
                </div>
              );
            })
          )}
        </div>
      </nav>
    </aside>
  );
}

type PairingWorkspaceProps = {
  peer?: PeerListItem;
  busy: boolean;
  onStartPairing: (peer: PeerListItem) => void;
  onAcceptPairing: (pairingId: string) => void;
  onRejectPairing: (pairingId: string) => void;
  onConfirmPairing: (pairingId: string) => void;
};

export function PairingWorkspace({
  peer,
  busy,
  onStartPairing,
  onAcceptPairing,
  onRejectPairing,
  onConfirmPairing,
}: PairingWorkspaceProps) {
  if (!peer) {
    return (
      <section className="ms-pairing-workspace" aria-label="设备配对">
        <header className="ms-settings-panel__header">
          <span className="ms-eyebrow">Pairing</span>
          <h2 className="ms-settings-panel__title">添加设备</h2>
        </header>
        <div className="ms-empty-card">选择左侧设备发起配对，或输入对方地址添加设备。</div>
      </section>
    );
  }

  if (peer.trusted) {
    return (
      <section className="ms-pairing-workspace" aria-label="设备配对">
        <div className="ms-empty-card">
          「{resolveDisplayName(peer)}」已完成配对，可前往设备页查看。
        </div>
      </section>
    );
  }

  return (
    <section className="ms-pairing-workspace" aria-label="设备配对">
      <header className="ms-settings-panel__header">
        <span className="ms-eyebrow">Pairing</span>
        <h2 className="ms-settings-panel__title">配对 {resolveDisplayName(peer)}</h2>
      </header>
      <PairCodeDialog
        busy={busy}
        onAcceptPairing={onAcceptPairing}
        onConfirmPairing={onConfirmPairing}
        onRejectPairing={onRejectPairing}
        onStartPairing={() => onStartPairing(peer)}
        peer={peer}
      />
    </section>
  );
}

function buildShortName(label: string): string {
  const compact = label.trim();
  if (compact.length <= 2) {
    return compact || "?";
  }
  return compact.slice(0, 2);
}
