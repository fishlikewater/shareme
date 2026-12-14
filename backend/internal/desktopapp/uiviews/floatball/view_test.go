package floatball

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

// TestCaptureFloatballEvidence 仅在 CWF_CAPTURE_EVIDENCE=1 时运行，把浮球
// 各状态渲染为 PNG 供任务证据归档（CWF_CAPTURE_DIR 指定输出目录）。
func TestCaptureFloatballEvidence(t *testing.T) {
	if os.Getenv("CWF_CAPTURE_EVIDENCE") != "1" {
		t.Skip("evidence capture disabled")
	}
	dir := os.Getenv("CWF_CAPTURE_DIR")
	if dir == "" {
		t.Fatal("CWF_CAPTURE_DIR not set")
	}
	write := func(name string, width, height float32) {
		t.Helper()
		tester := ui.NewTester(View, width, height)
		defer tester.Close()
		tester.Frame()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, tester.Image()); err != nil {
			t.Fatalf("encode %s: %v", name, err)
		}
	}
	SetHooks(Hooks{OnToggleWorkbench: func() {}, BuildMenu: func(*ui.Menu) {}})
	defer SetHooks(Hooks{})

	st := resetStore(t)
	SetMode(ModeBall)
	st.Apply(api.Event{EventSeq: 1, Kind: "conversation.updated", Payload: appruntime.ConversationSnapshot{
		ConversationID: "c1", UnreadCount: 3,
	}})
	write("floatball_unread.png", 72, 72)

	st.Apply(api.Event{EventSeq: 2, Kind: "transfer.updated", Payload: appruntime.TransferSnapshot{
		TransferID: "t1", Active: true, FileSize: 100, BytesTransferred: 64, ProgressPercent: 64,
	}})
	write("floatball_transfer.png", 72, 72)

	st.Apply(api.Event{EventSeq: 3, Kind: "transfer.updated", Payload: appruntime.TransferSnapshot{
		TransferID: "t1", Active: false, ProgressPercent: 64,
	}})
	st.Apply(api.Event{EventSeq: 4, Kind: "conversation.updated", Payload: appruntime.ConversationSnapshot{
		ConversationID: "c1", UnreadCount: 0,
	}})
	st.Apply(api.Event{EventSeq: 5, Kind: "peer.updated", Payload: appruntime.PeerSnapshot{
		DeviceID: "p1", Online: true,
	}})
	write("floatball_online.png", 72, 72)

	SetMode(ModeVBar)
	write("floatball_bar.png", 12, 72)
	SetMode(ModeBall)
}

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
	if tester.HasText("42%") || tester.HasExactText("传输") {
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
	if tester.HasExactText("未读") || tester.HasExactText("空闲") {
		t.Fatalf("bar mode must hide center label, texts=%q", tester.Texts())
	}
	defer SetMode(ModeBall)
}

// v3 球面 radial-gradient 高光：mygo 无渐变，用叠层白圆近似。左上高光区
// 应明显亮于右下基底，否则叠层没有生效。
func TestBallSheenLayersBrightenTopLeft(t *testing.T) {
	resetStore(t)
	SetMode(ModeBall)
	SetHooks(Hooks{OnToggleWorkbench: func() {}, BuildMenu: func(*ui.Menu) {}})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(View, 72, 72)
	defer tester.Close()

	img := tester.Image()
	sheenR, _, _, _ := img.At(22, 20).RGBA()
	baseR, _, _, _ := img.At(55, 55).RGBA()
	if sheenR>>8 <= baseR>>8+20 {
		t.Fatalf("sheen highlight too weak: top-left r=%d base r=%d", sheenR>>8, baseR>>8)
	}
}

// 传输进度环用 12 个刻度近似 conic-gradient：42% 时前 5 个刻度亮白、
// 其余保持 16% 白暗态。
func TestTransferProgressTicksReflectPercent(t *testing.T) {
	st := resetStore(t)
	SetMode(ModeBall)
	SetHooks(Hooks{OnToggleWorkbench: func() {}, BuildMenu: func(*ui.Menu) {}})
	defer SetHooks(Hooks{})

	st.Apply(api.Event{EventSeq: 1, Kind: "transfer.updated", Payload: appruntime.TransferSnapshot{
		TransferID: "t1", Active: true, FileSize: 100, BytesTransferred: 42, ProgressPercent: 42,
	}})
	tester := ui.NewTester(View, 72, 72)
	defer tester.Close()
	if _, ok := tester.Find("传输进度"); !ok {
		t.Fatalf("transfer ring missing, texts=%q", tester.Texts())
	}

	img := tester.Image()
	litR, _, _, _ := img.At(36, 8).RGBA()  // 刻度 0（顶部）：42% 已点亮
	dimR, _, _, _ := img.At(36, 64).RGBA() // 刻度 6（底部）：仍未点亮
	if litR>>8 < 200 {
		t.Fatalf("lit tick r=%d, want near white", litR>>8)
	}
	if dimR>>8 > 120 {
		t.Fatalf("dim tick r=%d, want translucent white over teal", dimR>>8)
	}

	st.Apply(api.Event{EventSeq: 2, Kind: "transfer.updated", Payload: appruntime.TransferSnapshot{
		TransferID: "t1", Active: false, ProgressPercent: 42,
	}})
	tester.Frame()
	img = tester.Image()
	offR, _, _, _ := img.At(36, 8).RGBA()
	if offR>>8 > 120 {
		t.Fatalf("ring still lit after transfer end, r=%d", offR>>8)
	}
}

// v3 状态点/角标外圈 2px ring：点环为深蓝 rgba(22,57,148,.55)，角标环为
// teal rgba(15,118,110,.55)。逐像素取样证明 ring 层真实渲染。
func TestStatusDotRingPixels(t *testing.T) {
	resetStore(t)
	SetMode(ModeBall)
	SetHooks(Hooks{OnToggleWorkbench: func() {}, BuildMenu: func(*ui.Menu) {}})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(View, 72, 72)
	defer tester.Close()
	if _, ok := tester.Find("连接状态"); !ok {
		t.Fatalf("status dot missing")
	}

	// 点体位于 right 12/top 12，环带覆盖 y 10..12：取 (55,11) 落在环带内。
	img := tester.Image()
	r, g, b, _ := img.At(55, 11).RGBA()
	if !colorNear(uint8(g>>8), 84) || !colorNear(uint8(b>>8), 131) {
		t.Fatalf("dot ring pixel = %d,%d,%d, want dark-blue ring blend", r>>8, g>>8, b>>8)
	}
}

// v3 file-drop-target-active：拖入文件时显示 3px 70% 白环，移出后复位。
func TestFileOverShowsDropRing(t *testing.T) {
	resetStore(t)
	SetMode(ModeBall)
	SetHooks(Hooks{
		OnToggleWorkbench: func() {},
		BuildMenu:         func(*ui.Menu) {},
		OnFileDragOver:    func(bool) {},
		OnFileDrop:        func([]string) {},
	})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(View, 72, 72)
	defer tester.Close()

	baseR, _, _, _ := tester.Image().At(36, 1).RGBA()
	if !tester.DragFiles(ui.Point{X: 36, Y: 36}) {
		t.Fatalf("drag files over ball: not taken")
	}
	tester.Frame()
	overR, _, _, _ := tester.Image().At(36, 1).RGBA()
	if overR>>8 < 150 {
		t.Fatalf("drop ring not drawn during file drag: r=%d (base %d)", overR>>8, baseR>>8)
	}

	tester.DragFilesOut()
	tester.Frame()
	outR, _, _, _ := tester.Image().At(36, 1).RGBA()
	if outR>>8 > 100 {
		t.Fatalf("drop ring still drawn after drag out: r=%d", outR>>8)
	}
}

// v3 hover：inset 0 0 0 2px 白环。指针悬停后球体上缘应提亮。
func TestBallHoverShowsRing(t *testing.T) {
	resetStore(t)
	SetMode(ModeBall)
	SetHooks(Hooks{OnToggleWorkbench: func() {}, BuildMenu: func(*ui.Menu) {}})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(View, 72, 72)
	defer tester.Close()

	beforeR, _, _, _ := tester.Image().At(36, 1).RGBA()
	tester.MoveTo(ui.Point{X: 36, Y: 36})
	tester.Frame()
	afterR, _, _, _ := tester.Image().At(36, 1).RGBA()
	if afterR>>8 <= beforeR>>8+40 {
		t.Fatalf("hover ring not drawn: before r=%d after r=%d", beforeR>>8, afterR>>8)
	}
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
