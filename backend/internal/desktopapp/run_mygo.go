//go:build mygo

package desktopapp

import (
	"context"
	"io/fs"
	"sync/atomic"

	"github.com/egoist/mygo"
)

var activeShellMygo atomic.Pointer[mygoShell]

// Run starts the MyGo native desktop shell. The frontend assets are unused:
// both windows draw native UI.
func Run(assets fs.FS) error {
	_ = assets
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func([]string, string) { activateExistingMygo() })

	desktopApp := NewDesktopApp()
	mygo.App.WhenReady(func() {
		desktopApp.Startup(context.Background())
		if err := desktopApp.StartupError(); err != nil {
			reportDesktopFailure(failureKindStartup, err)
			mygo.App.Quit()
			return
		}
		shell := newMygoShell(desktopApp)
		activeShellMygo.Store(shell)
		shell.setup()
		desktopApp.StartUpdateLoop(shell.applyUpdateStatus, shell.notifyUpdateAvailable)
	})

	err := mygo.App.Run()
	desktopApp.Shutdown(context.Background())
	return err
}

func activateExistingMygo() {
	if shell := activeShellMygo.Load(); shell != nil {
		shell.showMainWindow()
	}
}
