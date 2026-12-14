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
	// deviceMenuOpenID 是展开了「···」操作的设备 ID（同时最多一个）。
	deviceMenuOpenID = ui.NewSignal("")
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
	deviceMenuOpenID.Set("")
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
						Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(secondaryColor), s.LetterSpacing(0.24))
					ui.Text(func() string {
						return fmt.Sprintf("已配对 %d 台", len(currentTrustedDevices(st)))
					}).Style(s.FontSize(11), s.TextColor(mutedColor))
				})
			ui.Text(func() string {
				st.Version().Get()
				return st.SyncError()
			}).Style(s.FontSize(11), s.TextColor(errorColor))
			ui.ScrollView().ScrollbarStyle(workbenchScrollbarStyle()).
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
								emptyCard(func() string { return "还没有已配对设备，去“添加”页配对一台。" })
							})
						})
				})
		})
}

func deviceRow(item DeviceItem) {
	st := store.Default()
	menuOpen := func() bool { return deviceMenuOpenID.Get() == item.DeviceID }
	ui.Column().
		Style(s.Width(s.Fill), s.Gap(2)).
		ContextMenu(func(*ui.Menu) {
			// 对齐 v3：右键行直接展开行内操作菜单（空菜单不弹原生层）。
			openDeviceMenu(item.DeviceID)
		}).
		Children(func() {
			ui.Row().
				Style(s.Width(s.Fill), s.Gap(2), s.Align(s.Center)).
				Children(func() {
					ui.ButtonBase().
						Label(fmt.Sprintf("%s，已配对，%d 个会话", item.DisplayName, item.SessionCount)).
						OnClick(func() {
							deviceMenuOpenID.Set("")
							activeDeviceID.Set(item.DeviceID)
						}).
						Style(
							s.Grow(1),
							s.PaddingX(8),
							s.PaddingY(6),
							s.Radius(10),
							s.Gap(8),
							s.Align(s.Center),
							s.Background(func() s.Color {
								if effectiveDeviceID(currentTrustedDevices(st)) == item.DeviceID {
									return tealSoftBg
								}
								return s.RGBA(0, 0, 0, 0)
							}),
							s.BorderWidth(1),
							s.BorderColor(func() s.Color {
								if effectiveDeviceID(currentTrustedDevices(st)) == item.DeviceID {
									return tealColor
								}
								return s.RGBA(0, 0, 0, 0)
							}),
							rowHoverAttr(),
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
					deviceMenuToggle(item, menuOpen)
				})
			ui.Show(menuOpen, func() {
				ui.Row().
					Style(s.Width(s.Fill), s.Gap(6), s.PaddingX(8)).
					Children(func() {
						sessionMenuButton("备注", secondaryColor, func() {
							deviceMenuOpenID.Set("")
							openPeerRenameForDevice(item.DeviceID)
						})
						pinLabel := "置顶"
						if item.Pinned {
							pinLabel = "取消置顶"
						}
						sessionMenuButton(pinLabel, secondaryColor, func() {
							deviceMenuOpenID.Set("")
							togglePeerPinned(item)
						})
						sessionMenuButton("删除设备", errorColor, func() {
							deviceMenuOpenID.Set("")
							openDeletePeerForDevice(item.DeviceID)
						})
					})
			})
		})
}

// openDeviceMenu 展开指定设备的行内操作菜单（右键与「···」共用入口）。
func openDeviceMenu(deviceID string) {
	deviceMenuOpenID.Set(deviceID)
}

// deviceMenuToggle 绘制行尾「···」按钮，a11y 名对齐 v3「{设备名} 操作」。
func deviceMenuToggle(item DeviceItem, menuOpen func() bool) {
	ui.ButtonBase().
		Label(item.DisplayName+" 操作").
		Style(
			s.PaddingX(4), s.PaddingY(4), s.Radius(8),
			s.Background(func() s.Color {
				if menuOpen() {
					return navActiveBg
				}
				return s.RGBA(0, 0, 0, 0)
			}),
		).
		OnClick(func() {
			if menuOpen() {
				deviceMenuOpenID.Set("")
				return
			}
			openDeviceMenu(item.DeviceID)
		}).
		Children(func() {
			ui.Text("···").Style(s.FontSize(12), s.TextColor(mutedColor))
		})
}

// openPeerRenameForDevice 按设备 ID 打开备注对话框（行菜单目标与选中解耦）。
func openPeerRenameForDevice(deviceID string) {
	if deviceID == "" {
		return
	}
	peerRenameTargetID.Set(deviceID)
	peerRenameDraft.Set(deviceSnapshotName(store.Default(), deviceID))
	peerRenameError.Set("")
	peerRenameBusy.Set(false)
	peerRenameOpen.Set(true)
}

// openDeletePeerForDevice 按设备 ID 打开解除配对确认框。
func openDeletePeerForDevice(deviceID string) {
	if deviceID == "" || deletePeerBusy.Get() {
		return
	}
	deletePeerTargetID.Set(deviceID)
	deletePeerConfirmOpen.Set(true)
}

// togglePeerPinned 按行内设备快照切换置顶（不依赖详情区选中）。
func togglePeerPinned(item DeviceItem) {
	if viewHooks.OnSetPeerPinned == nil {
		return
	}
	viewHooks.OnSetPeerPinned(item.DeviceID, !item.Pinned)
}

func deviceAvatar(item DeviceItem) {
	ui.Box().
		Style(
			s.Width(40), s.Height(40), s.Radius(radiusRow),
			s.Background(avatarSoftBg),
			s.Align(s.Center), s.Justify(s.Center),
		).
		Children(func() {
			ui.Text(item.ShortName).
				Style(
					s.Width(40),
					s.MaxLines(1),
					s.TextAlign(s.Center),
					s.FontSize(13),
					s.FontWeight(s.Semibold),
					s.TextColor(tealStrong),
				)
		})
}

func deviceRowTop(item DeviceItem) {
	ui.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).
		Children(func() {
			if item.Pinned {
				ui.Text("置顶").Style(append(badgeAttrs(badgeOK), s.FontSize(10))...)
			}
			ui.Text(item.DisplayName).
				Style(s.Grow(1), s.MaxLines(1), s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(textColor))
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
				Style(s.FontSize(11), s.TextColor(mutedColor))
			ui.Text(deviceReachableText(item.Reachable)).
				Style(s.FontSize(11), s.TextColor(mutedColor))
		})
}
