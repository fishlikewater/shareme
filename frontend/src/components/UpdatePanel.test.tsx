import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { UpdatePanel } from "./UpdatePanel";
import type { UpdateStatusSnapshot } from "../lib/types";

function buildStatus(overrides: Partial<UpdateStatusSnapshot> = {}): UpdateStatusSnapshot {
  return {
    phase: "idle",
    currentVersion: "1.0.0",
    latestVersion: "",
    releaseNotes: "",
    releaseUrl: "",
    progress: 0,
    error: "",
    checkedAt: "",
    ...overrides,
  };
}

function renderPanel(status?: UpdateStatusSnapshot, supported = true) {
  const handlers = {
    onCheck: vi.fn(),
    onDownload: vi.fn(),
    onApply: vi.fn(),
    onCancel: vi.fn(),
    onOpenRelease: vi.fn(),
  };
  render(
    <UpdatePanel
      appInfo={{ version: "1.0.0" }}
      status={status}
      supported={supported}
      {...handlers}
    />,
  );
  return handlers;
}

describe("UpdatePanel", () => {
  it("展示当前构建版本", () => {
    renderPanel(buildStatus());
    expect(screen.getByText("当前版本：1.0.0")).toBeInTheDocument();
  });

  it("浏览器模式展示不支持说明且不提供更新操作", () => {
    renderPanel(buildStatus({ phase: "unsupported", currentVersion: "" }), false);

    expect(screen.getByText("在线更新仅在桌面版可用，请在桌面应用中检查更新。")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "检查更新" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "下载更新" })).not.toBeInTheDocument();
  });

  it("idle 阶段提示自动检查并提供手动检查", () => {
    const handlers = renderPanel(buildStatus());

    expect(screen.getByText("自动检查会在应用启动后运行，也可以立即检查。")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "检查更新" }));
    expect(handlers.onCheck).toHaveBeenCalledTimes(1);
  });

  it("checking 阶段禁用检查按钮并提示进行中", () => {
    renderPanel(buildStatus({ phase: "checking" }));

    expect(screen.getByRole("status")).toHaveTextContent("正在检查更新…");
    expect(screen.getByRole("button", { name: "检查中…" })).toBeDisabled();
  });

  it("available 阶段展示新版本、发布说明并触发下载，up-to-date 不显示安装按钮", () => {
    const handlers = renderPanel(
      buildStatus({
        phase: "available",
        latestVersion: "1.2.0",
        releaseUrl: "https://github.com/fishlikewater/shareme/releases/tag/v1.2.0",
        releaseNotes: "修复若干问题",
      }),
    );

    expect(screen.getByText("发现新版本 1.2.0。")).toBeInTheDocument();
    expect(screen.getByText("修复若干问题")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "下载更新" }));
    expect(handlers.onDownload).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole("button", { name: "打开发布页面" }));
    expect(handlers.onOpenRelease).toHaveBeenCalledTimes(1);
  });

  it("up-to-date 阶段不显示下载与安装按钮", () => {
    renderPanel(buildStatus({ phase: "up-to-date", latestVersion: "1.0.0" }));

    expect(screen.getByText("已是最新版本。")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "下载更新" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "立即重启安装" })).not.toBeInTheDocument();
  });

  it("downloading 阶段展示进度并支持取消", () => {
    const handlers = renderPanel(
      buildStatus({ phase: "downloading", latestVersion: "1.2.0", progress: 42 }),
    );

    expect(screen.getByRole("progressbar", { name: "下载进度" })).toHaveAttribute(
      "aria-valuenow",
      "42",
    );
    expect(screen.getByText("正在下载 1.2.0：42%")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "检查更新" })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "取消下载" }));
    expect(handlers.onCancel).toHaveBeenCalledTimes(1);
  });

  it("ready 阶段提供立即重启安装并打开发布页面", () => {
    const handlers = renderPanel(
      buildStatus({
        phase: "ready",
        latestVersion: "1.2.0",
        releaseUrl: "https://github.com/fishlikewater/shareme/releases/tag/v1.2.0",
      }),
    );

    expect(screen.getByText(/重启后完成安装/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "立即重启安装" }));
    expect(handlers.onApply).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole("button", { name: "打开发布页面" }));
    expect(handlers.onOpenRelease).toHaveBeenCalledTimes(1);
  });

  it("error 阶段展示错误信息与手动下载回退", () => {
    const handlers = renderPanel(
      buildStatus({
        phase: "error",
        latestVersion: "1.2.0",
        error: "安装目录不可写：C:\\Program Files\\shareme",
        releaseUrl: "https://github.com/fishlikewater/shareme/releases/tag/v1.2.0",
      }),
    );

    expect(screen.getByRole("alert")).toHaveTextContent("安装目录不可写");
    fireEvent.click(screen.getByRole("button", { name: "打开发布页面" }));
    expect(handlers.onOpenRelease).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole("button", { name: "检查更新" }));
    expect(handlers.onCheck).toHaveBeenCalledTimes(1);
  });
});
