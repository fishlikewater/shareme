//go:build mygo && windows

package desktopapp

import (
	"log"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
)

var (
	ballUser32           = syscall.NewLazyDLL("user32.dll")
	ballGdi32            = syscall.NewLazyDLL("gdi32.dll")
	procBallGetRect      = ballUser32.NewProc("GetWindowRect")
	procBallSetWindowRgn = ballUser32.NewProc("SetWindowRgn")
	procBallCreateRgn    = ballGdi32.NewProc("CreateRoundRectRgn")
	procBallDeleteRgn    = ballGdi32.NewProc("DeleteObject")
)

type ballRect struct {
	Left, Top, Right, Bottom int32
}

func applyBallShape(_ *mygo.Window, hwnd uintptr, _ floatballEdge, _, _ int) {
	applyBallWindowRegion(hwnd)
}

// applyBallWindowRegion 用窗口区域把浮球窗裁成圆形/胶囊：圆球模式为圆形，
// 细条模式为两端圆角胶囊（椭圆直径取短边，物理像素）。
// 与输入区域方案不同，窗口区域同时裁剪绘制与命中测试，OLE 拖放不受
// 输入区域在按键期间冻结透明状态的影响（见 mygo input_region.go）。
func applyBallWindowRegion(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	var rect ballRect
	if ret, _, callErr := procBallGetRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); ret == 0 {
		log.Printf("floatball shape skipped: GetWindowRect failed: %v", callErr)
		return
	}
	width := rect.Right - rect.Left
	height := rect.Bottom - rect.Top
	if width <= 0 || height <= 0 {
		log.Printf("floatball shape skipped: invalid window rect %dx%d", width, height)
		return
	}
	diameter := width
	if height < diameter {
		diameter = height
	}
	region, _, callErr := procBallCreateRgn.Call(
		0, 0,
		uintptr(width)+1, uintptr(height)+1,
		uintptr(diameter), uintptr(diameter),
	)
	if region == 0 {
		log.Printf("floatball shape skipped: CreateRoundRectRgn failed: %v", callErr)
		return
	}
	if ret, _, callErr := procBallSetWindowRgn.Call(hwnd, region, 1); ret == 0 {
		log.Printf("floatball shape skipped: SetWindowRgn failed: %v", callErr)
		procBallDeleteRgn.Call(region)
	}
}
