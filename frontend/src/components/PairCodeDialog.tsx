import { useEffect, useState } from "react";
import type { PeerSummary } from "../lib/types";

type PairCodeDialogProps = {
  peer?: PeerSummary;
  busy: boolean;
  onStartPairing: () => void;
  onAcceptPairing: (pairingId: string) => void;
  onRejectPairing: (pairingId: string) => void;
  onConfirmPairing: (pairingId: string) => void;
};

export function PairCodeDialog({
  peer,
  busy,
  onStartPairing,
  onAcceptPairing,
  onRejectPairing,
  onConfirmPairing,
}: PairCodeDialogProps) {
  const pairing = peer?.pairing;
  const pairingStatus = pairing?.status;
  const pending = pairingStatus === "pending";
  const incomingPending = Boolean(pending && pairing && !pairing.initiator && !pairing.localAccepted);
  const canConfirm = Boolean(pending && pairing?.localAccepted);
  const expired = pairingStatus === "expired";
  const rejected = pairingStatus === "rejected";
  const confirmedButPendingTrust = pairingStatus === "confirmed";
  const remaining = usePairingCountdown(pairing?.expiresAt, pending);
  const expiredLocally = remaining === "已过期";

  if (!peer || peer.trusted) {
    return null;
  }

  return (
    <section className="ms-panel ms-trust-task ms-pairing-card" aria-label="信任建立">
      <div className="ms-pairing-card__copy">
        <span className="ms-eyebrow">信任建立</span>
        <h3 className="ms-pairing-card__title">建立信任后再发送</h3>
        <p className="ms-pairing-card__body">{resolveBody(peer)}</p>
      </div>

      <ol className="ms-pairing-steps">
        <li>{incomingPending ? "接受对方发起的配对" : "发起或接受一次配对"}</li>
        <li>核对两端短码与指纹前缀</li>
        <li>确认后立刻开启点对点直传</li>
      </ol>

      {pairing?.shortCode && !expired && !rejected ? (
        <div className="ms-pairing-code">
          <span className="ms-pairing-code__label">本次短码</span>
          <strong>{pairing.shortCode}</strong>
          <div className="ms-pairing-fingerprints">
            <span>
              本机指纹 <code>{fingerprintPrefix(pairing.localFingerprint)}</code>
            </span>
            <span>
              对方指纹 <code>{fingerprintPrefix(pairing.peerFingerprint)}</code>
            </span>
          </div>
          {remaining ? (
            <span className="ms-pairing-countdown" role="timer">
              {expiredLocally ? "已过期" : `剩余 ${remaining}`}
            </span>
          ) : null}
        </div>
      ) : null}

      <div className="ms-button-row">
        {peer.reachable && !pairing ? (
          <button className="ms-button ms-button--primary" disabled={busy} onClick={onStartPairing} type="button">
            开始配对
          </button>
        ) : null}
        {incomingPending && pairing?.pairingId ? (
          <button
            className="ms-button ms-button--primary"
            disabled={busy || expiredLocally}
            onClick={() => onAcceptPairing(pairing.pairingId)}
            type="button"
          >
            接受配对
          </button>
        ) : null}
        {canConfirm && pairing?.pairingId && !confirmedButPendingTrust ? (
          <button
            className="ms-button ms-button--secondary"
            disabled={busy || expiredLocally}
            onClick={() => onConfirmPairing(pairing.pairingId)}
            type="button"
          >
            确认配对
          </button>
        ) : null}
        {pairing?.pairingId && pending ? (
          <button
            className="ms-button ms-button--ghost"
            disabled={busy}
            onClick={() => onRejectPairing(pairing.pairingId)}
            type="button"
          >
            拒绝
          </button>
        ) : null}
        {(expired || rejected) && peer.reachable ? (
          <button className="ms-button ms-button--primary" disabled={busy} onClick={onStartPairing} type="button">
            重新发起配对
          </button>
        ) : null}
        {confirmedButPendingTrust ? (
          <span className="ms-chip ms-chip--soft" role="status">
            已确认，等待同步
          </span>
        ) : null}
      </div>
    </section>
  );
}

function usePairingCountdown(expiresAt: string | undefined, active: boolean): string | undefined {
  const [remaining, setRemaining] = useState(() => formatPairingRemaining(expiresAt));

  useEffect(() => {
    if (!active || !expiresAt) {
      setRemaining(undefined);
      return;
    }
    const tick = () => setRemaining(formatPairingRemaining(expiresAt));
    tick();
    const timer = window.setInterval(tick, 1000);
    return () => window.clearInterval(timer);
  }, [active, expiresAt]);

  return remaining;
}

export function formatPairingRemaining(expiresAt: string | undefined, now: number = Date.now()): string | undefined {
  if (!expiresAt) {
    return undefined;
  }
  const expires = new Date(expiresAt).getTime();
  if (!Number.isFinite(expires)) {
    return undefined;
  }
  const totalSeconds = Math.max(0, Math.floor((expires - now) / 1000));
  if (totalSeconds <= 0) {
    return "已过期";
  }
  const minutes = String(Math.floor(totalSeconds / 60)).padStart(2, "0");
  const seconds = String(totalSeconds % 60).padStart(2, "0");
  return `${minutes}:${seconds}`;
}

function fingerprintPrefix(fingerprint: string | undefined): string {
  const value = (fingerprint ?? "").trim();
  return value ? value.slice(0, 8) : "--------";
}

function resolveBody(peer: PeerSummary): string {
  if (!peer.reachable) {
    return "设备当前不可达，等它重新上线后才能继续配对。";
  }
  const pairing = peer.pairing;
  if (!pairing) {
    return "这台设备还没建立信任，配对一次后，后续文字和文件都能直接发送。";
  }
  if (pairing.status === "expired") {
    return "配对已过期，请重新发起一次配对。";
  }
  if (pairing.status === "rejected") {
    return "配对已被拒绝，可重新发起。";
  }
  if (pairing.status === "confirmed") {
    return "已确认短码，正在等待设备完成信任同步。";
  }
  if (!pairing.initiator && !pairing.localAccepted) {
    return "对方请求与你配对。确认短码和指纹一致后接受。";
  }
  return "短码已经生成，请对照两端显示的六码短码与指纹前缀后完成确认。";
}
