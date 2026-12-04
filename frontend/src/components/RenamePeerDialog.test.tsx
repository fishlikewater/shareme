import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { RenamePeerDialog } from "./RenamePeerDialog";

describe("RenamePeerDialog", () => {
  it("默认使用初始化值，保存时提交修剪后的备注", () => {
    const onConfirm = vi.fn();

    render(
      <RenamePeerDialog
        deviceName="办公室副机"
        initialValue="办公室副机"
        onCancel={vi.fn()}
        onConfirm={onConfirm}
      />,
    );

    const input = screen.getByLabelText("设备备注");
    expect(input).toHaveValue("办公室副机");

    fireEvent.change(input, { target: { value: "  老板  " } });
    fireEvent.click(screen.getByRole("button", { name: "保存" }));

    expect(onConfirm).toHaveBeenCalledWith("老板");
  });

  it("清空备注保存会提交空字符串以恢复原名", () => {
    const onConfirm = vi.fn();

    render(
      <RenamePeerDialog
        deviceName="办公室副机"
        initialValue="老板"
        onCancel={vi.fn()}
        onConfirm={onConfirm}
      />,
    );

    fireEvent.change(screen.getByLabelText("设备备注"), { target: { value: "" } });
    fireEvent.click(screen.getByRole("button", { name: "保存" }));

    expect(onConfirm).toHaveBeenCalledWith("");
  });

  it("取消不提交变更", () => {
    const onCancel = vi.fn();
    const onConfirm = vi.fn();

    render(
      <RenamePeerDialog
        deviceName="办公室副机"
        initialValue="办公室副机"
        onCancel={onCancel}
        onConfirm={onConfirm}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "取消" }));

    expect(onCancel).toHaveBeenCalledTimes(1);
    expect(onConfirm).not.toHaveBeenCalled();
  });

  it("处理中禁用输入与按钮", () => {
    render(
      <RenamePeerDialog
        busy
        deviceName="办公室副机"
        initialValue="办公室副机"
        onCancel={vi.fn()}
        onConfirm={vi.fn()}
      />,
    );

    expect(screen.getByLabelText("设备备注")).toBeDisabled();
    expect(screen.getByRole("button", { name: "保存中…" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "取消" })).toBeDisabled();
  });
});
