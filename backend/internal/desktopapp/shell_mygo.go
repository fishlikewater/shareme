//go:build mygo

package desktopapp

import (
	_ "embed"
	"fmt"
	"log"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/desktopapp/uiviews/store"
	"shareme/backend/internal/desktopapp/uiviews/workbench"
	"shareme/backend/internal/updater"
)

//go:embed assets/tray.png
var trayIconPNG []byte

type mygoShell struct {
	desktopApp *DesktopApp
	win        *mygo.Window
	tray       *mygo.Tray
	quitting   atomic.Bool
}

func newMygoShell(desktopApp *DesktopApp) *mygoShell {
	return &mygoShell{desktopApp: desktopApp}
}

func (s *mygoShell) setup() {
	s.win = mygo.NewWindow(mygo.WindowOptions{
		Title:     "shareme",
		Width:     1360,
		Height:    900,
		MinWidth:  1080,
		MinHeight: 720,
		Content:   ui.View(workbench.View),
	})
	s.win.OnClose(func(e *mygo.CloseEvent) {
		if s.quitting.Load() {
			return
		}
		e.PreventDefault()
		s.win.Hide()
	})
	store.Default().SetInvalidate(func() {
		s.win.Update(func() {
			store.Default().Version().Update(func(v int) int { return v + 1 })
		})
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "shareme",
		Icon:    trayIconPNG,
		ToolTip: "shareme",
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "打开工作台", Click: func(*mygo.MenuItem, *mygo.Window) { s.showMainWindow() }},
			{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { s.quit() }},
		}),
	})
	if err != nil {
		log.Printf("tray unavailable: %v", err)
	} else {
		s.tray = tray
	}
	go func() {
		boot, err := s.desktopApp.Bootstrap()
		if err != nil {
			log.Printf("bootstrap: %v", err)
			store.Default().SetUpdateStatus("bootstrap 失败：" + err.Error())
			return
		}
		store.Default().Init(boot.BootstrapSnapshot, boot.EventSeq)
	}()
}

func (s *mygoShell) showMainWindow() {
	s.win.Show()
	s.win.Focus()
}

func (s *mygoShell) toggleMainWindow() {
	if s.win.IsVisible() {
		s.win.Hide()
		return
	}
	s.showMainWindow()
}

func (s *mygoShell) quit() {
	s.quitting.Store(true)
	mygo.App.Quit()
}

func (s *mygoShell) applyUpdateStatus(status updater.Status) {
	store.Default().SetUpdateStatus(updateStatusSummary(status))
}

func (s *mygoShell) notifyUpdateAvailable(status updater.Status) {
	store.Default().SetUpdateStatus("发现新版本：" + updateStatusSummary(status))
}

func updateStatusSummary(status updater.Status) string {
	if status.Error != "" {
		return "更新失败：" + status.Error
	}
	if status.LatestVersion != "" && status.LatestVersion != status.CurrentVersion {
		return fmt.Sprintf("可用新版本 %s（当前 %s）", status.LatestVersion, status.CurrentVersion)
	}
	if status.Phase != "" {
		return "更新状态：" + status.Phase
	}
	return "更新：空闲"
}
