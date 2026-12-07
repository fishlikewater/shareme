import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import App from "./App";
import type { LocalApi } from "./lib/api";
import type {
  AgentEvent,
  BootstrapSnapshot,
  ConversationSnapshot,
  LocalFileSnapshot,
  MessageHistoryPage,
  MessageSearchPage,
  MessageSnapshot,
  PairingSnapshot,
  PeerSnapshot,
  SettingsSnapshot,
  TransferSnapshot,
} from "./lib/types";

const originalRuntime = (window as Window & { runtime?: unknown }).runtime;

afterEach(() => {
  vi.useRealTimers();
  Object.defineProperty(window, "runtime", {
    configurable: true,
    value: originalRuntime,
  });
  localStorage.clear();
  delete document.documentElement.dataset.theme;
});

class FakeApi implements LocalApi {
  private eventHandler?: (event: AgentEvent) => void;
  readonly startedPairings: string[] = [];
  readonly confirmedPairings: string[] = [];
  readonly acceptedPairings: string[] = [];
  readonly rejectedPairings: string[] = [];
  readonly sentTexts: Array<{ conversationId: string; body: string }> = [];
  readonly sentFiles: Array<{ conversationId: string; fileName?: string }> = [];
  readonly sentFilePaths: Array<{ conversationId: string; path: string }> = [];
  readonly pickedLocalFiles: number[] = [];
  readonly sentAcceleratedFiles: Array<{ conversationId: string; localFileId: string }> = [];
  readonly listedHistory: Array<{ conversationId: string; beforeCursor?: string }> = [];
  readonly removedMessages: string[] = [];
  readonly removedMessageBatches: Array<{ conversationId: string; messageIds: string[] }> = [];
  readonly createdConversations: Array<{ peerDeviceId: string; name: string }> = [];
  readonly renamedConversations: Array<{ conversationId: string; name: string }> = [];
  readonly updatedSettings: SettingsSnapshot[] = [];
  readonly deletedPeers: string[] = [];
  readonly deletedConversations: string[] = [];
  readonly remarks: Array<{ deviceId: string; remarkName: string }> = [];
  readonly pinnedState: Array<{ deviceId: string; pinned: boolean }> = [];
  readonly readConversations: string[] = [];
  private settings: SettingsSnapshot;

  constructor(private readonly snapshot: BootstrapSnapshot) {
    this.settings = {
      deviceName: snapshot.localDeviceName,
      downloadDir: "D:\\shareme\\downloads",
      maxAutoAcceptFileMB: 200,
    };
  }

  async bootstrap(): Promise<BootstrapSnapshot> {
    return this.snapshot;
  }

  async startPairing(peerDeviceId: string): Promise<PairingSnapshot> {
    this.startedPairings.push(peerDeviceId);
    return {
      pairingId: "pair-2",
      peerDeviceId,
      peerDeviceName: "会议室电脑",
      shortCode: "314159",
      status: "pending",
      initiator: true,
      localAccepted: true,
      expiresAt: new Date(Date.now() + 90_000).toISOString(),
    };
  }

  async confirmPairing(pairingId: string): Promise<PairingSnapshot> {
    this.confirmedPairings.push(pairingId);
    return {
      pairingId,
      peerDeviceId: "peer-2",
      peerDeviceName: "会议室电脑",
      shortCode: "314159",
      status: "confirmed",
      initiator: true,
      localAccepted: true,
    };
  }

  async acceptPairing(pairingId: string): Promise<PairingSnapshot> {
    this.acceptedPairings.push(pairingId);
    return {
      pairingId,
      peerDeviceId: "peer-2",
      peerDeviceName: "会议室电脑",
      shortCode: "314159",
      status: "pending",
      localAccepted: true,
    };
  }

  async rejectPairing(pairingId: string): Promise<PairingSnapshot> {
    this.rejectedPairings.push(pairingId);
    return {
      pairingId,
      peerDeviceId: "peer-2",
      peerDeviceName: "会议室电脑",
      shortCode: "",
      status: "rejected",
    };
  }

  async addPeerByAddress(address: string): Promise<PeerSnapshot> {
    return {
      deviceId: "manual-peer",
      deviceName: address,
      trusted: false,
      online: true,
      reachable: true,
      compatible: true,
    };
  }

  async sendText(conversationId: string, body: string): Promise<MessageSnapshot> {
    this.sentTexts.push({ conversationId, body });
    return {
      messageId: "msg-out-1",
      conversationId,
      direction: "outgoing",
      kind: "text",
      body,
      status: "sent",
      createdAt: "2026-04-10T08:20:00Z",
    };
  }

  async sendFile(conversationId: string, file?: File): Promise<TransferSnapshot> {
    this.sentFiles.push({ conversationId, fileName: file?.name });
    return {
      transferId: "transfer-1",
      messageId: "msg-file-1",
      fileName: file?.name ?? "hello.txt",
      fileSize: file?.size ?? 5,
      state: "done",
      createdAt: "2026-04-10T08:25:00Z",
      direction: "outgoing",
      bytesTransferred: 5,
      progressPercent: 100,
      rateBytesPerSec: 0,
      etaSeconds: 0,
      active: false,
    };
  }

  async sendFilePath(conversationId: string, path: string): Promise<TransferSnapshot> {
    this.sentFilePaths.push({ conversationId, path });
    const fileName = path.split(/[\\/]/).pop() || "文件";
    return {
      transferId: "transfer-path-1",
      messageId: "msg-file-path-1",
      fileName,
      fileSize: 5,
      state: "done",
      createdAt: "2026-04-10T08:25:00Z",
      direction: "outgoing",
      bytesTransferred: 5,
      progressPercent: 100,
      rateBytesPerSec: 0,
      etaSeconds: 0,
      active: false,
    };
  }

  async pickLocalFile(): Promise<LocalFileSnapshot> {
    this.pickedLocalFiles.push(Date.now());
    return {
      localFileId: "lf-1",
      displayName: "archive.iso",
      size: 3_221_225_472,
      acceleratedEligible: true,
    };
  }

  async sendAcceleratedFile(conversationId: string, localFileId: string): Promise<TransferSnapshot> {
    this.sentAcceleratedFiles.push({ conversationId, localFileId });
    return {
      transferId: "transfer-accelerated-1",
      messageId: "msg-accelerated-1",
      fileName: "archive.iso",
      fileSize: 3_221_225_472,
      state: "preparing",
      createdAt: "2026-04-16T09:00:00Z",
      direction: "outgoing",
      bytesTransferred: 0,
      progressPercent: 0,
      rateBytesPerSec: 0,
      etaSeconds: null,
      active: true,
    };
  }

  async listMessageHistory(conversationId: string, beforeCursor?: string): Promise<MessageHistoryPage> {
    this.listedHistory.push({ conversationId, beforeCursor });
    return {
      conversationId,
      messages: [],
      hasMore: false,
      nextCursor: "",
    };
  }

  async removeMessage(messageId: string): Promise<void> {
    this.removedMessages.push(messageId);
  }

  async removeMessages(conversationId: string, messageIds: string[]): Promise<ConversationSnapshot> {
    this.removedMessageBatches.push({ conversationId, messageIds });
    const existing = this.snapshot.conversations.find(
      (conversation) => conversation.conversationId === conversationId,
    );
    return {
      conversationId,
      peerDeviceId: existing?.peerDeviceId ?? "peer-1",
      peerDeviceName: existing?.peerDeviceName ?? "办公室副机",
      unreadCount: Math.max(0, (existing?.unreadCount ?? 0) - messageIds.length),
    };
  }

  async listMessageHistoryEndingAt(conversationId: string, endingAtCursor: string): Promise<MessageHistoryPage> {
    this.listedHistory.push({ conversationId, beforeCursor: endingAtCursor });
    return {
      conversationId,
      messages: [],
      hasMore: false,
    };
  }

  async searchMessages(conversationId: string, query: string): Promise<MessageSearchPage> {
    return { hits: [] };
  }

  async deletePeer(deviceId: string): Promise<void> {
    this.deletedPeers.push(deviceId);
  }

  async deleteConversation(conversationId: string): Promise<void> {
    this.deletedConversations.push(conversationId);
  }

  async setPeerRemark(deviceId: string, remarkName: string): Promise<PeerSnapshot> {
    this.remarks.push({ deviceId, remarkName });
    const existing = this.snapshot.peers.find((peer) => peer.deviceId === deviceId);
    return {
      ...existing,
      deviceId,
      deviceName: existing?.deviceName ?? deviceId,
      trusted: existing?.trusted ?? true,
      online: existing?.online ?? true,
      reachable: existing?.reachable ?? true,
      remarkName,
    };
  }

  async setPeerPinned(deviceId: string, pinned: boolean): Promise<PeerSnapshot> {
    this.pinnedState.push({ deviceId, pinned });
    const existing = this.snapshot.peers.find((peer) => peer.deviceId === deviceId);
    return {
      ...existing,
      deviceId,
      deviceName: existing?.deviceName ?? deviceId,
      trusted: existing?.trusted ?? true,
      online: existing?.online ?? true,
      reachable: existing?.reachable ?? true,
      pinned,
    };
  }

  async markConversationRead(conversationId: string): Promise<ConversationSnapshot> {
    this.readConversations.push(conversationId);
    const existing = this.snapshot.conversations.find(
      (conversation) => conversation.conversationId === conversationId,
    );
    return {
      conversationId,
      peerDeviceId: existing?.peerDeviceId ?? "peer-1",
      peerDeviceName: existing?.peerDeviceName ?? "办公室副机",
      unreadCount: 0,
    };
  }

  async createConversation(peerDeviceId: string, name: string): Promise<ConversationSnapshot> {
    this.createdConversations.push({ peerDeviceId, name });
    const peer = this.snapshot.peers.find((item) => item.deviceId === peerDeviceId);
    return {
      conversationId: `conv-${peerDeviceId}-new`,
      peerDeviceId,
      peerDeviceName: peer?.deviceName ?? peerDeviceId,
      name,
    };
  }

  async setConversationName(conversationId: string, name: string): Promise<ConversationSnapshot> {
    this.renamedConversations.push({ conversationId, name });
    const existing = this.snapshot.conversations.find(
      (conversation) => conversation.conversationId === conversationId,
    );
    return {
      ...existing,
      conversationId,
      peerDeviceId: existing?.peerDeviceId ?? "peer-1",
      peerDeviceName: existing?.peerDeviceName ?? "办公室副机",
      name,
    };
  }

  async getSettings(): Promise<SettingsSnapshot> {
    return { ...this.settings };
  }

  async updateSettings(settings: SettingsSnapshot): Promise<SettingsSnapshot> {
    this.updatedSettings.push(settings);
    this.settings = { ...settings };
    return { ...this.settings };
  }

  subscribeEvents(options: { lastEventSeq?: number; onEvent: (event: AgentEvent) => void }) {
    this.eventHandler = options.onEvent;
    return {
      close: vi.fn(),
      reconnect: vi.fn(),
    };
  }

  emit(event: AgentEvent) {
    this.eventHandler?.(event);
  }
}

const bootstrapSnapshot: BootstrapSnapshot = {
  localDeviceName: "我的电脑",
  health: {
    status: "degraded",
    discovery: "broadcast-ok",
    localAPIReady: true,
    agentPort: 19090,
    issues: ["自动发现正常，但有一台设备暂时不可达"],
  },
  peers: [
    {
      deviceId: "peer-1",
      deviceName: "办公室副机",
      trusted: true,
      online: true,
      reachable: true,
      agentTcpPort: 19090,
    },
    {
      deviceId: "peer-2",
      deviceName: "会议室电脑",
      trusted: false,
      online: true,
      reachable: true,
      agentTcpPort: 19090,
    },
    {
      deviceId: "peer-3",
      deviceName: "测试笔记本",
      trusted: true,
      online: true,
      reachable: false,
      agentTcpPort: 19090,
    },
  ],
  pairings: [],
  conversations: [
    {
      conversationId: "conv-peer-1",
      peerDeviceId: "peer-1",
      peerDeviceName: "办公室副机",
    },
  ],
  messages: [
    {
      messageId: "msg-in-1",
      conversationId: "conv-peer-1",
      direction: "incoming",
      kind: "text",
      body: "昨晚的文件已经收到",
      status: "sent",
      createdAt: "2026-04-10T08:00:00Z",
    },
  ],
  transfers: [],
  eventSeq: 7,
};

const activeTransferSnapshot: TransferSnapshot = {
  transferId: "transfer-banner-1",
  messageId: "msg-banner-1",
  fileName: "demo.pdf",
  fileSize: 2_097_152,
  state: "sending",
  createdAt: "2026-04-10T09:00:00Z",
  direction: "outgoing",
  bytesTransferred: 1_048_576,
  progressPercent: 50,
  rateBytesPerSec: 512_000,
  etaSeconds: 4,
  active: true,
};

const bootstrapSnapshotWithActiveTransfer: BootstrapSnapshot = {
  ...bootstrapSnapshot,
  messages: [
    ...bootstrapSnapshot.messages,
    {
      messageId: "msg-banner-1",
      conversationId: "conv-peer-1",
      direction: "outgoing",
      kind: "file",
      body: "demo.pdf",
      status: "sending",
      createdAt: "2026-04-10T09:00:00Z",
    },
  ],
  transfers: [activeTransferSnapshot],
};

const unreadConversationSnapshot: BootstrapSnapshot = {
  ...bootstrapSnapshot,
  conversations: [
    {
      conversationId: "conv-peer-1",
      peerDeviceId: "peer-1",
      peerDeviceName: "办公室副机",
      unreadCount: 2,
      lastReadAt: "2026-04-10T07:30:00Z",
    },
  ],
};

const twoUnreadConversationsSnapshot: BootstrapSnapshot = {
  ...bootstrapSnapshot,
  conversations: [
    {
      conversationId: "conv-peer-1",
      peerDeviceId: "peer-1",
      peerDeviceName: "办公室副机",
      unreadCount: 2,
      lastReadAt: "2026-04-10T07:30:00Z",
    },
    {
      conversationId: "conv-peer-1-b",
      peerDeviceId: "peer-1",
      peerDeviceName: "办公室副机",
      name: "项目 B",
      unreadCount: 1,
      lastReadAt: "2026-04-10T07:40:00Z",
    },
  ],
  messages: [
    ...bootstrapSnapshot.messages,
    {
      messageId: "msg-peer-1-b-unread",
      conversationId: "conv-peer-1-b",
      direction: "incoming",
      kind: "text",
      body: "项目 B 的新消息",
      status: "sent",
      createdAt: "2026-04-10T07:50:00Z",
    },
  ],
};

function buildSnapshotWithHistory(total: number): BootstrapSnapshot {
  return {
    ...bootstrapSnapshot,
    conversations: [
      {
        conversationId: "conv-peer-1",
        peerDeviceId: "peer-1",
        peerDeviceName: "办公室副机",
        hasMoreHistory: total > 10,
        nextCursor: total > 10 ? "cursor-peer-1" : "",
      },
    ],
    messages: Array.from({ length: total }, (_, index) => ({
      messageId: `msg-${index.toString().padStart(2, "0")}`,
      conversationId: "conv-peer-1",
      direction: "incoming" as const,
      kind: "text" as const,
      body: `body-${index.toString().padStart(2, "0")}`,
      status: "sent" as const,
      createdAt: `2026-04-17T10:00:${index.toString().padStart(2, "0")}Z`,
    })).slice(-10),
  };
}

describe("App", () => {
  it("渲染四入口工作台并默认展示会话视图", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);

    expect(screen.getByText("正在连接本机 shareme 服务")).toBeInTheDocument();
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);
    expect(screen.queryByRole("banner", { name: "shareme 工作台" })).not.toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "工作台导航" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "会话" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("main", { name: "会话工作区" })).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "会话列表" })).toBeInTheDocument();
    expect(screen.getByText("共 1 个会话")).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole("button", { name: /办公室副机/ })).toHaveAttribute("aria-pressed", "true");
    });
    expect(screen.queryByRole("button", { name: /会议室电脑/ })).not.toBeInTheDocument();
    expect(screen.queryByText("一页直传")).not.toBeInTheDocument();
    expect(screen.queryByRole("complementary", { name: "运行状态" })).not.toBeInTheDocument();
    expect(screen.getAllByText("昨晚的文件已经收到").length).toBeGreaterThan(0);
    expect(screen.getByRole("textbox", { name: "消息输入框" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "设备" }));
    expect(screen.getByRole("main", { name: "设备工作区" })).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "设备列表" })).toBeInTheDocument();
    expect(screen.getByText("已配对 2 台")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /办公室副机，已配对，1 个会话/ }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /测试笔记本，已配对，0 个会话/ }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /会议室电脑/ })).not.toBeInTheDocument();
    expect(screen.getByText("设备在线，可随时开启新会话。")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "添加" }));
    expect(screen.getByRole("main", { name: "添加设备工作区" })).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "待配对设备列表" })).toBeInTheDocument();
    expect(screen.getByText("待配对 1 台")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /会议室电脑，待配对/ })).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "开始配对" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "设置" }));
    expect(screen.getByRole("main", { name: "设置工作区" })).toBeInTheDocument();
    expect(await screen.findByDisplayValue("我的电脑")).toBeInTheDocument();
    expect(screen.getByText("自动发现正常，但有一台设备暂时不可达")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "设置" })).toHaveAttribute("aria-pressed", "true");
  });

  it("列表侧栏可折叠并在重新打开后保持状态", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    const { unmount } = render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);
    expect(screen.getByRole("navigation", { name: "会话列表" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "收起侧栏" }));

    expect(screen.queryByRole("navigation", { name: "会话列表" })).not.toBeInTheDocument();
    expect(localStorage.getItem("shareme.workbench.sidebar")).toBe("collapsed");

    fireEvent.click(screen.getByRole("button", { name: "设备" }));
    expect(screen.getByRole("main", { name: "设备工作区" })).toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "设备列表" })).not.toBeInTheDocument();

    unmount();
    render(<App api={new FakeApi(bootstrapSnapshot)} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    expect(screen.queryByRole("navigation", { name: "会话列表" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "展开侧栏" }));
    expect(screen.getByRole("navigation", { name: "会话列表" })).toBeInTheDocument();
    expect(localStorage.getItem("shareme.workbench.sidebar")).toBe("expanded");
  });

  it("未配对设备在添加页完成配对后进入设备列表", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "添加" }));
    expect(await screen.findByText("建立信任后再发送")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "开始配对" }));

    await waitFor(() => {
      expect(api.startedPairings).toEqual(["peer-2"]);
    });
    expect(await screen.findByText("314159")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "确认配对" }));
    await waitFor(() => {
      expect(api.confirmedPairings).toEqual(["pair-2"]);
    });

    expect(
      await screen.findByText("已确认短码，正在等待设备完成信任同步。"),
    ).toBeInTheDocument();
    expect(screen.getByText("已确认，等待同步")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "开始配对" })).not.toBeInTheDocument();

    act(() => {
      api.emit({
        eventSeq: 9,
        kind: "peer.updated",
        payload: {
          deviceId: "peer-2",
          deviceName: "会议室电脑",
          trusted: true,
          online: true,
          reachable: true,
        },
      });
    });

    expect(
      await screen.findByText("选择左侧设备发起配对，或输入对方地址添加设备。"),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "设备" }));
    expect(
      await screen.findByRole("button", { name: /会议室电脑，已配对，0 个会话/ }),
    ).toBeInTheDocument();
  });

  it("入站配对需先接受再确认", async () => {
    const snapshot: BootstrapSnapshot = {
      ...bootstrapSnapshot,
      pairings: [
        {
          pairingId: "pair-in",
          peerDeviceId: "peer-2",
          peerDeviceName: "会议室电脑",
          shortCode: "271828",
          status: "pending",
          initiator: false,
          localAccepted: false,
          expiresAt: new Date(Date.now() + 90_000).toISOString(),
          peerFingerprint: "abcdef1234567890",
          localFingerprint: "1234567890abcdef",
        },
      ],
    };
    const api = new FakeApi(snapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "添加" }));
    expect(await screen.findByRole("button", { name: "接受配对" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "确认配对" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "接受配对" }));
    await waitFor(() => {
      expect(api.acceptedPairings).toEqual(["pair-in"]);
    });
    expect(await screen.findByRole("button", { name: "确认配对" })).toBeInTheDocument();
  });

  it("可以发送文字和文件，并展示到当前会话", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: /办公室副机/ }));

    fireEvent.change(screen.getByRole("textbox", { name: "消息输入框" }), {
      target: { value: "你好" },
    });
    fireEvent.click(screen.getByRole("button", { name: "发送文字" }));

    await waitFor(() => {
      expect(api.sentTexts).toEqual([{ conversationId: "conv-peer-1", body: "你好" }]);
    });
    await waitFor(() => {
      expect(screen.getAllByText("你好").length).toBeGreaterThan(0);
    });

    fireEvent.click(screen.getByRole("button", { name: "更多发送方式" }));
    fireEvent.click(screen.getByRole("button", { name: "选择文件" }));

    await waitFor(() => {
      expect(api.sentFiles).toHaveLength(1);
    });
    expect(api.sentFiles[0]?.conversationId).toBe("conv-peer-1");
    await waitFor(() => {
      expect(screen.getAllByText("hello.txt").length).toBeGreaterThan(0);
    });
  });

  it("消息输入框支持拖拽外部文件发送", async () => {
    const api = new FakeApi(bootstrapSnapshot);
    const file = new File(["drop"], "drop.txt", { type: "text/plain" });

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: /办公室副机/ }));
    fireEvent.drop(screen.getByRole("textbox", { name: "消息输入框" }), {
      dataTransfer: { files: [file] },
    });

    await waitFor(() => {
      expect(api.sentFiles).toContainEqual({
        conversationId: "conv-peer-1",
        fileName: "drop.txt",
      });
    });
    await waitFor(() => {
      expect(screen.getAllByText("drop.txt").length).toBeGreaterThan(0);
    });
  });

  it("Wails 文件拖拽路径落在输入框时走桌面路径发送", async () => {
    const api = new FakeApi(bootstrapSnapshot);
    let onFileDrop: ((x: number, y: number, paths: string[]) => void) | undefined;
    const runtime = {
      OnFileDrop: vi.fn((callback: (x: number, y: number, paths: string[]) => void) => {
        onFileDrop = callback;
      }),
      OnFileDropOff: vi.fn(),
    };
    Object.defineProperty(window, "runtime", {
      configurable: true,
      value: runtime,
    });

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole("button", { name: /办公室副机/ }));

    await waitFor(() => {
      expect(runtime.OnFileDrop).toHaveBeenCalledWith(expect.any(Function), true);
    });
    act(() => {
      onFileDrop?.(10, 10, ["C:\\tmp\\drop.txt"]);
    });

    await waitFor(() => {
      expect(api.sentFilePaths).toEqual([
        { conversationId: "conv-peer-1", path: "C:\\tmp\\drop.txt" },
      ]);
    });
    await waitFor(() => {
      expect(screen.getAllByText("drop.txt").length).toBeGreaterThan(0);
    });
  });

  it("可以选择本地大文件并发起极速发送", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: /办公室副机/ }));

    expect(screen.queryByRole("button", { name: "选择文件" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "更多发送方式" }));
    fireEvent.click(screen.getByRole("button", { name: "极速发送大文件" }));

    await waitFor(() => {
      expect(api.pickedLocalFiles).toHaveLength(1);
    });

    expect(screen.getByText("已选本地文件")).toBeInTheDocument();
    expect(screen.getByText("archive.iso")).toBeInTheDocument();
    expect(screen.getByText("满足极速条件")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "发送已选大文件" }));

    await waitFor(() => {
      expect(api.sentAcceleratedFiles).toEqual([
        { conversationId: "conv-peer-1", localFileId: "lf-1" },
      ]);
    });
    await waitFor(() => {
      expect(screen.getAllByText("archive.iso").length).toBeGreaterThan(0);
    });
    expect(screen.queryByLabelText("待发送文件")).not.toBeInTheDocument();
  });

  it("取消已选文件会清空待发送条且不发起极速发送", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: /办公室副机/ }));
    fireEvent.click(screen.getByRole("button", { name: "更多发送方式" }));
    fireEvent.click(screen.getByRole("button", { name: "极速发送大文件" }));

    expect(await screen.findByLabelText("待发送文件")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "取消已选文件" }));

    expect(screen.queryByLabelText("待发送文件")).not.toBeInTheDocument();
    expect(api.sentAcceleratedFiles).toHaveLength(0);
  });

  it("宿主选中的非极速文件也可以继续走普通文件发送闭环", async () => {
    const api = new FakeApi(bootstrapSnapshot);
    vi.spyOn(api, "pickLocalFile").mockResolvedValue({
      localFileId: "lf-small",
      displayName: "notes.txt",
      size: 1024,
      acceleratedEligible: false,
    });

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: /办公室副机/ }));
    fireEvent.click(screen.getByRole("button", { name: "更多发送方式" }));
    fireEvent.click(screen.getByRole("button", { name: "极速发送大文件" }));

    expect(await screen.findByText("已选本地文件")).toBeInTheDocument();
    expect(screen.getByText("当前文件会继续走普通文件传输")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "发送已选文件" }));

    await waitFor(() => {
      expect(api.sentAcceleratedFiles).toEqual([
        { conversationId: "conv-peer-1", localFileId: "lf-small" },
      ]);
    });
  });

  it("bootstrap 失败时显示明确的连接错误页", async () => {
    const api: LocalApi = {
      bootstrap: vi.fn().mockRejectedValue(new Error("ECONNREFUSED")),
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
        deviceName: "我的电脑",
        downloadDir: "D:\\shareme\\downloads",
        maxAutoAcceptFileMB: 200,
      }),
      updateSettings: vi.fn(),
      subscribeEvents: vi.fn(() => ({
        close: vi.fn(),
        reconnect: vi.fn(),
      })),
    };

    render(<App api={api} />);

    expect(await screen.findByText("无法连接本机服务")).toBeInTheDocument();
    expect(screen.getByText("ECONNREFUSED")).toBeInTheDocument();
  });

  it("活动文件传输会内联展示在文件气泡中", async () => {
    const api = new FakeApi(bootstrapSnapshotWithActiveTransfer);

    render(<App api={api} />);

    const list = await screen.findByTestId("message-list");
    expect(within(list).getByText("demo.pdf")).toBeInTheDocument();
    expect(within(list).getByText("50%")).toBeInTheDocument();
    expect(within(list).getByText("发送")).toBeInTheDocument();
    expect(within(list).getByText("预计 4 秒")).toBeInTheDocument();
    expect(screen.queryByLabelText("传输横幅")).not.toBeInTheDocument();
  });

  it("极速传输回退事件会更新文件气泡并提示正在回退普通传输", async () => {
    const api = new FakeApi(bootstrapSnapshotWithActiveTransfer);

    render(<App api={api} />);

    const list = await screen.findByTestId("message-list");
    expect(within(list).getByText("demo.pdf")).toBeInTheDocument();

    act(() => {
      api.emit({
        eventSeq: 10,
        kind: "transfer.updated",
        payload: {
          ...activeTransferSnapshot,
          state: "fallback_pending",
          progressPercent: 50,
          rateBytesPerSec: 0,
          etaSeconds: null,
        },
      });
    });

    expect(within(list).getByText("准备回退普通传输")).toBeInTheDocument();
    expect(within(list).getAllByText("demo.pdf")).toHaveLength(1);
  });

  it("only renders the newest ten bootstrap messages for the active conversation", async () => {
    const api = new FakeApi(buildSnapshotWithHistory(12));

    render(<App api={api} />);

    const list = await screen.findByTestId("message-list");
    expect(within(list).getByText("body-11")).toBeInTheDocument();
    expect(within(list).queryByText("body-00")).not.toBeInTheDocument();
  });

  it("loads older messages when scrolling near the top", async () => {
    const api = new FakeApi(buildSnapshotWithHistory(12));
    vi.spyOn(api, "listMessageHistory").mockResolvedValue({
      conversationId: "conv-peer-1",
      hasMore: false,
      nextCursor: "",
      messages: [
        {
          messageId: "msg-00",
          conversationId: "conv-peer-1",
          direction: "incoming",
          kind: "text",
          body: "body-00",
          status: "sent",
          createdAt: "2026-04-17T10:00:00Z",
        },
        {
          messageId: "msg-01",
          conversationId: "conv-peer-1",
          direction: "incoming",
          kind: "text",
          body: "body-01",
          status: "sent",
          createdAt: "2026-04-17T10:00:01Z",
        },
      ],
    });

    render(<App api={api} />);

    const list = await screen.findByTestId("message-list");
    fireEvent.scroll(list, { target: { scrollTop: 0 } });

    await waitFor(() => {
      expect(api.listMessageHistory).toHaveBeenCalledWith("conv-peer-1", "cursor-peer-1");
    });
    expect(await screen.findByText("body-00")).toBeInTheDocument();
  });

  it("keeps loaded history when a realtime message arrives", async () => {
    const api = new FakeApi(buildSnapshotWithHistory(12));
    vi.spyOn(api, "listMessageHistory").mockResolvedValue({
      conversationId: "conv-peer-1",
      hasMore: false,
      nextCursor: "",
      messages: [
        {
          messageId: "msg-00",
          conversationId: "conv-peer-1",
          direction: "incoming",
          kind: "text",
          body: "body-00",
          status: "sent",
          createdAt: "2026-04-17T10:00:00Z",
        },
        {
          messageId: "msg-01",
          conversationId: "conv-peer-1",
          direction: "incoming",
          kind: "text",
          body: "body-01",
          status: "sent",
          createdAt: "2026-04-17T10:00:01Z",
        },
      ],
    });

    render(<App api={api} />);

    const list = await screen.findByTestId("message-list");
    fireEvent.scroll(list, { target: { scrollTop: 0 } });
    expect(await screen.findByText("body-00")).toBeInTheDocument();

    act(() => {
      api.emit({
        eventSeq: 99,
        kind: "message.upserted",
        payload: {
          messageId: "msg-live",
          conversationId: "conv-peer-1",
          direction: "incoming",
          kind: "text",
          body: "live-body",
          status: "sent",
          createdAt: "2026-04-17T10:01:00Z",
        },
      });
    });

    expect(within(list).getByText("live-body")).toBeInTheDocument();
    expect(within(list).getAllByText("body-00")).toHaveLength(1);
  });

  it("does not duplicate messages when paged history overlaps with realtime updates", async () => {
    const api = new FakeApi(buildSnapshotWithHistory(12));
    vi.spyOn(api, "listMessageHistory").mockResolvedValue({
      conversationId: "conv-peer-1",
      hasMore: false,
      nextCursor: "",
      messages: [
        {
          messageId: "msg-09",
          conversationId: "conv-peer-1",
          direction: "incoming",
          kind: "text",
          body: "body-09",
          status: "sent",
          createdAt: "2026-04-17T10:00:09Z",
        },
        {
          messageId: "msg-00",
          conversationId: "conv-peer-1",
          direction: "incoming",
          kind: "text",
          body: "body-00",
          status: "sent",
          createdAt: "2026-04-17T10:00:00Z",
        },
      ],
    });

    render(<App api={api} />);

    const list = await screen.findByTestId("message-list");
    fireEvent.scroll(list, { target: { scrollTop: 0 } });

    await waitFor(() => {
      expect(api.listMessageHistory).toHaveBeenCalledWith("conv-peer-1", "cursor-peer-1");
    });

    act(() => {
      api.emit({
        eventSeq: 100,
        kind: "message.upserted",
        payload: {
          messageId: "msg-00",
          conversationId: "conv-peer-1",
          direction: "incoming",
          kind: "text",
          body: "body-00",
          status: "sent",
          createdAt: "2026-04-17T10:00:00Z",
        },
      });
    });

    expect(within(list).getAllByText("body-00")).toHaveLength(1);
    expect(within(list).getAllByText("body-09")).toHaveLength(1);
  });

  it("preserves loaded history after periodic bootstrap refresh", async () => {
    vi.useFakeTimers();

    const api = new FakeApi(buildSnapshotWithHistory(12));
    const bootstrapSpy = vi.spyOn(api, "bootstrap");
    vi.spyOn(api, "listMessageHistory").mockResolvedValue({
      conversationId: "conv-peer-1",
      hasMore: false,
      nextCursor: "",
      messages: [
        {
          messageId: "msg-00",
          conversationId: "conv-peer-1",
          direction: "incoming",
          kind: "text",
          body: "body-00",
          status: "sent",
          createdAt: "2026-04-17T10:00:00Z",
        },
        {
          messageId: "msg-01",
          conversationId: "conv-peer-1",
          direction: "incoming",
          kind: "text",
          body: "body-01",
          status: "sent",
          createdAt: "2026-04-17T10:00:01Z",
        },
      ],
    });

    render(<App api={api} />);

    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });

    const list = screen.getByTestId("message-list");
    fireEvent.scroll(list, { target: { scrollTop: 0 } });
    await act(async () => {
      await Promise.resolve();
    });
    expect(within(list).getByText("body-00")).toBeInTheDocument();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(3000);
    });

    expect(bootstrapSpy).toHaveBeenCalledTimes(2);
    expect(within(list).getByText("body-00")).toBeInTheDocument();
  });

  it("删除历史消息后会调用接口并立即从列表移除", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: /办公室副机/ }));
    expect(screen.getAllByText("昨晚的文件已经收到").length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "删除消息" }));

    await waitFor(() => {
      expect(api.removedMessages).toEqual(["msg-in-1"]);
    });
    await waitFor(() => {
      expect(screen.queryByText("昨晚的文件已经收到")).not.toBeInTheDocument();
    });
  });

  it("批量删除所选消息会调用批量接口并从列表移除", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: /办公室副机/ }));
    expect(screen.getAllByText("昨晚的文件已经收到").length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "批量管理" }));
    fireEvent.click(screen.getByRole("button", { name: "全选" }));
    fireEvent.click(screen.getByRole("button", { name: "删除所选(1)" }));

    const dialog = screen.getByRole("dialog", { name: "删除所选消息" });
    fireEvent.click(within(dialog).getByRole("button", { name: "删除" }));

    await waitFor(() => {
      expect(api.removedMessageBatches).toEqual([
        { conversationId: "conv-peer-1", messageIds: ["msg-in-1"] },
      ]);
    });
    await waitFor(() => {
      expect(screen.queryByText("昨晚的文件已经收到")).not.toBeInTheDocument();
    });
  });

  it("批量删除未读消息后按服务端返回同步未读计数", async () => {
    const api = new FakeApi(unreadConversationSnapshot);
    const markRead = vi.spyOn(api, "markConversationRead").mockImplementation(
      () => new Promise<ConversationSnapshot>(() => undefined),
    );

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);
    await waitFor(() => {
      expect(markRead).toHaveBeenCalledWith("conv-peer-1");
    });
    expect(screen.getAllByLabelText("2 条未读").length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "批量管理" }));
    fireEvent.click(screen.getByRole("button", { name: "全选" }));
    fireEvent.click(screen.getByRole("button", { name: "删除所选(1)" }));
    const dialog = screen.getByRole("dialog", { name: "删除所选消息" });
    fireEvent.click(within(dialog).getByRole("button", { name: "删除" }));

    await waitFor(() => {
      expect(api.removedMessageBatches).toEqual([
        { conversationId: "conv-peer-1", messageIds: ["msg-in-1"] },
      ]);
    });
    await waitFor(() => {
      expect(screen.queryByLabelText("2 条未读")).not.toBeInTheDocument();
      expect(screen.getAllByLabelText("1 条未读").length).toBeGreaterThan(0);
    });
  });

  it("重命名设备后设备列表显示备注名", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "设备" }));
    const peerRow = screen
      .getAllByRole("listitem")
      .find((item) => within(item).queryByText("办公室副机"));
    fireEvent.click(within(peerRow!).getByRole("button", { name: "设备操作" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "备注" }));

    const input = screen.getByLabelText("设备备注");
    expect(input).toHaveValue("办公室副机");
    fireEvent.change(input, { target: { value: "老板" } });
    fireEvent.click(screen.getByRole("button", { name: "保存" }));

    await waitFor(() => {
      const nav = screen.getByRole("navigation", { name: "设备列表" });
      expect(within(nav).getByText("老板", { selector: ".ms-device-card__name" })).toBeInTheDocument();
      expect(within(nav).queryByText("办公室副机", { selector: ".ms-device-card__name" })).not.toBeInTheDocument();
    });
    expect(api.remarks).toEqual([{ deviceId: "peer-1", remarkName: "老板" }]);
    expect(screen.queryByRole("dialog", { name: "重命名设备" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "会话" }));
    const sessionsNav = screen.getByRole("navigation", { name: "会话列表" });
    expect(within(sessionsNav).getByText("老板", { selector: ".ms-session-row__name" })).toBeInTheDocument();
  });

  it("置顶设备后设备列表排到首位并展示置顶标记", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "设备" }));
    const peerRow = screen
      .getAllByRole("listitem")
      .find((item) => within(item).queryByText("测试笔记本"));
    fireEvent.click(within(peerRow!).getByRole("button", { name: "设备操作" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "置顶" }));

    await waitFor(() => {
      expect(api.pinnedState).toEqual([{ deviceId: "peer-3", pinned: true }]);
    });
    await waitFor(() => {
      const nav = screen.getByRole("navigation", { name: "设备列表" });
      const firstRow = within(nav).getAllByRole("listitem")[0];
      expect(within(firstRow).getByText("测试笔记本")).toBeInTheDocument();
      expect(
        within(firstRow).getByText("置顶", { selector: ".ms-device-card__pin" }),
      ).toBeInTheDocument();
    });
  });

  it("解除配对后设备与会话一起移除，会话页显示空态", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "设备" }));
    const peerRow = screen
      .getAllByRole("listitem")
      .find((item) => within(item).queryByText("办公室副机"));
    fireEvent.click(within(peerRow!).getByRole("button", { name: "设备操作" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "解除配对" }));

    expect(screen.getByRole("dialog", { name: "解除配对" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "解除配对" }));

    await waitFor(() => {
      expect(api.deletedPeers).toEqual(["peer-1"]);
    });
    const devicesNav = screen.getByRole("navigation", { name: "设备列表" });
    await waitFor(() => {
      expect(within(devicesNav).queryByText("办公室副机")).not.toBeInTheDocument();
    });
    expect(screen.queryByRole("dialog", { name: "解除配对" })).not.toBeInTheDocument();
    expect(
      await screen.findByText("测试笔记本", { selector: "h2.ms-settings-panel__title" }),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "会话" }));
    expect(await screen.findByText("还没有会话，选择已配对设备新建一个。")).toBeInTheDocument();
    expect(screen.getAllByText("选择一个设备开始聊天").length).toBeGreaterThan(0);
  });

  it("删除会话后保留设备并显示会话空态", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    const sessionRow = screen
      .getAllByRole("listitem")
      .find((item) => within(item).queryByText("办公室副机"));
    fireEvent.click(within(sessionRow!).getByRole("button", { name: "会话操作" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "删除会话" }));

    expect(screen.getByRole("dialog", { name: "删除会话" })).toBeInTheDocument();
    expect(screen.getByText(/保留设备/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "删除" }));

    await waitFor(() => {
      expect(api.deletedConversations).toEqual(["conv-peer-1"]);
    });
    expect(await screen.findByText("还没有会话，选择已配对设备新建一个。")).toBeInTheDocument();
    expect(screen.queryByRole("dialog", { name: "删除会话" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "设备" }));
    expect(
      screen.getByRole("button", { name: /办公室副机，已配对，0 个会话/ }),
    ).toBeInTheDocument();
  });

  it("同一设备可以创建多个会话并重命名", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "新建会话" }));
    fireEvent.change(screen.getByLabelText("选择设备"), { target: { value: "peer-1" } });
    fireEvent.change(screen.getByLabelText("会话名称"), { target: { value: "项目 A" } });
    fireEvent.click(screen.getByRole("button", { name: "创建" }));

    await waitFor(() => {
      expect(api.createdConversations).toEqual([{ peerDeviceId: "peer-1", name: "项目 A" }]);
    });
    expect(
      await screen.findByText("项目 A", { selector: ".ms-session-row__name" }),
    ).toBeInTheDocument();
    expect(screen.getByText("共 2 个会话")).toBeInTheDocument();
    expect(await screen.findByText("还没有消息，先发一条试试看。")).toBeInTheDocument();

    const sessionRow = screen
      .getAllByRole("listitem")
      .find((item) => within(item).queryByText("项目 A"));
    fireEvent.click(within(sessionRow!).getByRole("button", { name: "会话操作" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "重命名会话" }));

    const dialog = screen.getByRole("dialog", { name: "重命名会话" });
    const input = within(dialog).getByLabelText("会话名称");
    expect(input).toHaveValue("项目 A");
    fireEvent.change(input, { target: { value: "项目 B" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "保存" }));

    await waitFor(() => {
      expect(api.renamedConversations).toEqual([
        { conversationId: "conv-peer-1-new", name: "项目 B" },
      ]);
    });
    expect(
      await screen.findByText("项目 B", { selector: ".ms-session-row__name" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("dialog", { name: "重命名会话" })).not.toBeInTheDocument();
  });

  it("设置页保存后调用 updateSettings 并回填本机设备名", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "设置" }));
    const nameInput = await screen.findByLabelText("设备名称");
    await waitFor(() => expect(nameInput).toHaveValue("我的电脑"));
    expect(screen.getByLabelText("下载目录")).toHaveValue("D:\\shareme\\downloads");
    expect(screen.getByLabelText("自动接收上限（MB）")).toHaveValue(200);

    fireEvent.change(nameInput, { target: { value: "小鱼的工作站" } });
    fireEvent.change(screen.getByLabelText("下载目录"), { target: { value: "E:\\inbox" } });
    fireEvent.change(screen.getByLabelText("自动接收上限（MB）"), { target: { value: "512" } });
    fireEvent.click(screen.getByRole("button", { name: "保存设置" }));

    await waitFor(() => {
      expect(api.updatedSettings).toEqual([
        { deviceName: "小鱼的工作站", downloadDir: "E:\\inbox", maxAutoAcceptFileMB: 512 },
      ]);
    });
    expect(await screen.findByText("设置已保存")).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "工作台导航" })).toHaveTextContent(
      "小鱼的工作站",
    );
  });

  it("设置页切换主题后立即应用到根节点并持久化", async () => {
    const api = new FakeApi(bootstrapSnapshot);

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "设置" }));
    expect(await screen.findByRole("radio", { name: "浅色" })).toHaveAttribute(
      "aria-checked",
      "true",
    );

    fireEvent.click(screen.getByRole("radio", { name: "深色" }));

    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(localStorage.getItem("shareme.theme")).toBe("dark");
    expect(screen.getByRole("radio", { name: "深色" })).toHaveAttribute("aria-checked", "true");

    fireEvent.click(screen.getByRole("radio", { name: "浅色" }));

    expect(document.documentElement.dataset.theme).toBe("light");
    expect(localStorage.getItem("shareme.theme")).toBe("light");
  });

  it("进入未读会话后标记已读并清除未读徽标", async () => {
    const api = new FakeApi(unreadConversationSnapshot);
    let resolveRead: ((value: ConversationSnapshot) => void) | undefined;
    const markRead = vi.spyOn(api, "markConversationRead").mockImplementation(
      () =>
        new Promise<ConversationSnapshot>((resolve) => {
          resolveRead = resolve;
        }),
    );

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    await waitFor(() => {
      expect(markRead).toHaveBeenCalledWith("conv-peer-1");
    });
    expect(screen.getAllByLabelText("2 条未读").length).toBeGreaterThan(0);
    expect(screen.getByRole("separator", { name: "以下为新消息" })).toBeInTheDocument();

    act(() => {
      resolveRead?.({
        conversationId: "conv-peer-1",
        peerDeviceId: "peer-1",
        peerDeviceName: "办公室副机",
        unreadCount: 0,
        lastReadAt: "2026-04-10T08:30:00Z",
      });
    });

    await waitFor(() => {
      expect(screen.queryByLabelText("2 条未读")).not.toBeInTheDocument();
    });
    await waitFor(() => {
      expect(
        screen.queryByRole("separator", { name: "以下为新消息" }),
      ).not.toBeInTheDocument();
    });
    expect(markRead).toHaveBeenCalledTimes(1);
  });

  it("旧会话已读回写不清除当前会话未读分隔线", async () => {
    const api = new FakeApi(twoUnreadConversationsSnapshot);
    const pendingReads = new Map<string, (value: ConversationSnapshot) => void>();
    const markRead = vi.spyOn(api, "markConversationRead").mockImplementation(
      (conversationId) =>
        new Promise<ConversationSnapshot>((resolve) => {
          pendingReads.set(conversationId, resolve);
        }),
    );

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    await waitFor(() => {
      expect(markRead).toHaveBeenCalledWith("conv-peer-1");
    });
    expect(screen.getByRole("separator", { name: "以下为新消息" })).toBeInTheDocument();

    const sessionsNav = screen.getByRole("navigation", { name: "会话列表" });
    fireEvent.click(within(sessionsNav).getByRole("button", { name: /项目 B/ }));
    await waitFor(() => {
      expect(markRead).toHaveBeenCalledWith("conv-peer-1-b");
    });
    expect(screen.getByRole("separator", { name: "以下为新消息" })).toBeInTheDocument();

    act(() => {
      pendingReads.get("conv-peer-1")?.({
        conversationId: "conv-peer-1",
        peerDeviceId: "peer-1",
        peerDeviceName: "办公室副机",
        unreadCount: 0,
        lastReadAt: "2026-04-10T08:30:00Z",
      });
    });

    await waitFor(() => {
      expect(screen.queryByLabelText("2 条未读")).not.toBeInTheDocument();
    });
    expect(screen.getByRole("separator", { name: "以下为新消息" })).toBeInTheDocument();
    expect(screen.getAllByLabelText("1 条未读").length).toBeGreaterThan(0);

    act(() => {
      pendingReads.get("conv-peer-1-b")?.({
        conversationId: "conv-peer-1-b",
        peerDeviceId: "peer-1",
        peerDeviceName: "办公室副机",
        name: "项目 B",
        unreadCount: 0,
        lastReadAt: "2026-04-10T08:00:00Z",
      });
    });

    await waitFor(() => {
      expect(
        screen.queryByRole("separator", { name: "以下为新消息" }),
      ).not.toBeInTheDocument();
    });
    expect(screen.queryAllByLabelText("1 条未读")).toHaveLength(0);
  });

  it("搜索命中后定位高亮目标消息，回到底部后清除高亮", async () => {
    const targetMessage: MessageSnapshot = {
      messageId: "msg-target-1",
      conversationId: "conv-peer-1",
      direction: "incoming",
      kind: "text",
      body: "定位目标消息",
      status: "sent",
      createdAt: "2026-04-10T08:10:00Z",
    };
    const api = new FakeApi(bootstrapSnapshot);
    const searchSpy = vi.spyOn(api, "searchMessages").mockResolvedValue({
      hits: [{ message: targetMessage, cursor: "cursor-target-1" }],
    });
    const endingAtSpy = vi.spyOn(api, "listMessageHistoryEndingAt").mockResolvedValue({
      conversationId: "conv-peer-1",
      messages: [targetMessage],
      hasMore: true,
      nextCursor: "cursor-window-1",
    });

    render(<App api={api} />);
    expect((await screen.findAllByText("我的电脑")).length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "搜索消息" }));
    fireEvent.change(screen.getByRole("searchbox", { name: "搜索消息" }), {
      target: { value: "定位目标" },
    });

    await waitFor(() => {
      expect(searchSpy).toHaveBeenCalledWith("conv-peer-1", "定位目标");
    });

    const results = screen.getByRole("list", { name: "搜索结果" });
    fireEvent.click(within(results).getByRole("button", { name: /定位目标消息/ }));

    await waitFor(() => {
      expect(endingAtSpy).toHaveBeenCalledWith("conv-peer-1", "cursor-target-1");
    });
    await waitFor(() => {
      expect(document.querySelector('[data-message-id="msg-target-1"]')).toHaveClass(
        "ms-message-card--highlight",
      );
    });

    fireEvent.click(screen.getByRole("button", { name: "回到底部" }));

    await waitFor(() => {
      expect(api.listedHistory).toContainEqual({
        conversationId: "conv-peer-1",
        beforeCursor: undefined,
      });
    });
    await waitFor(() => {
      const highlighted = document.querySelector('[data-message-id="msg-target-1"]');
      expect(highlighted?.classList.contains("ms-message-card--highlight") ?? false).toBe(false);
    });
  });
});
