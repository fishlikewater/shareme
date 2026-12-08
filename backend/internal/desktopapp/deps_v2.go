//go:build !wails3 && !mygo

package desktopapp

import (
	"context"
	"fmt"

	"shareme/backend/internal/desktop"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type wails2Dialogs struct{}

func (wails2Dialogs) OpenFile(ctx context.Context) (string, error) {
	if ctx == nil {
		return "", fmt.Errorf("desktop context not initialized")
	}
	return wailsruntime.OpenFileDialog(ctx, wailsruntime.OpenDialogOptions{})
}

func defaultDesktopDeps() desktopAppDeps {
	return desktopAppDeps{
		emitter: desktop.EventEmitterFunc(func(ctx context.Context, eventName string, payload ...any) {
			wailsruntime.EventsEmit(ctx, eventName, payload...)
		}),
		dialogs: wails2Dialogs{},
		quit:    wailsruntime.Quit,
	}
}
