//go:build wails3 && darwin

package desktopapp

import "github.com/wailsapp/wails/v3/pkg/application"

func applyFloatballPopupStyle(*application.WebviewWindow) {}

// applyFloatballPlatformOptions 在 macOS 使用逐像素透明窗口：WKWebView 去
// 背景的私有 API 仅在 private_mac_apis 构建标签下生效（mac_public_api_darwin.go
// 中的同名实现是空操作），缺少标签时浮球会包在不透明的白色圆角卡片里。
// 窗口阴影对 8px 高的吸附细条会渲染出黑色拖影，浮球统一使用 CSS 阴影。
func applyFloatballPlatformOptions(options *application.WebviewWindowOptions) {
	options.BackgroundType = application.BackgroundTypeTransparent
	options.Mac.Backdrop = application.MacBackdropTransparent
	options.Mac.DisableShadow = true
}

func applyFloatballWindowShape(*application.WebviewWindow, int, int, floatballEdge) {}
