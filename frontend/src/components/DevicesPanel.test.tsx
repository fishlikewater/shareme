import { fireEvent, render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { DevicesPanel, DeviceWorkspace } from "./DevicesPanel";
import type { ConversationListItem, PeerListItem } from "../lib/snapshot-store";

const trustedPeer: PeerListItem = {
  deviceId: "peer-1",
  deviceName: "办公室副机",
  remarkName: "老板机",
  pinned: true,
  trusted: true,
  online: true,
  reachable: true,
  unreadCount: 0,
};

const offlinePeer: PeerListItem = {
  deviceId: "peer-2",
  deviceName: "测试笔记本",
  trusted: true,
  online: false,
  reachable: false,
  unreadCount: 0,
};

const untrustedPeer: PeerListItem = {
  deviceId: "peer-3",
  deviceName: "会议室电脑",
  trusted: false,
  online: true,
  reachable: true,
  unreadCount: 0,
};

const sessionA: ConversationListItem = {
  conversationId: "conv-a",
  peerDeviceId: "peer-1",
  peerDeviceName: "办公室副机",
  name: "项目 A",
  peer: trustedPeer,
  lastMessagePreview: "早上好",
  lastMessageAt: "2026-04-10T08:00:00Z",
};

const sessionB: ConversationListItem = {
  conversationId: "conv-b",
  peerDeviceId: "peer-1",
  peerDeviceName: "办公室副机",
  name: "项目 B",
  peer: trustedPeer,
  lastMessagePreview: "文件已收到",
  lastMessageAt: "2026-04-10T09:00:00Z",
};

function renderPanel(onDeletePeer = vi.fn(), onSelectDevice = vi.fn()) {
  render(
    <DevicesPanel
      onDeletePeer={onDeletePeer}
      onRenamePeer={vi.fn()}
      onSelectDevice={onSelectDevice}
      onTogglePinPeer={vi.fn()}
      peers={[trustedPeer, offlinePeer, untrustedPeer]}
      selectedDeviceId="peer-1"
      sessions={[sessionA, sessionB]}
    />,
  );
  return onDeletePeer;
}

describe("DevicesPanel", () => {
  it("只展示已配对设备，未配对设备不出现", () => {
    renderPanel();

    expect(screen.getByText("老板机")).toBeInTheDocument();
    expect(screen.getByText("测试笔记本")).toBeInTheDocument();
    expect(screen.queryByText("会议室电脑")).not.toBeInTheDocument();
    expect(screen.getByText("已配对 2 台")).toBeInTheDocument();
  });

  it("设备以卡片展示会话数徽章与置顶角标", () => {
    renderPanel();

    const grid = screen.getByRole("list", { name: "已配对设备" });
    expect(grid).toHaveClass("ms-device-grid");
    expect(within(grid).getAllByRole("listitem")).toHaveLength(2);
    const card = screen
      .getAllByRole("listitem")
      .find((item) => within(item).queryByText("老板机"));
    expect(within(card!).getByText("2 个会话")).toBeInTheDocument();
    expect(within(card!).getByText("置顶")).toBeInTheDocument();
    expect(within(card!).getByText("可连接")).toBeInTheDocument();
  });

  it("点击设备卡片主按钮选择对应设备", () => {
    const onSelectDevice = vi.fn();
    renderPanel(vi.fn(), onSelectDevice);

    fireEvent.click(
      screen.getByRole("button", { name: "老板机，已配对，2 个会话" }),
    );

    expect(onSelectDevice).toHaveBeenCalledTimes(1);
    expect(onSelectDevice).toHaveBeenCalledWith(
      expect.objectContaining({ deviceId: "peer-1" }),
    );
  });

  it("再次点击设备操作按钮可收起菜单", () => {
    renderPanel();

    const row = screen.getAllByRole("listitem")[0];
    const trigger = within(row).getByRole("button", { name: "设备操作" });
    fireEvent.click(trigger);
    expect(screen.getByRole("menu", { name: "老板机 操作" })).toBeInTheDocument();

    fireEvent.click(within(row).getByRole("button", { name: "设备操作" }));

    expect(screen.queryByRole("menu", { name: "老板机 操作" })).not.toBeInTheDocument();
  });

  it("解除配对通过 deletePeer 回调执行，且会话行菜单不出现删除设备入口", () => {
    const onDeletePeer = renderPanel();

    const row = screen.getAllByRole("listitem")[0];
    fireEvent.click(within(row).getByRole("button", { name: "设备操作" }));
    expect(screen.queryByRole("menuitem", { name: "删除设备" })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("menuitem", { name: "解除配对" }));

    expect(onDeletePeer).toHaveBeenCalledWith(trustedPeer);
  });

  it("设备操作菜单点击外部区域后关闭", () => {
    renderPanel();

    const row = screen.getAllByRole("listitem")[0];
    fireEvent.click(within(row).getByRole("button", { name: "设备操作" }));
    expect(screen.getByRole("menu", { name: "老板机 操作" })).toBeInTheDocument();

    fireEvent.pointerDown(document.body);

    expect(screen.queryByRole("menu", { name: "老板机 操作" })).not.toBeInTheDocument();
  });

  it("右键打开的菜单点击外部区域后关闭", () => {
    renderPanel();

    fireEvent.contextMenu(screen.getAllByRole("listitem")[1]);
    expect(screen.getByRole("menu", { name: "测试笔记本 操作" })).toBeInTheDocument();

    fireEvent.pointerDown(document.body);

    expect(screen.queryByRole("menu", { name: "测试笔记本 操作" })).not.toBeInTheDocument();
  });

  it("设备详情可打开该设备的会话并携带会话 ID", () => {
    const onOpenConversation = vi.fn();

    render(
      <DeviceWorkspace
        device={trustedPeer}
        onCreateConversation={vi.fn()}
        onOpenConversation={onOpenConversation}
        sessions={[sessionA, sessionB]}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "打开会话 项目 B" }));

    expect(onOpenConversation).toHaveBeenCalledWith(
      expect.objectContaining({ conversationId: "conv-b" }),
    );
  });

  it("设备详情可针对当前设备新建会话", () => {
    const onCreateConversation = vi.fn();

    render(
      <DeviceWorkspace
        device={trustedPeer}
        onCreateConversation={onCreateConversation}
        onOpenConversation={vi.fn()}
        sessions={[]}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "新建会话" }));

    expect(onCreateConversation).toHaveBeenCalledWith("peer-1");
  });

  it("没有选中设备时显示中文空态", () => {
    render(
      <DeviceWorkspace
        onCreateConversation={vi.fn()}
        onOpenConversation={vi.fn()}
        sessions={[]}
      />,
    );

    expect(screen.getByText("选择左侧设备查看备注、会话与配对操作。")).toBeInTheDocument();
  });
});
