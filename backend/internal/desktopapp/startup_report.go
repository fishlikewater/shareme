package desktopapp

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

const (
	failureKindWebview = "界面初始化失败（WebView2）"
	failureKindStartup = "本地服务启动失败"
)

// desktopLogPath 返回桌面壳诊断日志路径：优先用户缓存目录（Windows 为
// %LOCALAPPDATA%），解析失败回退临时目录，保证日志在任何环境下可写。
func desktopLogPath() string {
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		return filepath.Join(cacheDir, "shareme", "logs", "desktop.log")
	}
	return filepath.Join(os.TempDir(), "shareme-desktop.log")
}

// desktopWebviewDataPath 固定 WebView2 用户数据目录，避免默认的
// %APPDATA%\shareme.exe 在漫游配置被重定向或只读时导致界面初始化失败。
func desktopWebviewDataPath() string {
	cacheDir, err := os.UserCacheDir()
	if err != nil || cacheDir == "" {
		return ""
	}
	return filepath.Join(cacheDir, "shareme", "webview2")
}

// ensureWebviewDataDir 预检 WebView2 用户数据目录可创建且可写。
// Wails v3.0.0 的 Embed 失败路径会先 Close 重置错误回调再 os.Exit(1)，
// 自定义 ErrorHandler 收不到环境/控制器创建失败，因此目录不可用时必须
// 在启动前拦截，否则表现仍是双击后静默退出。
func ensureWebviewDataDir(path string) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return fmt.Errorf("WebView2 数据目录不可创建：%s: %w", path, err)
	}
	probe := filepath.Join(path, ".desktop-probe")
	if err := os.WriteFile(probe, []byte("ok"), 0o644); err != nil {
		return fmt.Errorf("WebView2 数据目录不可写：%s: %w", path, err)
	}
	if err := os.Remove(probe); err != nil {
		return fmt.Errorf("WebView2 数据目录不可用：%s: %w", path, err)
	}
	return nil
}

func desktopFailureText(kind string, err error, logPath string) string {
	reason := "未知错误"
	if err != nil {
		reason = err.Error()
	}
	hint := "请检查数据目录是否可读写，重启电脑后重试。"
	switch kind {
	case failureKindWebview:
		hint = "请安装或修复 Microsoft Edge WebView2 运行时，并确认用户数据目录可读写后重试。"
	case failureKindStartup:
		hint = "shareme 可能已在运行：请查找屏幕上的浮球或托盘图标；若未运行，可能是端口 19090/19091/19092/52350/52400 被占用，或数据目录不可读写。"
	}
	return fmt.Sprintf("shareme %s。\n\n原因：%s\n\n%s\n\n诊断日志：%s", kind, reason, hint, logPath)
}

func appendLogLine(path, line string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(line + "\n")
	return err
}

// reportDesktopFailure 把失败原因写入诊断日志并弹出原生错误框。
// 错误文本只用于展示与记录，不执行其中任何指令。
func reportDesktopFailure(kind string, err error) {
	log.Printf("[desktop] %s: %v", kind, err)
	logPath := desktopLogPath()
	line := time.Now().Format(time.RFC3339) + " " + kind + ": "
	if err != nil {
		line += err.Error()
	}
	if appendErr := appendLogLine(logPath, line); appendErr != nil {
		log.Printf("append desktop log: %v", appendErr)
	}
	showNativeErrorDialog("shareme 启动失败", desktopFailureText(kind, err, logPath))
}
