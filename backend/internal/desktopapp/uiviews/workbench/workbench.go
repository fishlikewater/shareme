package workbench

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/desktopapp/uiviews/store"
)

// View 绘制工作台壳：64px 导航栏 + 可折叠侧栏槽 + 主区。
// 面板内容由 3.2–3.6 任务填充；折叠状态由 shell 在建模前经
// SetSidebarCollapsed 恢复。
func View() {
	ui.Row().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bgColor)).
		Children(func() {
			navRail()
			sidebarSlot()
			mainPane()
		})
}

func sidebarSlot() {
	ui.Box().
		Style(
			s.Width(func() float32 {
				if collapsedNow() {
					return 0
				}
				return 280
			}),
			s.Height(s.Fill),
			s.Background(railBg),
		).
		Children(func() {
			ui.Show(func() bool { return !collapsedNow() }, func() {
				ui.Show(func() bool {
					return activeView.Get() == ViewSessions
				}, sessionsPanel, func() {
					ui.Show(func() bool {
						return activeView.Get() == ViewDevices
					}, devicesPanel, func() {
						ui.Show(func() bool {
							return activeView.Get() == ViewAdd
						}, addPanel, func() {
							ui.Show(func() bool {
								return activeView.Get() == ViewSettings
							}, func() { settingsSidebarPanel(store.Default()) })
						})
					})
				})
			})
		})
}

func mainPane() {
	st := store.Default()
	ui.Box().
		Style(s.Grow(1), s.Height(s.Fill)).
		Children(func() {
			ui.Show(func() bool {
				return activeView.Get() == ViewSessions && selectedConversationID.Get() != ""
			}, chatPanel, func() {
				ui.Show(func() bool {
					return activeView.Get() == ViewDevices
				}, deviceWorkspace, func() {
					ui.Show(func() bool {
						return activeView.Get() == ViewAdd
					}, pairingWorkspace, func() {
						ui.Show(func() bool {
							return activeView.Get() == ViewSettings
						}, func() { settingsPanel(st) }, emptyChatPane)
					})
				})
			})
			peerRenameDialog(st)
			deletePeerDialog(st)
			deleteConversationDialog(st)
			renameDialog(st)
			applyInstallDialog()
		})
}

// emptyChatPane 对齐 v3 ChatPane 空态：无选中会话时居中展示引导文案。
func emptyChatPane() {
	ui.Column().
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(bgColor),
			s.Padding(32),
			s.Gap(8),
			s.Align(s.Center),
			s.Justify(s.Center),
		).
		Children(func() {
			ui.Text("选择一个设备开始聊天").
				Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(textColor))
			ui.Text("从左侧选择设备，完成配对后即可互传文字与文件。").
				Style(s.FontSize(13), s.TextColor(mutedColor))
		})
}
