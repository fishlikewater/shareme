package main

import (
	"embed"
	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed assets
var assets embed.FS

func main() {
	trayIcon, err := assets.ReadFile("assets/tray.png")
	if err != nil {
		log.Fatal(err)
	}

	app := application.New(application.Options{
		Name:        "shareme-floatball-spike",
		Description: "Wails v3 floatball spike",
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(assets),
		},
		Windows: application.WindowsOptions{
			AdditionalBrowserArgs: []string{"--process-per-site", "--disable-gpu"},
		},
	})

	ball := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "shareme-ball",
		Frameless:      true,
		AlwaysOnTop:    true,
		BackgroundType: application.BackgroundTypeTransparent,
		EnableFileDrop: true,
		Width:          72,
		Height:         72,
		MinWidth:       72,
		MinHeight:      72,
		Windows: application.WindowsWindow{
			DisableFramelessWindowDecorations: true,
		},
	})

	mockPeers := []map[string]string{
		{"id": "dev-1", "name": "Mock-PC-A"},
		{"id": "dev-2", "name": "Mock-PC-B"},
		{"id": "dev-3", "name": "Mock-Laptop"},
	}

	panel := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:       "shareme-panel",
		URL:         "/panel.html",
		Hidden:      true,
		Frameless:   true,
		AlwaysOnTop: true,
		Width:       280,
		Height:      320,
	})

	const toastWidth, toastHeight = 240, 56
	toast := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "shareme-toast",
		URL:            "/toast.html",
		Hidden:         true,
		Frameless:      true,
		AlwaysOnTop:    true,
		BackgroundType: application.BackgroundTypeTransparent,
		Width:          toastWidth,
		Height:         toastHeight,
		Windows: application.WindowsWindow{
			DisableFramelessWindowDecorations: true,
		},
	})

	var toastTimer *time.Timer
	showToast := func(text string) {
		app.Event.Emit("toast-show", map[string]any{"text": text})
		bx, by := ball.Position()
		bw, bh := ball.Size()
		x := bx - toastWidth - 10
		y := by + (bh-toastHeight)/2
		if screen, err := ball.GetScreen(); err == nil && screen != nil {
			if x < screen.WorkArea.X {
				x = bx + bw + 10
			}
			maxY := screen.WorkArea.Y + screen.WorkArea.Height - toastHeight
			if y < screen.WorkArea.Y {
				y = screen.WorkArea.Y
			}
			if y > maxY {
				y = maxY
			}
		}
		toast.SetPosition(x, y)
		toast.Show()
		if toastTimer != nil {
			toastTimer.Stop()
		}
		toastTimer = time.AfterFunc(2200*time.Millisecond, func() { toast.Hide() })
	}

	app.Event.On("ball-clicked", func(*application.CustomEvent) {
		showToast("拖入文件或右键操作")
	})

	openTargetPanel := func(files []string) {
		app.Event.Emit("files-dropped", map[string]any{"files": files})
		x, y := ball.Position()
		w, _ := ball.Size()
		panel.SetPosition(x+w+8, y)
		panel.Show()
		panel.Focus()
		app.Event.Emit("panel-open", map[string]any{"files": files, "peers": mockPeers})
	}

	ball.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		files := e.Context().DroppedFiles()
		log.Printf("dropped files: %v", files)
		openTargetPanel(files)
	})

	app.ContextMenu.Add("ball-menu", buildBallMenu(app, ball, openTargetPanel))

	app.Event.On("target-selected", func(e *application.CustomEvent) {
		log.Printf("target selected: %v", e.Data)
		panel.Hide()
		app.Event.Emit("send-mock-done", e.Data)
	})

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetLabel("shareme spike")
	menu := application.NewMenu()
	menu.Add("退出").OnClick(func(*application.Context) { app.Quit() })
	tray.SetMenu(menu)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func buildBallMenu(app *application.App, ball *application.WebviewWindow, openTargetPanel func([]string)) *application.ContextMenu {
	menu := app.ContextMenu.New()
	menu.Add("发送文件…").OnClick(func(*application.Context) {
		files, err := app.Dialog.OpenFile().
			SetTitle("选择要发送的文件").
			CanChooseFiles(true).
			CanChooseDirectories(true).
			PromptForMultipleSelection()
		if err != nil {
			log.Printf("open file dialog: %v", err)
			return
		}
		if len(files) == 0 {
			return
		}
		log.Printf("selected files: %v", files)
		openTargetPanel(files)
	})
	menu.AddCheckbox("置顶", true).OnClick(func(ctx *application.Context) {
		ball.SetAlwaysOnTop(ctx.IsChecked())
	})
	menu.AddSeparator()
	menu.Add("关于").OnClick(func(*application.Context) {
		info := app.Dialog.Info().
			SetTitle("关于 shareme 浮球").
			SetMessage("shareme floatball spike\nWails v3 交互增强演示")
		info.AddButton("确定")
		info.Show()
	})
	menu.Add("退出").OnClick(func(*application.Context) { app.Quit() })
	return menu
}
