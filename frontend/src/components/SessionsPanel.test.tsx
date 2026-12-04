import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ComponentProps } from "react";
import { describe, expect, it, vi } from "vitest";

import { SessionsPanel, formatConversationTime } from "./SessionsPanel";
import type { ConversationListItem, PeerListItem } from "../lib/snapshot-store";

const deviceA: PeerListItem = {
  deviceId: "peer-1",
  deviceName: "办公室副机",
  trusted: true,
  online: true,
  reachable: true,
  unreadCount: 0,
};

const deviceB: PeerListItem = {
  deviceId: "peer-2",
  deviceName: "测试笔记本",
  trusted: true,
  online: true,
  reachable: true,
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
  peer: deviceA,
  unreadCount: 1,
  lastMessagePreview: "早上好",
  lastMessageAt: "2026-04-10T08:00:00Z",
};

const sessionB: ConversationListItem = {
  conversationId: "conv-b",
  peerDeviceId: "peer-1",
  peerDeviceName: "办公室副机",
  name: "项目 B",
  peer: deviceA,
  lastMessagePreview: "文件已收到",
  lastMessageAt: "2026-04-10T09:00:00Z",
};

function renderPanel(overrides: Partial<ComponentProps<typeof SessionsPanel>> = {}) {
  const props: ComponentProps<typeof SessionsPanel> = {
    sessions: [sessionA, sessionB],
    devices: [deviceA, deviceB, untrustedPeer],
    selectedConversationId: "conv-a",
    onSelectConversation: vi.fn(),
    onCreateConversation: vi.fn().mockResolvedValue(undefined),
    onRenameConversation: vi.fn(),
    onDeleteConversation: vi.fn(),
    ...overrides,
  };
  render(<SessionsPanel {...props} />);
  return props;
}

describe("SessionsPanel", () => {
  it("同一设备的不同会话独立显示并可切换", () => {
    const props = renderPanel();

    const first = screen.getByRole("button", { name: /项目 A/ });
    const second = screen.getByRole("button", { name: /项目 B/ });
    expect(first).toHaveAttribute("aria-pressed", "true");
    expect(second).toHaveAttribute("aria-pressed", "false");

    fireEvent.click(second);
    expect(props.onSelectConversation).toHaveBeenCalledWith(sessionB);
  });

  it("删除会话只回调目标会话，设备仍可用于新建会话", async () => {
    const props = renderPanel();

    const row = screen.getAllByRole("listitem")[0];
    fireEvent.click(within(row).getByRole("button", { name: "会话操作" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "删除会话" }));

    expect(props.onDeleteConversation).toHaveBeenCalledWith(sessionA);

    fireEvent.click(screen.getByRole("button", { name: "新建会话" }));
    const form = screen.getByRole("form", { name: "新建会话" });
    expect(within(form).getByRole("option", { name: "办公室副机" })).toBeInTheDocument();
  });

  it("重命名会话回调携带会话对象", () => {
    const props = renderPanel();

    const row = screen.getAllByRole("listitem")[1];
    fireEvent.click(within(row).getByRole("button", { name: "会话操作" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "重命名会话" }));

    expect(props.onRenameConversation).toHaveBeenCalledWith(sessionB);
  });

  it("会话行展示预览、时间与未读徽标", () => {
    renderPanel();

    const row = screen.getAllByRole("listitem")[0];
    expect(within(row).getByText("早上好")).toBeInTheDocument();
    expect(within(row).getByLabelText("1 条未读")).toBeInTheDocument();
    expect(within(row).getByText("04-10")).toBeInTheDocument();
  });

  it("再次点击会话操作按钮可收起菜单", () => {
    renderPanel();

    const row = screen.getAllByRole("listitem")[0];
    const trigger = within(row).getByRole("button", { name: "会话操作" });
    fireEvent.click(trigger);
    expect(screen.getByRole("menu", { name: "项目 A 操作" })).toBeInTheDocument();

    fireEvent.click(within(row).getByRole("button", { name: "会话操作" }));

    expect(screen.queryByRole("menu", { name: "项目 A 操作" })).not.toBeInTheDocument();
  });

  it("会话操作菜单点击外部区域后关闭", () => {
    renderPanel();

    const row = screen.getAllByRole("listitem")[0];
    fireEvent.click(within(row).getByRole("button", { name: "会话操作" }));
    expect(screen.getByRole("menu", { name: "项目 A 操作" })).toBeInTheDocument();

    fireEvent.pointerDown(document.body);

    expect(screen.queryByRole("menu", { name: "项目 A 操作" })).not.toBeInTheDocument();
  });

  it("右键打开的会话菜单点击外部区域后关闭", () => {
    renderPanel();

    fireEvent.contextMenu(screen.getAllByRole("listitem")[1]);
    expect(screen.getByRole("menu", { name: "项目 B 操作" })).toBeInTheDocument();

    fireEvent.pointerDown(document.body);

    expect(screen.queryByRole("menu", { name: "项目 B 操作" })).not.toBeInTheDocument();
  });

  it("内联新建选择设备与名称后调用创建回调并收起表单", async () => {
    const props = renderPanel();

    fireEvent.click(screen.getByRole("button", { name: "新建会话" }));
    const form = screen.getByRole("form", { name: "新建会话" });
    expect(within(form).queryByRole("option", { name: "会议室电脑" })).not.toBeInTheDocument();

    fireEvent.change(within(form).getByLabelText("选择设备"), { target: { value: "peer-2" } });
    fireEvent.change(within(form).getByLabelText("会话名称"), { target: { value: " 新会话 " } });
    fireEvent.click(within(form).getByRole("button", { name: "创建" }));

    await waitFor(() => {
      expect(props.onCreateConversation).toHaveBeenCalledWith("peer-2", "新会话");
    });
    await waitFor(() => {
      expect(screen.queryByRole("form", { name: "新建会话" })).not.toBeInTheDocument();
    });
  });

  it("没有会话时显示中文空态", () => {
    renderPanel({ sessions: [] });

    expect(screen.getByText("还没有会话，选择已配对设备新建一个。")).toBeInTheDocument();
  });

  it("格式化会话时间：当天显示时分，跨天显示月日", () => {
    const now = new Date(2026, 3, 10, 12, 0, 0).getTime();
    const sameDay = new Date(2026, 3, 10, 9, 5, 0).toISOString();
    const otherDay = new Date(2026, 3, 9, 23, 0, 0).toISOString();

    expect(formatConversationTime(sameDay, now)).toBe("09:05");
    expect(formatConversationTime(otherDay, now)).toBe("04-09");
    expect(formatConversationTime("not-a-time", now)).toBeUndefined();
  });
});
