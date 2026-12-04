import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { ConfirmDialog } from "./ConfirmDialog";

describe("ConfirmDialog", () => {
  it("展示标题与描述，确认和取消分别触发回调", () => {
    const onConfirm = vi.fn();
    const onCancel = vi.fn();

    render(
      <ConfirmDialog
        description="删除后不可恢复。"
        onCancel={onCancel}
        onConfirm={onConfirm}
        title="删除设备"
      />,
    );

    expect(screen.getByRole("dialog", { name: "删除设备" })).toBeInTheDocument();
    expect(screen.getByText("删除后不可恢复。")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "确认" }));
    expect(onConfirm).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole("button", { name: "取消" }));
    expect(onCancel).toHaveBeenCalledTimes(1);
  });

  it("危险操作用危险样式按钮", () => {
    render(
      <ConfirmDialog
        confirmLabel="删除"
        onCancel={vi.fn()}
        onConfirm={vi.fn()}
        title="删除会话"
        tone="danger"
      />,
    );

    expect(screen.getByRole("button", { name: "删除" })).toHaveClass("ms-button--danger");
  });

  it("处理中时两个按钮都禁用且主按钮显示加载态", () => {
    render(
      <ConfirmDialog
        busy
        confirmLabel="删除"
        onCancel={vi.fn()}
        onConfirm={vi.fn()}
        title="删除设备"
      />,
    );

    expect(screen.getByRole("button", { name: "处理中…" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "取消" })).toBeDisabled();
  });
});
