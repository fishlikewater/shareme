//go:build wails3

package desktopapp

import (
	_ "embed"
	"fmt"
	"log"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"shareme/backend/internal/buildinfo"
	"shareme/backend/internal/updater"
)

//go:embed assets/tray.png
var trayIconPNG []byte

const (
	floatballSize          = 72
	floatballPage          = "/floatball.html"
	floatballSnapThreshold = 24
	floatballSnapMargin    = 8

	quickSendMenuID = "ball-send-menu"
	quickSendLimit  = 5
)

type desktopShell struct {
	app         *application.App
	desktopApp  *DesktopApp
	dataDir     string
	main        *application.WebviewWindow
	ball        *application.WebviewWindow
	tray        *application.SystemTray
	ballMode    floatballEdge
	ballHover   atomic.Bool
	ballClamped atomic.Bool
	quitting    atomic.Bool
}

func newDesktopShell(app *application.App, desktopApp *DesktopApp) *desktopShell {
	shell := &desktopShell{app: app, desktopApp: desktopApp, dataDir: desktopApp.Config().DataDir}

	shell.main = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "shareme",
		Hidden:         true,
		EnableFileDrop: true,
		Width:          1360,
		Height:         900,
		MinWidth:       1080,
		MinHeight:      720,
	})
	shell.main.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if shell.quitting.Load() {
			return
		}
		event.Cancel()
		shell.main.Hide()
	})
	shell.main.RegisterHook(events.Common.WindowFullscreen, func(*application.WindowEvent) {
		if shell.ball != nil {
			shell.ball.Hide()
		}
	})
	shell.main.RegisterHook(events.Common.WindowUnFullscreen, func(*application.WindowEvent) {
		if shell.ball != nil {
			shell.ball.Show()
		}
	})
	shell.registerPlatformHooks()

	app.Event.On("ball:activate", func(*application.CustomEvent) {
		shell.toggleMainWindow()
	})
	app.Event.On("ball:drag-end", func(*application.CustomEvent) {
		shell.onDragEnd()
	})
	app.Event.On("ball:undock", func(*application.CustomEvent) {
		shell.expandFloatball()
	})
	app.Event.On("ball:hover", func(event *application.CustomEvent) {
		hover := ballHoverRequested(event.Data)
		shell.ballHover.Store(hover)
		shell.onBallHover(hover)
	})
	app.ContextMenu.Add("ball-menu", shell.buildBallMenu())
	shell.setupTray()

	return shell
}

// createFloatball 在 ApplicationStarted 中创建浮球窗口：先以隐藏状态建窗，
// 应用 WS_POPUP 样式并完成吸附定位后再显示，避免窗口创建时按 WS_VISIBLE
// 直接显示导致启动瞬间出现 135 DIP 宽的透明带。
func (s *desktopShell) createFloatball() {
	options := application.WebviewWindowOptions{
		Title:          "shareme 浮球",
		URL:            floatballPage,
		Frameless:      true,
		DisableResize:  true,
		AlwaysOnTop:    true,
		Hidden:         true,
		EnableFileDrop: true,
		Windows: application.WindowsWindow{
			DisableFramelessWindowDecorations: true,
			HiddenOnTaskbar:                   true,
		},
	}
	if state, ok, err := loadFloatballState(filepath.Join(s.dataDir, floatballStateFile)); err != nil {
		log.Printf("load floatball state: %v", err)
	} else if ok {
		s.ballMode = normalizeFloatballEdge(state.Mode)
		options.InitialPosition = application.WindowXY
		options.X = state.X
		options.Y = state.Y
	}
	width, height := floatballEdgeSize(s.ballMode, floatballSize)
	options.Width = width
	options.Height = height
	options.MinWidth = width
	options.MinHeight = height
	applyFloatballPlatformOptions(&options)
	s.ball = s.app.Window.NewWithOptions(options)
	s.ball.RegisterHook(events.Common.WindowShow, func(*application.WindowEvent) {
		s.clampFloatballOnShow()
	})
	s.ball.RegisterHook(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		s.showQuickSendMenu(event.Context().DroppedFiles())
	})
	// DPI 变化时系统会调整窗口物理尺寸，HRGN 不随缩放，需按新尺寸重裁。
	s.ball.RegisterHook(events.Common.WindowDPIChanged, func(*application.WindowEvent) {
		thickness := floatballBarThickness
		if s.ballHover.Load() {
			thickness = floatballBarHoverThickness
		}
		width, height := floatballBarSize(s.ballMode, floatballSize, thickness)
		applyFloatballWindowShape(s.ball, width, height, s.ballMode)
	})
	s.clampFloatballOnShow()
	s.ball.Show()
}

func (s *desktopShell) toggleMainWindow() {
	if mainWindowShouldHide(s.main.IsVisible(), s.main.IsFocused()) {
		s.main.Hide()
		return
	}
	s.showMainWindow()
}

func (s *desktopShell) showMainWindow() {
	s.main.Show()
	s.main.UnMinimise()
	s.main.Focus()
}

func (s *desktopShell) showFloatball() {
	s.ball.Show()
}

func (s *desktopShell) clampFloatballOnShow() {
	if s.ballClamped.Swap(true) {
		return
	}
	applyFloatballPopupStyle(s.ball)
	width, height := floatballEdgeSize(s.ballMode, floatballSize)
	s.ball.SetSize(width, height)
	applyFloatballWindowShape(s.ball, width, height, s.ballMode)
	screens := s.app.Screen.GetAll()
	if len(screens) == 0 {
		return
	}
	areas := make([]floatballWorkArea, 0, len(screens))
	for _, screen := range screens {
		areas = append(areas, toFloatballWorkArea(screen.WorkArea))
	}
	x, y := s.ball.Position()
	targetX, targetY := restoreFloatballPosition(floatballState{X: x, Y: y}, width, height, areas)
	if targetX != x || targetY != y {
		s.ball.SetPosition(targetX, targetY)
		s.saveFloatballPosition(targetX, targetY, s.ballMode)
	}
}

func (s *desktopShell) onDragEnd() {
	x, y := s.ball.Position()

	area, ok := s.floatballWorkAreaAt(x, y)
	if !ok {
		s.saveFloatballPosition(x, y, s.ballMode)
		return
	}
	x, y = clampPositionToArea(x, y, floatballSize, floatballSize, area)
	edge, snapped := dockEdgeAt(x, y, floatballSize, floatballSize, area, floatballSnapThreshold)
	if snapped {
		s.dockFloatball(edge, x, y, area)
		return
	}

	if clampedX, clampedY := s.ball.Position(); x != clampedX || y != clampedY {
		s.ball.SetPosition(x, y)
	}
	// 拖拽可能跨越不同缩放的显示器，窗口物理尺寸已被系统调整；
	// 结束时按当前实际尺寸重裁圆球区域，避免残留旧尺寸的 HRGN。
	applyFloatballWindowShape(s.ball, floatballSize, floatballSize, floatballEdgeNone)
	previousMode := s.ballMode
	s.ballMode = floatballEdgeNone
	s.ballHover.Store(false)
	s.saveFloatballPosition(x, y, floatballEdgeNone)
	if previousMode != floatballEdgeNone {
		s.emitFloatballMode(floatballEdgeNone)
	}
}

// floatballWorkAreaAt 返回浮球中心点所在屏幕的工作区。统一优先使用
// Screen.GetAll() 的 workarea 口径：Linux/GTK3 上 GetScreen() 返回整屏
// 几何（含面板区），只有 GetAll() 排除了面板与任务栏；找不到时回退
// GetScreen()，两者都不可用则报告失败，由调用方保存位置后返回。
func (s *desktopShell) floatballWorkAreaAt(x, y int) (floatballWorkArea, bool) {
	screens := s.app.Screen.GetAll()
	areas := make([]floatballWorkArea, 0, len(screens))
	for _, screen := range screens {
		areas = append(areas, toFloatballWorkArea(screen.WorkArea))
	}
	if area, ok := workAreaContaining(x+floatballSize/2, y+floatballSize/2, areas); ok {
		return area, true
	}
	if screen, err := s.ball.GetScreen(); err == nil && screen != nil {
		return toFloatballWorkArea(screen.WorkArea), true
	}
	return floatballWorkArea{}, false
}

// dockFloatball 把浮球窗口变形为细条并吸附到指定边缘：先调整窗口尺寸，
// 再动画贴边，最后按新尺寸重新裁剪窗口区域并持久化形态。
func (s *desktopShell) dockFloatball(edge floatballEdge, x, y int, area floatballWorkArea) {
	width, height := floatballEdgeSize(edge, floatballSize)
	targetX, targetY := dockedPosition(x, y, width, height, area, edge, floatballSnapMargin)
	s.ball.SetSize(width, height)
	s.animateFloatball(targetX, targetY)
	applyFloatballWindowShape(s.ball, width, height, edge)
	s.ballMode = edge
	s.saveFloatballPosition(targetX, targetY, edge)
	s.emitFloatballMode(edge)
}

// expandFloatball 响应前端「抓住条形」事件：恢复圆球形态与形状裁剪，
// 但不落盘——随后前端会以 drag-end 事件按最终位置重新判定吸附。
func (s *desktopShell) expandFloatball() {
	s.ballMode = floatballEdgeNone
	s.ballHover.Store(false)
	applyFloatballWindowShape(s.ball, floatballSize, floatballSize, floatballEdgeNone)
}

// onBallHover 在吸附条悬停时加宽条体提供抓取提示：只调整窗口尺寸、位置与
// 裁剪区域，不写持久化位置；移出后恢复默认厚度。
func (s *desktopShell) onBallHover(hover bool) {
	if s.ball == nil || s.ballMode == floatballEdgeNone {
		return
	}
	thickness := floatballBarThickness
	if hover {
		thickness = floatballBarHoverThickness
	}
	width, height := floatballBarSize(s.ballMode, floatballSize, thickness)
	screen, err := s.ball.GetScreen()
	if err != nil || screen == nil {
		return
	}
	area := toFloatballWorkArea(screen.WorkArea)
	x, y := s.ball.Position()
	targetX, targetY := dockedPosition(x, y, width, height, area, s.ballMode, floatballSnapMargin)
	s.ball.SetSize(width, height)
	if targetX != x || targetY != y {
		s.ball.SetPosition(targetX, targetY)
	}
	applyFloatballWindowShape(s.ball, width, height, s.ballMode)
}

// restoreBallForQuickSend 把接收拖入文件的吸附条展开为圆球，确保原生菜单与
// 球内发送反馈可见；展开位置不落盘，后续拖拽结束会按最终位置重新持久化。
func (s *desktopShell) restoreBallForQuickSend() {
	if s.ball == nil || s.ballMode == floatballEdgeNone {
		return
	}
	barWidth, barHeight := floatballEdgeSize(s.ballMode, floatballSize)
	x, y := s.ball.Position()
	s.ballMode = floatballEdgeNone
	s.ballHover.Store(false)
	s.ball.SetSize(floatballSize, floatballSize)
	if screen, err := s.ball.GetScreen(); err == nil && screen != nil {
		targetX, targetY := expandFloatballPosition(
			x, y, barWidth, barHeight, floatballSize, toFloatballWorkArea(screen.WorkArea),
		)
		s.ball.SetPosition(targetX, targetY)
	}
	applyFloatballWindowShape(s.ball, floatballSize, floatballSize, floatballEdgeNone)
	s.emitFloatballMode(floatballEdgeNone)
}

// showQuickSendMenu 在拖入文件后弹出原生会话菜单；菜单项点击后异步发送，
// 逐文件统计成功/失败并通过 ball:quick-send 事件反馈给浮球页。
func (s *desktopShell) showQuickSendMenu(files []string) {
	if len(files) == 0 || s.desktopApp == nil || s.ball == nil {
		return
	}
	s.restoreBallForQuickSend()

	menu := s.app.ContextMenu.New()
	snapshot, err := s.desktopApp.Bootstrap()
	if err != nil {
		log.Printf("quick send bootstrap: %v", err)
		menu.Add("无法读取会话列表").SetEnabled(false)
	} else {
		targets := buildQuickSendTargets(snapshot.BootstrapSnapshot, quickSendLimit)
		if len(targets) == 0 {
			menu.Add("暂无可发送会话").SetEnabled(false)
		} else {
			for _, target := range targets {
				target := target
				menu.Add(fmt.Sprintf("发送到 %s", target.Label)).OnClick(func(*application.Context) {
					go s.sendFilesToConversation(target.ConversationID, files)
				})
			}
		}
	}

	s.app.ContextMenu.Add(quickSendMenuID, menu)
	s.ball.OpenContextMenu(&application.ContextMenuData{Id: quickSendMenuID})
}

func (s *desktopShell) sendFilesToConversation(conversationID string, files []string) {
	sent := 0
	failed := 0
	for _, file := range files {
		if _, err := s.desktopApp.SendFilePath(conversationID, file); err != nil {
			failed++
			log.Printf("quick send file %q to %s: %v", file, conversationID, err)
			continue
		}
		sent++
	}
	s.ball.EmitEvent("ball:quick-send", map[string]any{"sent": sent, "failed": failed})
}

func (s *desktopShell) emitFloatballMode(edge floatballEdge) {
	s.app.Event.Emit("ball:mode", map[string]string{"mode": floatballPageMode(edge)})
}

func floatballPageMode(edge floatballEdge) string {
	switch edge {
	case floatballEdgeLeft, floatballEdgeRight:
		return "vbar"
	case floatballEdgeTop:
		return "hbar"
	}
	return "ball"
}

func (s *desktopShell) animateFloatball(targetX, targetY int) {
	startX, startY := s.ball.Position()
	const steps = 6
	for step := 1; step <= steps; step++ {
		s.ball.SetPosition(
			startX+(targetX-startX)*step/steps,
			startY+(targetY-startY)*step/steps,
		)
		time.Sleep(16 * time.Millisecond)
	}
	s.ball.SetPosition(targetX, targetY)
}

func (s *desktopShell) saveFloatballPosition(x, y int, mode floatballEdge) {
	if err := saveFloatballState(filepath.Join(s.dataDir, floatballStateFile), floatballState{X: x, Y: y, Mode: string(mode)}); err != nil {
		log.Printf("save floatball state: %v", err)
	}
}

func toFloatballWorkArea(rect application.Rect) floatballWorkArea {
	return floatballWorkArea{X: rect.X, Y: rect.Y, Width: rect.Width, Height: rect.Height}
}

func (s *desktopShell) quit() {
	s.quitting.Store(true)
	s.app.Quit()
}

func (s *desktopShell) buildBallMenu() *application.ContextMenu {
	menu := s.app.ContextMenu.New()
	menu.Add("打开工作台").OnClick(func(*application.Context) {
		s.showMainWindow()
	})
	menu.AddCheckbox("浮球置顶", true).OnClick(func(ctx *application.Context) {
		s.ball.SetAlwaysOnTop(ctx.IsChecked())
	})
	menu.Add("检查更新").OnClick(func(*application.Context) {
		s.checkForUpdateManually()
	})
	menu.AddSeparator()
	menu.Add("关于").OnClick(func(*application.Context) {
		dialog := s.app.Dialog.Info().
			SetTitle("关于 shareme").
			SetMessage(fmt.Sprintf("shareme 局域网文件与消息传输\nWails v3 桌面版 · 版本 %s", buildinfo.Version))
		dialog.AddButton("确定")
		dialog.Show()
	})
	menu.Add("退出").OnClick(func(*application.Context) {
		s.quit()
	})
	return menu
}

func (s *desktopShell) setupTray() {
	tray := s.app.SystemTray.New()
	tray.SetIcon(trayIconPNG)
	tray.SetLabel("shareme")
	tray.SetTooltip("shareme")

	menu := application.NewMenu()
	menu.Add("打开工作台").OnClick(func(*application.Context) {
		s.showMainWindow()
	})
	menu.Add("显示浮球").OnClick(func(*application.Context) {
		s.showFloatball()
	})
	menu.Add("检查更新").OnClick(func(*application.Context) {
		s.checkForUpdateManually()
	})
	menu.AddSeparator()
	menu.Add("退出").OnClick(func(*application.Context) {
		s.quit()
	})
	tray.SetMenu(menu)
	s.tray = tray
}

// applyUpdateStatus 由自动检查循环回调：有新版时把版本写进托盘提示。
func (s *desktopShell) applyUpdateStatus(status updater.Status) {
	if s.tray == nil {
		return
	}
	tooltip := "shareme"
	if status.Phase == updater.PhaseAvailable && status.LatestVersion != "" {
		tooltip = fmt.Sprintf("shareme · %s 可更新", status.LatestVersion)
	}
	s.tray.SetTooltip(tooltip)
}

// notifyUpdateAvailable 每个新版本只弹一次提示；下载与安装仍由用户在设置页确认。
func (s *desktopShell) notifyUpdateAvailable(status updater.Status) {
	s.showInfoDialog("发现新版本", fmt.Sprintf("shareme %s 已发布，可在“设置 → 软件更新”中下载安装。", status.LatestVersion))
}

func (s *desktopShell) checkForUpdateManually() {
	go func() {
		status, err := s.desktopApp.CheckForUpdate()
		if err != nil {
			s.showInfoDialog("检查更新失败", err.Error())
			return
		}
		switch status.Phase {
		case updater.PhaseAvailable:
			s.showInfoDialog("发现新版本", fmt.Sprintf("shareme %s 已发布，可在“设置 → 软件更新”中下载安装。", status.LatestVersion))
		case updater.PhaseUpToDate:
			s.showInfoDialog("检查更新", "当前已是最新版本。")
		case updater.PhaseError:
			s.showInfoDialog("检查更新失败", status.Error)
		default:
			s.showInfoDialog("检查更新", "更新状态已刷新。")
		}
	}()
}

func (s *desktopShell) showInfoDialog(title, message string) {
	dialog := s.app.Dialog.Info().
		SetTitle(title).
		SetMessage(message)
	dialog.AddButton("确定")
	dialog.Show()
}
