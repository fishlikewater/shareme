//go:build windows

package desktopapp

import (
	"syscall"
	"unsafe"
)

var (
	desktopUser32DLL      = syscall.NewLazyDLL("user32.dll")
	procDesktopMessageBox = desktopUser32DLL.NewProc("MessageBoxW")
)

const (
	messageBoxIconError = 0x00000010
	messageBoxTopmost   = 0x00040000
)

// showNativeErrorDialog 以置顶模态框显示错误；windowsgui 构建没有控制台，
// 这是启动失败时用户唯一可见的出口。
func showNativeErrorDialog(title, text string) {
	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	textPtr, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	procDesktopMessageBox.Call(
		0,
		uintptr(unsafe.Pointer(textPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		uintptr(messageBoxIconError|messageBoxTopmost),
	)
}
