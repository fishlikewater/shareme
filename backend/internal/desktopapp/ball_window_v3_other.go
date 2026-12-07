//go:build wails3 && !windows && !darwin

package desktopapp

import "github.com/wailsapp/wails/v3/pkg/application"

func applyFloatballPopupStyle(*application.WebviewWindow) {}

func applyFloatballPlatformOptions(options *application.WebviewWindowOptions) {
	options.BackgroundType = application.BackgroundTypeTransparent
}

func applyFloatballWindowShape(*application.WebviewWindow, int, int, floatballEdge) {}
