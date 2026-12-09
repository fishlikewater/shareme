package workbench

import "github.com/egoist/mygo/ui"

// Hooks 由 mygo 壳注入：侧栏折叠状态变化时持久化（保存失败由壳记录）。
type Hooks struct {
	OnSidebarToggled func(collapsed bool)
}

var viewHooks Hooks

func SetHooks(h Hooks) { viewHooks = h }

var sidebarCollapsed = ui.NewSignal(false)

func SetSidebarCollapsed(collapsed bool) { sidebarCollapsed.Set(collapsed) }

func SidebarCollapsedSignal() *ui.Signal[bool] { return sidebarCollapsed }

func collapsedNow() bool { return sidebarCollapsed.Get() }

// toggleSidebar 取反折叠状态并交给壳持久化，语义对齐 v3 useSidebarCollapsed。
func toggleSidebar() {
	next := !sidebarCollapsed.Get()
	sidebarCollapsed.Set(next)
	if viewHooks.OnSidebarToggled != nil {
		viewHooks.OnSidebarToggled(next)
	}
}
