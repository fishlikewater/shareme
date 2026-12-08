package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type appState struct {
	workbench *mygo.Window
	ball      *mygo.Window
	ballTone  *ui.Signal[int]
}

var app = &appState{ballTone: ui.NewSignal(0)}

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		log.Printf("second instance: args=%v dir=%s", args, workingDir)
		if app.workbench != nil {
			app.workbench.Show()
			app.workbench.Focus()
		}
	})
	mygo.App.WhenReady(func() {
		app.workbench = newWorkbenchWindow()
		app.ball = newBallWindow()
		setupTray()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func newWorkbenchWindow() *mygo.Window {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     "shareme-poc 工作台",
		Width:     1360,
		Height:    900,
		MinWidth:  1080,
		MinHeight: 720,
		Content:   ui.View(workbenchView),
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		win.Hide()
	})
	win.OnFileDrop(func(e *mygo.FileDropEvent) {
		log.Printf("dropped %d file(s): %v", len(e.Paths), e.Paths)
		droppedFiles.Set(joinPaths(e.Paths))
	})
	return win
}

func newBallWindow() *mygo.Window {
	workArea := mygo.Screen.PrimaryDisplay().WorkArea
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:       "shareme-poc 浮球",
		Width:       72,
		Height:      72,
		Frameless:   true,
		Transparent: true,
		AlwaysOnTop: true,
		SkipTaskbar: true,
		Position: &mygo.Point{
			X: workArea.X + workArea.Width - 100,
			Y: workArea.Y + workArea.Height/3,
		},
		Content: ui.View(ballView),
	})
	win.SetInputRegion([]mygo.Rectangle{{X: 8, Y: 8, Width: 56, Height: 56}})
	win.OnMove(func() {
		x, y := win.Position()
		log.Printf("ball moved: %d,%d", x, y)
	})
	return win
}

func setupTray() {
	_, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "shareme-poc",
		Icon:    trayIconPNG(),
		Title:   "shareme-poc",
		ToolTip: "shareme-poc · mygo PoC",
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "显示工作台", Click: func(*mygo.MenuItem, *mygo.Window) {
				app.workbench.Show()
				app.workbench.Focus()
			}},
			{Label: "隐藏工作台", Click: func(*mygo.MenuItem, *mygo.Window) { app.workbench.Hide() }},
			{Label: "显示浮球", Click: func(*mygo.MenuItem, *mygo.Window) { app.ball.Show() }},
			{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		}),
	})
	if err != nil {
		log.Printf("tray unavailable: %v", err)
	}
}

func pickFile(c *ui.Context) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: app.workbench,
		Title:  "选择要发送的文件",
	})
	if err != nil {
		log.Printf("open dialog: %v", err)
		return
	}
	if len(paths) > 0 {
		c.Post(func() { pickedPath.Set(paths[0]) })
	}
}

func trayIconPNG() []byte {
	const n = 32
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx, dy := float64(x)-15.5, float64(y)-15.5
			if dx*dx+dy*dy <= 15.5*15.5 {
				img.SetRGBA(x, y, color.RGBA{15, 118, 110, 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}
