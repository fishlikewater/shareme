//go:build mygo

package desktopapp

import (
	"testing"

	"shareme/backend/internal/desktopapp/uiviews/floatball"
)

// 吸附/悬停定时器与快捷发送都在 goroutine 中回调，setMode 必须把形态
// 信号与窗口区域的提交投递到主线程：直接写信号会与渲染帧竞态（mygo
// 信号归属主线程）。
func TestSetModeCommitIsPostedToMain(t *testing.T) {
	floatball.SetMode(floatball.ModeBall)
	posted := make(chan func(), 64)
	b := &floatballWindow{postUI: func(fn func()) { posted <- fn }}

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 200; i++ {
			b.setMode(floatballEdgeLeft, 12, 72)
		}
		b.setMode(floatballEdgeTop, 72, 12)
	}()

	count := 0
	for {
		select {
		case <-posted:
			count++
		case <-done:
			for {
				select {
				case <-posted:
					count++
				default:
					if got := floatball.ModeSignal().Get(); got != floatball.ModeBall {
						t.Fatalf("worker wrote mode signal off the main thread: %d", got)
					}
					if count != 201 {
						t.Fatalf("posted UI commits = %d, want 201", count)
					}
					if got := b.edge(); got != floatballEdgeTop {
						t.Fatalf("mode = %v, want top edge", got)
					}
					return
				}
			}
		}
	}
}

func TestFloatballViewMode(t *testing.T) {
	cases := []struct {
		edge floatballEdge
		want int
	}{
		{floatballEdgeNone, floatball.ModeBall},
		{floatballEdgeLeft, floatball.ModeVBar},
		{floatballEdgeRight, floatball.ModeVBar},
		{floatballEdgeTop, floatball.ModeHBar},
	}
	for _, tc := range cases {
		if got := floatballViewMode(tc.edge); got != tc.want {
			t.Fatalf("floatballViewMode(%v) = %d, want %d", tc.edge, got, tc.want)
		}
	}
}
