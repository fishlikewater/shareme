package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWorkbenchDefaultsToSessions(t *testing.T) {
	resetWorkbench(t, snapshotWithUnread(0))
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if !tester.HasText("选择一个设备开始聊天") {
		t.Fatalf("default main pane empty state missing, texts=%q", tester.Texts())
	}
	if !tester.HasText("共 1 个会话") {
		t.Fatalf("default sessions panel header missing, texts=%q", tester.Texts())
	}
}

func TestWorkbenchEntrySwitchChangesMainPane(t *testing.T) {
	resetWorkbench(t, snapshotWithUnread(0))
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if err := tester.Click("设备"); err != nil {
		t.Fatalf("click 设备: %v", err)
	}
	tester.Frame()
	if !tester.HasText("已配对设备") || !tester.HasText("已配对 1 台") {
		t.Fatalf("main pane not switched to devices, texts=%q", tester.Texts())
	}
	if tester.HasText("选择一个设备开始聊天") {
		t.Fatalf("sessions empty state still shown, texts=%q", tester.Texts())
	}

	if err := tester.Click("设置"); err != nil {
		t.Fatalf("click 设置: %v", err)
	}
	tester.Frame()
	if !tester.HasText("常规设置") || !tester.HasText("软件更新") {
		t.Fatalf("main pane not switched to settings, texts=%q", tester.Texts())
	}
	if !tester.HasText("本机设备") {
		t.Fatalf("settings sidebar missing, texts=%q", tester.Texts())
	}
}

func TestWorkbenchSidebarCollapseHidesContent(t *testing.T) {
	resetWorkbench(t, snapshotWithUnread(0))
	var toggles []bool
	SetHooks(Hooks{OnSidebarToggled: func(collapsed bool) { toggles = append(toggles, collapsed) }})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if err := tester.Click("«"); err != nil {
		t.Fatalf("click collapse: %v", err)
	}
	tester.Frame()
	if tester.HasText("共 1 个会话") {
		t.Fatalf("sidebar content still visible when collapsed, texts=%q", tester.Texts())
	}
	if len(toggles) != 1 || !toggles[0] {
		t.Fatalf("toggles = %v, want [true]", toggles)
	}

	if err := tester.Click("»"); err != nil {
		t.Fatalf("click expand: %v", err)
	}
	tester.Frame()
	if !tester.HasText("共 1 个会话") {
		t.Fatalf("sidebar content not restored, texts=%q", tester.Texts())
	}
	if len(toggles) != 2 || toggles[1] {
		t.Fatalf("toggles = %v, want [true false]", toggles)
	}
}

func TestWorkbenchStartsCollapsedFromPreference(t *testing.T) {
	resetWorkbench(t, snapshotWithUnread(0))
	SetSidebarCollapsed(true)

	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if tester.HasText("共 1 个会话") {
		t.Fatalf("sidebar shown despite collapsed preference, texts=%q", tester.Texts())
	}
	if !tester.HasText("»") {
		t.Fatalf("collapse button should offer expand, texts=%q", tester.Texts())
	}
}

func TestWorkbenchStatusDotSitsAtRailBottom(t *testing.T) {
	resetWorkbench(t, snapshotWithUnread(0))
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	dot, ok := tester.Find("服务状态")
	if !ok {
		t.Fatalf("status dot missing, texts=%q", tester.Texts())
	}
	if dot.Y < 800 {
		t.Fatalf("status dot Y = %v, want pinned to rail bottom", dot.Y)
	}
	collapse, ok := tester.Find("«")
	if ok && !(dot.Y > collapse.Y) {
		t.Fatalf("status dot Y=%v must sit below collapse button Y=%v", dot.Y, collapse.Y)
	}
}

func TestWorkbenchUnreadBadgeVisible(t *testing.T) {
	resetWorkbench(t, snapshotWithUnread(120))
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if !tester.HasText("99+") {
		t.Fatalf("unread badge missing in full shell, texts=%q", tester.Texts())
	}
}

func TestWorkbenchSidebarWidthReflectsCollapse(t *testing.T) {
	resetWorkbench(t, snapshotWithUnread(0))
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	// 空态文案在主区居中：折叠侧栏后主区左移 280px，居中位置随之左移 140px。
	expanded, ok := tester.Find("选择一个设备开始聊天")
	if !ok {
		t.Fatalf("empty state text missing, texts=%q", tester.Texts())
	}

	if err := tester.Click("«"); err != nil {
		t.Fatalf("click collapse: %v", err)
	}
	tester.Frame()
	collapsed, ok := tester.Find("选择一个设备开始聊天")
	if !ok || !(collapsed.X < expanded.X-100) {
		t.Fatalf("collapsed empty state X = %v (expanded %v, ok=%v), want shift left", collapsed.X, expanded.X, ok)
	}
}

func TestToggleSidebarWithoutHooks(t *testing.T) {
	resetWorkbench(t, snapshotWithUnread(0))

	toggleSidebar()
	if !SidebarCollapsedSignal().Get() {
		t.Fatalf("toggleSidebar without hooks: not collapsed")
	}
	toggleSidebar()
	if SidebarCollapsedSignal().Get() {
		t.Fatalf("toggleSidebar without hooks: not expanded")
	}
}

// v3 WorkbenchFrame：命令失败以底部居中 toast（role=alert）出现，清除后消失；
// 设备命令错误共用同一提示位。
func TestCommandErrorToast(t *testing.T) {
	resetWorkbench(t, snapshotWithUnread(0))
	tester := ui.NewTester(View, 1280, 800)
	defer tester.Close()

	chatCommandError.Set("发送文件失败")
	tester.Frame()
	if !tester.HasText("发送文件失败") {
		t.Fatalf("chat command error toast missing, texts=%q", tester.Texts())
	}
	if _, ok := tester.AccessByRole(ui.RoleAlert, "发送文件失败"); !ok {
		t.Fatalf("toast must expose role=alert with the message")
	}

	chatCommandError.Set("")
	tester.Frame()
	if tester.HasText("发送文件失败") {
		t.Fatalf("toast must clear with the error, texts=%q", tester.Texts())
	}

	deviceCommandError.Set("解除配对失败")
	tester.Frame()
	if !tester.HasText("解除配对失败") {
		t.Fatalf("device command error toast missing, texts=%q", tester.Texts())
	}
	deviceCommandError.Set("")
}
