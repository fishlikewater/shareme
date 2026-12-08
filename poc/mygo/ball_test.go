package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestBallDragRegionAndCenterClick(t *testing.T) {
	app.ballTone.Set(0)
	lastBallClick = time.Time{}
	tester := ui.NewTester(ballView, 72, 72)
	defer tester.Close()

	// 56x56 圆居中于 72x72 窗口：圆心 (36,36)，半径 28；中心白点 20x20。
	if !tester.DragRegionAt(ui.Point{X: 36, Y: 10}) {
		t.Fatal("ring press should start a window drag")
	}
	if tester.DragRegionAt(ui.Point{X: 36, Y: 36}) {
		t.Fatal("center dot press should not start a window drag")
	}

	tester.ClickAt(ui.Point{X: 36, Y: 36})
	if got := app.ballTone.Get(); got != 1 {
		t.Fatalf("tone after center click = %d, want 1", got)
	}
}
