//go:build wails3

package desktopapp

import (
	"io/fs"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// activeShell 记录已启动的桌面壳，供第二实例启动时唤醒已有窗口。
var activeShell atomic.Pointer[desktopShell]

// Run starts the Wails v3 desktop shell with pre-selected frontend assets.
func Run(assets fs.FS) error {
	// Wails v3.0.0 的 Embed 失败路径在调用 ErrorHandler 之前会 Close 并重置
	// 回调，随后 os.Exit(1)；WebView2 环境/控制器创建失败对自定义
	// ErrorHandler 不可见，因此 Windows 上数据目录不可用必须在进入 Wails
	// 之前拦截。
	if err := ensurePlatformWebviewDataDir(); err != nil {
		reportDesktopFailure(failureKindWebview, err)
		return err
	}

	app := application.New(newApplicationOptions(assets))

	desktopApp := NewDesktopApp()
	app.RegisterService(application.NewService(desktopApp))

	// 在 Run 之前同步启动运行时宿主：失败时 Startup 会调用 app.Quit，而
	// ApplicationStarted 事件在独立 goroutine 中派发，等到那时再弹窗会与
	// 主线程退出竞速而丢失提示；提前执行可先弹窗、再退出。
	desktopApp.Startup(app.Context())
	if err := desktopApp.StartupError(); err != nil {
		reportDesktopFailure(failureKindStartup, err)
		return err
	}

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		shell := newDesktopShell(app, desktopApp)
		activeShell.Store(shell)
		shell.createFloatball()
		desktopApp.StartUpdateLoop(shell.applyUpdateStatus, shell.notifyUpdateAvailable)
	})
	app.OnShutdown(func() {
		desktopApp.Shutdown(app.Context())
	})

	return app.Run()
}

func newApplicationOptions(assets fs.FS) application.Options {
	return application.Options{
		Name:        "shareme",
		Description: "shareme 局域网文件与消息传输",
		Icon:        appIconPNG,
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(assets),
		},
		// Windows 下 WebView2 初始化失败默认走 go-webview2 的错误回调直接
		// os.Exit(1)，windowsgui 构建无控制台，必须在此接管才能让用户看到原因。
		ErrorHandler: func(err error) {
			reportDesktopFailure(failureKindWebview, err)
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: desktopWebviewDataPath(),
		},
		Linux: application.LinuxOptions{
			DisableQuitOnLastWindowClosed: true,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.shareme.desktop",
			ExitCode: 0,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				activateExistingInstance()
			},
		},
	}
}

// activateExistingInstance 在第二实例启动时唤醒已有实例的工作台；
// 首个实例尚未完成启动时占位为空，浮球随后出现即为反馈。
func activateExistingInstance() {
	shell := activeShell.Load()
	if shell == nil {
		return
	}
	shell.showMainWindow()
}
