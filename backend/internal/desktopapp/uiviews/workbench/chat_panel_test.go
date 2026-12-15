package workbench

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

func chatSnapshot() appruntime.BootstrapSnapshot {
	now := time.Now()
	outgoingAt := now.Add(-2 * time.Minute).Format(time.RFC3339)
	incomingAt := now.Add(-1 * time.Minute).Format(time.RFC3339)
	return appruntime.BootstrapSnapshot{
		LocalDeviceName: "本机",
		Peers: []appruntime.PeerSnapshot{
			{DeviceID: "peer-1", DeviceName: "办公室副机", Trusted: true, Reachable: true, Online: true},
		},
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "conv-a", PeerDeviceID: "peer-1", PeerDeviceName: "办公室副机", Name: "项目 A", UpdatedAt: now.Format(time.RFC3339)},
		},
		Messages: []appruntime.MessageSnapshot{
			{MessageID: "m1", ConversationID: "conv-a", Direction: "outgoing", Kind: "text", Body: "我发的", Status: "sent", CreatedAt: outgoingAt},
			{MessageID: "m2", ConversationID: "conv-a", Direction: "incoming", Kind: "text", Body: "收到的", Status: "sent", CreatedAt: incomingAt},
		},
	}
}

func openChatWindow(st *store.Store, convID string, hasMore bool) {
	st.SetChatWindow(store.ChatWindow{
		ConversationID: convID,
		OlderMessages:  nil,
		HasMore:        hasMore,
		NextCursor:     cursorFor(hasMore),
	})
}

func cursorFor(hasMore bool) string {
	if hasMore {
		return "cur-1"
	}
	return ""
}

func countNodesContaining(tester *ui.Tester, substr string) int {
	count := 0
	for _, text := range tester.Texts() {
		if strings.Contains(text, substr) {
			count++
		}
	}
	return count
}

func setupChat(t *testing.T) (*ui.Tester, *store.Store) {
	t.Helper()
	st := resetWorkbench(t, chatSnapshot())
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", false)
	tester := ui.NewTester(View, 1360, 900)
	t.Cleanup(tester.Close)
	return tester, st
}

func TestChatPanelWithoutSelectionShowsEmptyState(t *testing.T) {
	resetWorkbench(t, chatSnapshot())
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if !tester.HasText("选择一个设备开始聊天") {
		t.Fatalf("empty state title missing, texts=%q", tester.Texts())
	}
	if !tester.HasText("从左侧选择设备，完成配对后即可互传文字与文件。") {
		t.Fatalf("empty state copy missing, texts=%q", tester.Texts())
	}
	if tester.HasText("面板待迁移（Phase 3.2–3.5）") {
		t.Fatalf("legacy placeholder must be removed")
	}
	if tester.HasText("还没有消息，先发一条试试看。") {
		t.Fatalf("chat panel must not show without selection")
	}
}

func TestChatPanelShowsBubblesAndMeta(t *testing.T) {
	tester, _ := setupChat(t)
	sn := chatSnapshot()

	outgoingMeta := FormatChatTime(sn.Messages[0].CreatedAt) + " · 已发送"
	incomingMeta := FormatChatTime(sn.Messages[1].CreatedAt)

	if !tester.HasText("我发的") || !tester.HasText("收到的") {
		t.Fatalf("bubble bodies missing, texts=%q", tester.Texts())
	}
	// 会话 label 出现在两处：会话行与聊天头部；头部缺失时计数降为 1。
	// 行「···」按钮的 a11y 名「项目 A 操作」也含该子串，故按精确文本计数。
	labelNodes := 0
	for _, text := range tester.Texts() {
		if text == "项目 A" {
			labelNodes++
		}
	}
	if labelNodes != 2 {
		t.Fatalf("conversation label must show in session row and chat header, got %d nodes, texts=%q", labelNodes, tester.Texts())
	}
	if !hasExactText(tester, outgoingMeta) {
		t.Fatalf("outgoing meta %q missing, texts=%q", outgoingMeta, tester.Texts())
	}
	if !hasExactText(tester, incomingMeta) {
		t.Fatalf("incoming meta %q missing, texts=%q", incomingMeta, tester.Texts())
	}
	if got := countNodesContaining(tester, "· 已发送"); got != 1 {
		t.Fatalf("only outgoing bubbles carry state, got %d nodes", got)
	}
}

func TestChatPanelEmptyState(t *testing.T) {
	st := resetWorkbench(t, appruntime.BootstrapSnapshot{LocalDeviceName: "本机", Peers: chatSnapshot().Peers, Conversations: chatSnapshot().Conversations})
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", false)
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if !tester.HasText("还没有消息，先发一条试试看。") {
		t.Fatalf("empty state missing, texts=%q", tester.Texts())
	}
}

func TestChatPanelHeaderShowsPeerStatusDot(t *testing.T) {
	tester, _ := setupChat(t)

	// v3 语义：状态点作为软底头像右下角标，旧「●」字形不再出现。
	if _, ok := tester.Find("会话头像"); !ok {
		t.Fatalf("chat header avatar missing, texts=%q", tester.Texts())
	}
	if got := countNodesContaining(tester, "●"); got != 0 {
		t.Fatalf("legacy glyph dot must be replaced by avatar corner dot, got %d, texts=%q", got, tester.Texts())
	}
}

func TestChatPanelHeaderMatchesV3Style(t *testing.T) {
	tester, st := setupChat(t)

	if tester.HasText("聊天（文本/文件/搜索/管理/重命名）") {
		t.Fatalf("dev placeholder must be removed, texts=%q", tester.Texts())
	}
	if hasExactText(tester, "重命名") {
		t.Fatalf("header text rename button must be removed, texts=%q", tester.Texts())
	}
	for _, badge := range []string{"已信任", "可连接"} {
		if !hasExactText(tester, badge) {
			t.Fatalf("peer badge %q missing, texts=%q", badge, tester.Texts())
		}
	}

	// 对端状态变化后徽标随之切换（独立 Show 条件驱动）。
	sn := chatSnapshot()
	sn.Peers[0].Trusted = false
	sn.Peers[0].Reachable = false
	st.Init(sn, 0)
	tester.Frame()
	for _, badge := range []string{"未信任", "连接受限"} {
		if !hasExactText(tester, badge) {
			t.Fatalf("peer badge %q missing after state change, texts=%q", badge, tester.Texts())
		}
	}
	if hasExactText(tester, "已信任") || hasExactText(tester, "可连接") {
		t.Fatalf("stale badges must disappear, texts=%q", tester.Texts())
	}

	// 图标按钮经 a11y 名可达，并保持原有开合语义。
	if err := tester.Click("搜索"); err != nil {
		t.Fatalf("icon search button not clickable: %v", err)
	}
	tester.Frame()
	if !SearchOpenSignal().Get() {
		t.Fatalf("icon search button must open search")
	}
	if err := tester.Click("关闭搜索"); err != nil {
		t.Fatalf("icon close-search button not clickable: %v", err)
	}
	tester.Frame()
	if err := tester.Click("批量管理"); err != nil {
		t.Fatalf("icon batch button not clickable: %v", err)
	}
	tester.Frame()
	if !selectionMode.Get() {
		t.Fatalf("icon batch button must enter selection mode")
	}
	if err := tester.Click("退出批量管理"); err != nil {
		t.Fatalf("icon exit-batch button not clickable: %v", err)
	}
	tester.Frame()
	if selectionMode.Get() {
		t.Fatalf("icon exit-batch must leave selection mode")
	}
}

// TestChatHeaderCompactSingleLine 锁定用户反馈的单行状态条：
// 头部高度 ≤44（v3 两行布局约 66-72 会失败）、头像 28×28、
// 徽标与设备名副文案与头像同一垂直中心线。
func TestChatHeaderCompactSingleLine(t *testing.T) {
	tester, _ := setupChat(t)

	header, ok := tester.Find("聊天头部")
	if !ok {
		t.Fatalf("chat header rect missing, texts=%q", tester.Texts())
	}
	if header.H > 44 || header.H < 36 {
		t.Fatalf("chat header height = %.1f, want compact single-line ~40 (<=44)", header.H)
	}
	avatar, ok := tester.Find("会话头像")
	if !ok {
		t.Fatalf("header avatar missing, texts=%q", tester.Texts())
	}
	if avatar.W != 28 || avatar.H != 28 {
		t.Fatalf("header avatar = %.1fx%.1f, want 28x28", avatar.W, avatar.H)
	}
	center := func(r ui.Rect) float32 { return r.Y + r.H/2 }
	for _, label := range []string{"已信任", "办公室副机"} {
		rect, ok := tester.Find(label)
		if !ok {
			t.Fatalf("header element %q missing, texts=%q", label, tester.Texts())
		}
		if d := center(rect) - center(avatar); d > 2 || d < -2 {
			t.Fatalf("%q center offset %.1f from avatar center, want one line", label, d)
		}
	}
}

// TestChatHeaderHidesDuplicateDeviceName 未改名会话的标题即设备名：
// 副文案必须省略，「办公室副机」只剩侧栏行与头部标题两处（重复渲染会增至 3）。
func TestChatHeaderHidesDuplicateDeviceName(t *testing.T) {
	sn := chatSnapshot()
	sn.Conversations[0].Name = "办公室副机"
	st := resetWorkbench(t, sn)
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", false)
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if got := exactTextCount(tester, "办公室副机"); got != 2 {
		t.Fatalf("duplicate device name must be omitted, count = %d, texts=%q", got, tester.Texts())
	}
}

func TestChatPanelLoadOlderButton(t *testing.T) {
	st := resetWorkbench(t, chatSnapshot())
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", true)
	loads := 0
	SetHooks(Hooks{OnLoadOlder: func() { loads++ }})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if !tester.HasText("加载更早消息") {
		t.Fatalf("load older button missing, texts=%q", tester.Texts())
	}
	if !tester.HasText("继续上滑可加载更早消息") {
		t.Fatalf("has-more status missing, texts=%q", tester.Texts())
	}
	if err := tester.Click("加载更早消息"); err != nil {
		t.Fatalf("click load older: %v", err)
	}
	if loads != 1 {
		t.Fatalf("OnLoadOlder calls = %d, want 1", loads)
	}

	openChatWindow(st, "conv-a", false)
	tester.Frame()
	if tester.HasText("加载更早消息") {
		t.Fatalf("button must hide when no more history, texts=%q", tester.Texts())
	}
	if !tester.HasText("已显示全部历史消息") {
		t.Fatalf("all-loaded status missing, texts=%q", tester.Texts())
	}
}

func TestChatPanelSendFlow(t *testing.T) {
	resetWorkbench(t, chatSnapshot())
	SetSelectedConversationID("conv-a")
	store.Default().SetChatWindow(store.ChatWindow{ConversationID: "conv-a"})
	var sentConv, sentBody string
	SetHooks(Hooks{OnSendText: func(convID, body string) { sentConv, sentBody = convID, body }})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	SetComposerDraft("你好 world")
	tester.Frame()
	if err := tester.Click("发送"); err != nil {
		t.Fatalf("click send: %v", err)
	}
	if sentConv != "conv-a" || sentBody != "你好 world" {
		t.Fatalf("OnSendText = (%q,%q)", sentConv, sentBody)
	}
	if !ComposerSendingSignal().Get() {
		t.Fatalf("sending flag must be set while in flight")
	}
	if got := ComposerDraftSignal().Get(); got != "你好 world" {
		t.Fatalf("draft must stay until result, got %q", got)
	}

	NotifySendResult("conv-a", false, "发送失败")
	tester.Frame()
	if ComposerSendingSignal().Get() {
		t.Fatalf("sending flag must clear on result")
	}
	if got := ComposerDraftSignal().Get(); got != "你好 world" {
		t.Fatalf("failed send must keep draft, got %q", got)
	}
	if !tester.HasText("发送失败") {
		t.Fatalf("send error line missing, texts=%q", tester.Texts())
	}

	NotifySendResult("conv-a", true, "")
	tester.Frame()
	if got := ComposerDraftSignal().Get(); got != "" {
		t.Fatalf("successful send must clear draft, got %q", got)
	}
	if tester.HasText("发送失败") {
		t.Fatalf("send error line must clear on success, texts=%q", tester.Texts())
	}
}

func TestChatPanelSendBlockedWhileInFlight(t *testing.T) {
	resetWorkbench(t, chatSnapshot())
	SetSelectedConversationID("conv-a")
	store.Default().SetChatWindow(store.ChatWindow{ConversationID: "conv-a"})
	calls := 0
	SetHooks(Hooks{OnSendText: func(convID, body string) { calls++ }})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	SetComposerDraft("第一条")
	tester.Frame()
	submitChat()
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	// 发送在飞时输入框只读：期间键入不得进入草稿（否则成功后清草稿会吞输入）
	if err := tester.Focus("输入消息，Enter 发送"); err != nil {
		t.Fatalf("text input not focusable: %v", err)
	}
	tester.Type(" more")
	if got := ComposerDraftSignal().Get(); got != "第一条" {
		t.Fatalf("draft changed while sending (ReadOnly expected), got %q", got)
	}
	// 在飞期间按钮已被 AccessDisabled 拦截，此处直接触发提交函数验证守卫
	submitChat()
	submitChat()
	if calls != 1 {
		t.Fatalf("duplicate submits while in flight = %d, want 1", calls)
	}

	NotifySendResult("conv-a", true, "")
	if ComposerSendingSignal().Get() {
		t.Fatalf("sending flag must clear on result")
	}
	SetComposerDraft("第二条")
	tester.Frame()
	submitChat()
	if calls != 2 {
		t.Fatalf("calls after result = %d, want 2", calls)
	}
}

func TestChatPanelSendResultScopedToConversation(t *testing.T) {
	resetWorkbench(t, chatSnapshot())
	SetSelectedConversationID("conv-a")
	store.Default().SetChatWindow(store.ChatWindow{ConversationID: "conv-a"})
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	SetComposerDraft("草稿")
	tester.Frame()

	// 串会话失败结果：不得显示错误、不得动草稿
	NotifySendResult("conv-b", false, "发送失败")
	tester.Frame()
	if tester.HasText("发送失败") {
		t.Fatalf("foreign conversation error must not show, texts=%q", tester.Texts())
	}
	if got := ComposerDraftSignal().Get(); got != "草稿" {
		t.Fatalf("foreign conversation result must not touch draft, got %q", got)
	}

	// 串会话成功结果：不得清空当前草稿
	NotifySendResult("conv-b", true, "")
	if got := ComposerDraftSignal().Get(); got != "草稿" {
		t.Fatalf("foreign success must not clear draft, got %q", got)
	}

	// 本会话失败结果：显示错误并保留草稿
	NotifySendResult("conv-a", false, "发送失败")
	tester.Frame()
	if !tester.HasText("发送失败") {
		t.Fatalf("own conversation error missing, texts=%q", tester.Texts())
	}

	// 切换会话清空错误行
	selectSessionByID("conv-b")
	tester.Frame()
	if got := ComposerErrorSignal().Get(); got != "" {
		t.Fatalf("conversation switch must clear composer error, got %q", got)
	}
	if tester.HasText("发送失败") {
		t.Fatalf("error line must disappear after switch, texts=%q", tester.Texts())
	}
}

func TestChatPanelRealtimeUpsertAppears(t *testing.T) {
	tester, st := setupChat(t)

	st.UpsertMessage(appruntime.MessageSnapshot{
		MessageID: "m3", ConversationID: "conv-a", Direction: "incoming", Kind: "text",
		Body: "实时到达", Status: "sent", CreatedAt: time.Now().Format(time.RFC3339),
	})
	tester.Frame()
	if !tester.HasText("实时到达") {
		t.Fatalf("upserted message missing, texts=%q", tester.Texts())
	}
}

func TestChatPanelStatusLine(t *testing.T) {
	st := resetWorkbench(t, chatSnapshot())
	SetSelectedConversationID("conv-a")
	st.SetChatWindow(store.ChatWindow{ConversationID: "conv-a", Loading: true})
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if !tester.HasText("正在加载更早消息...") {
		t.Fatalf("loading status missing, texts=%q", tester.Texts())
	}
	if tester.HasText("还没有消息，先发一条试试看。") {
		t.Fatalf("empty state must not show while loading")
	}

	st.SetChatWindow(store.ChatWindow{ConversationID: "conv-a", Error: "加载历史消息失败"})
	tester.Frame()
	if !tester.HasText("加载历史消息失败") {
		t.Fatalf("error status missing, texts=%q", tester.Texts())
	}
}

func TestChatPanelEnterSubmitsDraft(t *testing.T) {
	resetWorkbench(t, chatSnapshot())
	SetSelectedConversationID("conv-a")
	store.Default().SetChatWindow(store.ChatWindow{ConversationID: "conv-a"})
	var sentBody string
	SetHooks(Hooks{OnSendText: func(convID, body string) { sentBody = body }})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()
	if err := tester.Focus("输入消息，Enter 发送"); err != nil {
		t.Fatalf("text input not focusable by placeholder: %v", err)
	}
	tester.Type("enter send")
	tester.Key(0, ui.KeyEnter)
	if sentBody != "enter send" {
		t.Fatalf("Enter submit body = %q", sentBody)
	}
}

func TestChatPanelMultiLineBodyNotClamped(t *testing.T) {
	body := "第一行\n第二行\n第三行\n第四行\n第五行"
	sn := chatSnapshot()
	sn.Messages = append(sn.Messages, appruntime.MessageSnapshot{
		MessageID: "m9", ConversationID: "conv-a", Direction: "incoming", Kind: "text",
		Body: body, Status: "sent", CreatedAt: time.Now().Format(time.RFC3339),
	})
	st := resetWorkbench(t, sn)
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", false)
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if !hasExactText(tester, body) {
		t.Fatalf("multi-line body must render in full (v3 pre-wrap, no clamp), texts=%q", tester.Texts())
	}
}

func fileChatSnapshot() appruntime.BootstrapSnapshot {
	now := time.Now()
	at := func(minutesAgo int) string {
		return now.Add(-time.Duration(minutesAgo) * time.Minute).Format(time.RFC3339)
	}
	etaShort := int64(2)
	etaDone := int64(9)
	etaFailed := int64(5)
	return appruntime.BootstrapSnapshot{
		LocalDeviceName: "本机",
		Peers: []appruntime.PeerSnapshot{
			{DeviceID: "peer-1", DeviceName: "办公室副机", Trusted: true, Reachable: true, Online: true},
		},
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "conv-a", PeerDeviceID: "peer-1", PeerDeviceName: "办公室副机", Name: "项目 A", UpdatedAt: at(1)},
		},
		Messages: []appruntime.MessageSnapshot{
			{MessageID: "mf1", ConversationID: "conv-a", Direction: "outgoing", Kind: "file", Body: "演示文档.pdf", Status: "sent", CreatedAt: at(6), FilePath: "/documents/演示文档.pdf", FileExists: true},
			{MessageID: "mf2", ConversationID: "conv-a", Direction: "incoming", Kind: "file", Body: "照片.jpg", Status: "sent", CreatedAt: at(5), FilePath: "/downloads/照片.jpg", FileExists: true},
			{MessageID: "mf3", ConversationID: "conv-a", Direction: "outgoing", Kind: "file", Body: "视频.mp4", Status: "sending", CreatedAt: at(4)},
			{MessageID: "mf4", ConversationID: "conv-a", Direction: "outgoing", Kind: "file", Body: "失败.bin", Status: "failed", CreatedAt: at(3)},
			{MessageID: "mf5", ConversationID: "conv-a", Direction: "incoming", Kind: "file", Body: "已删除.txt", Status: "sent", CreatedAt: at(2), FilePath: "/downloads/已删除.txt", FileExists: false},
			{MessageID: "mf6", ConversationID: "conv-a", Direction: "outgoing", Kind: "file", Body: "零遥测.bin", Status: "sending", CreatedAt: at(1)},
			{MessageID: "mf7", ConversationID: "conv-a", Direction: "incoming", Kind: "file", Body: "缺失回执.pdf", Status: "sent", CreatedAt: at(1), FilePath: "/downloads/缺失回执.pdf", FileExists: false},
			{MessageID: "mt1", ConversationID: "conv-a", Direction: "incoming", Kind: "text", Body: "普通文本", Status: "sent", CreatedAt: at(1)},
		},
		Transfers: []appruntime.TransferSnapshot{
			{TransferID: "t1", MessageID: "mf1", FileName: "演示文档.pdf", FileSize: 1024, State: "done", Direction: "outgoing", BytesTransferred: 1024, ProgressPercent: 100, EtaSeconds: &etaDone},
			{TransferID: "t2", MessageID: "mf2", FileName: "照片.jpg", FileSize: 2048, State: "received", Direction: "incoming", BytesTransferred: 2048},
			{TransferID: "t3", MessageID: "mf3", FileName: "视频.mp4", FileSize: 1000, State: "sending", Direction: "outgoing", BytesTransferred: 500, RateBytesPerSec: 1024, EtaSeconds: &etaShort, Active: true},
			{TransferID: "t4", MessageID: "mf4", FileName: "失败.bin", FileSize: 4096, State: "failed", Direction: "outgoing", BytesTransferred: 1000, EtaSeconds: &etaFailed},
			{TransferID: "t6", MessageID: "mf6", FileName: "零遥测.bin", FileSize: 4096, State: "sending", Direction: "outgoing", Active: true},
			{TransferID: "t7", MessageID: "mf7", FileName: "缺失回执.pdf", FileSize: 512, State: "received", Direction: "incoming", BytesTransferred: 512, Active: true},
		},
	}
}

func setupFileChat(t *testing.T) *ui.Tester {
	t.Helper()
	st := resetWorkbench(t, fileChatSnapshot())
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", false)
	tester := ui.NewTester(View, 1360, 900)
	t.Cleanup(tester.Close)
	return tester
}

func TestFileCardsRenderStates(t *testing.T) {
	tester := setupFileChat(t)

	for _, name := range []string{"演示文档.pdf", "照片.jpg", "视频.mp4", "失败.bin", "已删除.txt"} {
		if !tester.HasText(name) {
			t.Fatalf("file card title %q missing, texts=%q", name, tester.Texts())
		}
	}
	wantStates := map[string]int{"已完成": 1, "已接收": 3, "传输中": 2, "传输失败": 1}
	for stateLabel, want := range wantStates {
		if got := countExactText(tester, stateLabel); got != want {
			t.Fatalf("state %q count = %d, want %d, texts=%q", stateLabel, got, want, tester.Texts())
		}
	}
	if !tester.HasText("普通文本") {
		t.Fatalf("text bubble regression, texts=%q", tester.Texts())
	}
	if hasExactText(tester, "[文件] 演示文档.pdf") {
		t.Fatalf("file message must render card title, not text placeholder")
	}
}

func fileRevealMenuLabel() string {
	switch runtime.GOOS {
	case "windows":
		return "在文件资源管理器中打开"
	case "darwin":
		return "在访达中显示"
	default:
		return "在文件管理器中打开"
	}
}

// TestFileMessageContextMenuRevealsInFileManager 锁定文件消息右键菜单：
// 接收方与发送方文件气泡只要本地文件存在，都可按平台文案在文件管理器中打开。
func TestFileMessageContextMenuRevealsInFileManager(t *testing.T) {
	tester := setupFileChat(t)
	var revealed []string
	SetHooks(Hooks{OnRevealInExplorer: func(path string) { revealed = append(revealed, path) }})
	defer SetHooks(Hooks{})
	label := fileRevealMenuLabel()

	// 接收方：打开下载落地文件。
	rightClickLabel(t, tester, "照片.jpg")
	if !hasExactText(tester, label) {
		t.Fatalf("file context menu item %q missing, texts=%q", label, tester.Texts())
	}
	if err := tester.Click(label); err != nil {
		t.Fatalf("click reveal item: %v", err)
	}
	tester.Frame()
	if len(revealed) != 1 || revealed[0] != "/downloads/照片.jpg" {
		t.Fatalf("OnRevealInExplorer = %v, want [/downloads/照片.jpg]", revealed)
	}
	if hasExactText(tester, label) {
		t.Fatalf("menu must close after choosing reveal, texts=%q", tester.Texts())
	}

	// 发送方：打开发送时的本地源文件。
	rightClickLabel(t, tester, "演示文档.pdf")
	if !hasExactText(tester, label) {
		t.Fatalf("outgoing file context menu item %q missing, texts=%q", label, tester.Texts())
	}
	if err := tester.Click(label); err != nil {
		t.Fatalf("click reveal item for outgoing file: %v", err)
	}
	tester.Frame()
	if len(revealed) != 2 || revealed[1] != "/documents/演示文档.pdf" {
		t.Fatalf("OnRevealInExplorer = %v, want outgoing source path", revealed)
	}
	if hasExactText(tester, label) {
		t.Fatalf("menu must close after choosing reveal, texts=%q", tester.Texts())
	}
}

// TestFileMessageContextMenuHiddenWhenUnavailable 文件已移除或无本地
// 路径时不出现「打开位置」菜单。
func TestFileMessageContextMenuHiddenWhenUnavailable(t *testing.T) {
	tester := setupFileChat(t)

	rightClickLabel(t, tester, "已删除.txt")
	if _, ok := tester.Find("上下文菜单"); ok {
		t.Fatalf("no context menu must open for removed file, texts=%q", tester.Texts())
	}
	closeContextMenu()
	tester.Frame()

	// 出站文件没有记录源路径（如发送中）时同样不提供。
	rightClickLabel(t, tester, "视频.mp4")
	if _, ok := tester.Find("上下文菜单"); ok {
		t.Fatalf("no context menu must open for file without local path, texts=%q", tester.Texts())
	}
}

func TestFileCardProgressTelemetry(t *testing.T) {
	tester := setupFileChat(t)

	if !hasExactText(tester, "50%") {
		t.Fatalf("in-flight percent 50%% missing, texts=%q", tester.Texts())
	}
	if !hasExactText(tester, "500 B / 1000 B") {
		t.Fatalf("progress ratio missing, texts=%q", tester.Texts())
	}
	if !hasExactText(tester, "速率 1 KB/s") {
		t.Fatalf("rate label missing, texts=%q", tester.Texts())
	}
	if !hasExactText(tester, "预计 2 秒") {
		t.Fatalf("eta label missing, texts=%q", tester.Texts())
	}
	if !hasExactText(tester, "1 KB / 1 KB") {
		t.Fatalf("done ratio missing, texts=%q", tester.Texts())
	}
	if !hasExactText(tester, "2 KB / 2 KB") {
		t.Fatalf("received ratio missing, texts=%q", tester.Texts())
	}
	if !hasExactText(tester, "1000 B / 4 KB") {
		t.Fatalf("failed ratio missing, texts=%q", tester.Texts())
	}
	if hasExactText(tester, "预计 9 秒") || hasExactText(tester, "预计 5 秒") {
		t.Fatalf("terminal cards must hide eta, texts=%q", tester.Texts())
	}
	if hasExactText(tester, "100%") {
		t.Fatalf("terminal cards must hide in-card percent, texts=%q", tester.Texts())
	}
	if hasExactText(tester, "0%") {
		t.Fatalf("cards without telemetry must not fake 0%%, texts=%q", tester.Texts())
	}
	// Active 但零遥测：不得出现 0 B / 0 B 比例；缺失文件即使带 transfer 也不得出现比例
	if hasExactText(tester, "0 B / 4 KB") {
		t.Fatalf("active card without telemetry must not fake ratio, texts=%q", tester.Texts())
	}
	if hasExactText(tester, "512 B / 512 B") {
		t.Fatalf("missing-file card must hide ratio even with received transfer, texts=%q", tester.Texts())
	}
	if !tester.HasText("零遥测.bin") {
		t.Fatalf("zero-telemetry card missing, texts=%q", tester.Texts())
	}
	// missing 文件即便带 Active transfer 也不得有进度条：唯一百分比文本必须是进行中卡的 50%
	percentNodes := 0
	for _, text := range tester.Texts() {
		if strings.HasSuffix(text, "%") {
			percentNodes++
			if text != "50%" {
				t.Fatalf("unexpected percent text %q (missing card must hide progress)", text)
			}
		}
	}
	if percentNodes != 1 {
		t.Fatalf("percent nodes = %d, want 1 (only the in-flight card)", percentNodes)
	}
}

func TestFileCardMissingState(t *testing.T) {
	tester := setupFileChat(t)

	if got := countNodesContaining(tester, "文件已移除"); got != 2 {
		t.Fatalf("missing label must appear twice (已删除.txt, 缺失回执.pdf), got %d, texts=%q", got, tester.Texts())
	}
	if got := countExactText(tester, "接收"); got != 3 {
		t.Fatalf("incoming file direction labels = %d, want 3 (照片.jpg, 已删除.txt, 缺失回执.pdf)", got)
	}
}

func countExactText(tester *ui.Tester, want string) int {
	count := 0
	for _, text := range tester.Texts() {
		if text == want {
			count++
		}
	}
	return count
}

// countAccessNamed 按无障碍名统计元素数（图标按钮无文本节点，用名字断言）。
func countAccessNamed(tester *ui.Tester, name string) int {
	count := 0
	for _, an := range tester.AccessAll() {
		if an.Name == name {
			count++
		}
	}
	return count
}

// countDarkPixels 统计矩形内深色像素（<200），用于证明图标显隐。
func countDarkPixels(tester *ui.Tester, rect ui.Rect) int {
	img := tester.Image()
	count := 0
	for y := int(rect.Y); y < int(rect.Y+rect.H); y++ {
		for x := int(rect.X); x < int(rect.X+rect.W); x++ {
			r, _, _, _ := img.At(x, y).RGBA()
			if r>>8 < 200 {
				count++
			}
		}
	}
	return count
}

func TestChatBubbleCopyWritesClipboardAndShowsTip(t *testing.T) {
	tester, st := setupChat(t)

	if got := countAccessNamed(tester, "复制消息文本"); got != 2 {
		t.Fatalf("copy buttons = %d, want 2 (one per text bubble)", got)
	}
	if got := countAccessNamed(tester, "删除消息"); got != 2 {
		t.Fatalf("delete buttons = %d, want 2", got)
	}
	if tester.HasText("已复制") {
		t.Fatalf("tip must not show before copy, texts=%q", tester.Texts())
	}

	if err := tester.Click("复制消息文本"); err != nil {
		t.Fatalf("click copy: %v", err)
	}
	// 剪贴板写入经粘贴回读验证（Cmd+V 为平台快捷键：Windows=Ctrl）
	if err := tester.Focus("输入消息，Enter 发送"); err != nil {
		t.Fatalf("focus composer: %v", err)
	}
	tester.Key(ui.Cmd, ui.KeyV)
	if got := ComposerDraftSignal().Get(); got != "我发的" {
		t.Fatalf("clipboard paste = %q, want outgoing body 我发的", got)
	}
	SetComposerDraft("")

	if got := countExactText(tester, "已复制"); got != 1 {
		t.Fatalf("copied tip nodes = %d, want 1, texts=%q", got, tester.Texts())
	}

	// 过期等价验证：把提示时间拨回窗口外，Version tick 后提示消失
	st.SetCopiedMessage("m1", time.Now().Add(-2*time.Second))
	tester.Frame()
	if tester.HasText("已复制") {
		t.Fatalf("tip must expire after tick, texts=%q", tester.Texts())
	}
}

func TestChatBubbleDeleteInvokesHookAndClearsError(t *testing.T) {
	tester, st := setupChat(t)
	deleted := make([]string, 0, 1)
	SetHooks(Hooks{OnDeleteMessage: func(_, messageID string) { deleted = append(deleted, messageID) }})
	defer SetHooks(Hooks{})

	// 先放一条失败行，触发删除时清空
	NotifyDeleteResult("conv-a", errors.New("boom"))
	tester.Frame()
	if !tester.HasText("删除消息失败") {
		t.Fatalf("delete error line missing, texts=%q", tester.Texts())
	}

	if err := tester.Click("删除消息"); err != nil {
		t.Fatalf("click delete: %v", err)
	}
	if len(deleted) != 1 || deleted[0] != "m1" {
		t.Fatalf("delete hook calls = %v, want [m1]", deleted)
	}
	if tester.HasText("删除消息失败") {
		t.Fatalf("starting a delete must clear stale error, texts=%q", tester.Texts())
	}

	// 协调器成功后从 store 移除：气泡即时消失（无需等同步 tick）
	st.RemoveMessage("m1")
	tester.Frame()
	if tester.HasText("我发的") {
		t.Fatalf("deleted message must disappear, texts=%q", tester.Texts())
	}
}

func TestChatDeleteFailureShowsErrorLine(t *testing.T) {
	tester, _ := setupChat(t)

	NotifyDeleteResult("conv-a", errors.New("disk gone"))
	tester.Frame()
	if !tester.HasText("删除消息失败") {
		t.Fatalf("failure notify must show error line, texts=%q", tester.Texts())
	}
	NotifyDeleteResult("conv-a", nil)
	tester.Frame()
	if tester.HasText("删除消息失败") {
		t.Fatalf("success notify must clear error line, texts=%q", tester.Texts())
	}
}

func TestFileCardDeleteButtons(t *testing.T) {
	tester := setupFileChat(t)
	deleted := make([]string, 0, 1)
	SetHooks(Hooks{OnDeleteMessage: func(_, messageID string) { deleted = append(deleted, messageID) }})
	defer SetHooks(Hooks{})

	// 文件卡：5 张可删（mf1/mf2/mf3/mf4/mf6）+ 文本气泡 1；缺失卡 2 张清除
	if got := countAccessNamed(tester, "删除文件消息"); got != 5 {
		t.Fatalf("file delete buttons = %d, want 5, texts=%q", got, tester.Texts())
	}
	if got := countAccessNamed(tester, "删除消息"); got != 1 {
		t.Fatalf("text bubble delete buttons = %d, want 1", got)
	}
	if got := countAccessNamed(tester, "清除缺失文件"); got != 2 {
		t.Fatalf("clear buttons = %d, want 2 (missing cards)", got)
	}
	if err := tester.Click("清除缺失文件"); err != nil {
		t.Fatalf("click clear: %v", err)
	}
	if len(deleted) != 1 || deleted[0] != "mf5" {
		t.Fatalf("clear hook calls = %v, want [mf5]", deleted)
	}
}

func TestUnreadDividerRendering(t *testing.T) {
	st := resetWorkbench(t, chatSnapshot())
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", false)
	boundaryAt := time.Now().Add(-90 * time.Second).Format(time.RFC3339)
	st.SetUnreadBoundary(store.UnreadBoundary{ConversationID: "conv-a", LastReadAt: boundaryAt})

	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if got := countExactText(tester, "以下为新消息"); got != 1 {
		t.Fatalf("divider nodes = %d, want 1, texts=%q", got, tester.Texts())
	}
	// 分隔线位于「我发的」（boundary 前）与「收到的」（boundary 后）之间
	texts := tester.Texts()
	dividerAt, outgoingAt, incomingAt := -1, -1, -1
	for i, text := range texts {
		switch text {
		case "以下为新消息":
			dividerAt = i
		case "我发的":
			outgoingAt = i
		case "收到的":
			incomingAt = i
		}
	}
	if dividerAt < 0 || outgoingAt < 0 || incomingAt < 0 || !(outgoingAt < dividerAt && dividerAt < incomingAt) {
		t.Fatalf("divider position wrong: outgoing=%d divider=%d incoming=%d texts=%q", outgoingAt, dividerAt, incomingAt, texts)
	}

	// 其他会话的边界不显示分隔线
	st.SetUnreadBoundary(store.UnreadBoundary{ConversationID: "conv-b", LastReadAt: boundaryAt})
	tester.Frame()
	if tester.HasText("以下为新消息") {
		t.Fatalf("foreign conversation boundary must not show divider, texts=%q", tester.Texts())
	}

	// 标记已读成功清除边界后消失
	st.SetUnreadBoundary(store.UnreadBoundary{ConversationID: "conv-a", LastReadAt: boundaryAt})
	tester.Frame()
	if !tester.HasText("以下为新消息") {
		t.Fatalf("divider missing after boundary re-set, texts=%q", tester.Texts())
	}
	st.ClearUnreadBoundary("conv-a")
	tester.Frame()
	if tester.HasText("以下为新消息") {
		t.Fatalf("divider must disappear after boundary cleared, texts=%q", tester.Texts())
	}

	// boundary 为空或无匹配消息时不显示
	st.SetUnreadBoundary(store.UnreadBoundary{ConversationID: "conv-a"})
	tester.Frame()
	if tester.HasText("以下为新消息") {
		t.Fatalf("empty boundary must not show divider, texts=%q", tester.Texts())
	}
	st.SetUnreadBoundary(store.UnreadBoundary{ConversationID: "conv-a", LastReadAt: time.Now().Add(time.Minute).Format(time.RFC3339)})
	tester.Frame()
	if tester.HasText("以下为新消息") {
		t.Fatalf("future boundary must not show divider, texts=%q", tester.Texts())
	}
}

func TestChatCommandErrorClearsOnConversationSwitch(t *testing.T) {
	tester, _ := setupChat(t)

	NotifyDeleteResult("conv-a", errors.New("boom"))
	tester.Frame()
	if !tester.HasText("删除消息失败") {
		t.Fatalf("delete error line missing, texts=%q", tester.Texts())
	}
	selectSessionByID("conv-b")
	tester.Frame()
	if got := ChatCommandErrorSignal().Get(); got != "" {
		t.Fatalf("conversation switch must clear command error, got %q", got)
	}
	if tester.HasText("删除消息失败") {
		t.Fatalf("delete error line must disappear after switch, texts=%q", tester.Texts())
	}
}

func longChatSnapshot() appruntime.BootstrapSnapshot {
	now := time.Now()
	sn := chatSnapshot()
	sn.Messages = nil
	for i := 1; i <= 20; i++ {
		direction := "incoming"
		if i%2 == 0 {
			direction = "outgoing"
		}
		sn.Messages = append(sn.Messages, appruntime.MessageSnapshot{
			MessageID:      fmt.Sprintf("gm%02d", i),
			ConversationID: "conv-a",
			Direction:      direction,
			Kind:           "text",
			Body:           fmt.Sprintf("长消息 %02d", i),
			Status:         "sent",
			CreatedAt:      now.Add(time.Duration(i-21) * time.Minute).Format(time.RFC3339),
		})
	}
	return sn
}

func setupLongChat(t *testing.T) (*ui.Tester, *store.Store) {
	t.Helper()
	st := resetWorkbench(t, longChatSnapshot())
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", false)
	tester := ui.NewTester(View, 1360, 900)
	t.Cleanup(tester.Close)
	return tester, st
}

func TestChatJumpToBottomButtonAndCount(t *testing.T) {
	tester, st := setupLongChat(t)
	tester.Frame()

	if tester.HasText("回到底部") {
		t.Fatalf("jump button must hide at end, texts=%q", tester.Texts())
	}

	tester.Scroll(ui.Point{X: 800, Y: 420}, 0, -4000)
	tester.Frame()
	if !tester.HasText("回到底部") {
		t.Fatalf("jump button missing after scrolling up, texts=%q", tester.Texts())
	}
	if got := countNodesContaining(tester, "条新消息"); got != 0 {
		t.Fatalf("no new messages means no count, got %d", got)
	}

	st.UpsertMessage(appruntime.MessageSnapshot{
		MessageID: "gm99", ConversationID: "conv-a", Direction: "incoming", Kind: "text",
		Body: "新来到", Status: "sent", CreatedAt: time.Now().Add(time.Minute).Format(time.RFC3339),
	})
	tester.Frame()
	if !tester.HasText("回到底部，1 条新消息") {
		t.Fatalf("jump count missing, texts=%q", tester.Texts())
	}

	if err := tester.Click("回到底部，1 条新消息"); err != nil {
		t.Fatalf("click jump: %v", err)
	}
	tester.Frame()
	tester.Frame()
	if tester.HasText("回到底部") {
		t.Fatalf("jump button must hide after scrolling to end, texts=%q", tester.Texts())
	}
}

func TestChatJumpCountIgnoresOlderHistory(t *testing.T) {
	tester, st := setupLongChat(t)
	tester.Frame()

	tester.Scroll(ui.Point{X: 800, Y: 420}, 0, -4000)
	tester.Frame()
	if got := countNodesContaining(tester, "条新消息"); got != 0 {
		t.Fatalf("no new messages means no count, got %d", got)
	}

	// 离开底部后合并更早历史：总数增大但不应计为新消息（ID 基线语义）。
	base := time.Now().Add(-2 * time.Hour)
	older := make([]appruntime.MessageSnapshot, 0, 20)
	for i := 1; i <= 20; i++ {
		older = append(older, appruntime.MessageSnapshot{
			MessageID:      fmt.Sprintf("go%02d", i),
			ConversationID: "conv-a",
			Direction:      "incoming",
			Kind:           "text",
			Body:           fmt.Sprintf("更早消息 %02d", i),
			Status:         "sent",
			CreatedAt:      base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339),
		})
	}
	st.SetChatWindow(store.ChatWindow{ConversationID: "conv-a", OlderMessages: older})
	tester.Frame()
	if got := countNodesContaining(tester, "条新消息"); got != 0 {
		t.Fatalf("older history must not count as new, got %d", got)
	}

	st.UpsertMessage(appruntime.MessageSnapshot{
		MessageID: "gm99", ConversationID: "conv-a", Direction: "incoming", Kind: "text",
		Body: "新来到", Status: "sent", CreatedAt: time.Now().Add(time.Minute).Format(time.RFC3339),
	})
	tester.Frame()
	if !tester.HasText("回到底部，1 条新消息") {
		t.Fatalf("new message after older merge must count 1, texts=%q", tester.Texts())
	}
}

func TestChatRepeatHitClickRescrollsToHighlight(t *testing.T) {
	tester, st := setupLongChat(t)
	tester.Frame()

	st.SetChatWindow(store.ChatWindow{ConversationID: "conv-a", HighlightMessageID: "gm10"})
	tester.Frame()

	if err := tester.Click("回到底部"); err != nil {
		t.Fatalf("click jump at end: %v", err)
	}
	tester.Frame()
	if tester.HasText("回到底部") {
		t.Fatalf("list must be back at end, texts=%q", tester.Texts())
	}

	if err := tester.Click("搜索"); err != nil {
		t.Fatalf("click search toggle: %v", err)
	}
	if err := tester.Focus("搜索当前会话的消息"); err != nil {
		t.Fatalf("search input not focusable: %v", err)
	}
	tester.Type("10")
	tester.Frame()
	hit := appruntime.MessageSearchHitSnapshot{
		Message: appruntime.MessageSnapshot{
			MessageID: "gm10", ConversationID: "conv-a", Direction: "outgoing",
			Kind: "text", Body: "长消息 10", Status: "sent", CreatedAt: time.Now().Format(time.RFC3339),
		},
		Cursor: "cur-gm10",
	}
	NotifySearchResult("conv-a", "10", []appruntime.MessageSearchHitSnapshot{hit}, nil)
	tester.Frame()
	if err := tester.Click("长消息 10"); err != nil {
		t.Fatalf("click hit: %v", err)
	}
	tester.Frame()
	if !tester.HasText("回到底部") {
		t.Fatalf("repeat hit click must scroll back to highlight (list away from end), texts=%q", tester.Texts())
	}
}

func TestNotifyDeleteResultsGatedByConversation(t *testing.T) {
	resetWorkbench(t, chatSnapshot())
	SetSelectedConversationID("conv-a")
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	NotifyDeleteResult("conv-b", errors.New("x"))
	tester.Frame()
	if tester.HasText("删除消息失败") {
		t.Fatalf("foreign delete error must be ignored, texts=%q", tester.Texts())
	}
	NotifyDeleteResult("conv-a", errors.New("x"))
	tester.Frame()
	if !tester.HasText("删除消息失败") {
		t.Fatalf("current conversation delete error missing, texts=%q", tester.Texts())
	}
	NotifyDeleteResult("conv-a", nil)
	tester.Frame()
	if tester.HasText("删除消息失败") {
		t.Fatalf("success must clear error line, texts=%q", tester.Texts())
	}

	NotifyBulkDeleteResult("conv-b", errors.New("x"))
	tester.Frame()
	if tester.HasText("批量删除消息失败") {
		t.Fatalf("foreign bulk delete error must be ignored, texts=%q", tester.Texts())
	}
	NotifyBulkDeleteResult("conv-a", errors.New("x"))
	tester.Frame()
	if !tester.HasText("批量删除消息失败") {
		t.Fatalf("current conversation bulk error missing, texts=%q", tester.Texts())
	}
	NotifyBulkDeleteResult("conv-a", nil)
	tester.Frame()
	if tester.HasText("批量删除消息失败") {
		t.Fatalf("bulk success must clear error line, texts=%q", tester.Texts())
	}
}

func TestChatAnchoredShowsJumpAndCallsLatest(t *testing.T) {
	st := resetWorkbench(t, chatSnapshot())
	SetSelectedConversationID("conv-a")
	st.SetChatWindow(store.ChatWindow{ConversationID: "conv-a", Anchored: true})
	jumps := 0
	SetHooks(Hooks{OnJumpLatest: func() { jumps++ }})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if !tester.HasText("回到底部") {
		t.Fatalf("anchored window must show jump button, texts=%q", tester.Texts())
	}
	if err := tester.Click("回到底部"); err != nil {
		t.Fatalf("click anchored jump: %v", err)
	}
	if jumps != 1 {
		t.Fatalf("OnJumpLatest calls = %d, want 1", jumps)
	}
}

func TestChatAnchoredJumpReloadScrollsToEnd(t *testing.T) {
	tester, st := setupLongChat(t)
	tester.Frame()

	st.SetChatWindow(store.ChatWindow{ConversationID: "conv-a", Anchored: true})
	tester.Frame()
	if !tester.HasText("回到底部") {
		t.Fatalf("anchored mid list must show jump button, texts=%q", tester.Texts())
	}

	tester.Scroll(ui.Point{X: 800, Y: 420}, 0, -4000)
	tester.Frame()

	SetHooks(Hooks{OnJumpLatest: func() {
		// 壳 ReloadLatest 同步生效：窗口回到最新页（无锚定/高亮）。
		st.SetChatWindow(store.ChatWindow{ConversationID: "conv-a"})
	}})
	defer SetHooks(Hooks{})

	if err := tester.Click("回到底部"); err != nil {
		t.Fatalf("click anchored jump: %v", err)
	}
	tester.Frame()
	tester.Frame()

	if tester.HasText("回到底部") {
		t.Fatalf("after reload the list must return to end and hide jump button, texts=%q", tester.Texts())
	}
}

func TestChatHighlightedBubbleDrawsBorder(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		LocalDeviceName: "本机",
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "conv-a", PeerDeviceID: "peer-1", PeerDeviceName: "办公室副机", Name: "项目 A"},
		},
		Messages: []appruntime.MessageSnapshot{
			{MessageID: "m1", ConversationID: "conv-a", Direction: "incoming", Kind: "text", Body: "高亮目标", Status: "sent", CreatedAt: time.Now().Format(time.RFC3339)},
		},
	}
	st := resetWorkbench(t, sn)
	SetSelectedConversationID("conv-a")
	st.SetChatWindow(store.ChatWindow{ConversationID: "conv-a", HighlightMessageID: "m1"})
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	// 只统计聊天区域（排除侧栏会话预览与右下发送按钮）内的青色像素：
	// 入站气泡白底，命中态沿气泡描边一周约数百个青色像素，普通态为零。
	countChatTeal := func() int {
		img := tester.Image()
		teal := 0
		for y := 46; y < 400; y++ {
			for x := 340; x < 1360; x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if r>>8 < 60 && g>>8 > 90 && g>>8 < 150 && b>>8 > 80 && b>>8 < 140 {
					teal++
				}
			}
		}
		return teal
	}
	items := chatItemsSource(st)()
	if len(items) != 1 || !items[0].Highlighted {
		t.Fatalf("source items = %+v, want highlighted m1", items)
	}
	highlightTeal := countChatTeal()
	if highlightTeal < 200 {
		t.Fatalf("highlighted bubble border teal pixels = %d, want >= 200", highlightTeal)
	}

	st.SetChatWindow(store.ChatWindow{ConversationID: "conv-a"})
	tester.Frame()
	if plainTeal := countChatTeal(); plainTeal > highlightTeal/4 {
		t.Fatalf("plain bubble teal pixels = %d, highlight = %d (border must vanish)", plainTeal, highlightTeal)
	}
}

func TestChatAttachMenuSendsNormalFile(t *testing.T) {
	tester, _ := setupChat(t)
	var sent []string
	SetHooks(Hooks{OnSendFile: func(conversationID string) {
		sent = append(sent, conversationID)
	}})
	defer SetHooks(Hooks{})

	if err := tester.Click("更多发送方式"); err != nil {
		t.Fatalf("open attach menu: %v", err)
	}
	tester.Frame()
	for _, label := range []string{"选择文件", "极速发送大文件"} {
		if !hasExactText(tester, label) {
			t.Fatalf("attach menu item %q missing, texts=%q", label, tester.Texts())
		}
	}
	if err := tester.Click("选择文件"); err != nil {
		t.Fatalf("click 选择文件: %v", err)
	}
	tester.Frame()
	if len(sent) != 1 || sent[0] != "conv-a" || !fileSendBusy.Get() {
		t.Fatalf("send file = %v busy=%v, want conv-a busy", sent, fileSendBusy.Get())
	}
	if hasExactText(tester, "选择文件") {
		t.Fatalf("attach menu must close after pick, texts=%q", tester.Texts())
	}

	NotifyFileSendResult("conv-a", false)
	tester.Frame()
	if !tester.HasText("发送文件失败") || fileSendBusy.Get() {
		t.Fatalf("failure must show error row and clear busy, texts=%q", tester.Texts())
	}
	NotifyFileSendResult("conv-a", true)
	tester.Frame()
	if tester.HasText("发送文件失败") {
		t.Fatalf("success must clear error row, texts=%q", tester.Texts())
	}
}

func TestChatAcceleratedFilePendingFlow(t *testing.T) {
	tester, _ := setupChat(t)
	var picked []string
	var sent []string
	SetHooks(Hooks{
		OnPickLocalFile: func(conversationID string) { picked = append(picked, conversationID) },
		OnSendAcceleratedFile: func(conversationID, localFileID string) {
			sent = append(sent, conversationID, localFileID)
		},
	})
	defer SetHooks(Hooks{})

	if err := tester.Click("更多发送方式"); err != nil {
		t.Fatalf("open attach menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("极速发送大文件"); err != nil {
		t.Fatalf("click 极速发送大文件: %v", err)
	}
	tester.Frame()
	if len(picked) != 1 || picked[0] != "conv-a" || !fileSendBusy.Get() {
		t.Fatalf("pick local = %v busy=%v, want conv-a busy", picked, fileSendBusy.Get())
	}

	NotifyPickLocalFileResult("conv-a", appruntime.LocalFileSnapshot{
		LocalFileID: "lf-1", DisplayName: "大包.bin", Size: 5 << 20, AcceleratedEligible: true,
	}, nil)
	tester.Frame()
	for _, want := range []string{"已选本地文件", "大包.bin", "满足极速条件", "5 MB", "发送已选大文件", "取消已选文件"} {
		if !tester.HasText(want) {
			t.Fatalf("pending card text %q missing, texts=%q", want, tester.Texts())
		}
	}
	if fileSendBusy.Get() {
		t.Fatalf("pending card must clear busy after pick")
	}

	if err := tester.Click("发送已选大文件"); err != nil {
		t.Fatalf("send pending: %v", err)
	}
	if len(sent) != 2 || sent[0] != "conv-a" || sent[1] != "lf-1" {
		t.Fatalf("accelerated send = %v, want [conv-a lf-1]", sent)
	}
	NotifyFileSendResult("conv-a", true)
	tester.Frame()
	if tester.HasText("已选本地文件") || fileSendBusy.Get() {
		t.Fatalf("success must clear pending card, texts=%q", tester.Texts())
	}
}

func TestChatAcceleratedPickCancelAndClear(t *testing.T) {
	tester, _ := setupChat(t)
	SetHooks(Hooks{OnPickLocalFile: func(string) {}})
	defer SetHooks(Hooks{})

	// 选择失败显示错误行。
	fileSendBusy.Set(true)
	NotifyPickLocalFileResult("conv-a", appruntime.LocalFileSnapshot{}, errors.New("picker down"))
	tester.Frame()
	if !tester.HasText("选择文件失败") || fileSendBusy.Get() {
		t.Fatalf("pick failure must show error and clear busy, texts=%q", tester.Texts())
	}

	// 取消已选文件清空待发送条。
	NotifyPickLocalFileResult("conv-a", appruntime.LocalFileSnapshot{
		LocalFileID: "lf-2", DisplayName: "小包.bin", Size: 1024,
	}, nil)
	tester.Frame()
	if !tester.HasText("不满足极速条件") || !tester.HasText("发送已选文件") {
		t.Fatalf("non-accelerated pending card missing, texts=%q", tester.Texts())
	}
	if err := tester.Click("取消已选文件"); err != nil {
		t.Fatalf("clear pending: %v", err)
	}
	tester.Frame()
	if tester.HasText("已选本地文件") {
		t.Fatalf("clear must hide pending card, texts=%q", tester.Texts())
	}
}

func TestChatComposerDropSendsFirstFile(t *testing.T) {
	tester, _ := setupChat(t)
	var sent []string
	SetHooks(Hooks{OnSendDroppedFile: func(conversationID, path string) {
		sent = append(sent, conversationID, path)
	}})
	defer SetHooks(Hooks{})

	// 真实投递到输入区（Row 的 OnFileDrop 接线，而非直接调用处理函数）。
	rect, ok := tester.Find("输入消息，Enter 发送")
	if !ok {
		t.Fatalf("composer input not found, texts=%q", tester.Texts())
	}
	if !tester.DropFiles(rect.Center(), "C:/tmp/a.bin", "C:/tmp/b.bin") {
		t.Fatalf("composer drop not taken, texts=%q", tester.Texts())
	}
	tester.Frame()
	if len(sent) != 2 || sent[0] != "conv-a" || sent[1] != "C:/tmp/a.bin" {
		t.Fatalf("drop send = %v, want [conv-a C:/tmp/a.bin]", sent)
	}
	if !fileSendBusy.Get() {
		t.Fatalf("drop must set busy")
	}
	tester.DropFiles(rect.Center(), "C:/tmp/c.bin")
	tester.Frame()
	if len(sent) != 2 {
		t.Fatalf("busy drop must be ignored, sent=%v", sent)
	}
	NotifyFileSendResult("conv-a", true)
	tester.Frame()
	if fileSendBusy.Get() {
		t.Fatalf("result must clear busy")
	}
}

func TestChatAcceleratedPickCancelClearsBusy(t *testing.T) {
	tester, _ := setupChat(t)
	picked := 0
	SetHooks(Hooks{OnPickLocalFile: func(string) { picked++ }})
	defer SetHooks(Hooks{})

	if err := tester.Click("更多发送方式"); err != nil {
		t.Fatalf("open attach menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("极速发送大文件"); err != nil {
		t.Fatalf("click accelerated entry: %v", err)
	}
	tester.Frame()
	if picked != 1 || !fileSendBusy.Get() {
		t.Fatalf("accelerated pick = (%d, busy=%v), want started", picked, fileSendBusy.Get())
	}
	NotifyPickFileCancelled()
	tester.Frame()
	if fileSendBusy.Get() || tester.HasText("选择文件失败") || tester.HasText("已选本地文件") {
		t.Fatalf("picker cancel must stay silent and idle, texts=%q", tester.Texts())
	}
}

func TestChatFileEntryIgnoredWhileBusy(t *testing.T) {
	tester, _ := setupChat(t)
	fileSendBusy.Set(true)
	pendingLocalFile.Set(appruntime.LocalFileSnapshot{LocalFileID: "lf-busy", DisplayName: "x.bin", Size: 1})
	tester.Frame()

	// 「+」在忙碌期不得展开菜单（Disabled 阻断浮层打开）。
	_ = tester.Click("更多发送方式")
	tester.Frame()
	if attachMenuOpen.Get() || hasExactText(tester, "选择文件") {
		t.Fatalf("busy attach toggle must stay closed, texts=%q", tester.Texts())
	}
	// 忙碌期取消已选文件应被忽略。
	_ = tester.Click("取消已选文件")
	clearPendingFile()
	tester.Frame()
	if pendingLocalFile.Get().LocalFileID != "lf-busy" {
		t.Fatalf("busy cancel must keep pending file, got %q", pendingLocalFile.Get().LocalFileID)
	}
	fileSendBusy.Set(false)
}

// v3 气泡像素与字号：出站浅青底 #d9f4ec、入站白底、正文 14（气泡高
// ≥34；改成 11 号或透明底会让断言失败）。
func TestChatBubbleV3PixelsAndFont(t *testing.T) {
	tester, _ := setupChat(t)

	out, ok := tester.Find("气泡背景 m1")
	if !ok {
		t.Fatalf("outgoing bubble missing, texts=%q", tester.Texts())
	}
	in, ok := tester.Find("气泡背景 m2")
	if !ok {
		t.Fatalf("incoming bubble missing, texts=%q", tester.Texts())
	}
	body, ok := tester.Find("消息正文 m1")
	if !ok {
		t.Fatalf("outgoing body text missing")
	}
	// 14 号正文行高约 19；11 号时约 15。
	if body.H < 17 {
		t.Fatalf("outgoing body line height = %v, want 14px font", body.H)
	}
	for name, bubble := range map[string]ui.Rect{"outgoing": out, "incoming": in} {
		if bubble.H < 34 {
			t.Fatalf("%s bubble height = %v, want 14px body", name, bubble.H)
		}
	}
	near := func(got int, want uint8, tol int) bool {
		diff := got - int(want)
		if diff < 0 {
			diff = -diff
		}
		return diff <= tol
	}
	pixel := func(rect ui.Rect) (r, g, b int) {
		// 气泡左缘 13px 内边内取底色，避开文字与圆角。
		cr, cg, cb, _ := tester.Image().At(int(rect.X)+6, int(rect.Y+rect.H/2)).RGBA()
		return int(cr >> 8), int(cg >> 8), int(cb >> 8)
	}
	r, g, b := pixel(out)
	if !near(r, 217, 4) || !near(g, 244, 4) || !near(b, 236, 4) {
		t.Fatalf("outgoing bubble bg = %d,%d,%d, want #d9f4ec", r, g, b)
	}
	r, g, b = pixel(in)
	if !near(r, 255, 4) || !near(g, 255, 4) || !near(b, 255, 4) {
		t.Fatalf("incoming bubble bg = %d,%d,%d, want white", r, g, b)
	}
}

// v3 输入区：TextInput 36 高；键盘聚焦显示 3px focus ring（12% teal）。
func TestChatComposerInputV3Style(t *testing.T) {
	tester, _ := setupChat(t)

	var input ui.AccessInfo
	for _, an := range tester.AccessAll() {
		if an.Role == ui.RoleTextField && an.Placeholder == "输入消息，Enter 发送" {
			input = an
			break
		}
	}
	if input.Role != ui.RoleTextField {
		t.Fatalf("composer text field not found in access tree")
	}
	if input.Bounds.H < 35 || input.Bounds.H > 37 {
		t.Fatalf("composer input height = %v, want 36", input.Bounds.H)
	}

	cx := int(input.Bounds.X + input.Bounds.W/2)
	ringY := int(input.Bounds.Y) - 2
	beforeR, _, _, _ := tester.Image().At(cx, ringY).RGBA()
	if beforeR>>8 < 248 {
		t.Fatalf("pre-focus ring pixel r=%d, want surface white", beforeR>>8)
	}
	if err := tester.Focus("输入消息，Enter 发送"); err != nil {
		t.Fatalf("focus composer input: %v", err)
	}
	tester.Frame()
	afterR, afterG, _, _ := tester.Image().At(cx, ringY).RGBA()
	if afterR>>8 > 240 || afterG>>8 > 248 {
		t.Fatalf("focus ring pixel = %d,%d, want 12%% teal ring", afterR>>8, afterG>>8)
	}
}

// 附件菜单为「+」上方浮层：打开前后消息列表几何不变，不再推挤聊天内容。
func TestAttachMenuFloatsWithoutPushingLayout(t *testing.T) {
	tester, _ := setupChat(t)

	bubbleBefore, ok := tester.Find("气泡背景 m2")
	if !ok {
		t.Fatalf("incoming bubble missing")
	}
	toggle, ok := tester.Find("更多发送方式")
	if !ok {
		t.Fatalf("attach toggle missing")
	}
	if err := tester.Click("更多发送方式"); err != nil {
		t.Fatalf("open attach menu: %v", err)
	}
	tester.Frame()
	item, ok := tester.Find("选择文件")
	if !ok {
		t.Fatalf("attach menu item missing, texts=%q", tester.Texts())
	}
	if item.H < 16 {
		t.Fatalf("attach menu item height = %v, want 13px font row", item.H)
	}
	if !hasExactText(tester, "极速发送大文件") {
		t.Fatalf("accelerated entry missing, texts=%q", tester.Texts())
	}
	bubbleAfter, ok := tester.Find("气泡背景 m2")
	if !ok || bubbleAfter != bubbleBefore {
		t.Fatalf("chat content moved when attach menu opened: before=%v after=%v", bubbleBefore, bubbleAfter)
	}
	if item.Y+item.H > toggle.Y {
		t.Fatalf("attach menu must float above the toggle: item bottom=%v toggle top=%v", item.Y+item.H, toggle.Y)
	}
}

// v3 气泡操作：复制/删除位于气泡下方、默认隐形，悬停消息卡后显示图标。
func TestBubbleActionsHiddenUntilHover(t *testing.T) {
	tester, _ := setupChat(t)

	action, ok := tester.Find("复制消息文本")
	if !ok {
		t.Fatalf("copy action missing from access tree")
	}
	bubble, ok := tester.Find("气泡背景 m1")
	if !ok {
		t.Fatalf("outgoing bubble missing")
	}
	if action.Y < bubble.Y+bubble.H {
		t.Fatalf("actions must sit below the bubble: action=%v bubble=%v", action, bubble)
	}
	if dark := countDarkPixels(tester, action); dark > 3 {
		t.Fatalf("actions must be invisible before hover, dark pixels=%d", dark)
	}
	if err := tester.Hover("消息正文 m1"); err != nil {
		t.Fatalf("hover bubble: %v", err)
	}
	tester.Frame()
	if dark := countDarkPixels(tester, action); dark < 10 {
		t.Fatalf("actions must show on hover, dark pixels=%d", dark)
	}
}
