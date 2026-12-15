package workbench

import (
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/desktopapp/uiviews/store"
)

// contextMenuState 描述应用内上下文菜单的目标与打开坐标。
// 菜单状态由根级信号驱动（跨列表/存储刷新保持打开），渲染在 PopoverBase
// 浮层上：点击菜单外部或按 Esc 由浮层关闭，外部点击继续落到原元素上。
type contextMenuState struct {
	kind   string // session | device | file
	id     string // conversationID / deviceID / messageID
	path   string // 文件消息的本地落地路径
	x, y   float32
	toggle bool // 由行尾「···」打开：以按钮矩形作为浮层锚点，再点按钮由锚点免于点外关闭
}

var activeContextMenu = ui.NewSignal(contextMenuState{})
var contextMenuOpen = ui.NewSignal(false)

func closeContextMenu() {
	contextMenuOpen.Set(false)
	activeContextMenu.Set(contextMenuState{})
}

func openContextMenuAt(m contextMenuState, at ui.Point) {
	m.x, m.y = at.X, at.Y
	activeContextMenu.Set(m)
	contextMenuOpen.Set(true)
}

func toggleContextMenu(m contextMenuState, at ui.Point) {
	cur := activeContextMenu.Get()
	if contextMenuOpen.Get() && cur.kind == m.kind && cur.id == m.id && cur.path == m.path {
		closeContextMenu()
		return
	}
	openContextMenuAt(m, at)
}

// menuTogglePressPoint / menuToggleButtonRect 记录最近一次「···」按下的
// 窗口坐标与按钮矩形（OnClick 不带坐标，浮层以按钮矩形为锚点）。
var menuTogglePressPoint ui.Point
var menuToggleButtonRect ui.Rect

// onMenuTogglePress 挂在「···」按钮的 OnPointer 上，先于 OnClick 记录按点与按钮矩形。
func onMenuTogglePress(el ui.Element, ev ui.PointerEvent) {
	if ev.Kind == ui.PointerPress && ev.Button == 0 {
		menuTogglePressPoint = ev.Window
		menuToggleButtonRect = el.Bounds()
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
// 独立面板测试脚手架），以 PopoverBase 浮层显示：点击菜单外部或按
// Esc 关闭，打开/关闭不推挤任何布局。
func contextMenuOverlay() {
	ui.DynamicOn(func() contextMenuState {
		if !contextMenuOpen.Get() {
			return contextMenuState{}
		}
		m := activeContextMenu.Get()
		if m.kind == "" {
			return contextMenuState{}
		}
		return m
	}, func(m contextMenuState) {
		if m.kind == "" {
			return
		}
		items := contextMenuItems(m)
		anchorRect := ui.Rect{W: 1, H: 1}
		if m.toggle && menuToggleButtonRect.W > 0 {
			anchorRect = menuToggleButtonRect
		} else {
			x, y := contextMenuCoords(m, len(items))
			anchorRect.X, anchorRect.Y = x, y-1
		}
		anchor := ui.Box().
			Style(
				s.Position(s.Absolute),
				s.Left(anchorRect.X),
				s.Top(anchorRect.Y),
				s.Width(anchorRect.W),
				s.Height(anchorRect.H),
			)
		ui.PopoverBase(anchor, contextMenuOpen, func(panel ui.Element) {
			panel.Label("上下文菜单").
				Style(append(menuPanelAttrs(),
					s.Width(168),
					s.Padding(4),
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
		}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 0})
	})
}
