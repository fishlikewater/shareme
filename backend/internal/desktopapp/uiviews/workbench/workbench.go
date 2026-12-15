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
	applyWorkbenchTheme()
	ui.Box().
		Style(s.Width(s.Fill), s.Height(s.Fill)).
		Children(func() {
			ui.Row().
				Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bgColor)).
				Children(func() {
					navRail()
					sidebarSlot()
					mainPane()
				})
			contextMenuOverlay()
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
			// 对齐 v3 .ms-conversation-panel 的右侧分隔线。
			s.BorderColor(borderColor),
			s.BorderWidth(s.Edges{Right: 1}),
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
			commandToast()
		})
}

// commandErrorText 合并聊天与设备命令错误（聊天优先，其后操作覆盖前者）。
func commandErrorText() string {
	if msg := chatCommandError.Get(); msg != "" {
		return msg
	}
	return deviceCommandError.Get()
}

// commandToast 对齐 v3 WorkbenchFrame .ms-toast：命令失败在窗口底部居中
// 弹出的反色提示（role=alert），不拦截指针。
func commandToast() {
	ui.Show(func() bool { return commandErrorText() != "" }, func() {
		ui.Box().
			Role(ui.RoleAlert).
			Label(func() string { return commandErrorText() }).
			PassThrough(true).
			Style(toastAttrs()...).
			Children(func() {
				ui.Text(func() string { return commandErrorText() }).
					Style(s.FontSize(12), s.TextColor(overlayText))
			})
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
