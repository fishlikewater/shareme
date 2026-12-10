package workbench

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/desktopapp/uiviews/store"
)

var (
	addAddressDraft = ui.NewSignal("")
	addBusy         = ui.NewSignal(false)
	addError        = ui.NewSignal("")
	addNotice       = ui.NewSignal("")
)

func submitAddPeer() {
	if addBusy.Get() {
		return
	}
	address := strings.TrimSpace(addAddressDraft.Get())
	if address == "" {
		addError.Set("请输入 IP 或 IP:端口")
		addNotice.Set("")
		return
	}
	if viewHooks.OnAddPeerByAddress == nil {
		return
	}
	addBusy.Set(true)
	addError.Set("")
	addNotice.Set("")
	viewHooks.OnAddPeerByAddress(address)
}

// addPanel 绘制添加侧栏：手动添加表单与待配对设备列表。
func addPanel() {
	st := store.Default()
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(8)).
		Children(func() {
			ui.Row().
				Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).
				Children(func() {
					ui.Text("添加").
						Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(textColor))
					ui.Text(func() string {
						return fmt.Sprintf("待配对 %d 台", len(currentWaitingPeers(st)))
					}).Style(s.FontSize(11), s.TextColor(mutedColor))
				})
			ui.Column().
				Style(s.Width(s.Fill), s.Gap(6), s.Padding(10), s.Radius(10), s.Background(fileCardBg)).
				Children(func() {
					ui.TextInput(addAddressDraft).
						Placeholder("192.168.1.20:19090").
						ReadOnly(func() bool { return addBusy.Get() }).
						OnSubmit(func() { submitAddPeer() }).
						Style(s.Width(s.Fill)).
						Label("设备地址")
					ui.ButtonBase().
						AccessDisabled(func() bool { return addBusy.Get() }).
						OnClick(func() { submitAddPeer() }).
						Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.PaddingY(5), s.Radius(6), s.Background(tealColor)).
						Children(func() {
							ui.Text(func() string {
								if addBusy.Get() {
									return "添加中…"
								}
								return "添加设备"
							}).Style(s.FontSize(10), s.TextColor(onAccent))
						})
					ui.Text(func() string {
						return addNotice.Get()
					}).Style(s.FontSize(10), s.TextColor(tealColor))
					ui.Text(func() string {
						return addError.Get()
					}).Style(s.FontSize(10), s.TextColor(s.RGB(180, 35, 24)))
					ui.Text("广播无法覆盖时，可直接输入对方的 IP 和端口。").
						Style(s.FontSize(10), s.TextColor(mutedColor))
				})
			ui.ScrollView().
				Style(s.Grow(1), s.Width(s.Fill)).
				Children(func() {
					ui.Column().
						Style(s.Width(s.Fill), s.Gap(4)).
						Children(func() {
							ui.For(func() []DeviceItem {
								return currentWaitingPeers(st)
							}, func(item DeviceItem) string {
								return item.DeviceID
							}, waitingPeerRow)
							ui.Show(func() bool {
								return len(currentWaitingPeers(st)) == 0
							}, func() {
								ui.Text("暂时没有待配对设备。").
									Style(s.FontSize(11), s.TextColor(mutedColor), s.Padding(8))
							})
						})
				})
		})
}

func waitingPeerRow(item DeviceItem) {
	st := store.Default()
	ui.ButtonBase().
		Label(fmt.Sprintf("%s，待配对，可建立信任", item.DisplayName)).
		OnClick(func() { pairingPeerID.Set(item.DeviceID) }).
		Style(
			s.Width(s.Fill),
			s.PaddingX(8),
			s.PaddingY(6),
			s.Radius(10),
			s.Gap(8),
			s.Align(s.Center),
			s.Background(func() s.Color {
				if effectiveWaitingDeviceID(st) == item.DeviceID {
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
					ui.Text(item.DisplayName).
						Style(s.MaxLines(1), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(textColor))
					ui.Text(func() string {
						if item.Reachable {
							return "点击开始配对"
						}
						return "当前不可达"
					}).Style(s.FontSize(10), s.TextColor(mutedColor))
				})
		})
}
