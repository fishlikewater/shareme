package workbench

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/desktopapp/uiviews/store"
)

func TestSelectionToggleAndHelpers(t *testing.T) {
	exitSelectionMode()
	if selectionCount() != 0 || selectionMode.Get() {
		t.Fatalf("initial selection state dirty")
	}
	toggleSelection("m1")
	toggleSelection("m2")
	if selectionCount() != 2 || !selectionContains("m1") || !selectionContains("m2") {
		t.Fatalf("toggle selection = %v", selectedIDsSorted())
	}
	toggleSelection("m1")
	if selectionCount() != 1 || selectionContains("m1") {
		t.Fatalf("second toggle must remove m1, ids=%v", selectedIDsSorted())
	}
	toggleSelection("")
	if selectionCount() != 1 {
		t.Fatalf("empty id must be ignored, count=%d", selectionCount())
	}
	ids := selectedIDsSorted()
	if len(ids) != 1 || ids[0] != "m2" {
		t.Fatalf("selectedIDsSorted = %v", ids)
	}
	clearSelection()
	if selectionCount() != 0 {
		t.Fatalf("clearSelection left %d", selectionCount())
	}
}

func TestSelectionModeBulkDeleteFlow(t *testing.T) {
	tester, _ := setupChat(t)

	var gotConv string
	var gotIDs []string
	SetHooks(Hooks{OnDeleteMessages: func(conversationID string, ids []string) {
		gotConv, gotIDs = conversationID, ids
	}})
	defer SetHooks(Hooks{})

	if err := tester.Click("批量管理"); err != nil {
		t.Fatalf("enter selection mode: %v", err)
	}
	tester.Frame()
	for _, text := range []string{"已选 0 条", "全选", "删除所选(0)", "取消"} {
		if !tester.HasText(text) {
			t.Fatalf("toolbar text %q missing, texts=%q", text, tester.Texts())
		}
	}
	if err := tester.Click("删除所选(0)"); err != nil {
		t.Fatalf("click disabled delete-selected: %v", err)
	}
	tester.Frame()
	if tester.HasText("删除所选消息") {
		t.Fatalf("disabled delete-selected must not open confirm dialog")
	}

	if err := tester.Click("选择消息 m1"); err != nil {
		t.Fatalf("click select toggle: %v", err)
	}
	tester.Frame()
	if !tester.HasText("已选 1 条") || !tester.HasText("删除所选(1)") {
		t.Fatalf("selection count not reflected, texts=%q", tester.Texts())
	}
	if got := countNodesContaining(tester, "✓"); got < 1 {
		t.Fatalf("selected row must show check glyph, got %d", got)
	}
	if countAccessNamed(tester, "复制消息文本") != 0 || countAccessNamed(tester, "删除消息") != 0 {
		t.Fatalf("bubble actions must hide in selection mode, texts=%q", tester.Texts())
	}

	// 取消勾选后 glyph 还原
	if err := tester.Click("选择消息 m1"); err != nil {
		t.Fatalf("untoggle m1: %v", err)
	}
	tester.Frame()
	if got := countNodesContaining(tester, "✓"); got != 0 {
		t.Fatalf("untoggled row must drop check glyph, got %d", got)
	}
	if err := tester.Click("选择消息 m1"); err != nil {
		t.Fatalf("re-toggle m1: %v", err)
	}
	tester.Frame()

	if err := tester.Click("全选"); err != nil {
		t.Fatalf("click select all: %v", err)
	}
	tester.Frame()
	if !tester.HasText("已选 2 条") || !tester.HasText("删除所选(2)") {
		t.Fatalf("select all not applied, texts=%q", tester.Texts())
	}
	if err := tester.Click("全选"); err != nil {
		t.Fatalf("click disabled select-all: %v", err)
	}
	tester.Frame()
	if !tester.HasText("已选 2 条") {
		t.Fatalf("disabled select-all must keep selection, texts=%q", tester.Texts())
	}

	if err := tester.Click("删除所选(2)"); err != nil {
		t.Fatalf("open confirm dialog: %v", err)
	}
	tester.Frame()
	if !tester.HasText("删除所选消息") || !tester.HasText("将删除选中的 2 条消息，删除后无法恢复。") {
		t.Fatalf("confirm dialog texts missing, texts=%q", tester.Texts())
	}

	if err := tester.Click("确认删除"); err != nil {
		t.Fatalf("confirm bulk delete: %v", err)
	}
	tester.Frame()
	if gotConv != "conv-a" || len(gotIDs) != 2 || gotIDs[0] != "m1" || gotIDs[1] != "m2" {
		t.Fatalf("OnDeleteMessages = (%q, %v)", gotConv, gotIDs)
	}
	if tester.HasText("已选 2 条") || tester.HasText("删除所选(2)") {
		t.Fatalf("selection mode must exit after confirm, texts=%q", tester.Texts())
	}
	if !tester.HasText("批量管理") {
		t.Fatalf("batch toggle label must restore, texts=%q", tester.Texts())
	}
}

func TestSelectionModeCancelKeepsMessages(t *testing.T) {
	tester, _ := setupChat(t)
	var called bool
	SetHooks(Hooks{OnDeleteMessages: func(string, []string) { called = true }})
	defer SetHooks(Hooks{})

	if err := tester.Click("批量管理"); err != nil {
		t.Fatalf("enter selection mode: %v", err)
	}
	tester.Frame()
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("exit selection mode: %v", err)
	}
	tester.Frame()
	if tester.HasText("已选 0 条") || called {
		t.Fatalf("cancel must exit without delete, texts=%q", tester.Texts())
	}
}

func TestSelectionResetsOnConversationSwitch(t *testing.T) {
	tester, _ := setupChat(t)

	if err := tester.Click("批量管理"); err != nil {
		t.Fatalf("enter selection mode: %v", err)
	}
	tester.Frame()
	if err := tester.Click("选择消息 m1"); err != nil {
		t.Fatalf("toggle selection: %v", err)
	}
	tester.Frame()
	if err := tester.Click("删除所选(1)"); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	tester.Frame()
	if !tester.HasText("将删除选中的 1 条消息，删除后无法恢复。") {
		t.Fatalf("confirm dialog must open, texts=%q", tester.Texts())
	}

	selectSessionByID("conv-b")
	tester.Frame()
	if selectionMode.Get() || selectionCount() != 0 {
		t.Fatalf("selection must reset on switch, mode=%v count=%d", selectionMode.Get(), selectionCount())
	}
	if deleteConfirmOpen.Get() || tester.HasText("将删除选中的 1 条消息，删除后无法恢复。") {
		t.Fatalf("delete confirm must close on switch, open=%v texts=%q", deleteConfirmOpen.Get(), tester.Texts())
	}
	if tester.HasText("已选 1 条") {
		t.Fatalf("selection toolbar must hide after switch, texts=%q", tester.Texts())
	}
}

func TestChatReturnLoopStopsWhenSuperseded(t *testing.T) {
	tester, st := setupLongChat(t)
	tester.Frame()

	// 锚定 + 高亮（模拟上一次搜索跳转落定）：点击回底后立即被取代，循环应终止。
	st.SetChatWindow(store.ChatWindow{
		ConversationID:     "conv-a",
		Anchored:           true,
		HighlightMessageID: "gm10",
	})
	tester.Frame()

	SetHooks(Hooks{OnJumpLatest: func() {}})
	defer SetHooks(Hooks{})
	if err := tester.Click("回到底部"); err != nil {
		t.Fatalf("click jump: %v", err)
	}
	tester.Frame()
	tester.Frame()
	if chatReturnPending {
		t.Fatalf("return intent must clear when superseded")
	}
	if chatReturnLoopActive {
		t.Fatalf("return frame loop must stop when superseded")
	}
}

func TestChatReturnLoopStopsAfterReload(t *testing.T) {
	tester, st := setupLongChat(t)
	tester.Frame()

	st.SetChatWindow(store.ChatWindow{ConversationID: "conv-a", Anchored: true})
	tester.Frame()
	tester.Scroll(ui.Point{X: 800, Y: 420}, 0, -3000)
	tester.Frame()

	SetHooks(Hooks{OnJumpLatest: func() {
		st.SetChatWindow(store.ChatWindow{ConversationID: "conv-a"})
	}})
	defer SetHooks(Hooks{})
	if err := tester.Click("回到底部"); err != nil {
		t.Fatalf("click jump: %v", err)
	}
	for i := 0; i < 4; i++ {
		tester.Frame()
	}
	if chatReturnPending || chatReturnLoopActive {
		t.Fatalf("return loop must finish after reload, pending=%v active=%v", chatReturnPending, chatReturnLoopActive)
	}
}

func TestChatReturnSuperseded(t *testing.T) {
	cases := []struct {
		name   string
		window store.ChatWindow
		want   bool
	}{
		{"anchored-highlight", store.ChatWindow{Anchored: true, HighlightMessageID: "m1"}, true},
		{"anchored-loading", store.ChatWindow{Anchored: true, Loading: true, HighlightMessageID: "m1"}, false},
		{"anchored-plain", store.ChatWindow{Anchored: true}, false},
		{"follow-highlight", store.ChatWindow{HighlightMessageID: "m1"}, false},
	}
	for _, c := range cases {
		if got := chatReturnSuperseded(c.window); got != c.want {
			t.Fatalf("%s: chatReturnSuperseded = %v, want %v", c.name, got, c.want)
		}
	}
}
