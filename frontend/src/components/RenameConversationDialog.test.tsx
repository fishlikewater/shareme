import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { RenameConversationDialog } from "./RenameConversationDialog";

describe("RenameConversationDialog", () => {
  it("展示当前会话名称并提交新名称", () => {
    const onConfirm = vi.fn();

    render(
      <RenameConversationDialog
        deviceName="办公室副机"
        initialValue="项目 A"
        onCancel={vi.fn()}
        onConfirm={onConfirm}
      />,
    );

    expect(screen.getByRole("dialog", { name: "重命名会话" })).toBeInTheDocument();
    expect(screen.getByLabelText("会话名称")).toHaveValue("项目 A");

    fireEvent.change(screen.getByLabelText("会话名称"), { target: { value: " 项目 B " } });
    fireEvent.click(screen.getByRole("button", { name: "保存" }));

    expect(onConfirm).toHaveBeenCalledWith("项目 B");
  });

  it("取消时不提交", () => {
    const onCancel = vi.fn();
    const onConfirm = vi.fn();

    render(
      <RenameConversationDialog
        deviceName="办公室副机"
        initialValue=""
        onCancel={onCancel}
        onConfirm={onConfirm}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "取消" }));

    expect(onCancel).toHaveBeenCalledTimes(1);
    expect(onConfirm).not.toHaveBeenCalled();
  });
});
