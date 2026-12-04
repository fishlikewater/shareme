//go:build wails3 && windows

package desktopapp

import (
	"log"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	windowsStyleIndex   int32  = -16
	windowsPopupStyle   uint32 = 0x80000000
	windowsClipSiblings uint32 = 0x04000000
	windowsClipChildren uint32 = 0x02000000
	windowsFrameChanged uint32 = 0x0020
	windowsNoMoveNoSize uint32 = 0x0001 | 0x0002 | 0x0004
	floatballWinStyle          = windowsPopupStyle | windowsClipSiblings | windowsClipChildren
)

var (
	user32DLL            = syscall.NewLazyDLL("user32.dll")
	gdi32DLL             = syscall.NewLazyDLL("gdi32.dll")
	procSetWindowLongPtr = user32DLL.NewProc("SetWindowLongPtrW")
	procSetWindowPos     = user32DLL.NewProc("SetWindowPos")
	procGetWindowRect    = user32DLL.NewProc("GetWindowRect")
	procSetWindowRgn     = user32DLL.NewProc("SetWindowRgn")
	procCreateRoundRgn   = gdi32DLL.NewProc("CreateRoundRectRgn")
	procDeleteRgnObject  = gdi32DLL.NewProc("DeleteObject")
)

type windowsRect struct {
	Left, Top, Right, Bottom int32
}

// Windows 对普通顶层窗口强制约 135 DIP 的最小宽度，72 DIP 的浮球会被撑成
// 一条透明带并吞掉点击。改为 WS_POPUP 后窗口可以恰好等于浮球尺寸。
func applyFloatballPopupStyle(window *application.WebviewWindow) {
	handle := window.NativeWindow()
	if handle == nil {
		return
	}
	hwnd := uintptr(handle)
	styleIndex := windowsStyleIndex
	procSetWindowLongPtr.Call(hwnd, uintptr(styleIndex), uintptr(floatballWinStyle))
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, uintptr(windowsFrameChanged|windowsNoMoveNoSize))
}

// applyFloatballPlatformOptions 在 Windows 使用实心背景窗口：透明窗口依赖
// DWM 逐像素合成，在部分机器上不渲染；实心底色与球体边缘同色，再叠加窗口
// 区域裁剪出圆球/细条形状。
func applyFloatballPlatformOptions(options *application.WebviewWindowOptions) {
	options.BackgroundType = application.BackgroundTypeSolid
	options.BackgroundColour = application.NewRGBA(15, 118, 110, 255)
}

// applyFloatballWindowShape 用窗口区域把浮球窗口裁成胶囊/圆形：
// 圆球模式为圆形，细条模式为两端圆角胶囊。CreateRoundRectRgn 的椭圆参数是
// 直径（角部椭圆宽高），必须传短边的完整长度才能得到半圆角；坐标使用物理
// 像素，尺寸取自 GetWindowRect，避免 DIP 换算误差。
func applyFloatballWindowShape(window *application.WebviewWindow, _, _ int, _ floatballEdge) {
	handle := window.NativeWindow()
	if handle == nil {
		log.Printf("floatball shape skipped: native window unavailable")
		return
	}
	hwnd := uintptr(handle)
	var rect windowsRect
	if ret, _, callErr := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); ret == 0 {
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
	region, _, callErr := procCreateRoundRgn.Call(
		0, 0,
		uintptr(width)+1, uintptr(height)+1,
		uintptr(diameter), uintptr(diameter),
	)
	if region == 0 {
		log.Printf("floatball shape skipped: CreateRoundRectRgn failed: %v", callErr)
		return
	}
	if ret, _, callErr := procSetWindowRgn.Call(hwnd, region, 1); ret == 0 {
		log.Printf("floatball shape skipped: SetWindowRgn failed: %v", callErr)
		procDeleteRgnObject.Call(region)
	}
}
