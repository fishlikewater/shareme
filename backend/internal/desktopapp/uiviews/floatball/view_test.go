package floatball

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

func resetStore(t *testing.T) *store.Store {
	t.Helper()
	st := store.Default()
	st.Init(appruntime.BootstrapSnapshot{}, 0)
	// 与 shell 的 invalidate 一致：store 变化唤醒版本信号，驱动视图重绘。
	st.SetInvalidate(func() { st.Version().Update(func(v int) int { return v + 1 }) })
	return st
}

func TestDoubleClickTogglesWorkbench(t *testing.T) {
	resetStore(t)
	SetMode(ModeBall)
	toggles := 0
	SetHooks(Hooks{OnToggleWorkbench: func() { toggles++ }, BuildMenu: func(*ui.Menu) {}})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(View, 72, 72)
	defer tester.Close()
	tester.ClickCount(ui.Point{X: 36, Y: 36}, 2)

	if toggles != 1 {
		t.Fatalf("toggle called %d times, want 1", toggles)
	}
}

func TestRightClickBuildsMenu(t *testing.T) {
	resetStore(t)
	SetMode(ModeBall)
	built := 0
	SetHooks(Hooks{
		OnToggleWorkbench: func() {},
		BuildMenu: func(m *ui.Menu) {
			built++
			m.Item("打开工作台").OnClick(func() {})
		},
	})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(View, 72, 72)
	defer tester.Close()
	tester.RightClickAt(ui.Point{X: 36, Y: 36})

	if built != 1 {
		t.Fatalf("BuildMenu called %d times, want 1", built)
	}
	items := tester.Menu()
	found := false
	for _, item := range items {
		if item == "打开工作台" {
			found = true
		}
	}
	if !found {
		t.Fatalf("menu = %v, want 打开工作台", items)
	}
}

func TestUnreadBadgeFollowsStore(t *testing.T) {
	st := resetStore(t)
	SetMode(ModeBall)
	SetHooks(Hooks{OnToggleWorkbench: func() {}, BuildMenu: func(*ui.Menu) {}})
	defer SetHooks(Hooks{})

	st.Apply(api.Event{EventSeq: 1, Kind: "conversation.updated", Payload: appruntime.ConversationSnapshot{
		ConversationID: "c1", UnreadCount: 3,
	}})

	tester := ui.NewTester(View, 72, 72)
	defer tester.Close()
	if !tester.HasText("3") {
		t.Fatalf("unread badge missing after unread=3")
	}

	st.Apply(api.Event{EventSeq: 2, Kind: "conversation.updated", Payload: appruntime.ConversationSnapshot{
		ConversationID: "c1", UnreadCount: 0,
	}})
	if got := st.Snapshot().Conversations[0].UnreadCount; got != 0 {
		t.Fatalf("store unread = %d, want 0", got)
	}
	tester.Frame()
	if tester.HasText("3") {
		t.Fatalf("unread badge still shown after read, texts=%q", tester.Texts())
	}
}

func TestBallCenterLabelShowsOnlineCount(t *testing.T) {
	st := resetStore(t)
	SetMode(ModeBall)
	SetHooks(Hooks{OnToggleWorkbench: func() {}, BuildMenu: func(*ui.Menu) {}})
	defer SetHooks(Hooks{})

	st.Apply(api.Event{EventSeq: 1, Kind: "peer.updated", Payload: appruntime.PeerSnapshot{
		DeviceID: "p1", Online: true,
	}})
	tester := ui.NewTester(View, 72, 72)
	defer tester.Close()
	if !tester.HasText("1") || !tester.HasText("在线") {
		t.Fatalf("online center label missing, texts=%q", tester.Texts())
	}

	st.Apply(api.Event{EventSeq: 2, Kind: "peer.updated", Payload: appruntime.PeerSnapshot{
		DeviceID: "p1", Online: false,
	}})
	tester.Frame()
	if !tester.HasText("空闲") || tester.HasText("在线") {
		t.Fatalf("idle center label wrong, texts=%q", tester.Texts())
	}
}

func TestBallCenterLabelShowsTransferPercent(t *testing.T) {
	st := resetStore(t)
	SetMode(ModeBall)
	SetHooks(Hooks{OnToggleWorkbench: func() {}, BuildMenu: func(*ui.Menu) {}})
	defer SetHooks(Hooks{})

	st.Apply(api.Event{EventSeq: 1, Kind: "transfer.updated", Payload: appruntime.TransferSnapshot{
		TransferID: "t1", Active: true, FileSize: 100, BytesTransferred: 42, ProgressPercent: 42,
	}})
	tester := ui.NewTester(View, 72, 72)
	defer tester.Close()
	if !tester.HasText("42%") || !tester.HasText("传输") {
		t.Fatalf("transfer center label missing, texts=%q", tester.Texts())
	}

	st.Apply(api.Event{EventSeq: 2, Kind: "transfer.updated", Payload: appruntime.TransferSnapshot{
		TransferID: "t1", Active: false, ProgressPercent: 42,
	}})
	tester.Frame()
	if tester.HasText("42%") || tester.HasText("传输") {
		t.Fatalf("inactive transfer must clear center label, texts=%q", tester.Texts())
	}
}

func TestBallCenterLabelShowsUnreadAndHidesInBarMode(t *testing.T) {
	st := resetStore(t)
	SetMode(ModeBall)
	SetHooks(Hooks{OnToggleWorkbench: func() {}, BuildMenu: func(*ui.Menu) {}})
	defer SetHooks(Hooks{})

	st.Apply(api.Event{EventSeq: 1, Kind: "conversation.updated", Payload: appruntime.ConversationSnapshot{
		ConversationID: "c1", UnreadCount: 4,
	}})
	tester := ui.NewTester(View, 72, 72)
	defer tester.Close()
	// 计数 4 必须出现两次：右上角未读角标 + 中央主标签；
	// 只断言存在会被角标单独满足，不能证明中央读数。
	count4 := 0
	for _, text := range tester.Texts() {
		if text == "4" {
			count4++
		}
	}
	if !tester.HasText("未读") || count4 != 2 {
		t.Fatalf("unread center label must show count 4 (badge+center), count=%d texts=%q", count4, tester.Texts())
	}

	SetMode(ModeVBar)
	tester.Frame()
	if tester.HasText("未读") || tester.HasText("空闲") {
		t.Fatalf("bar mode must hide center label, texts=%q", tester.Texts())
	}
	defer SetMode(ModeBall)
}

func TestFileDropHooks(t *testing.T) {
	resetStore(t)
	SetMode(ModeBall)
	var overs []bool
	var dropped []string
	SetHooks(Hooks{
		OnToggleWorkbench: func() {},
		BuildMenu:         func(*ui.Menu) {},
		OnFileDragOver:    func(over bool) { overs = append(overs, over) },
		OnFileDrop:        func(files []string) { dropped = files },
	})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(View, 72, 72)
	defer tester.Close()

	if !tester.DragFiles(ui.Point{X: 36, Y: 36}) {
		t.Fatalf("drag files over ball: not taken")
	}
	tester.DragFilesOut()
	if len(overs) != 2 || !overs[0] || overs[1] {
		t.Fatalf("hover sequence = %v, want [true false]", overs)
	}

	if !tester.DropFiles(ui.Point{X: 36, Y: 36}, "a.txt", "b.txt") {
		t.Fatalf("drop files: not taken")
	}
	if len(dropped) != 2 || dropped[0] != "a.txt" || dropped[1] != "b.txt" {
		t.Fatalf("dropped = %v", dropped)
	}
}

func TestBarModeHidesBadge(t *testing.T) {
	st := resetStore(t)
	SetMode(ModeBall)
	SetHooks(Hooks{OnToggleWorkbench: func() {}, BuildMenu: func(*ui.Menu) {}})
	defer SetHooks(Hooks{})

	st.Apply(api.Event{EventSeq: 1, Kind: "conversation.updated", Payload: appruntime.ConversationSnapshot{
		ConversationID: "c1", UnreadCount: 5,
	}})

	tester := ui.NewTester(View, 12, 72)
	defer tester.Close()
	if !tester.HasText("5") {
		t.Fatalf("ball mode should show badge")
	}

	SetMode(ModeVBar)
	tester.Frame()
	if tester.HasText("5") {
		t.Fatalf("bar mode must not show badge, texts=%q", tester.Texts())
	}
	defer SetMode(ModeBall)
}

func TestHBarModeHidesBadge(t *testing.T) {
	st := resetStore(t)
	SetMode(ModeBall)
	SetHooks(Hooks{OnToggleWorkbench: func() {}, BuildMenu: func(*ui.Menu) {}})
	defer SetHooks(Hooks{})

	st.Apply(api.Event{EventSeq: 1, Kind: "conversation.updated", Payload: appruntime.ConversationSnapshot{
		ConversationID: "c1", UnreadCount: 5,
	}})

	tester := ui.NewTester(View, 72, 12)
	defer tester.Close()
	if !tester.HasText("5") {
		t.Fatalf("ball mode should show badge")
	}

	SetMode(ModeHBar)
	tester.Frame()
	if tester.HasText("5") {
		t.Fatalf("hbar mode must not show badge, texts=%q", tester.Texts())
	}
	defer SetMode(ModeBall)
}

// 浮球窗在 Windows 上被 SetWindowRgn 裁成内切圆：圆外像素永远不会显示，
// 徽标与状态圆点必须整体落在圆内（旧布局整块落在圆外被裁掉）。
func TestBallPaintStaysInsideCircle(t *testing.T) {
	st := resetStore(t)
	SetMode(ModeBall)
	SetHooks(Hooks{OnToggleWorkbench: func() {}, BuildMenu: func(*ui.Menu) {}})
	defer SetHooks(Hooks{})

	st.Apply(api.Event{EventSeq: 1, Kind: "conversation.updated", Payload: appruntime.ConversationSnapshot{
		ConversationID: "c1", UnreadCount: 3,
	}})
	tester := ui.NewTester(View, 72, 72)
	defer tester.Close()
	assertPaintInsideBall(t, tester.Image())

	st.Apply(api.Event{EventSeq: 2, Kind: "conversation.updated", Payload: appruntime.ConversationSnapshot{
		ConversationID: "c1", UnreadCount: 0,
	}})
	tester.Frame()
	img := tester.Image()
	assertPaintInsideBall(t, img)

	// 未读归零后圆点可见：顶右内缘 (56,16) 应渲染 idle 色 #9db8ff。
	r, g, b, a := img.At(56, 16).RGBA()
	if a>>8 < 0xf0 || !colorNear(uint8(r>>8), 157) || !colorNear(uint8(g>>8), 184) || !colorNear(uint8(b>>8), 255) {
		t.Fatalf("dot pixel (56,16) = %d,%d,%d,%d, want idle color", r>>8, g>>8, b>>8, a>>8)
	}
}

func assertPaintInsideBall(t *testing.T, img *image.RGBA) {
	t.Helper()
	// Tester 的窗口背景不透明：以角落像素作为背景色基准，凡偏离背景
	// 的像素都是浮球内容，必须落在圆心 (36,36)、半径 36 的圆内
	// （允许 2px 抗锯齿/描边余量）。
	br, bg, bb, _ := img.At(0, 0).RGBA()
	const cx, cy, radius = 36.0, 36.0, 38.0
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if colorNear16(r, br) && colorNear16(g, bg) && colorNear16(b, bb) {
				continue
			}
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			if dx*dx+dy*dy > radius*radius {
				t.Fatalf("painted pixel (%d,%d) outside ball circle", x, y)
			}
		}
	}
}

func colorNear16(got, want uint32) bool {
	diff := int64(got) - int64(want)
	if diff < 0 {
		diff = -diff
	}
	return diff <= 8*257
}

func colorNear(got, want uint8) bool {
	diff := int(got) - int(want)
	if diff < 0 {
		diff = -diff
	}
	return diff <= 20
}
