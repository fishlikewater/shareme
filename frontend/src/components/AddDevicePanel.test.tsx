import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { AddDevicePanel, PairingWorkspace } from "./AddDevicePanel";
import type { PeerListItem } from "../lib/snapshot-store";

const waitingPeer: PeerListItem = {
  deviceId: "peer-2",
  deviceName: "会议室电脑",
  trusted: false,
  online: true,
  reachable: true,
  unreadCount: 0,
};

const trustedPeer: PeerListItem = {
  deviceId: "peer-1",
  deviceName: "办公室副机",
  trusted: true,
  online: true,
  reachable: true,
  unreadCount: 0,
};

describe("AddDevicePanel", () => {
  it("手动地址提交后调用 addPeerByAddress 并显示成功提示", async () => {
    const onAddPeerByAddress = vi.fn().mockResolvedValue(undefined);
    render(
      <AddDevicePanel
        onAddPeerByAddress={onAddPeerByAddress}
        onSelectPeer={vi.fn()}
        peers={[waitingPeer, trustedPeer]}
        selectedPeerId="peer-2"
      />,
    );

    fireEvent.change(screen.getByLabelText("设备地址"), {
      target: { value: " 192.168.1.30:19090 " },
    });
    fireEvent.click(screen.getByRole("button", { name: "添加设备" }));

    await waitFor(() => {
      expect(onAddPeerByAddress).toHaveBeenCalledWith("192.168.1.30:19090");
    });
    expect(screen.getByRole("status")).toHaveTextContent("已添加设备");
    expect(screen.getByLabelText("设备地址")).toHaveValue("");
  });

  it("添加失败时展示错误并保留输入", async () => {
    const onAddPeerByAddress = vi.fn().mockRejectedValue(new Error("无法连接该地址"));
    render(
      <AddDevicePanel
        onAddPeerByAddress={onAddPeerByAddress}
        onSelectPeer={vi.fn()}
        peers={[waitingPeer]}
      />,
    );

    fireEvent.change(screen.getByLabelText("设备地址"), { target: { value: "10.0.0.9" } });
    fireEvent.click(screen.getByRole("button", { name: "添加设备" }));

    await waitFor(() => expect(screen.getByRole("alert")).toHaveTextContent("无法连接该地址"));
    expect(screen.getByLabelText("设备地址")).toHaveValue("10.0.0.9");
  });

  it("未配对设备展示配对入口，已配对设备不出现在添加页", () => {
    render(
      <AddDevicePanel
        onAddPeerByAddress={vi.fn()}
        onSelectPeer={vi.fn()}
        peers={[waitingPeer, trustedPeer]}
      />,
    );

    expect(screen.getByRole("button", { name: /会议室电脑，待配对/ })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /办公室副机/ })).not.toBeInTheDocument();
  });

  it("选中未配对设备后可在配对工作区发起配对", () => {
    const onStartPairing = vi.fn();
    render(
      <PairingWorkspace
        busy={false}
        onAcceptPairing={vi.fn()}
        onConfirmPairing={vi.fn()}
        onRejectPairing={vi.fn()}
        onStartPairing={onStartPairing}
        peer={waitingPeer}
      />,
    );

    expect(screen.getByText("建立信任后再发送")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "开始配对" }));

    expect(onStartPairing).toHaveBeenCalledWith(waitingPeer);
  });

  it("配对工作区在没有选中设备时显示中文空态", () => {
    render(
      <PairingWorkspace
        busy={false}
        onAcceptPairing={vi.fn()}
        onConfirmPairing={vi.fn()}
        onRejectPairing={vi.fn()}
        onStartPairing={vi.fn()}
      />,
    );

    expect(screen.getByText("选择左侧设备发起配对，或输入对方地址添加设备。")).toBeInTheDocument();
  });

  it("空地址不触发添加回调", async () => {
    const onAddPeerByAddress = vi.fn();
    render(
      <AddDevicePanel
        onAddPeerByAddress={onAddPeerByAddress}
        onSelectPeer={vi.fn()}
        peers={[waitingPeer]}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "添加设备" }));

    await waitFor(() => expect(screen.getByRole("alert")).toHaveTextContent("请输入 IP"));
    expect(onAddPeerByAddress).not.toHaveBeenCalled();
  });
});
