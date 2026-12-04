//go:build !windows

package desktopapp

// ensurePlatformWebviewDataDir 在非 Windows 平台跳过预检：WebviewUserDataPath
// 不生效，缓存目录限制不应阻止启动。
func ensurePlatformWebviewDataDir() error { return nil }

// showNativeErrorDialog 在非 Windows 平台不弹窗：终端运行时可从 stderr
// 看到 log.Printf 输出。
func showNativeErrorDialog(string, string) {}
