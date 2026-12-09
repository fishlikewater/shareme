//go:build mygo

package desktopapp

import (
	"fmt"
	"log"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/desktopapp/uiviews/floatball"
)

const (
	mygoBallSize           = 72
	floatballDragIdleDelay = 180 * time.Millisecond
	quickSendLimit         = 5
	// 与 shell_v3.go 相同的吸附阈值与贴边留白（v3 常量在 wails3 构建内）。
	floatballSnapThreshold = 24
	floatballSnapMargin    = 8
)

type floatballWindow struct {
	shell *mygoShell
	win   *mygo.Window

	// postUI 把形态信号与窗口区域的提交投递到 UI 主线程；运行时走
	// win.Update，测试可注入替身检查跨线程边界。
	postUI func(func())

	mu    sync.Mutex
	mode  floatballEdge
	timer *time.Timer

	// 文件拖拽悬停时的临时展开状态：吸附条展开为圆球以便落点；
	// 离开或处理完后恢复原细条几何，不改持久化状态。
	dropHover  bool
	hoverEdge  floatballEdge
	hoverX     int
	hoverY     int
	hoverW     int
	hoverH     int
	hoverTimer *time.Timer
}

func newFloatballWindow(shell *mygoShell) *floatballWindow {
	return &floatballWindow{shell: shell}
}

func (b *floatballWindow) create() {
	statePath := filepath.Join(b.shell.desktopApp.Config().DataDir, floatballStateFile)
	state, ok, err := loadFloatballState(statePath)
	if err != nil {
		log.Printf("load floatball state: %v", err)
	}
	mode := floatballEdgeNone
	if ok {
		mode = normalizeFloatballEdge(state.Mode)
	}

	width, height := floatballEdgeSize(mode, mygoBallSize)
	x, y := 0, 0
	areas := floatballWorkAreas()
	if len(areas) > 0 {
		if ok {
			x, y = restoreFloatballPosition(state, width, height, areas)
		} else {
			area := toFloatballWorkArea(mygo.Screen.PrimaryDisplay().WorkArea)
			x, y = clampPositionToArea(
				area.X+area.Width-mygoBallSize-80,
				area.Y+area.Height/3,
				mygoBallSize, mygoBallSize, area,
			)
		}
	}

	b.mu.Lock()
	b.mode = mode
	b.mu.Unlock()
	b.win = mygo.NewWindow(mygo.WindowOptions{
		Title:       "shareme 浮球",
		Width:       width,
		Height:      height,
		Position:    &mygo.Point{X: x, Y: y},
		Frameless:   true,
		Transparent: true,
		AlwaysOnTop: true,
		SkipTaskbar: true,
		Hidden:      true,
		// 不可缩放 + 无阴影使窗口成为 WS_POPUP：否则 Windows 给带标题的
		// 窗口强制约 136px 最小宽度，72px 浮球会被撑成透明条。
		DisableResize: true,
		DisableShadow: true,
		Content:       ui.View(floatball.View),
	})
	floatball.SetMode(floatballViewMode(mode))
	b.applyShape(mode, width, height)
	b.win.OnMove(b.scheduleSnap)
	b.win.OnFileDrop(func(e *mygo.FileDropEvent) {
		log.Printf("floatball file drop (window): %d paths at %d,%d", len(e.Paths), e.X, e.Y)
		paths := append([]string(nil), e.Paths...)
		b.quickSendAtPointer(paths)
	})
	b.win.Show()
	b.saveState(x, y, mode)
}

func (b *floatballWindow) show() { b.win.Show() }

func (b *floatballWindow) hide() { b.win.Hide() }

func (b *floatballWindow) isAlwaysOnTop() bool { return b.win.IsAlwaysOnTop() }

func (b *floatballWindow) setAlwaysOnTop(on bool) { b.win.SetAlwaysOnTop(on) }

// scheduleSnap 在窗口停止移动 180ms 后判定吸附/展开；程序化移动同样走此
// 路径，snapOrExpand 对同一目标的重复判定是幂等的。
func (b *floatballWindow) scheduleSnap() {
	if b.shell.quitting.Load() {
		return
	}
	b.mu.Lock()
	if b.dropHover {
		b.mu.Unlock()
		return
	}
	if b.timer != nil {
		b.timer.Stop()
	}
	b.timer = time.AfterFunc(floatballDragIdleDelay, b.snapOrExpand)
	b.mu.Unlock()
}

func (b *floatballWindow) snapOrExpand() {
	if b.shell.quitting.Load() {
		return
	}
	b.mu.Lock()
	hover := b.dropHover
	b.mu.Unlock()
	if hover {
		return
	}
	x, y := b.win.Position()
	width, height := b.win.Size()
	area, ok := floatballWorkAreaAt(x+width/2, y+height/2)
	if !ok {
		b.saveState(x, y, b.edge())
		return
	}
	x, y = clampPositionToArea(x, y, width, height, area)
	edge, snapped := dockEdgeAt(x, y, width, height, area, floatballSnapThreshold)
	if snapped {
		b.dock(edge, x, y, area)
		return
	}

	if b.edge() != floatballEdgeNone {
		tx, ty := expandFloatballPosition(x, y, width, height, mygoBallSize, area)
		b.win.SetSize(mygoBallSize, mygoBallSize)
		if tx != x || ty != y {
			b.win.SetPosition(tx, ty)
		}
		b.setMode(floatballEdgeNone, mygoBallSize, mygoBallSize)
		b.saveState(tx, ty, floatballEdgeNone)
		return
	}

	if cx, cy := clampPositionToArea(x, y, mygoBallSize, mygoBallSize, area); cx != x || cy != y {
		b.win.SetPosition(cx, cy)
		x, y = cx, cy
	}
	b.saveState(x, y, floatballEdgeNone)
}

func (b *floatballWindow) dock(edge floatballEdge, x, y int, area floatballWorkArea) {
	width, height := floatballEdgeSize(edge, mygoBallSize)
	tx, ty := dockedPosition(x, y, width, height, area, edge, floatballSnapMargin)
	x0, y0 := b.win.Position()
	w0, h0 := b.win.Size()
	if b.edge() == edge && x0 == tx && y0 == ty && w0 == width && h0 == height {
		return
	}
	b.win.SetSize(width, height)
	b.animateTo(tx, ty)
	b.setMode(edge, width, height)
	b.saveState(tx, ty, edge)
}

func (b *floatballWindow) animateTo(tx, ty int) {
	sx, sy := b.win.Position()
	const steps = 6
	for step := 1; step <= steps; step++ {
		b.win.SetPosition(sx+(tx-sx)*step/steps, sy+(ty-sy)*step/steps)
		time.Sleep(16 * time.Millisecond)
	}
	b.win.SetPosition(tx, ty)
}

func (b *floatballWindow) edge() floatballEdge {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.mode
}

func (b *floatballWindow) setMode(edge floatballEdge, width, height int) {
	b.mu.Lock()
	b.mode = edge
	b.mu.Unlock()
	b.commitModeView(edge, width, height)
}

// commitModeView 把形态信号与窗口区域提交到 UI 主线程：吸附定时器与
// 快捷发送的回调不在主线程，直接写信号会与渲染帧竞态（mygo 信号归属
// 主线程），也绕不开新帧请求。
func (b *floatballWindow) commitModeView(edge floatballEdge, width, height int) {
	fn := func() {
		floatball.SetMode(floatballViewMode(edge))
		b.applyShape(edge, width, height)
	}
	if b.postUI != nil {
		b.postUI(fn)
		return
	}
	b.win.Update(fn)
}

// applyShape 把窗口裁成圆球/胶囊形态：Windows 用窗口区域（同时裁剪
// 绘制与命中测试，OLE 拖放不受输入区域透明冻结影响）；其他平台用输入区域。
func (b *floatballWindow) applyShape(edge floatballEdge, width, height int) {
	applyBallShape(b.win, b.win.NativeHandle(), edge, width, height)
}

func (b *floatballWindow) saveState(x, y int, edge floatballEdge) {
	path := filepath.Join(b.shell.desktopApp.Config().DataDir, floatballStateFile)
	if err := saveFloatballState(path, floatballState{X: x, Y: y, Mode: string(edge)}); err != nil {
		log.Printf("save floatball state: %v", err)
	}
}

// handleFileDragOver 在文件拖到吸附细条上时临时展开为圆球，扩大落点；
// 拖拽离开 300ms 未落下则恢复细条几何。
func (b *floatballWindow) handleFileDragOver(over bool) {
	if b.shell.quitting.Load() {
		return
	}
	x, y := b.win.Position()
	w, h := b.win.Size()
	log.Printf("floatball drag over=%v at %d,%d size %dx%d edge=%s", over, x, y, w, h, b.edge())
	if over {
		b.mu.Lock()
		if b.hoverTimer != nil {
			b.hoverTimer.Stop()
			b.hoverTimer = nil
		}
		b.mu.Unlock()
		b.expandForDrop()
		return
	}
	b.mu.Lock()
	if b.hoverTimer != nil {
		b.hoverTimer.Stop()
	}
	b.hoverTimer = time.AfterFunc(300*time.Millisecond, b.collapseAfterDrop)
	b.mu.Unlock()
}

func (b *floatballWindow) expandForDrop() {
	edge := b.edge()
	if edge == floatballEdgeNone {
		return
	}
	x, y := b.win.Position()
	w, h := b.win.Size()
	area, ok := floatballWorkAreaAt(x+w/2, y+h/2)
	if !ok {
		return
	}
	b.mu.Lock()
	b.dropHover = true
	b.hoverEdge = edge
	b.hoverX, b.hoverY = x, y
	b.hoverW, b.hoverH = w, h
	b.mu.Unlock()

	tx, ty := expandFloatballPosition(x, y, w, h, mygoBallSize, area)
	b.win.SetSize(mygoBallSize, mygoBallSize)
	b.win.SetPosition(tx, ty)
	floatball.SetMode(floatball.ModeBall)
	b.applyShape(floatballEdgeNone, mygoBallSize, mygoBallSize)
}

func (b *floatballWindow) collapseAfterDrop() {
	if b.shell.quitting.Load() {
		return
	}
	b.mu.Lock()
	if !b.dropHover {
		b.mu.Unlock()
		return
	}
	edge := b.hoverEdge
	x, y := b.hoverX, b.hoverY
	w, h := b.hoverW, b.hoverH
	b.dropHover = false
	b.hoverEdge = floatballEdgeNone
	b.mu.Unlock()
	if edge == floatballEdgeNone {
		return
	}
	b.win.SetSize(w, h)
	b.win.SetPosition(x, y)
	b.commitModeView(edge, w, h)
}

// stopTimers 停掉吸附/悬停去抖定时器：退出后回调仍可能触发，把窗口
// 几何或持久化状态写坏。
func (b *floatballWindow) stopTimers() {
	b.mu.Lock()
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	if b.hoverTimer != nil {
		b.hoverTimer.Stop()
		b.hoverTimer = nil
	}
	b.mu.Unlock()
}

// quickSendAtPointer 在文件落下后于鼠标处弹出会话菜单；菜单关闭后恢复
// 细条几何（若为临时展开）。
func (b *floatballWindow) quickSendAtPointer(paths []string) {
	b.mu.Lock()
	if b.hoverTimer != nil {
		b.hoverTimer.Stop()
		b.hoverTimer = nil
	}
	b.mu.Unlock()
	if len(paths) == 0 {
		b.collapseAfterDrop()
		return
	}
	go func() {
		b.showQuickSendMenu(paths)
		b.collapseAfterDrop()
	}()
}

// showQuickSendMenu 弹出会话菜单；发送在 goroutine 中逐文件执行。
func (b *floatballWindow) showQuickSendMenu(paths []string) {
	if len(paths) == 0 {
		return
	}
	menu := mygo.NewMenu(nil)
	snapshot, err := b.shell.desktopApp.Bootstrap()
	if err != nil {
		log.Printf("quick send bootstrap: %v", err)
		menu.Append(&mygo.MenuItem{Label: "无法读取会话列表", Disabled: true})
	} else {
		targets := buildQuickSendTargets(snapshot.BootstrapSnapshot, quickSendLimit)
		if len(targets) == 0 {
			menu.Append(&mygo.MenuItem{Label: "暂无可发送会话", Disabled: true})
		}
		for _, target := range targets {
			target := target
			menu.Append(&mygo.MenuItem{
				Label: fmt.Sprintf("发送到 %s", target.Label),
				Click: func(*mygo.MenuItem, *mygo.Window) {
					go b.sendFilesToConversation(target.ConversationID, paths)
				},
			})
		}
	}
	log.Printf("quick send menu: %d items for %d files", len(menu.Items()), len(paths))
	menu.Popup(b.win)
}

func (b *floatballWindow) sendFilesToConversation(conversationID string, files []string) {
	sent, failed := 0, 0
	for _, file := range files {
		if _, err := b.shell.desktopApp.SendFilePath(conversationID, file); err != nil {
			failed++
			log.Printf("quick send file %q to %s: %v", file, conversationID, err)
			continue
		}
		sent++
	}
	body := fmt.Sprintf("已发送 %d 个文件", sent)
	if failed > 0 {
		body = fmt.Sprintf("已发送 %d，失败 %d", sent, failed)
	}
	if err := mygo.NewNotification(mygo.NotificationOptions{
		Title: "shareme",
		Body:  body,
	}).Show(); err != nil {
		log.Printf("quick send notification: %v", err)
	}
}

func floatballViewMode(edge floatballEdge) int {
	switch edge {
	case floatballEdgeLeft, floatballEdgeRight:
		return floatball.ModeVBar
	case floatballEdgeTop:
		return floatball.ModeHBar
	}
	return floatball.ModeBall
}

func floatballWorkAreas() []floatballWorkArea {
	displays := mygo.Screen.Displays()
	areas := make([]floatballWorkArea, 0, len(displays))
	for _, display := range displays {
		areas = append(areas, toFloatballWorkArea(display.WorkArea))
	}
	return areas
}

func floatballWorkAreaAt(x, y int) (floatballWorkArea, bool) {
	return workAreaContaining(x, y, floatballWorkAreas())
}

func toFloatballWorkArea(rect mygo.Rectangle) floatballWorkArea {
	return floatballWorkArea{X: rect.X, Y: rect.Y, Width: rect.Width, Height: rect.Height}
}
