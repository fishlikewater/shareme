package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
)

func sessionSnapshot() appruntime.BootstrapSnapshot {
	return appruntime.BootstrapSnapshot{
		LocalDeviceName: "本机",
		Health:          map[string]any{"status": "ok"},
		Peers: []appruntime.PeerSnapshot{
			{DeviceID: "peer-pin", DeviceName: "置顶设备", Pinned: true, Trusted: true, Reachable: true, Online: true},
			{DeviceID: "peer-1", DeviceName: "办公室副机", Trusted: true, Reachable: true, Online: true},
		},
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "conv-a", PeerDeviceID: "peer-1", PeerDeviceName: "办公室副机", Name: "项目 A", UnreadCount: 1, UpdatedAt: "2026-04-10T08:00:00Z"},
			{ConversationID: "conv-b", PeerDeviceID: "peer-1", PeerDeviceName: "办公室副机", Name: "项目 B", UpdatedAt: "2026-04-10T07:00:00Z"},
			{ConversationID: "conv-pin", PeerDeviceID: "peer-pin", PeerDeviceName: "置顶设备", Name: "会议记录", UpdatedAt: "2026-04-01T08:00:00Z"},
		},
		Messages: []appruntime.MessageSnapshot{
			{MessageID: "m-a", ConversationID: "conv-a", Direction: "incoming", Kind: "text", Body: "早上好", CreatedAt: "2026-04-10T08:00:00Z"},
			{MessageID: "m-b", ConversationID: "conv-b", Direction: "incoming", Kind: "text", Body: "文件已收到", CreatedAt: "2026-04-10T09:00:00Z"},
		},
	}
}

// hasExactText 判断是否存在与 want 完全相等的文本节点（避免 HasText 子串假阳性）。
func hasExactText(tester *ui.Tester, want string) bool {
	for _, text := range tester.Texts() {
		if text == want {
			return true
		}
	}
	return false
}

func TestSessionsPanelRendersSortedRows(t *testing.T) {
	resetWorkbench(t, sessionSnapshot())
	tester := ui.NewTester(sessionsPanel, 280, 600)
	defer tester.Close()

	for _, label := range []string{"项目 A", "项目 B", "会议记录"} {
		if !tester.HasText(label) {
			t.Fatalf("row %q missing, texts=%q", label, tester.Texts())
		}
	}
	pinned, okPin := tester.Find("会议记录")
	rowA, okA := tester.Find("项目 A")
	rowB, okB := tester.Find("项目 B")
	if !okPin || !okA || !okB {
		t.Fatalf("row rects missing: pin=%v a=%v b=%v", okPin, okA, okB)
	}
	if !(pinned.Y < rowB.Y && rowB.Y < rowA.Y) {
		t.Fatalf("row order pinned(%.1f) < newer(%.1f) < older(%.1f) violated", pinned.Y, rowB.Y, rowA.Y)
	}
	if !hasExactText(tester, "置顶") {
		t.Fatalf("pinned marker node missing, texts=%q", tester.Texts())
	}
	if !hasExactText(tester, "共 3 个会话") {
		t.Fatalf("header count missing, texts=%q", tester.Texts())
	}
}

func TestSessionsPanelRowContent(t *testing.T) {
	resetWorkbench(t, sessionSnapshot())
	tester := ui.NewTester(sessionsPanel, 280, 600)
	defer tester.Close()
	tester.Frame()

	if !hasExactText(tester, "早上好") || !hasExactText(tester, "文件已收到") {
		t.Fatalf("preview nodes missing, texts=%q", tester.Texts())
	}
	wantTime := sessionTimeText(SessionItem{LastMessageAt: "2026-04-10T09:00:00Z"})
	after := sessionTimeText(SessionItem{LastMessageAt: "2026-04-10T09:00:00Z"})
	tester.Frame()
	if !hasExactText(tester, wantTime) && !hasExactText(tester, after) {
		t.Fatalf("time node %q missing, texts=%q", wantTime, tester.Texts())
	}
	if got := wantTime; got == "" {
		t.Fatalf("time formatter returned empty for valid timestamp")
	}
	if !hasExactText(tester, "与 置顶设备 的会话") {
		t.Fatalf("named conversation describe preview missing, texts=%q", tester.Texts())
	}
}

func TestSessionsPanelSelectWritesSignalAndHook(t *testing.T) {
	resetWorkbench(t, sessionSnapshot())
	var selected []string
	SetHooks(Hooks{OnSelectConversation: func(id string) { selected = append(selected, id) }})
	defer SetHooks(Hooks{})

	tester := ui.NewTester(sessionsPanel, 280, 600)
	defer tester.Close()

	if err := tester.Click("项目 B"); err != nil {
		t.Fatalf("click row: %v", err)
	}
	if got := SelectedConversationIDSignal().Get(); got != "conv-b" {
		t.Fatalf("selected signal = %q, want conv-b", got)
	}
	if len(selected) != 1 || selected[0] != "conv-b" {
		t.Fatalf("hook calls = %v, want [conv-b]", selected)
	}
}

func TestSessionsPanelUnreadBadge(t *testing.T) {
	resetWorkbench(t, sessionSnapshot())
	tester := ui.NewTester(sessionsPanel, 280, 600)
	if !hasExactText(tester, "1") {
		t.Fatalf("unread badge node missing, texts=%q", tester.Texts())
	}
	tester.Close()

	sn := sessionSnapshot()
	for i := range sn.Conversations {
		sn.Conversations[i].UnreadCount = 0
	}
	resetWorkbench(t, sn)
	tester = ui.NewTester(sessionsPanel, 280, 600)
	defer tester.Close()
	if hasExactText(tester, "99+") || hasExactText(tester, "0") {
		t.Fatalf("unexpected badge when unread is zero, texts=%q", tester.Texts())
	}

	sn.Conversations[0].UnreadCount = 120
	resetWorkbench(t, sn)
	tester2 := ui.NewTester(sessionsPanel, 280, 600)
	defer tester2.Close()
	if !hasExactText(tester2, "99+") {
		t.Fatalf("badge must cap at 99+, texts=%q", tester2.Texts())
	}
}

func TestSessionsPanelEmptyStateAndError(t *testing.T) {
	resetWorkbench(t, appruntime.BootstrapSnapshot{LocalDeviceName: "本机"})
	tester := ui.NewTester(sessionsPanel, 280, 600)
	defer tester.Close()

	if !tester.HasText("还没有会话，选择已配对设备新建一个。") {
		t.Fatalf("empty state missing, texts=%q", tester.Texts())
	}

	st := resetWorkbench(t, sessionSnapshot())
	st.SetSyncError("无法连接本机服务")
	tester.Frame()
	if !tester.HasText("无法连接本机服务") {
		t.Fatalf("sync error line missing, texts=%q", tester.Texts())
	}
	st.SetSyncError("")
	tester.Frame()
	if tester.HasText("无法连接本机服务") {
		t.Fatalf("sync error line not cleared, texts=%q", tester.Texts())
	}
}

func TestWorkbenchMainPaneShowsChatAfterSelect(t *testing.T) {
	resetWorkbench(t, sessionSnapshot())
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if err := tester.Click("项目 A"); err != nil {
		t.Fatalf("click row: %v", err)
	}
	tester.Frame()
	if !tester.HasText("还没有消息，先发一条试试看。") {
		t.Fatalf("chat panel missing after select, texts=%q", tester.Texts())
	}
	if tester.HasText("面板待迁移（Phase 3.2–3.5）") {
		t.Fatalf("legacy placeholder must be replaced by chat panel")
	}
}

func TestSessionsPanelRefreshesOnStoreUpdate(t *testing.T) {
	st := resetWorkbench(t, sessionSnapshot())
	tester := ui.NewTester(sessionsPanel, 280, 600)
	defer tester.Close()

	st.UpsertConversation(appruntime.ConversationSnapshot{
		ConversationID: "conv-a", PeerDeviceID: "peer-1", PeerDeviceName: "办公室副机", Name: "改名会话",
	})
	tester.Frame()
	if !tester.HasText("改名会话") || tester.HasText("项目 A") {
		t.Fatalf("row not refreshed after upsert, texts=%q", tester.Texts())
	}
}
