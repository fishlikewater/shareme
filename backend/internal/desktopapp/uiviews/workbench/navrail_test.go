package workbench

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

// resetWorkbench 重置全局信号/hooks/store，测试间互不影响。
func resetWorkbench(t *testing.T, sn appruntime.BootstrapSnapshot) *store.Store {
	t.Helper()
	st := store.Default()
	st.Init(sn, 0)
	st.SetInvalidate(func() { st.Version().Update(func(v int) int { return v + 1 }) })
	st.SetSyncError("")
	st.SetChatWindow(store.ChatWindow{})
	st.SetUnreadBoundary(store.UnreadBoundary{})
	st.SetCopiedMessage("", time.Time{})
	SetComposerDraft("")
	composerError.Set("")
	composerSending.Set(false)
	chatCommandError.Set("")
	resetChatAssistState()
	resetSessionAssistState()
	resetDeviceAssistState()
	resetSettingsAssistState()
	SetHooks(Hooks{})
	SetActiveView(defaultView)
	SetSidebarCollapsed(false)
	SetSelectedConversationID("")
	return st
}

func snapshotWithUnread(unread int) appruntime.BootstrapSnapshot {
	return appruntime.BootstrapSnapshot{
		LocalDeviceName: "小鱼的工作站",
		Health:          map[string]any{"status": "ok"},
		Peers: []appruntime.PeerSnapshot{
			{DeviceID: "d1", DeviceName: "小鱼的工作站", Trusted: true, Reachable: true, Online: true},
		},
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "c1", PeerDeviceID: "d1", PeerDeviceName: "小鱼的工作站", UnreadCount: unread},
		},
	}
}

func TestNavRailShowsDeviceAndEntries(t *testing.T) {
	resetWorkbench(t, snapshotWithUnread(0))
	tester := ui.NewTester(navRail, 64, 600)
	defer tester.Close()

	if !tester.HasText("小鱼的工作站") {
		t.Fatalf("device name missing, texts=%q", tester.Texts())
	}
	if !tester.HasText("小鱼") {
		t.Fatalf("short avatar name missing, texts=%q", tester.Texts())
	}
	for _, label := range []string{"会话", "设备", "添加", "设置"} {
		if !tester.HasText(label) {
			t.Fatalf("nav entry %q missing, texts=%q", label, tester.Texts())
		}
	}
	if !tester.HasText("«") {
		t.Fatalf("collapse button missing, texts=%q", tester.Texts())
	}
}

func TestNavRailEntriesSwitchActiveView(t *testing.T) {
	resetWorkbench(t, snapshotWithUnread(0))
	tester := ui.NewTester(navRail, 64, 600)
	defer tester.Close()

	cases := []struct {
		label string
		want  WorkbenchView
	}{
		{"设备", ViewDevices},
		{"添加", ViewAdd},
		{"设置", ViewSettings},
		{"会话", ViewSessions},
	}
	for _, tc := range cases {
		if err := tester.Click(tc.label); err != nil {
			t.Fatalf("click %q: %v", tc.label, err)
		}
		if got := ActiveViewSignal().Get(); got != tc.want {
			t.Fatalf("activeView after %q = %q, want %q", tc.label, got, tc.want)
		}
		tester.Frame()
	}
}

func TestNavRailUnreadBadgeCapsAt99(t *testing.T) {
	st := resetWorkbench(t, snapshotWithUnread(120))
	tester := ui.NewTester(navRail, 64, 600)
	defer tester.Close()

	if !tester.HasText("99+") {
		t.Fatalf("unread badge 99+ missing, texts=%q", tester.Texts())
	}

	st.Apply(api.Event{EventSeq: 1, Kind: "conversation.updated", Payload: appruntime.ConversationSnapshot{
		ConversationID: "c1", UnreadCount: 0,
	}})
	tester.Frame()
	if tester.HasText("99+") {
		t.Fatalf("unread badge still shown at 0 unread, texts=%q", tester.Texts())
	}
}

func TestBuildShortName(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"小鱼的工作站", "小鱼"},
		{"我的电脑", "我的"},
		{"ab", "ab"},
		{"a", "a"},
		{" 迷你 ", "迷你"},
		{"", "?"},
		{"   ", "?"},
	}
	for _, tc := range cases {
		if got := buildShortName(tc.name); got != tc.want {
			t.Fatalf("buildShortName(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestServiceStatusToneAndText(t *testing.T) {
	toneCases := []struct {
		status string
		want   int
	}{
		{"ok", StatusToneOK},
		{"degraded", StatusToneWarn},
		{"error", StatusToneError},
		{"", StatusToneNeutral},
		{"unknown", StatusToneNeutral},
	}
	for _, tc := range toneCases {
		if got := resolveServiceStatusTone(tc.status); got != tc.want {
			t.Fatalf("tone(%q) = %d, want %d", tc.status, got, tc.want)
		}
	}

	textCases := []struct {
		status string
		want   string
	}{
		{"ok", "本机服务已就绪"},
		{"degraded", "网络状态需要关注"},
		{"error", "传输服务异常"},
		{"", "正在同步局域网状态"},
	}
	for _, tc := range textCases {
		if got := resolveServiceStatusText(tc.status); got != tc.want {
			t.Fatalf("text(%q) = %q, want %q", tc.status, got, tc.want)
		}
	}
}

func TestNavButtonColors(t *testing.T) {
	bg, text := navButtonColors(true)
	if bg != navActiveBg || text != tealColor {
		t.Fatalf("active colors = (%v, %v), want (%v, %v)", bg, text, navActiveBg, tealColor)
	}
	bg, text = navButtonColors(false)
	if bg != railBg || text != mutedColor {
		t.Fatalf("inactive colors = (%v, %v), want (%v, %v)", bg, text, railBg, mutedColor)
	}
}

func TestStatusDotColorFromSnapshot(t *testing.T) {
	cases := []struct {
		status string
		want   s.Color
	}{
		{"ok", statusOK},
		{"degraded", statusWarn},
		{"error", statusError},
		{"", statusMuted},
	}
	for _, tc := range cases {
		sn := appruntime.BootstrapSnapshot{Health: map[string]any{"status": tc.status}}
		if got := statusDotColor(sn); got != tc.want {
			t.Fatalf("dot(%q) = %v, want %v", tc.status, got, tc.want)
		}
	}
	noHealth := appruntime.BootstrapSnapshot{}
	if got := statusDotColor(noHealth); got != statusMuted {
		t.Fatalf("dot(no health) = %v, want %v", got, statusMuted)
	}
}

func TestCollapseButtonTogglesPreference(t *testing.T) {
	resetWorkbench(t, snapshotWithUnread(0))
	var toggles []bool
	SetHooks(Hooks{OnSidebarToggled: func(collapsed bool) { toggles = append(toggles, collapsed) }})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(navRail, 64, 600)
	defer tester.Close()

	if err := tester.Click("«"); err != nil {
		t.Fatalf("click collapse: %v", err)
	}
	if !SidebarCollapsedSignal().Get() {
		t.Fatalf("sidebar not collapsed after click")
	}
	if len(toggles) != 1 || !toggles[0] {
		t.Fatalf("toggles = %v, want [true]", toggles)
	}
	tester.Frame()
	if !tester.HasText("»") || tester.HasText("«") {
		t.Fatalf("collapse button label not updated, texts=%q", tester.Texts())
	}

	if err := tester.Click("»"); err != nil {
		t.Fatalf("click expand: %v", err)
	}
	if SidebarCollapsedSignal().Get() {
		t.Fatalf("sidebar still collapsed after second click")
	}
	if len(toggles) != 2 || toggles[1] {
		t.Fatalf("toggles = %v, want [true false]", toggles)
	}
}
