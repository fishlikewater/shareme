//go:build wails3 && darwin

package desktopapp

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// registerPlatformHooks 补充 macOS 的 Dock 图标点击行为：默认实现只在没有
// 可见窗口时显示窗口，而浮球常驻时它有可见窗口，需要主动打开工作台。
func (s *desktopShell) registerPlatformHooks() {
	s.app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
		s.showMainWindow()
	})
}
