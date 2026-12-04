import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { MessageSearchPanel } from "./MessageSearchPanel";
import type { MessageSearchHit } from "../lib/types";

const targetHit: MessageSearchHit = {
  message: {
    messageId: "msg-hit-1",
    conversationId: "conv-1",
    direction: "incoming",
    kind: "text",
    body: "目标消息正文",
    status: "sent",
    createdAt: "2026-04-10T08:10:00Z",
  },
  cursor: "cursor-hit-1",
};

function renderPanel(overrides: Partial<Parameters<typeof MessageSearchPanel>[0]> = {}) {
  const onSearch = vi.fn().mockResolvedValue({ hits: [] });
  const onSelectHit = vi.fn();
  const onClose = vi.fn();
  render(
    <MessageSearchPanel
      onClose={onClose}
      onSearch={onSearch}
      onSelectHit={onSelectHit}
      {...overrides}
    />,
  );
  return { onSearch, onSelectHit, onClose };
}

async function advanceSearchDebounce(ms = 300) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

afterEach(() => {
  vi.useRealTimers();
});

describe("MessageSearchPanel", () => {
  it("输入停顿 300ms 后才发起搜索，且空白关键词不搜索", async () => {
    vi.useFakeTimers();
    const { onSearch } = renderPanel();
    const input = screen.getByRole("searchbox", { name: "搜索消息" });

    fireEvent.change(input, { target: { value: "  " } });
    await advanceSearchDebounce();
    expect(onSearch).not.toHaveBeenCalled();

    fireEvent.change(input, { target: { value: "hel" } });
    await advanceSearchDebounce(200);
    expect(onSearch).not.toHaveBeenCalled();

    fireEvent.change(input, { target: { value: "hello" } });
    await advanceSearchDebounce(299);
    expect(onSearch).not.toHaveBeenCalled();

    await advanceSearchDebounce(1);
    expect(onSearch).toHaveBeenCalledTimes(1);
    expect(onSearch).toHaveBeenCalledWith("hello");
  });

  it("无匹配结果时给出空态提示", async () => {
    vi.useFakeTimers();
    renderPanel({ onSearch: vi.fn().mockResolvedValue({ hits: [] }) });

    fireEvent.change(screen.getByRole("searchbox", { name: "搜索消息" }), {
      target: { value: "不存在" },
    });
    await advanceSearchDebounce();

    expect(screen.getByRole("status")).toHaveTextContent("未找到匹配消息");
  });

  it("搜索失败时展示错误信息", async () => {
    vi.useFakeTimers();
    renderPanel({ onSearch: vi.fn().mockRejectedValue(new Error("搜索服务不可用")) });

    fireEvent.change(screen.getByRole("searchbox", { name: "搜索消息" }), {
      target: { value: "文件" },
    });
    await advanceSearchDebounce();

    expect(screen.getByRole("alert")).toHaveTextContent("搜索服务不可用");
  });

  it("点击命中结果会回调完整命中信息", async () => {
    vi.useFakeTimers();
    const { onSelectHit } = renderPanel({
      onSearch: vi.fn().mockResolvedValue({ hits: [targetHit] }),
    });

    fireEvent.change(screen.getByRole("searchbox", { name: "搜索消息" }), {
      target: { value: "目标" },
    });
    await advanceSearchDebounce();

    const results = screen.getByRole("list", { name: "搜索结果" });
    fireEvent.click(screen.getByRole("button", { name: /目标消息正文/ }));

    expect(results).toBeInTheDocument();
    expect(onSelectHit).toHaveBeenCalledWith(targetHit);
  });

  it("关闭按钮触发 onClose", () => {
    const { onClose } = renderPanel();

    fireEvent.click(screen.getByRole("button", { name: "关闭搜索" }));

    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
