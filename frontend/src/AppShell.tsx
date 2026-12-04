import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { AddDevicePanel, PairingWorkspace } from "./components/AddDevicePanel";
import { ChatPane } from "./components/ChatPane";
import { ConfirmDialog } from "./components/ConfirmDialog";
import { DevicesPanel, DeviceWorkspace } from "./components/DevicesPanel";
import { RenameConversationDialog } from "./components/RenameConversationDialog";
import { RenamePeerDialog } from "./components/RenamePeerDialog";
import { SettingsPanel, SettingsSidebar } from "./components/SettingsPanel";
import { UpdatePanel } from "./components/UpdatePanel";
import {
  SessionsPanel,
  resolveDisplayName,
  resolveSessionLabel,
} from "./components/SessionsPanel";
import { WorkbenchFrame } from "./components/WorkbenchFrame";
import { WorkbenchNavRail, type WorkbenchView } from "./components/WorkbenchNavRail";
import { useBootstrapFeed } from "./hooks/useBootstrapFeed";
import { useConversationHistory } from "./hooks/useConversationHistory";
import { createDefaultLocalApi, type LocalApi } from "./lib/api";
import { useSidebarCollapsed } from "./lib/sidebar-preference";
import { useTheme } from "./lib/theme";
import {
  buildConversationSummaries,
  buildPeerSummaries,
  removeConversationFromSnapshot,
  removeMessageFromSnapshot,
  removeMessagesFromSnapshot,
  removePeerFromSnapshot,
  type ConversationListItem,
  type PeerListItem,
} from "./lib/snapshot-store";
import type {
  AppInfoSnapshot,
  BootstrapSnapshot,
  ConversationSnapshot,
  LocalFileSnapshot,
  MessageSearchHit,
  MessageSnapshot,
  PairingSnapshot,
  PeerSnapshot,
  SettingsSnapshot,
  TransferSnapshot,
  UpdateStatusSnapshot,
} from "./lib/types";

type AppProps = {
  api?: LocalApi;
};

type BusyState = {
  startingPairing: boolean;
  confirmingPairing: boolean;
  acceptingPairing: boolean;
  rejectingPairing: boolean;
  sendingText: boolean;
  sendingFile: boolean;
  pickingLocalFile: boolean;
  sendingAcceleratedFile: boolean;
};

type DeleteTarget =
  | { kind: "peer"; peer: PeerListItem }
  | { kind: "conversation"; conversation: ConversationListItem };

type WailsDropRuntime = {
  OnFileDrop?: (callback: (x: number, y: number, paths: string[]) => void, useDropTarget: boolean) => void;
  OnFileDropOff?: () => void;
};

const initialBusyState: BusyState = {
  startingPairing: false,
  confirmingPairing: false,
  acceptingPairing: false,
  rejectingPairing: false,
  sendingText: false,
  sendingFile: false,
  pickingLocalFile: false,
  sendingAcceleratedFile: false,
};

const mainLabels: Record<WorkbenchView, string> = {
  devices: "设备工作区",
  sessions: "会话工作区",
  add: "添加设备工作区",
  settings: "设置工作区",
};

export default function AppShell({ api }: AppProps) {
  const [defaultApi] = useState<LocalApi | undefined>(() => (api ? undefined : createDefaultLocalApi()));
  const resolvedApi = api ?? defaultApi!;
  const [theme, setTheme] = useTheme();
  const [sidebarCollapsed, toggleSidebar] = useSidebarCollapsed();
  const mainColumnRef = useRef<HTMLElement | null>(null);
  const { snapshot, errorMessage, updateSnapshot } = useBootstrapFeed(resolvedApi);
  const [activeView, setActiveView] = useState<WorkbenchView>("sessions");
  const [selectedConversationId, setSelectedConversationId] = useState<string>();
  const [selectedDeviceId, setSelectedDeviceId] = useState<string>();
  const [selectedPairingPeerId, setSelectedPairingPeerId] = useState<string>();
  const [generalSettings, setGeneralSettings] = useState<SettingsSnapshot>();
  const [settingsLoading, setSettingsLoading] = useState(true);
  const [appInfo, setAppInfo] = useState<AppInfoSnapshot>();
  const [updateStatus, setUpdateStatus] = useState<UpdateStatusSnapshot>();
  const [applyConfirmOpen, setApplyConfirmOpen] = useState(false);
  const [applyBusy, setApplyBusy] = useState(false);
  const [renamePeerTarget, setRenamePeerTarget] = useState<PeerListItem>();
  const [renameConversationTarget, setRenameConversationTarget] = useState<ConversationListItem>();
  const [deleteTarget, setDeleteTarget] = useState<DeleteTarget>();
  const [managementBusy, setManagementBusy] = useState(false);
  const [commandError, setCommandError] = useState<string>();
  const [busyState, setBusyState] = useState<BusyState>(initialBusyState);
  const [pickedLocalFile, setPickedLocalFile] = useState<LocalFileSnapshot | null>(null);

  const peers = useMemo(() => (snapshot ? buildPeerSummaries(snapshot) : []), [snapshot]);
  const sessions = useMemo(
    () => (snapshot ? buildConversationSummaries(snapshot) : []),
    [snapshot],
  );
  const unreadTotal = useMemo(
    () => peers.reduce((total, peer) => total + peer.unreadCount, 0),
    [peers],
  );
  const devices = useMemo(() => peers.filter((peer) => peer.trusted), [peers]);
  const selectedSession = useMemo(
    () => sessions.find((session) => session.conversationId === selectedConversationId),
    [sessions, selectedConversationId],
  );
  const selectedDevice = useMemo(
    () => devices.find((device) => device.deviceId === selectedDeviceId),
    [devices, selectedDeviceId],
  );
  const deviceSessions = useMemo(
    () =>
      selectedDevice
        ? sessions.filter((session) => session.peerDeviceId === selectedDevice.deviceId)
        : [],
    [selectedDevice, sessions],
  );
  const pairingPeer = useMemo(
    () => peers.find((peer) => peer.deviceId === selectedPairingPeerId),
    [peers, selectedPairingPeerId],
  );

  useEffect(() => {
    setSelectedConversationId((current) =>
      current && sessions.some((session) => session.conversationId === current)
        ? current
        : sessions[0]?.conversationId,
    );
  }, [sessions]);

  useEffect(() => {
    setSelectedDeviceId((current) =>
      current && devices.some((device) => device.deviceId === current)
        ? current
        : devices[0]?.deviceId,
    );
  }, [devices]);

  useEffect(() => {
    if (activeView !== "add") {
      return;
    }
    const waiting = peers.filter((peer) => !peer.trusted);
    setSelectedPairingPeerId((current) =>
      current && waiting.some((peer) => peer.deviceId === current)
        ? current
        : waiting[0]?.deviceId,
    );
  }, [activeView, peers]);

  useEffect(() => {
    let cancelled = false;
    setSettingsLoading(true);
    resolvedApi
      .getSettings()
      .then((settings) => {
        if (!cancelled) {
          setGeneralSettings(settings);
        }
      })
      .catch(() => {
        if (!cancelled) {
          setCommandError("读取本机设置失败");
        }
      })
      .finally(() => {
        if (!cancelled) {
          setSettingsLoading(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [resolvedApi]);

  useEffect(() => {
    const getAppInfo = resolvedApi.getAppInfo;
    const getUpdateStatus = resolvedApi.getUpdateStatus;
    if (!getAppInfo || !getUpdateStatus) {
      return;
    }
    let cancelled = false;
    getAppInfo()
      .then((info) => {
        if (!cancelled) {
          setAppInfo(info);
        }
      })
      .catch(() => undefined);
    getUpdateStatus()
      .then((status) => {
        if (!cancelled) {
          setUpdateStatus(status);
        }
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [resolvedApi]);

  const updatePhase = updateStatus?.phase;
  useEffect(() => {
    const getUpdateStatus = resolvedApi.getUpdateStatus;
    if (updatePhase !== "downloading" || !getUpdateStatus) {
      return;
    }
    const timer = window.setInterval(() => {
      getUpdateStatus()
        .then((status) => setUpdateStatus(status))
        .catch(() => undefined);
    }, 500);
    return () => window.clearInterval(timer);
  }, [resolvedApi, updatePhase]);

  const updateSupported =
    typeof resolvedApi.getAppInfo === "function" && typeof resolvedApi.getUpdateStatus === "function";

  const history = useConversationHistory({
    api: resolvedApi,
    conversation: selectedSession,
    snapshot,
  });
  const [unreadBoundary, setUnreadBoundary] = useState<{ conversationId: string; at: string }>();
  const boundaryConversationIdRef = useRef<string>();
  const markReadInFlightRef = useRef<Set<string>>(new Set());

  useEffect(() => {
    const conversation = selectedSession;
    if (!conversation) {
      boundaryConversationIdRef.current = undefined;
      setUnreadBoundary(undefined);
      return;
    }
    if (boundaryConversationIdRef.current === conversation.conversationId) {
      return;
    }
    boundaryConversationIdRef.current = conversation.conversationId;
    setUnreadBoundary(
      conversation.lastReadAt
        ? { conversationId: conversation.conversationId, at: conversation.lastReadAt }
        : undefined,
    );
  }, [selectedSession]);

  useEffect(() => {
    const conversation = selectedSession;
    if (!conversation || (conversation.unreadCount ?? 0) <= 0) {
      return;
    }
    if (typeof document !== "undefined" && document.visibilityState !== "visible") {
      return;
    }
    if (markReadInFlightRef.current.has(conversation.conversationId)) {
      return;
    }
    markReadInFlightRef.current.add(conversation.conversationId);
    resolvedApi
      .markConversationRead(conversation.conversationId)
      .then((updated) => {
        updateSnapshot((current) => upsertConversation(current, updated));
        setUnreadBoundary((current) =>
          current && current.conversationId === conversation.conversationId
            ? undefined
            : current,
        );
      })
      .catch(() => undefined)
      .finally(() => markReadInFlightRef.current.delete(conversation.conversationId));
  }, [resolvedApi, selectedSession, updateSnapshot]);

  const handleSearchMessages = useCallback(
    async (query: string) => {
      if (!selectedConversationId) {
        return { hits: [] };
      }
      return resolvedApi.searchMessages(selectedConversationId, query);
    },
    [resolvedApi, selectedConversationId],
  );

  const handleSelectSearchHit = useCallback(
    (hit: MessageSearchHit) => {
      void history.jumpToMessage(hit);
    },
    [history],
  );

  function scrollMainColumnIntoView() {
    if (
      typeof window !== "undefined" &&
      typeof window.matchMedia === "function" &&
      window.matchMedia("(max-width: 940px)").matches
    ) {
      window.requestAnimationFrame(() => {
        mainColumnRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
      });
    }
  }

  function handleSelectConversation(conversation: ConversationListItem) {
    setSelectedConversationId(conversation.conversationId);
    setSelectedDeviceId(conversation.peerDeviceId);
    setPickedLocalFile(null);
    setActiveView("sessions");
    scrollMainColumnIntoView();
  }

  function handleSelectDevice(device: PeerListItem) {
    setSelectedDeviceId(device.deviceId);
    setActiveView("devices");
    scrollMainColumnIntoView();
  }

  function handleSelectPairingPeer(peer: PeerListItem) {
    setSelectedPairingPeerId(peer.deviceId);
    setActiveView("add");
  }

  async function handleStartPairing(peer: PeerListItem) {
    setCommandError(undefined);
    setBusyState((current) => ({ ...current, startingPairing: true }));
    try {
      const pairing = await resolvedApi.startPairing(peer.deviceId);
      updateSnapshot((current) => upsertPairing(current, pairing));
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "start pairing failed");
    } finally {
      setBusyState((current) => ({ ...current, startingPairing: false }));
    }
  }

  async function handleConfirmPairing(pairingId: string) {
    setCommandError(undefined);
    setBusyState((current) => ({ ...current, confirmingPairing: true }));
    try {
      const pairing = await resolvedApi.confirmPairing(pairingId);
      updateSnapshot((current) => upsertPairing(current, pairing));
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "confirm pairing failed");
    } finally {
      setBusyState((current) => ({ ...current, confirmingPairing: false }));
    }
  }

  async function handleAddPeerByAddress(address: string) {
    setCommandError(undefined);
    const peer = await resolvedApi.addPeerByAddress(address);
    updateSnapshot((current) => upsertPeer(current, peer));
    setSelectedPairingPeerId(peer.deviceId);
  }

  async function handleAcceptPairing(pairingId: string) {
    setCommandError(undefined);
    setBusyState((current) => ({ ...current, acceptingPairing: true }));
    try {
      const pairing = await resolvedApi.acceptPairing(pairingId);
      updateSnapshot((current) => upsertPairing(current, pairing));
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "accept pairing failed");
    } finally {
      setBusyState((current) => ({ ...current, acceptingPairing: false }));
    }
  }

  async function handleRejectPairing(pairingId: string) {
    setCommandError(undefined);
    setBusyState((current) => ({ ...current, rejectingPairing: true }));
    try {
      const pairing = await resolvedApi.rejectPairing(pairingId);
      updateSnapshot((current) => upsertPairing(current, pairing));
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "reject pairing failed");
    } finally {
      setBusyState((current) => ({ ...current, rejectingPairing: false }));
    }
  }

  async function handleSendText(body: string) {
    if (!selectedSession) {
      return;
    }

    setCommandError(undefined);
    setBusyState((current) => ({ ...current, sendingText: true }));
    try {
      const message = await resolvedApi.sendText(selectedSession.conversationId, body);
      updateSnapshot((current) => upsertMessage(current, message));
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "send text failed");
    } finally {
      setBusyState((current) => ({ ...current, sendingText: false }));
    }
  }

  async function handleSendFile(file?: File) {
    if (!selectedSession) {
      return;
    }

    setCommandError(undefined);
    setBusyState((current) => ({ ...current, sendingFile: true }));
    try {
      const transfer = await resolvedApi.sendFile(selectedSession.conversationId, file);
      updateSnapshot((current) =>
        upsertOutgoingFile(current, selectedSession.conversationId, transfer),
      );
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "send file failed");
    } finally {
      setBusyState((current) => ({ ...current, sendingFile: false }));
    }
  }

  async function handleSendFilePath(path: string) {
    if (
      !selectedSession ||
      !resolvedApi.sendFilePath ||
      busyState.sendingFile ||
      busyState.pickingLocalFile ||
      busyState.sendingAcceleratedFile
    ) {
      return;
    }

    setCommandError(undefined);
    setBusyState((current) => ({ ...current, sendingFile: true }));
    try {
      const transfer = await resolvedApi.sendFilePath(selectedSession.conversationId, path);
      updateSnapshot((current) =>
        upsertOutgoingFile(current, selectedSession.conversationId, transfer),
      );
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "send dropped file failed");
    } finally {
      setBusyState((current) => ({ ...current, sendingFile: false }));
    }
  }

  useEffect(() => {
    const runtime = readWailsDropRuntime();
    if (!runtime?.OnFileDrop || !resolvedApi.sendFilePath) {
      return;
    }

    runtime.OnFileDrop((_x, _y, paths) => {
      const path = paths[0];
      if (!path) {
        return;
      }
      void handleSendFilePath(path);
    }, true);

    return () => {
      runtime.OnFileDropOff?.();
    };
  }, [
    busyState.pickingLocalFile,
    busyState.sendingAcceleratedFile,
    busyState.sendingFile,
    resolvedApi,
    selectedSession,
  ]);

  async function handlePickLocalFile() {
    if (!selectedSession) {
      return;
    }

    setCommandError(undefined);
    setBusyState((current) => ({ ...current, pickingLocalFile: true }));
    try {
      const localFile = await resolvedApi.pickLocalFile();
      setPickedLocalFile(localFile);
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "pick local file failed");
    } finally {
      setBusyState((current) => ({ ...current, pickingLocalFile: false }));
    }
  }

  async function handleSendAcceleratedFile() {
    if (!selectedSession || !pickedLocalFile) {
      return;
    }

    setCommandError(undefined);
    setBusyState((current) => ({ ...current, sendingAcceleratedFile: true }));
    try {
      const transfer = await resolvedApi.sendAcceleratedFile(
        selectedSession.conversationId,
        pickedLocalFile.localFileId,
      );
      updateSnapshot((current) =>
        upsertOutgoingPickedFile(current, selectedSession.conversationId, pickedLocalFile, transfer),
      );
      setPickedLocalFile(null);
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "accelerated send failed");
    } finally {
      setBusyState((current) => ({ ...current, sendingAcceleratedFile: false }));
    }
  }

  async function handleCreateConversation(peerDeviceId: string, name: string) {
    setCommandError(undefined);
    try {
      const conversation = await resolvedApi.createConversation(peerDeviceId, name);
      updateSnapshot((current) => upsertConversation(current, conversation));
      setSelectedConversationId(conversation.conversationId);
      setSelectedDeviceId(peerDeviceId);
      setActiveView("sessions");
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "新建会话失败");
      throw error;
    }
  }

  async function handleSaveSettings(settings: SettingsSnapshot) {
    setCommandError(undefined);
    const updated = await resolvedApi.updateSettings(settings);
    setGeneralSettings(updated);
    updateSnapshot((current) =>
      current ? { ...current, localDeviceName: updated.deviceName } : current,
    );
  }

  async function handleCheckUpdate() {
    if (!resolvedApi.checkForUpdate) {
      return;
    }
    setCommandError(undefined);
    setUpdateStatus((current) =>
      current ? { ...current, phase: "checking", error: "" } : current,
    );
    try {
      setUpdateStatus(await resolvedApi.checkForUpdate());
    } catch (error) {
      const refreshed = await resolvedApi.getUpdateStatus?.().catch(() => undefined);
      if (refreshed) {
        setUpdateStatus(refreshed);
      } else {
        setCommandError(error instanceof Error ? error.message : "检查更新失败");
      }
    }
  }

  async function handleDownloadUpdate() {
    if (!resolvedApi.downloadUpdate) {
      return;
    }
    setCommandError(undefined);
    setUpdateStatus((current) =>
      current ? { ...current, phase: "downloading", progress: 0, error: "" } : current,
    );
    try {
      setUpdateStatus(await resolvedApi.downloadUpdate());
    } catch (error) {
      const refreshed = await resolvedApi.getUpdateStatus?.().catch(() => undefined);
      if (refreshed) {
        setUpdateStatus(refreshed);
        if (refreshed.phase === "error" && refreshed.error) {
          setCommandError(refreshed.error);
        }
      } else {
        setCommandError(error instanceof Error ? error.message : "下载更新失败");
      }
    }
  }

  async function handleCancelUpdate() {
    if (!resolvedApi.cancelUpdate || !resolvedApi.getUpdateStatus) {
      return;
    }
    try {
      await resolvedApi.cancelUpdate();
      setUpdateStatus(await resolvedApi.getUpdateStatus());
    } catch {
      // 取消请求失败时保留下载状态，等待下载自行结束。
    }
  }

  async function handleApplyUpdate() {
    if (!resolvedApi.applyUpdate) {
      return;
    }
    setCommandError(undefined);
    setApplyBusy(true);
    try {
      await resolvedApi.applyUpdate();
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "启动更新助手失败");
      setApplyConfirmOpen(false);
    } finally {
      setApplyBusy(false);
    }
  }

  async function handleOpenReleasePage() {
    if (!resolvedApi.openReleasePage) {
      return;
    }
    try {
      await resolvedApi.openReleasePage();
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "打开发布页面失败");
    }
  }

  async function handleTogglePinPeer(peer: PeerListItem) {
    setCommandError(undefined);
    try {
      const updated = await resolvedApi.setPeerPinned(peer.deviceId, peer.pinned !== true);
      updateSnapshot((current) => upsertPeer(current, updated));
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "更新置顶状态失败");
    }
  }

  async function handleRenamePeerConfirm(remarkName: string) {
    const target = renamePeerTarget;
    if (!target) {
      return;
    }

    setCommandError(undefined);
    setManagementBusy(true);
    try {
      const updated = await resolvedApi.setPeerRemark(target.deviceId, remarkName);
      updateSnapshot((current) => upsertPeer(current, updated));
      setRenamePeerTarget(undefined);
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "重命名设备失败");
    } finally {
      setManagementBusy(false);
    }
  }

  async function handleRenameConversationConfirm(name: string) {
    const target = renameConversationTarget;
    if (!target) {
      return;
    }

    setCommandError(undefined);
    setManagementBusy(true);
    try {
      const updated = await resolvedApi.setConversationName(target.conversationId, name);
      updateSnapshot((current) => upsertConversation(current, updated));
      setRenameConversationTarget(undefined);
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "重命名会话失败");
    } finally {
      setManagementBusy(false);
    }
  }

  async function handleConfirmDelete() {
    const target = deleteTarget;
    if (!target) {
      return;
    }

    setCommandError(undefined);
    setManagementBusy(true);
    try {
      if (target.kind === "peer") {
        await resolvedApi.deletePeer(target.peer.deviceId);
        updateSnapshot((current) => removePeerFromSnapshot(current, target.peer.deviceId));
      } else {
        await resolvedApi.deleteConversation(target.conversation.conversationId);
        updateSnapshot((current) =>
          removeConversationFromSnapshot(current, target.conversation.conversationId),
        );
        if (selectedConversationId === target.conversation.conversationId) {
          setSelectedConversationId(undefined);
        }
      }
      setDeleteTarget(undefined);
    } catch (error) {
      const fallback = target.kind === "peer" ? "解除配对失败" : "删除会话失败";
      setCommandError(error instanceof Error ? error.message : fallback);
    } finally {
      setManagementBusy(false);
    }
  }

  async function handleDeleteMessage(messageId: string) {
    setCommandError(undefined);
    try {
      await resolvedApi.removeMessage(messageId);
      updateSnapshot((current) => removeMessageFromSnapshot(current, messageId));
      history.removeMessage(messageId);
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "delete message failed");
    }
  }

  async function handleDeleteMessages(messageIds: string[]) {
    if (!selectedSession || messageIds.length === 0) {
      return;
    }

    setCommandError(undefined);
    try {
      const updated = await resolvedApi.removeMessages(
        selectedSession.conversationId,
        messageIds,
      );
      updateSnapshot((current) =>
        upsertConversation(removeMessagesFromSnapshot(current, messageIds), updated),
      );
      history.removeMessages(messageIds);
    } catch (error) {
      setCommandError(error instanceof Error ? error.message : "批量删除消息失败");
    }
  }

  if (errorMessage) {
    return (
      <main className="ms-app">
        <div className="ms-shell">
          <section className="ms-splash ms-splash--error">
            <span className="ms-eyebrow">Connection Error</span>
            <h1 className="ms-splash__title">无法连接本机服务</h1>
            <p className="ms-splash__body">{errorMessage}</p>
          </section>
        </div>
      </main>
    );
  }

  if (!snapshot) {
    return (
      <main className="ms-app">
        <div className="ms-shell">
          <section className="ms-splash">
            <span className="ms-eyebrow">LAN P2P Share</span>
            <h1 className="ms-splash__title">一页直传</h1>
            <p className="ms-splash__body">正在连接本机 shareme 服务</p>
          </section>
        </div>
      </main>
    );
  }

  const serviceStatusText = resolveServiceStatusText(snapshot.health.status);
  const serviceStatusTone = resolveServiceStatusTone(snapshot.health.status);
  const serviceNotice = resolveServiceNotice(snapshot.health);
  const pairingBusy =
    busyState.startingPairing ||
    busyState.confirmingPairing ||
    busyState.acceptingPairing ||
    busyState.rejectingPairing;

  const deleteDescription = deleteTarget
    ? deleteTarget.kind === "peer"
      ? `解除后，本机将移除与「${resolveDisplayName(deleteTarget.peer)}」的会话、消息与传输记录；对方设备上的数据不受影响。`
      : `删除后，本机将清空「${resolveSessionLabel(deleteTarget.conversation)}」的会话记录，但保留设备。`
    : undefined;

  let sidebar: ReactNode;
  let main: ReactNode;

  if (activeView === "devices") {
    sidebar = (
      <DevicesPanel
        onDeletePeer={(peer) => setDeleteTarget({ kind: "peer", peer })}
        onRenamePeer={setRenamePeerTarget}
        onSelectDevice={handleSelectDevice}
        onTogglePinPeer={(peer) => {
          void handleTogglePinPeer(peer);
        }}
        peers={peers}
        selectedDeviceId={selectedDevice?.deviceId}
        sessions={sessions}
      />
    );
    main = (
      <DeviceWorkspace
        device={selectedDevice}
        onCreateConversation={(peerDeviceId) => {
          void handleCreateConversation(peerDeviceId, "").catch(() => undefined);
        }}
        onOpenConversation={handleSelectConversation}
        sessions={deviceSessions}
      />
    );
  } else if (activeView === "add") {
    sidebar = (
      <AddDevicePanel
        onAddPeerByAddress={handleAddPeerByAddress}
        onSelectPeer={handleSelectPairingPeer}
        peers={peers}
        selectedPeerId={pairingPeer?.deviceId}
      />
    );
    main = (
      <PairingWorkspace
        busy={pairingBusy}
        onAcceptPairing={(pairingId) => {
          void handleAcceptPairing(pairingId);
        }}
        onConfirmPairing={(pairingId) => {
          void handleConfirmPairing(pairingId);
        }}
        onRejectPairing={(pairingId) => {
          void handleRejectPairing(pairingId);
        }}
        onStartPairing={(peer) => {
          void handleStartPairing(peer);
        }}
        peer={pairingPeer}
      />
    );
  } else if (activeView === "settings") {
    sidebar = (
      <SettingsSidebar
        localDeviceName={snapshot.localDeviceName}
        serviceStatusText={serviceStatusText}
        serviceStatusTone={serviceStatusTone}
      />
    );
    main = (
      <SettingsPanel
        issues={snapshot.health.issues}
        onSave={handleSaveSettings}
        onThemeChange={setTheme}
        settings={generalSettings}
        settingsLoading={settingsLoading}
        theme={theme}
        updatePanel={
          <UpdatePanel
            appInfo={appInfo}
            onApply={() => setApplyConfirmOpen(true)}
            onCancel={() => {
              void handleCancelUpdate();
            }}
            onCheck={() => {
              void handleCheckUpdate();
            }}
            onDownload={() => {
              void handleDownloadUpdate();
            }}
            onOpenRelease={() => {
              void handleOpenReleasePage();
            }}
            status={updateStatus}
            supported={updateSupported}
          />
        }
      />
    );
  } else {
    sidebar = (
      <SessionsPanel
        devices={peers}
        onCreateConversation={handleCreateConversation}
        onDeleteConversation={(conversation) =>
          setDeleteTarget({ kind: "conversation", conversation })
        }
        onRenameConversation={setRenameConversationTarget}
        onSelectConversation={handleSelectConversation}
        selectedConversationId={selectedSession?.conversationId}
        sessions={sessions}
      />
    );
    main = (
      <ChatPane
        anchored={history.anchored}
        conversationId={selectedSession?.conversationId}
        highlightMessageId={history.highlightMessageId}
        historyError={history.error}
        historyHasMore={history.hasMore}
        historyLoading={history.loading}
        messages={history.messages}
        onClearPickedLocalFile={() => setPickedLocalFile(null)}
        onDeleteMessage={handleDeleteMessage}
        onDeleteMessages={handleDeleteMessages}
        onJumpToLatest={history.jumpToLatest}
        onLoadOlderMessages={history.loadOlder}
        onPickLocalFile={handlePickLocalFile}
        onSearchMessages={handleSearchMessages}
        onSelectSearchHit={handleSelectSearchHit}
        onSendAcceleratedFile={handleSendAcceleratedFile}
        onSendFile={handleSendFile}
        onSendText={handleSendText}
        peer={selectedSession?.peer}
        pickedLocalFile={pickedLocalFile}
        pickingLocalFile={busyState.pickingLocalFile}
        sendingAcceleratedFile={busyState.sendingAcceleratedFile}
        sendingFile={busyState.sendingFile}
        sendingText={busyState.sendingText}
        serviceNotice={serviceNotice}
        unreadBoundaryAt={
          unreadBoundary &&
          unreadBoundary.conversationId === selectedSession?.conversationId
            ? unreadBoundary.at
            : undefined
        }
      />
    );
  }

  return (
    <>
      <WorkbenchFrame
        commandError={commandError}
        main={
          <main
            aria-label={mainLabels[activeView]}
            className="ms-main-column"
            ref={mainColumnRef}
          >
            {main}
          </main>
        }
        rail={
          <WorkbenchNavRail
            activeView={activeView}
            localDeviceName={snapshot.localDeviceName}
            onSelectView={setActiveView}
            onToggleSidebar={toggleSidebar}
            serviceStatusText={serviceStatusText}
            serviceStatusTone={serviceStatusTone}
            sidebarCollapsed={sidebarCollapsed}
            unreadTotal={unreadTotal}
          />
        }
        sidebar={sidebar}
        sidebarCollapsed={sidebarCollapsed}
      />

      {deleteTarget ? (
        <ConfirmDialog
          busy={managementBusy}
          confirmLabel={deleteTarget.kind === "peer" ? "解除配对" : "删除"}
          description={deleteDescription}
          onCancel={() => {
            if (!managementBusy) {
              setDeleteTarget(undefined);
            }
          }}
          onConfirm={() => {
            void handleConfirmDelete();
          }}
          title={deleteTarget.kind === "peer" ? "解除配对" : "删除会话"}
          tone="danger"
        />
      ) : null}

      {renamePeerTarget ? (
        <RenamePeerDialog
          busy={managementBusy}
          deviceName={renamePeerTarget.deviceName}
          initialValue={renamePeerTarget.remarkName ?? renamePeerTarget.deviceName}
          onCancel={() => {
            if (!managementBusy) {
              setRenamePeerTarget(undefined);
            }
          }}
          onConfirm={(remarkName) => {
            void handleRenamePeerConfirm(remarkName);
          }}
        />
      ) : null}

      {renameConversationTarget ? (
        <RenameConversationDialog
          busy={managementBusy}
          deviceName={
            renameConversationTarget.peer
              ? resolveDisplayName(renameConversationTarget.peer)
              : renameConversationTarget.peerDeviceName
          }
          initialValue={renameConversationTarget.name ?? ""}
          onCancel={() => {
            if (!managementBusy) {
              setRenameConversationTarget(undefined);
            }
          }}
          onConfirm={(name) => {
            void handleRenameConversationConfirm(name);
          }}
        />
      ) : null}

      {applyConfirmOpen ? (
        <ConfirmDialog
          busy={applyBusy}
          confirmLabel="退出并安装"
          description={
            updateStatus?.latestVersion
              ? `shareme 将退出，由更新助手替换为 ${updateStatus.latestVersion} 并重新启动。`
              : "shareme 将退出，由更新助手替换当前版本并重新启动。"
          }
          onCancel={() => {
            if (!applyBusy) {
              setApplyConfirmOpen(false);
            }
          }}
          onConfirm={() => {
            void handleApplyUpdate();
          }}
          title="安装更新"
        />
      ) : null}
    </>
  );
}

function resolveServiceStatusText(status: string): string {
  if (status === "ok") {
    return "本机服务已就绪";
  }
  if (status === "degraded") {
    return "网络状态需要关注";
  }
  if (status === "error") {
    return "传输服务异常";
  }
  return "正在同步局域网状态";
}

function resolveServiceStatusTone(status: string): "ok" | "warn" | "error" | "neutral" {
  if (status === "ok") {
    return "ok";
  }
  if (status === "degraded") {
    return "warn";
  }
  if (status === "error") {
    return "error";
  }
  return "neutral";
}

function resolveServiceNotice(health: { status: string; issues?: string[] }): string | undefined {
  if (health.issues?.length) {
    return health.issues[0];
  }
  if (health.status !== "ok") {
    return resolveServiceStatusText(health.status);
  }
  return undefined;
}

function upsertConversation(
  snapshot: BootstrapSnapshot,
  conversation: ConversationSnapshot,
): BootstrapSnapshot {
  const conversations = snapshot.conversations.some(
    (current) => current.conversationId === conversation.conversationId,
  )
    ? snapshot.conversations.map((current) =>
        current.conversationId === conversation.conversationId ? conversation : current,
      )
    : [...snapshot.conversations, conversation];

  return {
    ...snapshot,
    conversations,
  };
}

function upsertPeer(
  snapshot: BootstrapSnapshot,
  nextPeer: Partial<PeerSnapshot> & { deviceId: string },
): BootstrapSnapshot {
  const existing = snapshot.peers.find((peer) => peer.deviceId === nextPeer.deviceId);
  const peers = existing
    ? snapshot.peers.map((peer) =>
        peer.deviceId === nextPeer.deviceId ? { ...peer, ...nextPeer } : peer,
      )
    : [
        ...snapshot.peers,
        {
          deviceId: nextPeer.deviceId,
          deviceName: nextPeer.deviceName ?? nextPeer.deviceId,
          trusted: nextPeer.trusted ?? false,
          online: nextPeer.online ?? false,
          reachable: nextPeer.reachable ?? false,
          agentTcpPort: nextPeer.agentTcpPort,
          lastKnownAddr: nextPeer.lastKnownAddr,
        },
      ];

  return {
    ...snapshot,
    peers,
  };
}

function upsertPairing(snapshot: BootstrapSnapshot, pairing: PairingSnapshot): BootstrapSnapshot {
  const pairings = snapshot.pairings.some((current) => current.pairingId === pairing.pairingId)
    ? snapshot.pairings.map((current) =>
        current.pairingId === pairing.pairingId ? pairing : current,
      )
    : [...snapshot.pairings, pairing];

  return {
    ...snapshot,
    pairings,
  };
}

function upsertMessage(snapshot: BootstrapSnapshot, message: MessageSnapshot): BootstrapSnapshot {
  const messages = snapshot.messages.some((current) => current.messageId === message.messageId)
    ? snapshot.messages.map((current) =>
        current.messageId === message.messageId ? message : current,
      )
    : [...snapshot.messages, message];

  return {
    ...snapshot,
    messages,
  };
}

function upsertTransfer(snapshot: BootstrapSnapshot, transfer: TransferSnapshot): BootstrapSnapshot {
  const transfers = snapshot.transfers.some((current) => current.transferId === transfer.transferId)
    ? snapshot.transfers.map((current) =>
        current.transferId === transfer.transferId ? transfer : current,
      )
    : [...snapshot.transfers, transfer];

  return {
    ...snapshot,
    transfers,
  };
}

function upsertOutgoingFile(
  snapshot: BootstrapSnapshot,
  conversationId: string,
  transfer: TransferSnapshot,
): BootstrapSnapshot {
  return upsertMessage(upsertTransfer(snapshot, transfer), {
    messageId: transfer.messageId,
    conversationId,
    direction: "outgoing",
    kind: "file",
    body: transfer.fileName || "文件",
    status: transfer.state === "done" ? "sent" : transfer.state,
    createdAt: transfer.createdAt,
  });
}

function upsertOutgoingPickedFile(
  snapshot: BootstrapSnapshot,
  conversationId: string,
  pickedLocalFile: LocalFileSnapshot,
  transfer: TransferSnapshot,
): BootstrapSnapshot {
  return upsertMessage(upsertTransfer(snapshot, transfer), {
    messageId: transfer.messageId,
    conversationId,
    direction: "outgoing",
    kind: "file",
    body: transfer.fileName || pickedLocalFile.displayName,
    status: transfer.state === "done" ? "sent" : transfer.state,
    createdAt: transfer.createdAt,
  });
}

function readWailsDropRuntime(): WailsDropRuntime | undefined {
  if (typeof window === "undefined") {
    return undefined;
  }
  return (window as Window & { runtime?: WailsDropRuntime }).runtime;
}
