import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { WorkbenchNavRail } from "./WorkbenchNavRail";

describe("WorkbenchNavRail", () => {
  it("展示本机设备名与服务状态，四入口可切换", () => {
    const onSelectView = vi.fn();

    render(
      <WorkbenchNavRail
        activeView="sessions"
        localDeviceName="小鱼的工作站"
        onSelectView={onSelectView}
        onToggleSidebar={vi.fn()}
        serviceStatusText="本机服务已就绪"
        serviceStatusTone="ok"
        sidebarCollapsed={false}
        unreadTotal={0}
      />,
    );

    expect(screen.getByText("小鱼的工作站")).toBeInTheDocument();
    expect(screen.getByRole("img", { name: "本机服务已就绪" })).toBeInTheDocument();

    const sessionsButton = screen.getByRole("button", { name: "会话" });
    expect(sessionsButton).toHaveAttribute("aria-pressed", "true");
    for (const label of ["设备", "添加", "设置"]) {
      expect(screen.getByRole("button", { name: label })).toHaveAttribute("aria-pressed", "false");
    }

    fireEvent.click(screen.getByRole("button", { name: "设备" }));
    expect(onSelectView).toHaveBeenCalledWith("devices");

    fireEvent.click(screen.getByRole("button", { name: "添加" }));
    expect(onSelectView).toHaveBeenCalledWith("add");

    fireEvent.click(screen.getByRole("button", { name: "设置" }));
    expect(onSelectView).toHaveBeenCalledWith("settings");

    fireEvent.click(sessionsButton);
    expect(onSelectView).toHaveBeenCalledWith("sessions");
  });

  it("未读总数以徽标展示在会话入口并封顶 99+", () => {
    render(
      <WorkbenchNavRail
        activeView="settings"
        localDeviceName="my-pc"
        onSelectView={vi.fn()}
        onToggleSidebar={vi.fn()}
        serviceStatusText="网络状态需要关注"
        serviceStatusTone="warn"
        sidebarCollapsed={false}
        unreadTotal={120}
      />,
    );

    const badge = screen.getByText("99+");
    expect(badge).toHaveAttribute("aria-label", "120 条未读");
    expect(screen.getByRole("button", { name: "设置" })).toHaveAttribute("aria-pressed", "true");
  });

  it("折叠按钮随状态切换语义并触发回调", () => {
    const onToggleSidebar = vi.fn();
    const baseProps = {
      activeView: "sessions" as const,
      localDeviceName: "my-pc",
      onSelectView: vi.fn(),
      onToggleSidebar,
      serviceStatusText: "本机服务已就绪",
      serviceStatusTone: "ok" as const,
      unreadTotal: 0,
    };

    const { rerender } = render(
      <WorkbenchNavRail {...baseProps} sidebarCollapsed={false} />,
    );

    const collapseButton = screen.getByRole("button", { name: "收起侧栏" });
    expect(collapseButton).toHaveAttribute("aria-expanded", "true");
    fireEvent.click(collapseButton);
    expect(onToggleSidebar).toHaveBeenCalledTimes(1);

    rerender(<WorkbenchNavRail {...baseProps} sidebarCollapsed={true} />);

    expect(
      screen.getByRole("button", { name: "展开侧栏" }),
    ).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("button", { name: "收起侧栏" })).not.toBeInTheDocument();
  });

  it("服务状态按 tone 映射到状态点样式", () => {
    render(
      <WorkbenchNavRail
        activeView="sessions"
        localDeviceName="my-pc"
        onSelectView={vi.fn()}
        onToggleSidebar={vi.fn()}
        serviceStatusText="传输服务异常"
        serviceStatusTone="error"
        sidebarCollapsed={false}
        unreadTotal={2}
      />,
    );

    const dot = screen.getByRole("img", { name: "传输服务异常" });
    expect(dot.className).toContain("ms-status-dot--error");
    expect(screen.getByText("2")).toHaveAttribute("aria-label", "2 条未读");
  });
});
