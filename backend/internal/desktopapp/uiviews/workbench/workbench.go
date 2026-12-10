package workbench

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/desktopapp/uiviews/store"
)

var mainLabels = map[WorkbenchView]string{
	ViewSessions: "会话工作区",
	ViewDevices:  "设备工作区",
	ViewAdd:      "添加设备工作区",
	ViewSettings: "设置工作区",
}

var (
	bgColor        = s.RGB(245, 245, 245)
	textColor      = s.RGB(31, 35, 41)
	secondaryColor = s.RGB(78, 85, 97)
)

// View 绘制工作台壳：64px 导航栏 + 可折叠侧栏槽 + 主区占位。
// 面板内容由 3.2–3.5 任务填充；折叠状态由 shell 在建模前经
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
						}, func() { settingsPanel(st) }, legacyMainPane)
					})
				})
			})
			peerRenameDialog(st)
			deletePeerDialog(st)
			applyInstallDialog()
		})
}

func legacyMainPane() {
	ui.Column().
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(bgColor),
			s.Padding(24),
			s.Gap(6),
		).
		Children(func() {
			ui.Text(func() string {
				return mainLabels[activeView.Get()]
			}).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(textColor))
			ui.Text(func() string {
				if activeView.Get() == ViewSessions && selectedConversationID.Get() != "" {
					// 选中会话时主区由 chatPanel 接管，不走占位。
					return ""
				}
				return "面板待迁移（Phase 3.2–3.5）"
			}).Style(s.FontSize(12), s.TextColor(secondaryColor))
		})
}
