package workbench

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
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
func exactTextCount(tester *ui.Tester, want string) int {
	count := 0
	for _, text := range tester.Texts() {
		if text == want {
			count++
		}
	}
	return count
}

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
	if tester.HasText("选择一个设备开始聊天") {
		t.Fatalf("empty state must be replaced by chat panel")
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

// setupSessionsView 挂载会话侧栏、行操作对话框（重命名/删除确认）
// 与持久上下文菜单浮层（View 根挂载的同款组件）。
func setupSessionsView(t *testing.T) *ui.Tester {
	t.Helper()
	resetWorkbench(t, sessionSnapshot())
	tester := ui.NewTester(func() {
		sessionsPanel()
		renameDialog(store.Default())
		deleteConversationDialog(store.Default())
		contextMenuOverlay()
	}, 480, 700)
	t.Cleanup(tester.Close)
	return tester
}

// rightClickLabel 在标签元素中心发送右键：自绘持久菜单不经 ContextMenu，
// Tester.RightClick 依赖 menuOwner 解析目标，故直接按坐标驱动 OnPointer。
func rightClickLabel(t *testing.T, tester *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tester.Find(label)
	if !ok {
		t.Fatalf("right-click target %q missing, texts=%q", label, tester.Texts())
	}
	tester.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tester.Frame()
	return r
}

// assertFloatingMenuGeometry 断言菜单项是浮层形态而非行内文本：
// 行内展开实现实测 50×13.3（2f64039），高 ≥24、宽 ≥100 会失败。
func assertFloatingMenuGeometry(t *testing.T, tester *ui.Tester, label string) ui.Rect {
	t.Helper()
	item, ok := tester.Find(label)
	if !ok {
		t.Fatalf("menu item %q rect missing, texts=%q", label, tester.Texts())
	}
	if item.H < 24 {
		t.Fatalf("menu item %q height = %.1f, want >=24 (floating panel, not inline text)", label, item.H)
	}
	if item.W < 100 {
		t.Fatalf("menu item %q width = %.1f, want >=100 (floating panel, not inline text)", label, item.W)
	}
	return item
}

// assertRowStable 断言打开浮层菜单前后行 Rect 不变（浮层不得推挤布局）。
func assertRowStable(t *testing.T, tester *ui.Tester, label string, before ui.Rect) {
	t.Helper()
	after, ok := tester.Find(label)
	if !ok || after != before {
		t.Fatalf("row %q moved when menu opened: %+v -> %+v (ok=%v)", label, before, after, ok)
	}
}

func TestSessionRowContextMenuOpensPopover(t *testing.T) {
	tester := setupSessionsView(t)

	rowBefore, ok := tester.Find("项目 A")
	if !ok {
		t.Fatalf("row rect missing, texts=%q", tester.Texts())
	}
	// 真实右键驱动行持久浮层菜单：菜单项在指针处弹出，而不是行内按钮。
	rightClickLabel(t, tester, "项目 A")
	for _, label := range []string{"重命名会话", "删除会话"} {
		if !hasExactText(tester, label) {
			t.Fatalf("context menu item %q missing, texts=%q", label, tester.Texts())
		}
	}
	panel, ok := tester.Find("上下文菜单")
	if !ok {
		t.Fatalf("persistent context menu panel missing, texts=%q", tester.Texts())
	}
	assertFloatingMenuGeometry(t, tester, "重命名会话")
	// 浮层在指针（被点击行带）处弹出；行内展开会把菜单推到行下方
	// （2f64039 实测 Y=251.26，行带 199.93..218.60）。
	if panel.Y < rowBefore.Y-8 || panel.Y > rowBefore.Y+rowBefore.H+8 {
		t.Fatalf("menu panel Y = %.1f not at clicked row band %.1f..%.1f", panel.Y, rowBefore.Y, rowBefore.Y+rowBefore.H)
	}
	assertRowStable(t, tester, "项目 A", rowBefore)

	// 右键另一行：旧菜单关闭，新菜单只保留一份。
	rightClickLabel(t, tester, "项目 B")
	if exactTextCount(tester, "重命名会话") != 1 {
		t.Fatalf("context menu must show once, texts=%q", tester.Texts())
	}
}

// TestContextMenuOutsideClickDismisses 锁定菜单交互：跨列表/存储刷新保持
// 打开，但点击菜单外部（其它行或空白区域）必须关闭；外部点击仍落到原元素；
// Esc 也关闭。
func TestContextMenuOutsideClickDismisses(t *testing.T) {
	tester := setupSessionsView(t)
	st := store.Default()

	rightClickLabel(t, tester, "项目 A")
	if !hasExactText(tester, "重命名会话") {
		t.Fatalf("menu must open on right-click, texts=%q", tester.Texts())
	}

	// 列表/存储刷新（同步快照更新并驱动版本）不得关闭菜单。
	sn := sessionSnapshot()
	sn.Conversations[1].Name = "项目 B 更新"
	st.Init(sn, 0)
	st.Version().Update(func(v int) int { return v + 1 })
	tester.Frame()
	if !hasExactText(tester, "重命名会话") {
		t.Fatalf("menu must survive store refresh, texts=%q", tester.Texts())
	}

	// 点击其它行：菜单关闭，且该点击照常生效（选中会话）。
	if err := tester.Click("项目 B 更新"); err != nil {
		t.Fatalf("click outside row: %v", err)
	}
	tester.Frame()
	if hasExactText(tester, "重命名会话") {
		t.Fatalf("outside click must close the menu, texts=%q", tester.Texts())
	}
	if selectedConversationID.Get() != "conv-b" {
		t.Fatalf("outside click must still act, selection = %q", selectedConversationID.Get())
	}

	// 点击空白区域：菜单关闭。
	rightClickLabel(t, tester, "项目 A")
	if !hasExactText(tester, "重命名会话") {
		t.Fatalf("menu must reopen on right-click, texts=%q", tester.Texts())
	}
	tester.ClickAt(ui.Point{X: 30, Y: 650})
	tester.Frame()
	if hasExactText(tester, "重命名会话") {
		t.Fatalf("blank click must close the menu, texts=%q", tester.Texts())
	}

	// Esc 关闭。
	rightClickLabel(t, tester, "项目 A")
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if hasExactText(tester, "重命名会话") {
		t.Fatalf("Escape must close the menu, texts=%q", tester.Texts())
	}
}

func TestSessionRowMenuButtonOpensPopover(t *testing.T) {
	tester := setupSessionsView(t)

	rowBefore, ok := tester.Find("项目 A")
	if !ok {
		t.Fatalf("row rect missing, texts=%q", tester.Texts())
	}
	if err := tester.Click("项目 A 操作"); err != nil {
		t.Fatalf("open row menu: %v", err)
	}
	tester.Frame()
	for _, label := range []string{"重命名会话", "删除会话"} {
		if !hasExactText(tester, label) {
			t.Fatalf("menu item %q missing, texts=%q", label, tester.Texts())
		}
	}
	assertFloatingMenuGeometry(t, tester, "重命名会话")
	assertRowStable(t, tester, "项目 A", rowBefore)
	// 「···」菜单以按钮矩形为锚点：面板紧贴按钮下方弹出。
	toggleRect, ok := tester.Find("项目 A 操作")
	if !ok {
		t.Fatalf("toggle rect missing, texts=%q", tester.Texts())
	}
	panel, ok := tester.Find("上下文菜单")
	if !ok {
		t.Fatalf("toggle context menu panel missing, texts=%q", tester.Texts())
	}
	if panel.Y < toggleRect.Y+toggleRect.H-1 || panel.Y > toggleRect.Y+toggleRect.H+8 {
		t.Fatalf("toggle menu panel Y = %.1f, want just below toggle (%.1f..%.1f)",
			panel.Y, toggleRect.Y+toggleRect.H, toggleRect.Y+toggleRect.H+8)
	}

	// 再点「···」收起菜单。
	if err := tester.Click("项目 A 操作"); err != nil {
		t.Fatalf("close row menu: %v", err)
	}
	tester.Frame()
	if hasExactText(tester, "重命名会话") {
		t.Fatalf("menu must close on second toggle, texts=%q", tester.Texts())
	}

	// 菜单展开时点击行主体：菜单关闭，且该点击照常选中会话。
	var selected []string
	SetHooks(Hooks{OnSelectConversation: func(id string) { selected = append(selected, id) }})
	defer SetHooks(Hooks{})
	if err := tester.Click("项目 A 操作"); err != nil {
		t.Fatalf("reopen row menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("项目 A"); err != nil {
		t.Fatalf("click row body: %v", err)
	}
	tester.Frame()
	if hasExactText(tester, "重命名会话") {
		t.Fatalf("outside click must close the menu, texts=%q", tester.Texts())
	}
	if len(selected) == 0 || selected[len(selected)-1] != "conv-a" || selectedConversationID.Get() != "conv-a" {
		t.Fatalf("selection = %v, signal = %q", selected, selectedConversationID.Get())
	}

	// 重新打开菜单：菜单项执行动作后关闭并打开重命名对话框（对话框标题
	// 与菜单项同名，用面板 Label 判定菜单已收起）。
	if err := tester.Click("项目 A 操作"); err != nil {
		t.Fatalf("reopen menu for rename: %v", err)
	}
	tester.Frame()
	if err := tester.Click("重命名会话"); err != nil {
		t.Fatalf("choose rename from open menu: %v", err)
	}
	tester.Frame()
	if _, ok := tester.Find("上下文菜单"); ok {
		t.Fatalf("menu must close after choosing an item, texts=%q", tester.Texts())
	}
	if !hasExactText(tester, "所属设备：办公室副机") {
		t.Fatalf("rename dialog must open, texts=%q", tester.Texts())
	}
}

func TestSessionRowRenameTargetsRowConversation(t *testing.T) {
	tester := setupSessionsView(t)
	var gotConv, gotName string
	SetHooks(Hooks{OnRenameConversation: func(conversationID, name string) {
		gotConv, gotName = conversationID, name
	}})
	defer SetHooks(Hooks{})

	// 行菜单重命名任意会话：不要求它是当前聊天窗口（此处窗口为空）。
	if err := tester.Click("会议记录 操作"); err != nil {
		t.Fatalf("open pinned row menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("重命名会话"); err != nil {
		t.Fatalf("open rename dialog: %v", err)
	}
	tester.Frame()
	for _, text := range []string{"重命名会话", "所属设备：置顶设备"} {
		if !hasExactText(tester, text) {
			t.Fatalf("rename dialog text %q missing, texts=%q", text, tester.Texts())
		}
	}
	if renameDraft.Get() != "会议记录" {
		t.Fatalf("draft prefill = %q, want 会议记录", renameDraft.Get())
	}
	renameDraft.Set("  置顶改名  ")
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("submit rename: %v", err)
	}
	if gotConv != "conv-pin" || gotName != "置顶改名" {
		t.Fatalf("OnRenameConversation = (%q,%q)", gotConv, gotName)
	}
	if !renameBusy.Get() {
		t.Fatalf("rename must be busy after submit")
	}

	// 串会话结果不关闭对话框；目标结果成功回写并关闭。
	NotifyRenameResult("conv-a", appruntime.ConversationSnapshot{ConversationID: "conv-a", Name: "别的会话"}, nil)
	tester.Frame()
	if !hasExactText(tester, "重命名会话") {
		t.Fatalf("foreign result must keep dialog open, texts=%q", tester.Texts())
	}
	NotifyRenameResult("conv-pin", appruntime.ConversationSnapshot{
		ConversationID: "conv-pin", PeerDeviceID: "peer-pin", PeerDeviceName: "置顶设备", Name: "置顶改名",
	}, nil)
	tester.Frame()
	if hasExactText(tester, "重命名会话") {
		t.Fatalf("dialog must close on success, texts=%q", tester.Texts())
	}
	if !tester.HasText("置顶改名") {
		t.Fatalf("row must show new name, texts=%q", tester.Texts())
	}
}

func TestSessionDeleteConfirmFlow(t *testing.T) {
	tester := setupSessionsView(t)
	var deleted []string
	SetHooks(Hooks{OnDeleteConversation: func(conversationID string) {
		deleted = append(deleted, conversationID)
	}})
	defer SetHooks(Hooks{})

	if err := tester.Click("项目 A"); err != nil {
		t.Fatalf("select row: %v", err)
	}
	tester.Frame()
	if err := tester.Click("项目 A 操作"); err != nil {
		t.Fatalf("open row menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("删除会话"); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	tester.Frame()
	if !hasExactText(tester, "删除会话") {
		t.Fatalf("confirm dialog title missing, texts=%q", tester.Texts())
	}
	if !tester.HasText("删除后，本机将清空「项目 A」的会话记录，但保留设备。") {
		t.Fatalf("confirm description missing, texts=%q", tester.Texts())
	}
	if !hasExactText(tester, "取消") || !hasExactText(tester, "删除") {
		t.Fatalf("confirm buttons missing, texts=%q", tester.Texts())
	}

	if err := tester.Click("删除"); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	tester.Frame()
	if len(deleted) != 1 || deleted[0] != "conv-a" {
		t.Fatalf("OnDeleteConversation = %v", deleted)
	}
	if !deleteConversationBusy.Get() || !hasExactText(tester, "处理中…") {
		t.Fatalf("busy state missing, busy=%v texts=%q", deleteConversationBusy.Get(), tester.Texts())
	}
	if !hasExactText(tester, "删除会话") {
		t.Fatalf("dialog must stay open while busy, texts=%q", tester.Texts())
	}

	// 重复确认不得重复触发命令。
	confirmDeleteConversation()
	if len(deleted) != 1 {
		t.Fatalf("duplicate confirm must be guarded, deleted=%v", deleted)
	}

	NotifyDeleteConversationResult("conv-a", nil)
	tester.Frame()
	if hasExactText(tester, "删除会话") {
		t.Fatalf("dialog must close on success, texts=%q", tester.Texts())
	}
	if hasExactText(tester, "项目 A") {
		t.Fatalf("deleted row must disappear, texts=%q", tester.Texts())
	}
	if selectedConversationID.Get() != "" {
		t.Fatalf("selection must clear after delete, got %q", selectedConversationID.Get())
	}
}

func TestSessionDeleteFailureKeepsDialog(t *testing.T) {
	tester := setupSessionsView(t)
	deleted := 0
	SetHooks(Hooks{OnDeleteConversation: func(string) { deleted++ }})
	defer SetHooks(Hooks{})

	if err := tester.Click("项目 B 操作"); err != nil {
		t.Fatalf("open row menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("删除会话"); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	tester.Frame()
	if err := tester.Click("删除"); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	tester.Frame()
	if deleted != 1 {
		t.Fatalf("OnDeleteConversation calls = %d, want 1", deleted)
	}

	NotifyDeleteConversationResult("conv-b", errors.New("down"))
	tester.Frame()
	if deleteConversationBusy.Get() {
		t.Fatalf("busy must clear after failure")
	}
	if !hasExactText(tester, "删除会话") {
		t.Fatalf("dialog must stay open on failure, texts=%q", tester.Texts())
	}
	if !tester.HasText("删除会话失败") {
		t.Fatalf("failure error line missing, texts=%q", tester.Texts())
	}
	if !hasExactText(tester, "项目 B") {
		t.Fatalf("row must remain after failure, texts=%q", tester.Texts())
	}

	// 取消关闭对话框且不触发命令。
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("cancel dialog: %v", err)
	}
	tester.Frame()
	if hasExactText(tester, "删除会话") {
		t.Fatalf("cancel must close dialog, texts=%q", tester.Texts())
	}
	if deleted != 1 {
		t.Fatalf("cancel must not trigger OnDeleteConversation again, calls=%d", deleted)
	}
}

func TestSessionDeleteStaleResultKeepsOtherDialog(t *testing.T) {
	tester := setupSessionsView(t)
	SetHooks(Hooks{OnDeleteConversation: func(string) {}})
	defer SetHooks(Hooks{})

	if err := tester.Click("项目 B 操作"); err != nil {
		t.Fatalf("open row menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("删除会话"); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	tester.Frame()

	// 目标为 B 的对话框不被 A 的结果关闭；A 仍从快照移除。
	NotifyDeleteConversationResult("conv-a", nil)
	tester.Frame()
	if !hasExactText(tester, "删除会话") {
		t.Fatalf("stale result must not close target dialog, texts=%q", tester.Texts())
	}
	if hasExactText(tester, "项目 A") {
		t.Fatalf("stale result still applies snapshot removal, texts=%q", tester.Texts())
	}
}

// TestSessionDeleteEscapeCloseStillReportsFailure 锁定 ui.Dialog 引擎语义
// 下的反馈兜底：Escape/背板关闭对话框后失败仍经会话侧栏错误行浮现。
func TestSessionDeleteEscapeCloseStillReportsFailure(t *testing.T) {
	tester := setupSessionsView(t)
	SetHooks(Hooks{OnDeleteConversation: func(string) {}})
	defer SetHooks(Hooks{})

	if err := tester.Click("项目 B 操作"); err != nil {
		t.Fatalf("open row menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("删除会话"); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	tester.Frame()
	if err := tester.Click("删除"); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	tester.Frame()

	// Escape 关闭属引擎语义（对齐 3.4 G-6c）；失败仍不得静默。
	deleteConversationConfirmOpen.Set(false)
	tester.Frame()
	NotifyDeleteConversationResult("conv-b", errors.New("down"))
	tester.Frame()
	if deleteConversationBusy.Get() {
		t.Fatalf("busy must clear after failure")
	}
	if !tester.HasText("删除会话失败") {
		t.Fatalf("failure must surface via sidebar error row, texts=%q", tester.Texts())
	}
	if !hasExactText(tester, "项目 B") {
		t.Fatalf("row must remain after failure, texts=%q", tester.Texts())
	}
}

// TestSessionDeleteKeepsOtherSelection 锁定选中清空的限定：仅当删除的是
// 选中会话才清空选中。
func TestSessionDeleteKeepsOtherSelection(t *testing.T) {
	tester := setupSessionsView(t)
	SetHooks(Hooks{OnDeleteConversation: func(string) {}})
	defer SetHooks(Hooks{})

	if err := tester.Click("项目 A"); err != nil {
		t.Fatalf("select row: %v", err)
	}
	tester.Frame()
	if err := tester.Click("项目 B 操作"); err != nil {
		t.Fatalf("open row menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("删除会话"); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	tester.Frame()
	if err := tester.Click("删除"); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	tester.Frame()

	NotifyDeleteConversationResult("conv-b", nil)
	tester.Frame()
	if selectedConversationID.Get() != "conv-a" {
		t.Fatalf("selection must stay conv-a, got %q", selectedConversationID.Get())
	}
	if hasExactText(tester, "项目 B") {
		t.Fatalf("deleted row must disappear, texts=%q", tester.Texts())
	}
	if !hasExactText(tester, "项目 A") {
		t.Fatalf("selected row must remain, texts=%q", tester.Texts())
	}
}

// TestSessionRowRenameFromView 在完整 View 上验证行菜单重命名：无选中
// 会话时聊天面板不渲染，对话框必须由 mainPane 挂载才能出现。
func TestSessionRowRenameFromView(t *testing.T) {
	resetWorkbench(t, sessionSnapshot())
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	if err := tester.Click("项目 A 操作"); err != nil {
		t.Fatalf("open row menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("重命名会话"); err != nil {
		t.Fatalf("open rename dialog: %v", err)
	}
	tester.Frame()
	if !hasExactText(tester, "所属设备：办公室副机") {
		t.Fatalf("rename dialog must render without chat selection, texts=%q", tester.Texts())
	}
	if renameDraft.Get() != "项目 A" {
		t.Fatalf("draft prefill = %q, want 项目 A", renameDraft.Get())
	}
}
