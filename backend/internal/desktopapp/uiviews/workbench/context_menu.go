package workbench

import (
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/desktopapp/uiviews/store"
)

// contextMenuState 描述应用内持久上下文菜单的目标与打开坐标。
// 用户反馈：右键菜单不要自动消失——菜单不挂在会因重绘/点外关闭的
// PopoverMenu 层上，而是由本包信号驱动的根级浮层，仅在选中菜单项、
// 再次点击「···」、按 Esc 或打开另一目标的菜单时关闭/替换。
type contextMenuState struct {
	kind string // session | device | file
	id   string // conversationID / deviceID / messageID
	path string // 文件消息的本地落地路径
	x, y float32
}

var activeContextMenu = ui.NewSignal(contextMenuState{})

func closeContextMenu() { activeContextMenu.Set(contextMenuState{}) }

func openContextMenuAt(m contextMenuState, at ui.Point) {
	m.x, m.y = at.X, at.Y
	activeContextMenu.Set(m)
}

func toggleContextMenu(m contextMenuState, at ui.Point) {
	cur := activeContextMenu.Get()
	if cur.kind == m.kind && cur.id == m.id && cur.path == m.path {
		closeContextMenu()
		return
	}
	openContextMenuAt(m, at)
}

// menuTogglePressPoint 记录最近一次「···」按下的窗口坐标（OnClick 不带坐标）。
var menuTogglePressPoint ui.Point

// onMenuTogglePress 挂在「···」按钮的 OnPointer 上，先于 OnClick 记录按点。
func onMenuTogglePress(ev ui.PointerEvent) {
	if ev.Kind == ui.PointerPress && ev.Button == 0 {
		menuTogglePressPoint = ev.Window
	}
}

func menuToggleAnchor() ui.Point {
	if menuTogglePressPoint.X == 0 && menuTogglePressPoint.Y == 0 {
		return ui.Point{X: 8, Y: 8}
	}
	return menuTogglePressPoint
}

type contextMenuItem struct {
	label  string
	danger bool
	action func()
}

// contextMenuItems 按目标类型生成菜单项（数据从当前 store 快照读取，
// 目标在菜单打开期间被删除时动作自行守卫）。
func contextMenuItems(m contextMenuState) []contextMenuItem {
	switch m.kind {
	case "session":
		return []contextMenuItem{
			{label: "重命名会话", action: func() {
				openRenameDialogForID(store.Default(), m.id)
			}},
			{label: "删除会话", danger: true, action: func() {
				openDeleteConversationConfirm(store.Default(), m.id)
			}},
		}
	case "device":
		pinned := false
		for _, item := range currentTrustedDevices(store.Default()) {
			if item.DeviceID == m.id {
				pinned = item.Pinned
				break
			}
		}
		pinLabel := "置顶"
		if pinned {
			pinLabel = "取消置顶"
		}
		return []contextMenuItem{
			{label: "备注", action: func() {
				openPeerRenameForDevice(m.id)
			}},
			{label: pinLabel, action: func() {
				for _, item := range currentTrustedDevices(store.Default()) {
					if item.DeviceID == m.id {
						togglePeerPinned(item)
						return
					}
				}
			}},
			{label: "删除设备", danger: true, action: func() {
				openDeletePeerForDevice(m.id)
			}},
		}
	case "file":
		return []contextMenuItem{
			{label: revealFileLabel(), action: func() {
				revealFileInFileManager(m.path)
			}},
		}
	}
	return nil
}

// revealFileLabel 按运行平台返回文件菜单项文案。
func revealFileLabel() string {
	switch runtime.GOOS {
	case "windows":
		return "在文件资源管理器中打开"
	case "darwin":
		return "在访达中显示"
	default:
		return "在文件管理器中打开"
	}
}

// revealFileInFileManager 调起壳层在系统文件管理器中定位文件。
func revealFileInFileManager(path string) {
	if path == "" {
		return
	}
	if viewHooks.OnRevealInExplorer != nil {
		viewHooks.OnRevealInExplorer(path)
	}
}

// NotifyRevealFileResult 壳回报打开文件位置的结果；失败显示在聊天错误行。
func NotifyRevealFileResult(err error) {
	if err != nil {
		chatCommandError.Set("打开文件位置失败")
		return
	}
	chatCommandError.Set("")
}

// contextMenuCoords 把菜单坐标夹进窗口可见范围（面板约 168 宽，项高约 34）。
func contextMenuCoords(m contextMenuState, itemCount int) (float32, float32) {
	size := ui.Current().Size().Get()
	const menuW float32 = 168
	menuH := float32(10 + itemCount*34)
	x, y := m.x, m.y
	if x+menuW > size.Width-8 {
		x = size.Width - menuW - 8
	}
	if x < 8 {
		x = 8
	}
	if y+menuH > size.Height-8 {
		y = size.Height - menuH - 8
	}
	if y < 8 {
		y = 8
	}
	return x, y
}

// contextMenuOverlay 绘制活动上下文菜单。挂载在窗口根容器（View 与
// 独立面板测试脚手架），不参与文档流，打开/关闭不推挤任何布局。
func contextMenuOverlay() {
	ui.Shortcut(0, ui.KeyEscape, func() {
		if activeContextMenu.Get().kind != "" {
			closeContextMenu()
		}
	})
	ui.Show(func() bool { return activeContextMenu.Get().kind != "" }, func() {
		m := activeContextMenu.Get()
		items := contextMenuItems(m)
		x, y := contextMenuCoords(m, len(items))
		ui.Column().
			Label("上下文菜单").
			Style(append(menuPanelAttrs(),
				s.Padding(4),
				s.Position(s.Absolute),
				s.Left(x),
				s.Top(y),
			)...).
			Children(func() {
				for _, it := range items {
					item := it
					ui.ButtonBase().
						Label(item.label).
						Style(append(menuItemAttrs(),
							s.Width(s.Fill),
							s.Align(s.Start),
							s.Hover(s.Background(hoverBg)),
						)...).
						OnClick(func() {
							closeContextMenu()
							if item.action != nil {
								item.action()
							}
						}).
						Children(func() {
							color := textColor
							if item.danger {
								color = errorColor
							}
							ui.Text(item.label).
								Style(s.FontSize(13), s.TextColor(color), s.MaxLines(1))
						})
				}
			})
	})
}
