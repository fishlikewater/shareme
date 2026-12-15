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
	closeContextMenu()
	SetHooks(Hooks{})
	SetActiveView(defaultView)
	SetSidebarCollapsed(false)
	SetThemePreference(false)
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
	// v3：激活=选中灰底+正文色；未激活=透明底+次要文字色（悬停另有底色）。
	bg, text := navButtonColors(true)
	if bg != navActiveBg || text != textColor {
		t.Fatalf("active colors = (%v, %v), want (%v, %v)", bg, text, navActiveBg, textColor)
	}
	bg, text = navButtonColors(false)
	if bg != s.RGBA(0, 0, 0, 0) || text != secondaryColor {
		t.Fatalf("inactive colors = (%v, %v), want (transparent, %v)", bg, text, secondaryColor)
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

// v3 导航像素快照：激活项灰底、未激活透明底、行悬停提亮。断言按取色
// 值锁定 navButtonColors 与 rowHoverAttr 的真实渲染（删掉任一即失败）。
func TestNavButtonActiveAndHoverSnapshots(t *testing.T) {
	resetWorkbench(t, snapshotWithUnread(0))
	tester := ui.NewTester(View, 1280, 800)
	defer tester.Close()

	sessions, ok := tester.Find("会话入口")
	if !ok {
		t.Fatalf("sessions nav entry missing, texts=%q", tester.Texts())
	}
	devices, ok := tester.Find("设备入口")
	if !ok {
		t.Fatalf("devices nav entry missing, texts=%q", tester.Texts())
	}
	near := func(got int, want uint8, tol int) bool {
		diff := got - int(want)
		if diff < 0 {
			diff = -diff
		}
		return diff <= tol
	}
	sample := func(rect ui.Rect) (r, g, b int) {
		img := tester.Image()
		cr, cg, cb, _ := img.At(int(rect.X)+6, int(rect.Y+rect.H/2)).RGBA()
		return int(cr >> 8), int(cg >> 8), int(cb >> 8)
	}
	// 激活态 = navActiveBg(233,234,234)；未激活 = 轨道底 railBg(247,247,247)。
	r, g, b := sample(sessions)
	if !near(r, 233, 3) || !near(g, 234, 3) || !near(b, 234, 3) {
		t.Fatalf("active nav bg = %d,%d,%d, want navActiveBg", r, g, b)
	}
	activeR := r
	r, g, b = sample(devices)
	if !near(r, 247, 3) || !near(g, 247, 3) || !near(b, 247, 3) {
		t.Fatalf("inactive nav bg = %d,%d,%d, want railBg", r, g, b)
	}

	// 悬停态 = hoverBg(240,241,242)，压过激活底色。
	tester.MoveTo(ui.Point{X: sessions.X + sessions.W/2, Y: sessions.Y + sessions.H/2})
	tester.Frame()
	r, g, b = sample(sessions)
	if !near(r, 240, 3) || !near(g, 241, 3) || !near(b, 242, 3) {
		t.Fatalf("hovered nav bg = %d,%d,%d, want hoverBg", r, g, b)
	}
	if r <= activeR+2 {
		t.Fatalf("hover (%d) must be lighter than active (%d)", r, activeR)
	}
}
