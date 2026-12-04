import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { SettingsPanel, SettingsSidebar } from "./SettingsPanel";
import type { SettingsSnapshot } from "../lib/types";

const settings: SettingsSnapshot = {
  deviceName: "my-pc",
  downloadDir: "D:\\shareme\\downloads",
  maxAutoAcceptFileMB: 200,
};

function renderSettings(onSave: (next: SettingsSnapshot) => Promise<void>) {
  return render(
    <SettingsPanel
      onSave={onSave}
      onThemeChange={vi.fn()}
      settings={settings}
      theme="light"
    />,
  );
}

describe("SettingsPanel", () => {
  it("展示设备名称、下载目录与自动接收上限并回填当前值", () => {
    renderSettings(vi.fn());

    expect(screen.getByLabelText("设备名称")).toHaveValue("my-pc");
    expect(screen.getByLabelText("下载目录")).toHaveValue("D:\\shareme\\downloads");
    expect(screen.getByLabelText("自动接收上限（MB）")).toHaveValue(200);
  });

  it("三字段保存调用 onSave 并在保存后回填新值", async () => {
    const onSave = vi.fn().mockResolvedValue(undefined);
    const { rerender } = renderSettings(onSave);

    fireEvent.change(screen.getByLabelText("设备名称"), { target: { value: " 小鱼的工作站 " } });
    fireEvent.change(screen.getByLabelText("下载目录"), { target: { value: "E:\\inbox" } });
    fireEvent.change(screen.getByLabelText("自动接收上限（MB）"), { target: { value: "512" } });
    fireEvent.click(screen.getByRole("button", { name: "保存设置" }));

    await waitFor(() => {
      expect(onSave).toHaveBeenCalledWith({
        deviceName: "小鱼的工作站",
        downloadDir: "E:\\inbox",
        maxAutoAcceptFileMB: 512,
      });
    });
    expect(screen.getByRole("status")).toHaveTextContent("设置已保存");

    const nextSettings: SettingsSnapshot = {
      deviceName: "小鱼的工作站",
      downloadDir: "E:\\inbox",
      maxAutoAcceptFileMB: 512,
    };
    rerender(
      <SettingsPanel
        onSave={onSave}
        onThemeChange={vi.fn()}
        settings={nextSettings}
        theme="light"
      />,
    );
    expect(screen.getByLabelText("设备名称")).toHaveValue("小鱼的工作站");
    expect(screen.getByLabelText("下载目录")).toHaveValue("E:\\inbox");
    expect(screen.getByLabelText("自动接收上限（MB）")).toHaveValue(512);
  });

  it("保存失败时展示错误信息", async () => {
    const onSave = vi.fn().mockRejectedValue(new Error("磁盘不可写"));
    renderSettings(onSave);

    fireEvent.click(screen.getByRole("button", { name: "保存设置" }));

    await waitFor(() => expect(screen.getByRole("alert")).toHaveTextContent("磁盘不可写"));
  });

  it("设备名称为空或上限非法时不触发保存", async () => {
    const onSave = vi.fn();
    renderSettings(onSave);

    fireEvent.change(screen.getByLabelText("设备名称"), { target: { value: "  " } });
    fireEvent.click(screen.getByRole("button", { name: "保存设置" }));
    expect(screen.getByRole("alert")).toHaveTextContent("请输入本机设备名称");

    fireEvent.change(screen.getByLabelText("设备名称"), { target: { value: "my-pc" } });
    for (const invalidLimit of ["0", "-1", "1.5"]) {
      fireEvent.change(screen.getByLabelText("自动接收上限（MB）"), {
        target: { value: invalidLimit },
      });
      fireEvent.click(screen.getByRole("button", { name: "保存设置" }));
      expect(screen.getByRole("alert")).toHaveTextContent("自动接收上限必须是大于 0 的整数 MB");
    }

    expect(onSave).not.toHaveBeenCalled();
  });

  it("外观设置展示当前主题并可切换，保存设置不受影响", async () => {
    const onSave = vi.fn().mockResolvedValue(undefined);
    const onThemeChange = vi.fn();
    const { rerender } = render(
      <SettingsPanel
        onSave={onSave}
        onThemeChange={onThemeChange}
        settings={settings}
        theme="light"
      />,
    );

    const light = screen.getByRole("radio", { name: "浅色" });
    const dark = screen.getByRole("radio", { name: "深色" });
    expect(light).toHaveAttribute("aria-checked", "true");
    expect(dark).toHaveAttribute("aria-checked", "false");

    fireEvent.click(dark);
    expect(onThemeChange).toHaveBeenCalledWith("dark");
    expect(onSave).not.toHaveBeenCalled();

    rerender(
      <SettingsPanel
        onSave={onSave}
        onThemeChange={onThemeChange}
        settings={settings}
        theme="dark"
      />,
    );
    expect(screen.getByRole("radio", { name: "深色" })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByRole("radio", { name: "浅色" })).toHaveAttribute("aria-checked", "false");
  });

  it("渲染传入的软件更新面板", () => {
    render(
      <SettingsPanel
        onSave={vi.fn()}
        onThemeChange={vi.fn()}
        settings={settings}
        theme="light"
        updatePanel={<section aria-label="软件更新">更新卡片内容</section>}
      />,
    );

    expect(screen.getByText("更新卡片内容")).toBeInTheDocument();
  });

  it("有网络问题时展示提示列表", () => {    render(
      <SettingsPanel
        issues={["广播端口被占用", "发现服务降级"]}
        onSave={vi.fn()}
        onThemeChange={vi.fn()}
        settings={settings}
        theme="light"
      />,
    );

    expect(screen.getByText("广播端口被占用")).toBeInTheDocument();
    expect(screen.getByText("发现服务降级")).toBeInTheDocument();
  });

  it("设置侧栏展示本机身份与服务状态", () => {
    render(
      <SettingsSidebar
        localDeviceName="my-pc"
        serviceStatusText="本机服务已就绪"
        serviceStatusTone="ok"
      />,
    );

    expect(screen.getByText("本机设备")).toBeInTheDocument();
    expect(screen.getByText("my-pc")).toBeInTheDocument();
    expect(screen.getByText("本机服务已就绪")).toBeInTheDocument();
  });
});
