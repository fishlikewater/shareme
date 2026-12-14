package workbench

import "github.com/egoist/mygo/ui"

// themeDark 是浅色/深色主题偏好（false=浅色）。壳启动时经
// SetThemePreference 恢复持久化值，设置页外观卡经 selectTheme 切换。
var themeDark = ui.NewSignal(false)

// SetThemePreference 恢复持久化的主题偏好：仅置信号，由 View 构建时
// applyWorkbenchTheme 应用到窗口主题。
func SetThemePreference(dark bool) { themeDark.Set(dark) }

// applyWorkbenchTheme 把当前偏好应用到窗口主题（仅 UI 上下文内调用）。
func applyWorkbenchTheme() {
	if themeDark.Get() {
		ui.Current().SetTheme(ui.DarkTheme())
		return
	}
	ui.Current().SetTheme(ui.LightTheme())
}

// selectTheme 切换主题：置信号、立即应用并通知壳持久化。
func selectTheme(dark bool) {
	if themeDark.Get() == dark {
		return
	}
	themeDark.Set(dark)
	applyWorkbenchTheme()
	if viewHooks.OnThemeToggled != nil {
		viewHooks.OnThemeToggled(dark)
	}
}
