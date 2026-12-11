//go:build !windows

package desktopapp

// showNativeErrorDialog 在非 Windows 平台不弹窗：终端运行时可从 stderr
// 看到 log.Printf 输出。
func showNativeErrorDialog(string, string) {}
