package main

import (
	"log"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var ballColors = []s.Color{
	s.RGB(15, 118, 110),
	s.RGB(37, 99, 235),
	s.RGB(217, 119, 6),
}

var lastBallClick time.Time

func ballView() {
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).
		Children(func() {
			// 外层整圆是拖动柄：mygo 只有“仅含 DragWindow 标志”的按压才会移动窗口，
			// 因此点击目标放在子元素（中心小圆点）上，避免按压被路由为点击。
			ui.Box().
				Style(
					s.Width(56),
					s.Height(56),
					s.Radius(28),
					s.Background(func() s.Color { return ballColors[app.ballTone.Get()%len(ballColors)] }),
					s.Align(s.Center),
					s.Justify(s.Center),
				).
				DragWindow().
				ContextMenu(func(m *ui.Menu) {
					m.Item("打开工作台").OnClick(func() {
						app.workbench.Show()
						app.workbench.Focus()
					})
					m.Item("退出").OnClick(func() { mygo.App.Quit() })
				}).
				Children(func() {
					ui.Box().
						Style(
							s.Width(20),
							s.Height(20),
							s.Radius(10),
							s.Background(s.RGBA(255, 255, 255, 200)),
						).
						OnClick(onBallClick)
				})
		})
}

func onBallClick() {
	now := time.Now()
	if now.Sub(lastBallClick) < 400*time.Millisecond {
		log.Println("ball double-click: toggle workbench")
		if app.workbench != nil {
			if app.workbench.IsVisible() {
				app.workbench.Hide()
			} else {
				app.workbench.Show()
				app.workbench.Focus()
			}
		}
	} else {
		app.ballTone.Update(func(v int) int { return v + 1 })
		log.Printf("ball tone: %d", app.ballTone.Get())
	}
	lastBallClick = now
}
