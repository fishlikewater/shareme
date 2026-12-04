import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ComponentProps } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ChatPane } from "./ChatPane";
import type { ConversationMessage, PeerSummary } from "../lib/types";

const trustedPeer: PeerSummary = {
  deviceId: "peer-1",
  deviceName: "办公电脑",
  trusted: true,
  online: true,
  reachable: true,
  agentTcpPort: 19090,
};

function trustedChatPaneProps(
  overrides: Partial<ComponentProps<typeof ChatPane>> = {},
): ComponentProps<typeof ChatPane> {
  const defaults: ComponentProps<typeof ChatPane> = {
    peer: trustedPeer,
    messages: [],
    sendingText: false,
    sendingFile: false,
    pickingLocalFile: false,
    sendingAcceleratedFile: false,
    pickedLocalFile: null,
    historyHasMore: false,
    historyLoading: false,
    onSendText: vi.fn(),
    onSendFile: vi.fn().mockResolvedValue(undefined),
    onPickLocalFile: vi.fn(),
    onSendAcceleratedFile: vi.fn(),
    onClearPickedLocalFile: vi.fn(),
    onLoadOlderMessages: vi.fn(),
    onDeleteMessages: vi.fn().mockResolvedValue(undefined),
  };
  return { ...defaults, ...overrides };
}

function renderTrustedChatPane(
  props: Partial<ComponentProps<typeof ChatPane>> = {},
): ComponentProps<typeof ChatPane> {
  const mergedProps = trustedChatPaneProps(props);
  render(<ChatPane {...mergedProps} />);
  return mergedProps;
}

const textMessage: ConversationMessage = {
  messageId: "msg-text-1",
  conversationId: "conv-peer-1",
  direction: "incoming",
  kind: "text",
  body: "复制这段文本",
  status: "sent",
  createdAt: "2026-04-10T08:00:00Z",
};

const scrollHeightDescriptor = Object.getOwnPropertyDescriptor(
  HTMLElement.prototype,
  "scrollHeight",
);
const clientHeightDescriptor = Object.getOwnPropertyDescriptor(
  HTMLElement.prototype,
  "clientHeight",
);

afterEach(() => {
  vi.restoreAllMocks();
  if (scrollHeightDescriptor) {
    Object.defineProperty(HTMLElement.prototype, "scrollHeight", scrollHeightDescriptor);
  } else {
    delete (HTMLElement.prototype as unknown as Record<string, unknown>).scrollHeight;
  }
  if (clientHeightDescriptor) {
    Object.defineProperty(HTMLElement.prototype, "clientHeight", clientHeightDescriptor);
  } else {
    delete (HTMLElement.prototype as unknown as Record<string, unknown>).clientHeight;
  }
});

describe("ChatPane", () => {
  it("普通文件发送按钮直接调用桌面命令，不再依赖隐藏 file input", async () => {
    const onSendFile = vi.fn().mockResolvedValue(undefined);

    renderTrustedChatPane({ onSendFile });

    expect(screen.getByRole("heading", { name: trustedPeer.deviceName })).toBeInTheDocument();
    expect(screen.getByLabelText("当前设备状态")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "更多发送方式" }));
    fireEvent.click(screen.getByRole("button", { name: "选择文件" }));

    expect(onSendFile).toHaveBeenCalledTimes(1);
    expect(screen.queryByTestId("file-input")).not.toBeInTheDocument();
  });

  it("附件菜单提供极速发送入口", () => {
    const onPickLocalFile = vi.fn().mockResolvedValue(undefined);

    renderTrustedChatPane({ onPickLocalFile });

    fireEvent.click(screen.getByRole("button", { name: "更多发送方式" }));
    fireEvent.click(screen.getByRole("button", { name: "极速发送大文件" }));

    expect(onPickLocalFile).toHaveBeenCalledTimes(1);
  });

  it("待发送条可以取消已选文件", () => {
    const onClearPickedLocalFile = vi.fn();

    renderTrustedChatPane({
      pickedLocalFile: {
        localFileId: "lf-1",
        displayName: "archive.iso",
        size: 3_221_225_472,
        acceleratedEligible: true,
      },
      onClearPickedLocalFile,
    });

    expect(screen.getByText("已选本地文件")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "取消已选文件" }));

    expect(onClearPickedLocalFile).toHaveBeenCalledTimes(1);
  });

  it("文本消息右上角提供复制按钮，点击后写入剪贴板", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });

    renderTrustedChatPane({ messages: [textMessage] });

    const copyButton = screen.getByRole("button", { name: "复制消息文本" });
    expect(copyButton).toHaveClass("ms-message-copy-button");
    expect(copyButton).not.toHaveTextContent("复制");
    const icon = copyButton.querySelector(".ms-copy-icon");
    expect(icon).toBeInTheDocument();
    expect(icon?.tagName.toLowerCase()).toBe("svg");

    fireEvent.click(copyButton);

    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith(textMessage.body);
    });
    expect(screen.getByRole("status", { name: "复制结果" })).toHaveTextContent("已复制");
  });

  it("在消息输入框按 Enter 直接发送文字并清空草稿", async () => {
    const onSendText = vi.fn().mockResolvedValue(undefined);
    renderTrustedChatPane({ onSendText });

    const input = screen.getByRole("textbox", { name: "消息输入框" });
    fireEvent.change(input, { target: { value: "你好" } });
    fireEvent.keyDown(input, { key: "Enter", code: "Enter" });

    await waitFor(() => {
      expect(onSendText).toHaveBeenCalledWith("你好");
    });
    await waitFor(() => {
      expect(input).toHaveValue("");
    });
  });

  it("Shift+Enter 保留为输入换行，不触发发送", () => {
    const onSendText = vi.fn().mockResolvedValue(undefined);
    renderTrustedChatPane({ onSendText });

    const input = screen.getByRole("textbox", { name: "消息输入框" });
    fireEvent.change(input, { target: { value: "第一行" } });
    fireEvent.keyDown(input, { key: "Enter", code: "Enter", shiftKey: true });

    expect(onSendText).not.toHaveBeenCalled();
  });

  it("外部文件拖入消息输入框时直接发送该文件", async () => {
    const onSendFile = vi.fn().mockResolvedValue(undefined);
    const file = new File(["hello"], "hello.txt", { type: "text/plain" });
    renderTrustedChatPane({ onSendFile });

    fireEvent.drop(screen.getByRole("textbox", { name: "消息输入框" }), {
      dataTransfer: { files: [file] },
    });

    await waitFor(() => {
      expect(onSendFile).toHaveBeenCalledWith(file);
    });
  });

  it("收发消息以不同方向语义呈现且保留正文", () => {
    const incoming: ConversationMessage = {
      ...textMessage,
      messageId: "msg-in",
      body: "收到的内容",
    };
    const outgoing: ConversationMessage = {
      ...textMessage,
      messageId: "msg-out",
      direction: "outgoing",
      body: "发出的内容",
    };

    renderTrustedChatPane({ messages: [incoming, outgoing] });

    expect(screen.getByRole("article", { name: "收到的消息" })).toHaveTextContent("收到的内容");
    expect(screen.getByRole("article", { name: "我发出的消息" })).toHaveTextContent("发出的内容");
  });

  it("会话内搜索面板可开关且不影响发送区", () => {
    const onSearchMessages = vi.fn().mockResolvedValue({ hits: [] });
    renderTrustedChatPane({ onSearchMessages });

    expect(screen.queryByRole("button", { name: "搜索消息" })).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "会话内搜索" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "搜索消息" }));

    const panel = screen.getByRole("region", { name: "会话内搜索" });
    expect(within(panel).getByRole("searchbox", { name: "搜索消息" })).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "关闭搜索" })[0]).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    expect(screen.getByRole("textbox", { name: "消息输入框" })).toBeInTheDocument();

    fireEvent.click(within(panel).getByRole("button", { name: "关闭搜索" }));

    expect(screen.queryByRole("region", { name: "会话内搜索" })).not.toBeInTheDocument();
  });

  it("未提供搜索回调时不展示搜索入口", () => {
    renderTrustedChatPane();

    expect(screen.queryByRole("button", { name: "搜索消息" })).not.toBeInTheDocument();
  });

  it("批量管理入口位于聊天头部，选择条悬浮显示并可全选后一次请求删除", async () => {
    const onDeleteMessages = vi.fn().mockResolvedValue(undefined);
    const outgoingMessage: ConversationMessage = {
      ...textMessage,
      messageId: "msg-out-1",
      direction: "outgoing",
      body: "发出的内容",
    };

    renderTrustedChatPane({
      messages: [textMessage, outgoingMessage],
      onDeleteMessages,
    });

    const batchEntry = screen.getByRole("button", { name: "批量管理" });
    expect(batchEntry).toHaveAttribute("aria-pressed", "false");
    expect(screen.queryByRole("toolbar", { name: "消息选择工具栏" })).not.toBeInTheDocument();

    fireEvent.click(batchEntry);
    expect(batchEntry).toHaveAttribute("aria-pressed", "true");

    const toolbar = screen.getByRole("toolbar", { name: "消息选择工具栏" });
    expect(toolbar).toHaveTextContent("已选 0 条");
    expect(within(toolbar).getByRole("button", { name: "删除所选(0)" })).toBeDisabled();

    fireEvent.click(within(toolbar).getByRole("button", { name: "全选" }));
    expect(toolbar).toHaveTextContent("已选 2 条");
    expect(screen.queryByRole("button", { name: "复制消息文本" })).not.toBeInTheDocument();

    fireEvent.click(within(toolbar).getByRole("button", { name: "删除所选(2)" }));

    const dialog = screen.getByRole("dialog", { name: "删除所选消息" });
    expect(dialog).toHaveTextContent("将删除选中的 2 条消息，删除后无法恢复。");
    fireEvent.click(within(dialog).getByRole("button", { name: "删除" }));

    await waitFor(() => {
      expect(onDeleteMessages).toHaveBeenCalledTimes(1);
    });
    expect(onDeleteMessages).toHaveBeenCalledWith(["msg-text-1", "msg-out-1"]);
    await waitFor(() => {
      expect(screen.queryByRole("dialog", { name: "删除所选消息" })).not.toBeInTheDocument();
    });
    expect(screen.queryByRole("toolbar", { name: "消息选择工具栏" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "批量管理" })).toHaveAttribute(
      "aria-pressed",
      "false",
    );
    expect(screen.getAllByRole("button", { name: "复制消息文本" })).toHaveLength(2);
  });

  it("取消批量管理会退出选择模式并清空勾选", () => {
    renderTrustedChatPane({ messages: [textMessage] });

    fireEvent.click(screen.getByRole("button", { name: "批量管理" }));
    fireEvent.click(screen.getByRole("button", { name: "全选" }));
    expect(screen.getByRole("toolbar", { name: "消息选择工具栏" })).toHaveTextContent("已选 1 条");

    fireEvent.click(screen.getByRole("button", { name: "取消" }));

    expect(screen.queryByRole("toolbar", { name: "消息选择工具栏" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "批量管理" })).toHaveAttribute(
      "aria-pressed",
      "false",
    );
    expect(screen.getByRole("button", { name: "复制消息文本" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "批量管理" }));
    expect(screen.getByRole("toolbar", { name: "消息选择工具栏" })).toHaveTextContent("已选 0 条");
  });

  it("没有消息时不显示批量管理入口", () => {
    renderTrustedChatPane({ messages: [] });

    expect(screen.queryByRole("button", { name: "批量管理" })).not.toBeInTheDocument();
    expect(screen.queryByRole("toolbar", { name: "消息选择工具栏" })).not.toBeInTheDocument();
  });

  it("切换会话后回到最新消息，同会话内保留上滑位置", () => {
    Object.defineProperty(HTMLElement.prototype, "scrollHeight", {
      configurable: true,
      get: () => 1000,
    });
    Object.defineProperty(HTMLElement.prototype, "clientHeight", {
      configurable: true,
      get: () => 100,
    });
    const props = trustedChatPaneProps({ messages: [textMessage] });

    const { rerender } = render(<ChatPane {...props} conversationId="conv-a" />);
    const list = screen.getByTestId("message-list");
    expect(list.scrollTop).toBe(1000);
    expect(screen.queryByRole("button", { name: "回到底部" })).not.toBeInTheDocument();

    fireEvent.scroll(list, { target: { scrollTop: 0 } });
    expect(screen.getByRole("button", { name: "回到底部" })).toBeInTheDocument();

    rerender(<ChatPane {...props} conversationId="conv-a" />);
    expect(screen.getByTestId("message-list").scrollTop).toBe(0);
    expect(screen.getByRole("button", { name: "回到底部" })).toBeInTheDocument();

    rerender(<ChatPane {...props} conversationId="conv-b" />);
    expect(screen.getByTestId("message-list").scrollTop).toBe(1000);
    expect(screen.queryByRole("button", { name: "回到底部" })).not.toBeInTheDocument();
  });
});
