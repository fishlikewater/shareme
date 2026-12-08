//go:build !wails3 && !mygo

package desktopapp

import (
	"io/fs"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

// Run starts the Wails v2 desktop shell with pre-selected frontend assets.
func Run(assets fs.FS) error {
	desktopApp := NewDesktopApp()
	return wails.Run(&options.App{
		Title:     "shareme",
		Width:     1360,
		Height:    900,
		MinWidth:  1080,
		MinHeight: 720,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop: true,
		},
		OnStartup:  desktopApp.Startup,
		OnShutdown: desktopApp.Shutdown,
		Bind: []any{
			desktopApp,
		},
	})
}
