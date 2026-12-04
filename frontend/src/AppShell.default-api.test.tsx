import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { LocalApi } from "./lib/api";
import type { BootstrapSnapshot } from "./lib/types";

const createDefaultLocalApi = vi.fn();
const notifyDesktopUiReady = vi.fn().mockResolvedValue(undefined);

vi.mock("./lib/api", async () => {
  const actual = await vi.importActual<typeof import("./lib/api")>("./lib/api");
  return {
    ...actual,
    createDefaultLocalApi,
  };
});

const snapshot: BootstrapSnapshot = {
  localDeviceName: "Local Stable",
  health: {
    status: "ok",
    discovery: "broadcast-ok",
    localAPIReady: true,
    agentPort: 19090,
  },
  peers: [],
  pairings: [],
  conversations: [],
  messages: [],
  transfers: [],
  eventSeq: 1,
};

function buildApi(overrides: Partial<LocalApi> = {}): LocalApi {
  return {
    bootstrap: vi.fn().mockResolvedValue(snapshot),
    startPairing: vi.fn(),
    confirmPairing: vi.fn(),
    acceptPairing: vi.fn(),
    rejectPairing: vi.fn(),
    addPeerByAddress: vi.fn(),
    createConversation: vi.fn(),
    setConversationName: vi.fn(),
    sendText: vi.fn(),
    sendFile: vi.fn(),
    pickLocalFile: vi.fn(),
    sendAcceleratedFile: vi.fn(),
    listMessageHistory: vi.fn(),
    listMessageHistoryEndingAt: vi.fn(),
    searchMessages: vi.fn(),
    removeMessage: vi.fn().mockResolvedValue(undefined),
    removeMessages: vi.fn(),
    deletePeer: vi.fn(),
    deleteConversation: vi.fn(),
    setPeerRemark: vi.fn(),
    setPeerPinned: vi.fn(),
    markConversationRead: vi.fn(),
    getSettings: vi.fn().mockResolvedValue({
      deviceName: "Local Stable",
      downloadDir: "D:\\shareme\\downloads",
      maxAutoAcceptFileMB: 100,
    }),
    updateSettings: vi.fn(),
    subscribeEvents: vi.fn(() => ({
      close: vi.fn(),
      reconnect: vi.fn(),
    })),
    notifyUiReady: notifyDesktopUiReady,
    ...overrides,
  };
}

afterEach(() => {
  createDefaultLocalApi.mockReset();
  notifyDesktopUiReady.mockClear();
  vi.resetModules();
});

describe("AppShell default api", () => {
  it("creates the default local api only once across re-renders", async () => {
    createDefaultLocalApi.mockReturnValue(buildApi());

    const { default: AppShell } = await import("./AppShell");
    render(<AppShell />);

    await Promise.resolve();
    await Promise.resolve();
    expect(createDefaultLocalApi).toHaveBeenCalledTimes(1);
  });

  it("notifies desktop ui ready only after the main snapshot is loaded", async () => {
    let resolveBootstrap: ((value: BootstrapSnapshot) => void) | undefined;
    const bootstrap = vi.fn().mockImplementation(
      () =>
        new Promise<BootstrapSnapshot>((resolve) => {
          resolveBootstrap = resolve;
        }),
    );

    createDefaultLocalApi.mockReturnValue(buildApi({ bootstrap }));

    const { default: AppShell } = await import("./AppShell");
    render(<AppShell />);

    expect(notifyDesktopUiReady).not.toHaveBeenCalled();

    resolveBootstrap?.(snapshot);

    await waitFor(() => {
      expect(notifyDesktopUiReady).toHaveBeenCalledTimes(1);
    });
  });

  it("does not notify desktop ui ready when bootstrap falls into the error screen", async () => {
    createDefaultLocalApi.mockReturnValue(
      buildApi({ bootstrap: vi.fn().mockRejectedValue(new Error("bootstrap failed")) }),
    );

    const { default: AppShell } = await import("./AppShell");
    render(<AppShell />);

    await waitFor(() => {
      expect(notifyDesktopUiReady).not.toHaveBeenCalled();
    });
  });

  it("默认渲染会话视图，四入口均可切换且无空白视图", async () => {
    createDefaultLocalApi.mockReturnValue(buildApi());

    const { default: AppShell } = await import("./AppShell");
    render(<AppShell />);

    await waitFor(() => {
      expect(screen.getByRole("main", { name: "会话工作区" })).toBeInTheDocument();
    });
    expect(screen.getByText("还没有会话，选择已配对设备新建一个。")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "设备" }));
    expect(screen.getByRole("main", { name: "设备工作区" })).toBeInTheDocument();
    expect(screen.getByText("还没有已配对设备，去“添加”页配对一台。")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "添加" }));
    expect(screen.getByRole("main", { name: "添加设备工作区" })).toBeInTheDocument();
    expect(screen.getByText("暂时没有待配对设备。")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "设置" }));
    expect(screen.getByRole("main", { name: "设置工作区" })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByLabelText("设备名称")).toHaveValue("Local Stable");
    });

    fireEvent.click(screen.getByRole("button", { name: "会话" }));
    expect(screen.getByRole("main", { name: "会话工作区" })).toBeInTheDocument();
  });
});
