import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import type { PeerSummary } from "../lib/types";
import { PairCodeDialog, formatPairingRemaining } from "./PairCodeDialog";

function makePeer(overrides: Partial<PeerSummary> = {}, pairing: PeerSummary["pairing"] = undefined): PeerSummary {
  return {
    deviceId: "peer-1",
    deviceName: "会议室电脑",
    trusted: false,
    online: true,
    reachable: true,
    protocolVersion: "2",
    compatible: true,
    pairing,
    ...overrides,
  };
}

const basePairing = {
  pairingId: "pair-1",
  peerDeviceId: "peer-1",
  peerDeviceName: "会议室电脑",
  shortCode: "314159",
  status: "pending",
  expiresAt: new Date(Date.now() + 90_000).toISOString(),
  initiator: false,
  localAccepted: false,
  peerFingerprint: "abcdef1234567890",
  localFingerprint: "1234567890abcdef",
};

function renderDialog(peer: PeerSummary) {
  return render(
    <PairCodeDialog
      peer={peer}
      busy={false}
      onStartPairing={vi.fn()}
      onAcceptPairing={vi.fn()}
      onRejectPairing={vi.fn()}
      onConfirmPairing={vi.fn()}
    />,
  );
}

describe("PairCodeDialog", () => {
  it("入站未接受时显示接受与拒绝，不显示确认", () => {
    renderDialog(makePeer({}, basePairing));

    expect(screen.getByRole("button", { name: "接受配对" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "拒绝" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "确认配对" })).not.toBeInTheDocument();
    expect(screen.getByText("314159")).toBeInTheDocument();
    expect(screen.getByText("abcdef12")).toBeInTheDocument();
    expect(screen.getByText("12345678")).toBeInTheDocument();
  });

  it("接受后显示确认", () => {
    renderDialog(makePeer({}, { ...basePairing, localAccepted: true }));

    expect(screen.getByRole("button", { name: "确认配对" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "接受配对" })).not.toBeInTheDocument();
  });

  it("出站配对可直接确认", () => {
    renderDialog(makePeer({}, { ...basePairing, initiator: true, localAccepted: true }));

    expect(screen.getByRole("button", { name: "确认配对" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "拒绝" })).toBeInTheDocument();
  });

  it("已拒绝时提供重新发起", () => {
    renderDialog(makePeer({}, { ...basePairing, status: "rejected", localAccepted: false }));

    expect(screen.getByRole("button", { name: "重新发起配对" })).toBeInTheDocument();
    expect(screen.getByText("配对已被拒绝，可重新发起。")).toBeInTheDocument();
  });

  it("已过期时提供重新发起", () => {
    renderDialog(makePeer({}, { ...basePairing, status: "expired", localAccepted: true }));

    expect(screen.getByRole("button", { name: "重新发起配对" })).toBeInTheDocument();
    expect(screen.getByText("配对已过期，请重新发起一次配对。")).toBeInTheDocument();
  });

  it("本地倒计时归零时显示已过期并禁用确认", () => {
    renderDialog(
      makePeer(
        {},
        { ...basePairing, localAccepted: true, expiresAt: new Date(Date.now() - 5_000).toISOString() },
      ),
    );

    expect(screen.getByText("已过期")).toBeInTheDocument();
    expect(screen.queryByText(/剩余/)).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "确认配对" })).toBeDisabled();
  });

  it("点击重新发起配对会触发回调", () => {
    const onStartPairing = vi.fn();
    render(
      <PairCodeDialog
        peer={makePeer({}, { ...basePairing, status: "rejected", localAccepted: false })}
        busy={false}
        onStartPairing={onStartPairing}
        onAcceptPairing={vi.fn()}
        onRejectPairing={vi.fn()}
        onConfirmPairing={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "重新发起配对" }));
    expect(onStartPairing).toHaveBeenCalledTimes(1);
  });

  it("本地倒计时归零时禁用接受", () => {
    renderDialog(
      makePeer(
        {},
        { ...basePairing, localAccepted: false, initiator: false, expiresAt: new Date(Date.now() - 5_000).toISOString() },
      ),
    );

    expect(screen.getByText("已过期")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "接受配对" })).toBeDisabled();
  });

  it("不可达时不显示开始配对", () => {
    renderDialog(makePeer({ reachable: false }));

    expect(screen.queryByRole("button", { name: "开始配对" })).not.toBeInTheDocument();
    expect(screen.getByText("设备当前不可达，等它重新上线后才能继续配对。")).toBeInTheDocument();
  });
});

describe("formatPairingRemaining", () => {
  it("格式化为分秒并在过期时返回已过期", () => {
    const now = Date.parse("2026-11-19T10:00:00Z");
    expect(formatPairingRemaining("2026-11-19T10:01:30Z", now)).toBe("01:30");
    expect(formatPairingRemaining("2026-11-19T09:59:59Z", now)).toBe("已过期");
    expect(formatPairingRemaining(undefined, now)).toBeUndefined();
  });
});
