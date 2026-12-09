package workbench

import (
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

func TestChatPanelWithoutSelectionKeepsLegacyPlaceholder(t *testing.T) {
	resetWorkbench(t, chatSnapshot())
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if !tester.HasText("面板待迁移（Phase 3.2–3.5）") {
		t.Fatalf("legacy placeholder missing, texts=%q", tester.Texts())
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
	if got := countNodesContaining(tester, "项目 A"); got != 2 {
		t.Fatalf("conversation label must show in session row and chat header, got %d nodes, texts=%q", got, tester.Texts())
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

	if got := countNodesContaining(tester, "●"); got != 1 {
		t.Fatalf("chat header must show exactly one peer status dot, got %d, texts=%q", got, tester.Texts())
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
