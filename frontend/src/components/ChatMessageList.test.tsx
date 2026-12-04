import { fireEvent, render, screen, within } from "@testing-library/react";
import type { ComponentProps } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ChatMessageList } from "./ChatMessageList";
import type { ConversationMessage } from "../lib/types";

function makeMessage(
  messageId: string,
  direction: "incoming" | "outgoing",
  createdAt: string,
): ConversationMessage {
  return {
    messageId,
    conversationId: "conv-1",
    direction,
    kind: "text",
    body: `body-${messageId}`,
    status: "sent",
    createdAt,
  };
}

function makeProps(overrides: Partial<ComponentProps<typeof ChatMessageList>> = {}) {
  return {
    messages: [] as ConversationMessage[],
    historyHasMore: false,
    historyLoading: false,
    onCopyText: vi.fn().mockResolvedValue(undefined),
    onDeleteMessage: vi.fn().mockResolvedValue(undefined),
    onLoadOlder: vi.fn().mockResolvedValue(undefined),
    ...overrides,
  };
}

function defineScrollMetrics(
  element: HTMLElement,
  metrics: { scrollHeight: number; clientHeight: number },
) {
  Object.defineProperty(element, "scrollHeight", {
    configurable: true,
    value: metrics.scrollHeight,
  });
  Object.defineProperty(element, "clientHeight", {
    configurable: true,
    value: metrics.clientHeight,
  });
}

afterEach(() => {
  vi.restoreAllMocks();
  Reflect.deleteProperty(Element.prototype, "scrollIntoView");
});

describe("ChatMessageList", () => {
  it("未读分隔线出现在边界后首条收到消息之前", () => {
    const messages = [
      makeMessage("msg-before", "incoming", "2026-04-10T07:59:00Z"),
      makeMessage("msg-out", "outgoing", "2026-04-10T08:01:00Z"),
      makeMessage("msg-after", "incoming", "2026-04-10T08:02:00Z"),
    ];

    render(
      <ChatMessageList
        {...makeProps({
          messages,
          unreadBoundaryAt: "2026-04-10T08:00:00Z",
        })}
      />,
    );

    const divider = screen.getByRole("separator", { name: "以下为新消息" });
    const before = document.querySelector<HTMLElement>('[data-message-id="msg-before"]')!;
    const after = document.querySelector<HTMLElement>('[data-message-id="msg-after"]')!;

    expect(divider.compareDocumentPosition(after) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(divider.compareDocumentPosition(before) & Node.DOCUMENT_POSITION_PRECEDING).toBeTruthy();
  });

  it("没有未读边界时不渲染分隔线", () => {
    render(
      <ChatMessageList
        {...makeProps({ messages: [makeMessage("msg-1", "incoming", "2026-04-10T08:00:00Z")] })}
      />,
    );

    expect(screen.queryByRole("separator", { name: "以下为新消息" })).not.toBeInTheDocument();
  });

  it("离开底部后展示回到底部按钮并累计新消息数", () => {
    const firstPage = [
      makeMessage("msg-1", "incoming", "2026-04-10T08:00:00Z"),
      makeMessage("msg-2", "incoming", "2026-04-10T08:01:00Z"),
    ];
    const props = makeProps({ messages: firstPage });
    const { rerender } = render(<ChatMessageList {...props} />);

    const list = screen.getByTestId("message-list");
    defineScrollMetrics(list, { scrollHeight: 1000, clientHeight: 100 });
    fireEvent.scroll(list, { target: { scrollTop: 0 } });
    expect(screen.getByRole("button", { name: "回到底部" })).toBeInTheDocument();

    rerender(
      <ChatMessageList
        {...props}
        messages={[...firstPage, makeMessage("msg-3", "incoming", "2026-04-10T08:02:00Z")]}
      />,
    );

    const jumpButton = screen.getByRole("button", { name: "回到底部，1 条新消息" });
    expect(jumpButton).toHaveTextContent("回到底部");
    expect(jumpButton.querySelector(".ms-jump-latest__count")).toHaveTextContent("1");

    fireEvent.click(jumpButton);

    expect(screen.queryByRole("button", { name: /回到底部/ })).not.toBeInTheDocument();
  });

  it("加载更早消息后保持滚动位置不跳动", () => {
    const firstPage = [
      makeMessage("msg-2", "incoming", "2026-04-10T08:01:00Z"),
      makeMessage("msg-3", "incoming", "2026-04-10T08:02:00Z"),
    ];
    const props = makeProps({ messages: firstPage, historyHasMore: true });
    const { rerender } = render(<ChatMessageList {...props} />);

    const list = screen.getByTestId("message-list");
    defineScrollMetrics(list, { scrollHeight: 1000, clientHeight: 100 });
    fireEvent.scroll(list, { target: { scrollTop: 0 } });

    expect(props.onLoadOlder).toHaveBeenCalledTimes(1);

    defineScrollMetrics(list, { scrollHeight: 1500, clientHeight: 100 });
    rerender(
      <ChatMessageList
        {...props}
        messages={[makeMessage("msg-1", "incoming", "2026-04-10T08:00:00Z"), ...firstPage]}
      />,
    );

    expect(list.scrollTop).toBe(500);
  });

  it("历史全部加载后提示已显示全部历史消息", () => {
    const messages = [makeMessage("msg-1", "incoming", "2026-04-10T08:00:00Z")];
    const props = makeProps({ messages, historyHasMore: true });
    const { rerender } = render(<ChatMessageList {...props} />);

    const status = screen.getByRole("status");
    expect(status).toHaveTextContent("继续上滑可加载更早消息");
    expect(status).not.toHaveTextContent("已显示全部历史消息");

    rerender(<ChatMessageList {...props} historyHasMore={false} />);
    expect(status).toHaveTextContent("已显示全部历史消息");
    expect(status).not.toHaveTextContent("继续上滑可加载更早消息");

    rerender(<ChatMessageList {...props} messages={[]} historyHasMore={false} />);
    expect(status).not.toHaveTextContent("已显示全部历史消息");
  });

  it("只有发出的消息显示投递状态", () => {
    render(
      <ChatMessageList
        {...makeProps({
          messages: [
            makeMessage("msg-in", "incoming", "2026-04-10T08:00:00Z"),
            makeMessage("msg-out", "outgoing", "2026-04-10T08:01:00Z"),
          ],
        })}
      />,
    );

    const incoming = screen.getByLabelText("收到的消息");
    const outgoing = screen.getByLabelText("我发出的消息");
    expect(within(incoming).queryByText("已发送")).not.toBeInTheDocument();
    expect(within(outgoing).getByText("已发送")).toBeInTheDocument();
  });

  it("高亮消息出现时滚动到可视区域", () => {
    const scrollIntoView = vi.fn();
    Object.defineProperty(Element.prototype, "scrollIntoView", {
      configurable: true,
      value: scrollIntoView,
    });

    const messages = [
      makeMessage("msg-1", "incoming", "2026-04-10T08:00:00Z"),
      makeMessage("msg-2", "incoming", "2026-04-10T08:01:00Z"),
    ];
    const props = makeProps({ messages });
    const { rerender } = render(<ChatMessageList {...props} />);

    expect(scrollIntoView).not.toHaveBeenCalled();

    rerender(<ChatMessageList {...props} highlightMessageId="msg-2" />);

    expect(scrollIntoView).toHaveBeenCalledWith({ behavior: "smooth", block: "center" });
    expect(
      document.querySelector('[data-message-id="msg-2"]')?.classList.contains("ms-message-card--highlight"),
    ).toBe(true);
  });

  it("选择模式下隐藏复制与删除操作，并按勾选状态回传", () => {
    const onToggleMessageSelection = vi.fn();
    const messages = [
      makeMessage("msg-1", "incoming", "2026-04-10T08:00:00Z"),
      makeMessage("msg-2", "outgoing", "2026-04-10T08:01:00Z"),
    ];

    render(
      <ChatMessageList
        {...makeProps({
          messages,
          selectionMode: true,
          selectedMessageIds: new Set(["msg-2"]),
          onToggleMessageSelection,
        })}
      />,
    );

    expect(screen.queryByRole("button", { name: "复制消息文本" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "删除消息" })).not.toBeInTheDocument();

    const selectedToggle = screen.getByRole("button", { name: "选择消息 msg-2" });
    expect(selectedToggle).toHaveAttribute("aria-pressed", "true");
    expect(selectedToggle).toHaveTextContent("✓");

    const unselectedToggle = screen.getByRole("button", { name: "选择消息 msg-1" });
    expect(unselectedToggle).toHaveAttribute("aria-pressed", "false");

    fireEvent.click(unselectedToggle);
    expect(onToggleMessageSelection).toHaveBeenCalledWith("msg-1");
  });

  it("选择模式下文件消息不显示删除按钮但可选择", () => {
    const onToggleMessageSelection = vi.fn();
    const fileMessage: ConversationMessage = {
      ...makeMessage("msg-file", "outgoing", "2026-04-10T08:02:00Z"),
      kind: "file",
      body: "archive.zip",
      status: "sent",
    };

    render(
      <ChatMessageList
        {...makeProps({
          messages: [fileMessage],
          selectionMode: true,
          selectedMessageIds: new Set<string>(),
          onToggleMessageSelection,
        })}
      />,
    );

    expect(screen.queryByRole("button", { name: "删除消息" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "选择消息 msg-file" }));
    expect(onToggleMessageSelection).toHaveBeenCalledWith("msg-file");
  });
});
