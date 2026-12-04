//go:build wails3

package desktopapp

import (
	"context"
	"fmt"

	"shareme/backend/internal/desktop"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type wails3Dialogs struct {
	app *application.App
}

func (d wails3Dialogs) OpenFile(context.Context) (string, error) {
	if d.app == nil {
		return "", fmt.Errorf("desktop application not initialized")
	}
	return d.app.Dialog.OpenFile().
		SetTitle("选择要发送的文件").
		CanChooseFiles(true).
		PromptForSingleSelection()
}

func defaultDesktopDeps() desktopAppDeps {
	app := application.Get()
	if app == nil {
		return desktopAppDeps{quit: func(context.Context) {}}
	}
	return desktopAppDeps{
		emitter: desktop.EventEmitterFunc(func(_ context.Context, eventName string, payload ...any) {
			app.Event.Emit(eventName, payload...)
		}),
		dialogs: wails3Dialogs{app: app},
		quit:    func(context.Context) { app.Quit() },
	}
}
