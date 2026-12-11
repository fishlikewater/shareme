package workbench

import (
	"errors"
	"fmt"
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
			{MessageID: "mf1", ConversationID: "conv-a", Direction: "outgoing", Kind: "file", Body: "演示文档.pdf", Status: "sent", CreatedAt: at(6)},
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

func TestChatBubbleCopyWritesClipboardAndShowsTip(t *testing.T) {
	tester, st := setupChat(t)

	if got := countExactText(tester, "复制"); got != 2 {
		t.Fatalf("copy buttons = %d, want 2 (one per text bubble)", got)
	}
	if got := countExactText(tester, "删除"); got != 2 {
		t.Fatalf("delete buttons = %d, want 2", got)
	}
	if tester.HasText("已复制") {
		t.Fatalf("tip must not show before copy, texts=%q", tester.Texts())
	}

	if err := tester.Click("复制"); err != nil {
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

	if err := tester.Click("删除"); err != nil {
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

	// 文件卡：5 张可删（mf1/mf2/mf3/mf4/mf6）+ 文本气泡 1 = 6 个「删除」；缺失卡 2 个「清除」
	if got := countExactText(tester, "删除"); got != 6 {
		t.Fatalf("delete buttons = %d, want 6 (5 file cards + 1 text bubble), texts=%q", got, tester.Texts())
	}
	if got := countExactText(tester, "清除"); got != 2 {
		t.Fatalf("clear buttons = %d, want 2 (missing cards)", got)
	}
	if err := tester.Click("清除"); err != nil {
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
