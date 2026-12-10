package workbench

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/desktopapp/uiviews/store"
)

// deviceWorkspace 绘制设备主区：选中设备详情、操作按钮与该设备的会话。
func deviceWorkspace() {
	st := store.Default()
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bgColor), s.Padding(24), s.Gap(10)).
		Children(func() {
			ui.Text("已配对设备").
				Style(s.FontSize(11), s.TextColor(mutedColor))
			ui.Text(func() string {
				item, ok := selectedTrustedDevice(st)
				if !ok {
					return "设备"
				}
				return item.DisplayName
			}).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(textColor))
			ui.Text(func() string {
				item, ok := selectedTrustedDevice(st)
				if !ok {
					return "选择左侧设备查看备注、会话与配对操作。"
				}
				if item.Online {
					return "设备在线，可随时开启新会话。"
				}
				return "设备当前离线，历史会话仍可查看。"
			}).Style(s.FontSize(12), s.TextColor(secondaryColor))
			ui.Show(func() bool {
				_, ok := selectedTrustedDevice(st)
				return ok
			}, func() {
				deviceBadges(st)
				deviceActions(st)
				deviceSessionsCard(st)
			})
			ui.Text(func() string {
				return deviceCommandError.Get()
			}).Style(s.FontSize(11), s.TextColor(s.RGB(180, 35, 24)))
		})
}

func selectedTrustedDevice(st *store.Store) (DeviceItem, bool) {
	items := currentTrustedDevices(st)
	return findDeviceItem(items, effectiveDeviceID(items))
}

func deviceBadges(st *store.Store) {
	ui.Row().
		Style(s.Align(s.Center), s.Gap(6)).
		Children(func() {
			ui.Text("已配对").
				Style(s.PaddingX(8), s.PaddingY(3), s.Radius(8), s.FontSize(10), s.TextColor(tealColor))
			ui.Text(func() string {
				item, ok := selectedTrustedDevice(st)
				if !ok {
					return ""
				}
				return deviceReachableText(item.Reachable)
			}).Style(s.PaddingX(8), s.PaddingY(3), s.Radius(8), s.FontSize(10), s.TextColor(mutedColor))
		})
}

func deviceActions(st *store.Store) {
	ui.Row().
		Style(s.Align(s.Center), s.Gap(8)).
		Children(func() {
			ui.ButtonBase().
				OnClick(func() { openPeerRename(st) }).
				Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(navActiveBg)).
				Children(func() {
					ui.Text("备注").Style(s.FontSize(10), s.TextColor(secondaryColor))
				})
			ui.ButtonBase().
				OnClick(func() { toggleSelectedPin(st) }).
				Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(navActiveBg)).
				Children(func() {
					ui.Text(func() string {
						item, ok := selectedTrustedDevice(st)
						if ok && item.Pinned {
							return "取消置顶"
						}
						return "置顶"
					}).Style(s.FontSize(10), s.TextColor(secondaryColor))
				})
			ui.ButtonBase().
				OnClick(func() { openDeletePeerConfirm(st) }).
				Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(s.RGBA(180, 35, 24, 0.08))).
				Children(func() {
					ui.Text("解除配对").Style(s.FontSize(10), s.TextColor(s.RGB(180, 35, 24)))
				})
		})
}

func toggleSelectedPin(st *store.Store) {
	item, ok := selectedTrustedDevice(st)
	if !ok || viewHooks.OnSetPeerPinned == nil {
		return
	}
	viewHooks.OnSetPeerPinned(item.DeviceID, !item.Pinned)
}

func deviceSessionsCard(st *store.Store) {
	deviceID := func() string {
		item, ok := selectedTrustedDevice(st)
		if !ok {
			return ""
		}
		return item.DeviceID
	}
	ui.Column().
		Style(s.Width(s.Fill), s.Gap(8), s.Padding(14), s.Radius(12), s.Background(fileCardBg)).
		Children(func() {
			ui.Row().
				Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).
				Children(func() {
					ui.Text("该设备的会话").
						Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(textColor))
					ui.ButtonBase().
						OnClick(func() {
							if id := deviceID(); id != "" && viewHooks.OnCreateConversationForPeer != nil {
								viewHooks.OnCreateConversationForPeer(id)
							}
						}).
						Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(tealColor)).
						Children(func() {
							ui.Text("新建会话").Style(s.FontSize(10), s.TextColor(onAccent))
						})
				})
			ui.For(func() []SessionItem {
				return deviceSessionItems(st, deviceID())
			}, func(item SessionItem) string {
				return item.ConversationID
			}, deviceSessionRow)
			ui.Show(func() bool {
				return len(deviceSessionItems(st, deviceID())) == 0
			}, func() {
				ui.Text("该设备还没有会话，点击“新建会话”开始。").
					Style(s.FontSize(11), s.TextColor(mutedColor))
			})
		})
}

func deviceSessionItems(st *store.Store, deviceID string) []SessionItem {
	st.Version().Get()
	if deviceID == "" {
		return nil
	}
	all := BuildSessionItems(st.Snapshot())
	var items []SessionItem
	for _, item := range all {
		if item.PeerDeviceID == deviceID {
			items = append(items, item)
		}
	}
	return items
}

func deviceSessionRow(item SessionItem) {
	ui.ButtonBase().
		Label("打开会话 "+SessionLabel(item)).
		OnClick(func() {
			selectSessionByID(item.ConversationID)
			SetActiveView(ViewSessions)
		}).
		Style(s.Width(s.Fill), s.PaddingX(8), s.PaddingY(6), s.Radius(8), s.Gap(8), s.Align(s.Center)).
		Children(func() {
			ui.Column().
				Style(s.Grow(1), s.Gap(2)).
				Children(func() {
					ui.Text(SessionLabel(item)).
						Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(textColor))
					ui.Text(func() string {
						if item.LastMessagePreview != "" {
							return item.LastMessagePreview
						}
						return "暂无消息"
					}).Style(s.FontSize(10), s.TextColor(mutedColor))
				})
			ui.Text(func() string {
				if item.LastMessageAt != "" {
					return FormatSessionTime(item.LastMessageAt, time.Now())
				}
				return FormatSessionTime(item.UpdatedAt, time.Now())
			}).Style(s.FontSize(10), s.TextColor(mutedColor))
		})
}
