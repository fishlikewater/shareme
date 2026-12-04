import { fireEvent, render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import App from "./App";
import type { LocalApi } from "./lib/api";
import type {
  AgentEvent,
  BootstrapSnapshot,
  LocalFileSnapshot,
  MessageSnapshot,
  PairingSnapshot,
  TransferSnapshot,
} from "./lib/types";

function createApi(snapshot: BootstrapSnapshot): LocalApi {
  return {
    bootstrap: vi.fn().mockResolvedValue(snapshot),
    startPairing: vi.fn<(peerDeviceId: string) => Promise<PairingSnapshot>>(),
    confirmPairing: vi.fn<(pairingId: string) => Promise<PairingSnapshot>>(),
    acceptPairing: vi.fn(),
    rejectPairing: vi.fn(),
    addPeerByAddress: vi.fn(),
    createConversation: vi.fn(),
    setConversationName: vi.fn(),
    sendText: vi.fn<(conversationId: string, body: string) => Promise<MessageSnapshot>>(),
    sendFile: vi.fn<(conversationId: string, file?: File) => Promise<TransferSnapshot>>(),
    pickLocalFile: vi.fn<() => Promise<LocalFileSnapshot>>(),
    sendAcceleratedFile: vi.fn<(conversationId: string, localFileId: string) => Promise<TransferSnapshot>>(),
    listMessageHistory: vi.fn(),
    listMessageHistoryEndingAt: vi.fn(),
    searchMessages: vi.fn(),
    deletePeer: vi.fn(),
    deleteConversation: vi.fn(),
    setPeerRemark: vi.fn(),
    setPeerPinned: vi.fn(),
    markConversationRead: vi.fn(),
    removeMessage: vi.fn<(messageId: string) => Promise<void>>().mockResolvedValue(undefined),
    removeMessages: vi.fn(),
    getSettings: vi.fn().mockResolvedValue({
      deviceName: "我的电脑",
      downloadDir: "D:\\shareme\\downloads",
      maxAutoAcceptFileMB: 200,
    }),
    updateSettings: vi.fn(),
    subscribeEvents: vi.fn(
      (_options: { lastEventSeq?: number; onEvent: (event: AgentEvent) => void }) => ({
        close: vi.fn(),
        reconnect: vi.fn(),
      }),
    ),
  };
}

describe("App reachability copy", () => {
  it("设置页展示可连接的服务状态，设备页保留离线但可直连的语义", async () => {
    const snapshot: BootstrapSnapshot = {
      localDeviceName: "我的电脑",
      health: {
        status: "ok",
        discovery: "broadcast-ok",
        localAPIReady: true,
        agentPort: 19090,
      },
      peers: [
        {
          deviceId: "peer-1",
          deviceName: "会议室电脑",
          trusted: true,
          online: false,
          reachable: true,
          agentTcpPort: 19090,
        },
      ],
      pairings: [],
      conversations: [],
      messages: [],
      transfers: [],
      eventSeq: 1,
    };

    render(<App api={createApi(snapshot)} />);

    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole("button", { name: "设置" }));

    expect(await screen.findByText("本机服务已就绪")).toBeInTheDocument();
    expect(screen.getByLabelText("设备名称")).toHaveValue("我的电脑");

    fireEvent.click(screen.getByRole("button", { name: "设备" }));
    const devicesNav = screen.getByRole("navigation", { name: "设备列表" });
    expect(await within(devicesNav).findByText("会议室电脑")).toBeInTheDocument();
    expect(screen.getByText("设备当前离线，历史会话仍可查看。")).toBeInTheDocument();
    expect(screen.getAllByText("可连接").length).toBeGreaterThan(0);
  });
});
