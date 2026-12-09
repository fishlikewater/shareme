//go:build mygo && !windows

package desktopapp

import (
	"github.com/egoist/mygo"
)

// applyBallShape 非 Windows 平台用输入区域近似裁剪：圆球模式用
// 两段矩形，细条模式整窗可点击。Windows 使用窗口区域（见
// ball_shape_mygo_windows.go），避免 OLE 拖放与透明状态冻结冲突。
func applyBallShape(win *mygo.Window, _ uintptr, edge floatballEdge, width, height int) {
	if edge != floatballEdgeNone {
		win.SetInputRegion([]mygo.Rectangle{{X: 0, Y: 0, Width: width, Height: height}})
		return
	}
	win.SetInputRegion([]mygo.Rectangle{
		{X: 8, Y: 0, Width: 56, Height: mygoBallSize},
		{X: 0, Y: 8, Width: mygoBallSize, Height: 56},
	})
}
