package workbench

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/desktopapp/uiviews/store"
)

var (
	// activeDeviceID 是设备视图的选中设备；不在已配对清单时回退第一台
	// （对齐 v3 selectedDeviceId 自动选中语义）。
	activeDeviceID = ui.NewSignal("")
	// pairingPeerID 是添加/配对视图的独立选中（对齐 v3 selectedPairingPeerId）：
	// 与 activeDeviceID 分离，设备转 trusted 后仍保留选中以展示配对成功文案。
	pairingPeerID = ui.NewSignal("")
	// deviceCommandError 展示跨视图设备命令失败（配对/删除/新建会话等）。
	deviceCommandError = ui.NewSignal("")
)

func currentTrustedDevices(st *store.Store) []DeviceItem {
	st.Version().Get()
	return BuildDeviceItems(st.Snapshot(), true)
}

// resetDeviceAssistState 复位设备面板全部辅助状态（测试隔离用）。
func resetDeviceAssistState() {
	activeDeviceID.Set("")
	pairingPeerID.Set("")
	deviceCommandError.Set("")
	deletePeerBusy.Set(false)
	addAddressDraft.Set("")
	addBusy.Set(false)
	addError.Set("")
	addNotice.Set("")
	pairingBusy.Set(false)
	pairingCountdown.Set("")
	peerRenameOpen.Set(false)
	peerRenameTargetID.Set("")
	peerRenameDraft.Set("")
	peerRenameBusy.Set(false)
	peerRenameError.Set("")
	deletePeerConfirmOpen.Set(false)
	deletePeerTargetID.Set("")
}

func currentWaitingPeers(st *store.Store) []DeviceItem {
	st.Version().Get()
	all := BuildDeviceItems(st.Snapshot(), false)
	waiting := make([]DeviceItem, 0, len(all))
	for _, item := range all {
		if !item.Trusted {
			waiting = append(waiting, item)
		}
	}
	return waiting
}

// effectiveDeviceID 返回清单内有效选中：存储的选中在清单内则沿用，
// 否则回退第一台；空清单返回空。
func effectiveDeviceID(items []DeviceItem) string {
	if id := activeDeviceID.Get(); id != "" {
		for _, item := range items {
			if item.DeviceID == id {
				return id
			}
		}
	}
	if len(items) == 0 {
		return ""
	}
	return items[0].DeviceID
}

// effectiveWaitingDeviceID 待配对清单的选中：pairingPeerID 在清单内则
// 沿用（对齐 v3 selectedPeerId = selectedPairingPeerId），否则回退第一台。
func effectiveWaitingDeviceID(st *store.Store) string {
	items := currentWaitingPeers(st)
	if id := pairingPeerID.Get(); id != "" {
		for _, item := range items {
			if item.DeviceID == id {
				return id
			}
		}
	}
	if len(items) == 0 {
		return ""
	}
	return items[0].DeviceID
}

func findDeviceItem(items []DeviceItem, deviceID string) (DeviceItem, bool) {
	for _, item := range items {
		if item.DeviceID == deviceID {
			return item, true
		}
	}
	return DeviceItem{}, false
}

func deviceReachableText(reachable bool) string {
	if reachable {
		return "可连接"
	}
	return "连接受限"
}

func devicesPanel() {
	st := store.Default()
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(8)).
		Children(func() {
			ui.Row().
				Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).
				Children(func() {
					ui.Text("设备").
						Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(textColor))
					ui.Text(func() string {
						return fmt.Sprintf("已配对 %d 台", len(currentTrustedDevices(st)))
					}).Style(s.FontSize(11), s.TextColor(mutedColor))
				})
			ui.Text(func() string {
				st.Version().Get()
				return st.SyncError()
			}).Style(s.FontSize(11), s.TextColor(s.RGB(180, 35, 24)))
			ui.ScrollView().
				Style(s.Grow(1), s.Width(s.Fill)).
				Children(func() {
					ui.Column().
						Style(s.Width(s.Fill), s.Gap(4)).
						Children(func() {
							ui.For(func() []DeviceItem {
								return currentTrustedDevices(st)
							}, func(item DeviceItem) string {
								return item.DeviceID
							}, deviceRow)
							ui.Show(func() bool {
								return len(currentTrustedDevices(st)) == 0
							}, func() {
								ui.Text("还没有已配对设备，去“添加”页配对一台。").
									Style(s.FontSize(11), s.TextColor(mutedColor), s.Padding(8))
							})
						})
				})
		})
}

func deviceRow(item DeviceItem) {
	st := store.Default()
	ui.ButtonBase().
		Label(fmt.Sprintf("%s，已配对，%d 个会话", item.DisplayName, item.SessionCount)).
		OnClick(func() { activeDeviceID.Set(item.DeviceID) }).
		Style(
			s.Width(s.Fill),
			s.PaddingX(8),
			s.PaddingY(6),
			s.Radius(10),
			s.Gap(8),
			s.Align(s.Center),
			s.Background(func() s.Color {
				if effectiveDeviceID(currentTrustedDevices(st)) == item.DeviceID {
					return navActiveBg
				}
				return s.RGBA(0, 0, 0, 0)
			}),
		).
		Children(func() {
			deviceAvatar(item)
			ui.Column().
				Style(s.Grow(1), s.Gap(2)).
				Children(func() {
					deviceRowTop(item)
					deviceRowBottom(item)
				})
		})
}

func deviceAvatar(item DeviceItem) {
	ui.Box().
		Style(
			s.Width(36), s.Height(36), s.Radius(10),
			s.Background(avatarBg),
			s.Align(s.Center), s.Justify(s.Center),
		).
		Children(func() {
			ui.Text(item.ShortName).
				Style(
					s.Width(36),
					s.MaxLines(1),
					s.TextAlign(s.Center),
					s.FontSize(12),
					s.FontWeight(s.Bold),
					s.TextColor(onAccent),
				)
		})
}

func deviceRowTop(item DeviceItem) {
	ui.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).
		Children(func() {
			if item.Pinned {
				ui.Text("置顶").
					Style(s.FontSize(9), s.TextColor(tealColor))
			}
			ui.Text(item.DisplayName).
				Style(s.Grow(1), s.MaxLines(1), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(textColor))
		})
}

func deviceRowBottom(item DeviceItem) {
	ui.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).
		Children(func() {
			ui.Box().
				Style(
					s.Width(8), s.Height(8), s.Radius(4),
					s.Background(func() s.Color {
						if item.Reachable {
							return tealColor
						}
						return mutedColor
					}),
				)
			ui.Text(fmt.Sprintf("%d 个会话", item.SessionCount)).
				Style(s.FontSize(10), s.TextColor(mutedColor))
			ui.Text(deviceReachableText(item.Reachable)).
				Style(s.FontSize(10), s.TextColor(mutedColor))
		})
}
