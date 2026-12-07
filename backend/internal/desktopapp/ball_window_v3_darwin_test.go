//go:build wails3 && darwin

package desktopapp

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// TestApplyFloatballPlatformOptionsDarwin 固化 macOS 浮球窗口平台选项：
// CornerType 必须为 Square 才能得到 NSWindowStyleMaskBorderless 真·无边框
// 窗口；默认 Rounded 会保留原生 AppKit 框架并绘制一圈系统边框。
func TestApplyFloatballPlatformOptionsDarwin(t *testing.T) {
	options := &application.WebviewWindowOptions{Frameless: true}

	applyFloatballPlatformOptions(options)

	if options.Mac.CornerType != application.MacWindowCornerTypeSquare {
		t.Fatalf("Mac.CornerType = %d, want Square(%d)", options.Mac.CornerType, application.MacWindowCornerTypeSquare)
	}
	if options.Mac.Backdrop != application.MacBackdropTransparent {
		t.Fatalf("Mac.Backdrop = %d, want Transparent(%d)", options.Mac.Backdrop, application.MacBackdropTransparent)
	}
	if !options.Mac.DisableShadow {
		t.Fatal("Mac.DisableShadow = false, want true")
	}
	if options.BackgroundType != application.BackgroundTypeTransparent {
		t.Fatalf("BackgroundType = %d, want Transparent(%d)", options.BackgroundType, application.BackgroundTypeTransparent)
	}
}
