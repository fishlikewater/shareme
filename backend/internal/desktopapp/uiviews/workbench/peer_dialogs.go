package workbench

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

var (
	peerRenameOpen     = ui.NewSignal(false)
	peerRenameTargetID = ui.NewSignal("")
	peerRenameDraft    = ui.NewSignal("")
	peerRenameBusy     = ui.NewSignal(false)
	peerRenameError    = ui.NewSignal("")

	deletePeerConfirmOpen = ui.NewSignal(false)
	deletePeerTargetID    = ui.NewSignal("")
	deletePeerBusy        = ui.NewSignal(false)
)

// deviceSnapshotName 取设备展示名：备注优先，其次设备名，再回退 ID。
func deviceSnapshotName(st *store.Store, deviceID string) string {
	for _, p := range st.Snapshot().Peers {
		if p.DeviceID != deviceID {
			continue
		}
		if remark := strings.TrimSpace(p.RemarkName); remark != "" {
			return remark
		}
		if name := strings.TrimSpace(p.DeviceName); name != "" {
			return name
		}
		return deviceID
	}
	return deviceID
}

func openPeerRename(st *store.Store) {
	item, ok := selectedTrustedDevice(st)
	if !ok {
		return
	}
	peerRenameTargetID.Set(item.DeviceID)
	peerRenameDraft.Set(deviceSnapshotName(st, item.DeviceID))
	peerRenameError.Set("")
	peerRenameBusy.Set(false)
	peerRenameOpen.Set(true)
}

func submitPeerRename() {
	if peerRenameBusy.Get() {
		return
	}
	deviceID := peerRenameTargetID.Get()
	if deviceID == "" || viewHooks.OnSetPeerRemark == nil {
		return
	}
	peerRenameBusy.Set(true)
	peerRenameError.Set("")
	viewHooks.OnSetPeerRemark(deviceID, strings.TrimSpace(peerRenameDraft.Get()))
}

// NotifySetPeerRemarkResult 应用备注保存结果：成功回写设备快照并关闭对
// 应目标对话框，失败在目标对话框显示错误行。
func NotifySetPeerRemarkResult(deviceID string, updated appruntime.PeerSnapshot, err error) {
	peerRenameBusy.Set(false)
	if err != nil {
		if peerRenameTargetID.Get() == deviceID {
			peerRenameError.Set("保存备注失败")
		}
		return
	}
	if updated.DeviceID != "" {
		store.Default().UpsertPeer(updated)
	}
	if peerRenameTargetID.Get() == deviceID {
		peerRenameOpen.Set(false)
	}
}

func openDeletePeerConfirm(st *store.Store) {
	if deletePeerBusy.Get() {
		return
	}
	item, ok := selectedTrustedDevice(st)
	if !ok {
		return
	}
	deletePeerTargetID.Set(item.DeviceID)
	deletePeerConfirmOpen.Set(true)
}

func confirmDeletePeer() {
	deviceID := deletePeerTargetID.Get()
	if deviceID == "" || deletePeerBusy.Get() || viewHooks.OnDeletePeer == nil {
		return
	}
	deletePeerConfirmOpen.Set(false)
	deletePeerBusy.Set(true)
	deviceCommandError.Set("")
	viewHooks.OnDeletePeer(deviceID)
}

// NotifyDeletePeerResult 应用解除配对结果：成功从快照级联移除并清空
// 选中，失败显示错误行。
func NotifyDeletePeerResult(deviceID string, err error) {
	deletePeerBusy.Set(false)
	if err != nil {
		deviceCommandError.Set("解除配对失败")
		return
	}
	deviceCommandError.Set("")
	store.Default().RemovePeer(deviceID)
	if activeDeviceID.Get() == deviceID {
		activeDeviceID.Set("")
	}
	if pairingPeerID.Get() == deviceID {
		pairingPeerID.Set("")
	}
}

// NotifyStartPairingResult/NotifyAcceptPairingResult/NotifyConfirmPairingResult/
// NotifyRejectPairingResult 应用配对命令结果：成功覆盖配对快照，失败显示
// 错误行；均解除 busy。
func NotifyStartPairingResult(peerDeviceID string, updated appruntime.PairingSnapshot, err error) {
	notifyPairingResult(updated, err)
}

func NotifyAcceptPairingResult(pairingID string, updated appruntime.PairingSnapshot, err error) {
	notifyPairingResult(updated, err)
}

func NotifyConfirmPairingResult(pairingID string, updated appruntime.PairingSnapshot, err error) {
	notifyPairingResult(updated, err)
}

func NotifyRejectPairingResult(pairingID string, updated appruntime.PairingSnapshot, err error) {
	notifyPairingResult(updated, err)
}

func notifyPairingResult(updated appruntime.PairingSnapshot, err error) {
	pairingBusy.Set(false)
	if err != nil {
		deviceCommandError.Set(fmt.Sprintf("配对操作失败：%v", err))
		return
	}
	deviceCommandError.Set("")
	if updated.PairingID != "" {
		store.Default().UpsertPairing(updated)
	}
}

// NotifyAddPeerByAddressResult 应用手动添加结果：成功回写设备、清空地址
// 并提示「已添加设备」，失败在表单错误行显示服务端文案。
func NotifyAddPeerByAddressResult(address string, updated appruntime.PeerSnapshot, err error) {
	addBusy.Set(false)
	if err != nil {
		addError.Set(err.Error())
		return
	}
	if updated.DeviceID != "" {
		store.Default().UpsertPeer(updated)
		activeDeviceID.Set(updated.DeviceID)
		pairingPeerID.Set(updated.DeviceID)
	}
	addAddressDraft.Set("")
	addNotice.Set("已添加设备")
}

// NotifySetPeerPinnedResult 应用置顶结果：成功回写设备，失败显示错误行。
func NotifySetPeerPinnedResult(deviceID string, updated appruntime.PeerSnapshot, err error) {
	if err != nil {
		deviceCommandError.Set("置顶操作失败")
		return
	}
	deviceCommandError.Set("")
	if updated.DeviceID != "" {
		store.Default().UpsertPeer(updated)
	}
}

// NotifyCreateConversationForPeerResult 应用新建会话结果：成功回写会话、
// 选中并切到会话视图，失败显示错误行。
func NotifyCreateConversationForPeerResult(peerDeviceID string, conv appruntime.ConversationSnapshot, err error) {
	if err != nil {
		deviceCommandError.Set("新建会话失败")
		return
	}
	if conv.ConversationID == "" {
		return
	}
	deviceCommandError.Set("")
	store.Default().UpsertConversation(conv)
	SetSelectedConversationID(conv.ConversationID)
	SetActiveView(ViewSessions)
}

func peerRenameDialog(st *store.Store) {
	ui.Dialog(peerRenameOpen, func(panel ui.Element) {
		ui.Column().
			Style(s.Gap(8), s.Width(380), s.Padding(16), s.Radius(12), s.Background(fileCardBg)).
			Children(func() {
				ui.Text("重命名设备").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(textColor))
				ui.Text(func() string {
					return "设备：" + deviceSnapshotName(st, peerRenameTargetID.Get())
				}).Style(s.FontSize(11), s.TextColor(mutedColor))
				ui.TextInput(peerRenameDraft).
					Placeholder("输入备注名").
					MaxLength(32).
					ReadOnly(func() bool { return peerRenameBusy.Get() }).
					OnSubmit(func() { submitPeerRename() }).
					Style(s.Width(s.Fill)).
					Label("设备备注")
				ui.Text("留空保存会恢复显示设备原名。").Style(s.FontSize(10), s.TextColor(mutedColor))
				ui.Text(func() string {
					return peerRenameError.Get()
				}).Style(s.FontSize(10), s.TextColor(s.RGB(180, 35, 24)))
				ui.Row().
					Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).
					Children(func() {
						ui.ButtonBase().
							AccessDisabled(func() bool { return peerRenameBusy.Get() }).
							OnClick(func() {
								if peerRenameBusy.Get() {
									return
								}
								peerRenameOpen.Set(false)
							}).
							Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(navActiveBg)).
							Children(func() {
								ui.Text("取消").Style(s.FontSize(10), s.TextColor(secondaryColor))
							})
						ui.ButtonBase().
							AccessDisabled(func() bool { return peerRenameBusy.Get() }).
							OnClick(func() { submitPeerRename() }).
							Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(tealColor)).
							Children(func() {
								ui.Text(func() string {
									if peerRenameBusy.Get() {
										return "保存中…"
									}
									return "保存"
								}).Style(s.FontSize(10), s.TextColor(onAccent))
							})
					})
			})
	})
}

func deletePeerDialog(st *store.Store) {
	ui.Dialog(deletePeerConfirmOpen, func(panel ui.Element) {
		ui.Column().
			Style(s.Gap(8), s.Width(420), s.Padding(16), s.Radius(12), s.Background(fileCardBg)).
			Children(func() {
				ui.Text("解除配对").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(textColor))
				ui.Text(func() string {
					return fmt.Sprintf("解除后，本机将移除与「%s」的会话、消息与传输记录；对方设备上的数据不受影响。",
						deviceSnapshotName(st, deletePeerTargetID.Get()))
				}).Style(s.FontSize(11), s.TextColor(secondaryColor))
				ui.Row().
					Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).
					Children(func() {
						ui.ButtonBase().
							OnClick(func() { deletePeerConfirmOpen.Set(false) }).
							Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(navActiveBg)).
							Children(func() {
								ui.Text("取消").Style(s.FontSize(10), s.TextColor(secondaryColor))
							})
						ui.ButtonBase().
							AccessDisabled(func() bool { return deletePeerBusy.Get() }).
							OnClick(func() { confirmDeletePeer() }).
							Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(s.RGB(180, 35, 24))).
							Children(func() {
								ui.Text(func() string {
									if deletePeerBusy.Get() {
										return "处理中…"
									}
									return "解除配对"
								}).Style(s.FontSize(10), s.TextColor(onAccent))
							})
					})
			})
	})
}
