package workbench

import (
	"errors"
	"strings"
	"testing"

	appruntime "shareme/backend/internal/app"
)

func TestClampRenameName(t *testing.T) {
	if got := clampRenameName("  烟雾改名  "); got != "烟雾改名" {
		t.Fatalf("trim = %q", got)
	}
	long := strings.Repeat("名", 40)
	if got := clampRenameName(long); len([]rune(got)) != 32 {
		t.Fatalf("clamp length = %d, want 32", len([]rune(got)))
	}
	if got := clampRenameName("   "); got != "" {
		t.Fatalf("blank = %q, want empty", got)
	}
}

func TestChatRenameDialogFlow(t *testing.T) {
	tester, _ := setupChat(t)

	var gotConv, gotName string
	SetHooks(Hooks{OnRenameConversation: func(conversationID, name string) {
		gotConv, gotName = conversationID, name
	}})
	defer SetHooks(Hooks{})

	if err := tester.RightClick("项目 A"); err != nil {
		t.Fatalf("open session menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("重命名会话"); err != nil {
		t.Fatalf("open rename dialog: %v", err)
	}
	tester.Frame()
	for _, text := range []string{"重命名会话", "所属设备：办公室副机", "留空保存会恢复显示设备名称。"} {
		if !tester.HasText(text) {
			t.Fatalf("rename dialog text %q missing, texts=%q", text, tester.Texts())
		}
	}
	if renameDraft.Get() != "项目 A" {
		t.Fatalf("draft prefill = %q, want 项目 A", renameDraft.Get())
	}

	renameDraft.Set("  烟雾改名  ")
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("submit rename: %v", err)
	}
	if gotConv != "conv-a" || gotName != "烟雾改名" {
		t.Fatalf("OnRenameConversation = (%q,%q)", gotConv, gotName)
	}
	if !renameBusy.Get() {
		t.Fatalf("rename must be busy after submit")
	}

	// 失败路径：保留对话框并显示错误行
	NotifyRenameResult("conv-a", appruntime.ConversationSnapshot{}, errors.New("down"))
	tester.Frame()
	if renameBusy.Get() {
		t.Fatalf("busy must clear after failure")
	}
	if !tester.HasText("重命名会话失败") || !tester.HasText("重命名会话") {
		t.Fatalf("failure must keep dialog with error, texts=%q", tester.Texts())
	}

	// 串会话结果忽略
	NotifyRenameResult("conv-b", appruntime.ConversationSnapshot{}, errors.New("down"))
	tester.Frame()

	// 成功路径：回写快照并关闭对话框
	updated := appruntime.ConversationSnapshot{
		ConversationID: "conv-a", PeerDeviceID: "peer-1", PeerDeviceName: "办公室副机", Name: "烟雾改名",
	}
	NotifyRenameResult("conv-a", updated, nil)
	tester.Frame()
	if tester.HasText("重命名会话") {
		t.Fatalf("dialog must close on success, texts=%q", tester.Texts())
	}
	if !tester.HasText("烟雾改名") {
		t.Fatalf("header must show new name, texts=%q", tester.Texts())
	}

	// 取消路径；重开对话框后串会话成功/失败结果都必须忽略
	if err := tester.RightClick("烟雾改名"); err != nil {
		t.Fatalf("open session menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("重命名会话"); err != nil {
		t.Fatalf("reopen rename dialog: %v", err)
	}
	tester.Frame()
	NotifyRenameResult("conv-b", appruntime.ConversationSnapshot{ConversationID: "conv-b", Name: "别的会话"}, nil)
	NotifyRenameResult("conv-b", appruntime.ConversationSnapshot{}, errors.New("down"))
	tester.Frame()
	if tester.HasText("重命名会话失败") || tester.HasText("别的会话") {
		t.Fatalf("foreign rename result must be ignored, texts=%q", tester.Texts())
	}
	if !tester.HasText("重命名会话") {
		t.Fatalf("foreign result must not close dialog, texts=%q", tester.Texts())
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("cancel rename dialog: %v", err)
	}
	tester.Frame()
	if tester.HasText("重命名会话") {
		t.Fatalf("cancel must close dialog, texts=%q", tester.Texts())
	}
}

func TestChatRenameBlankRestoresDeviceName(t *testing.T) {
	tester, _ := setupChat(t)
	var gotName string
	SetHooks(Hooks{OnRenameConversation: func(_, name string) { gotName = name }})
	defer SetHooks(Hooks{})

	if err := tester.RightClick("项目 A"); err != nil {
		t.Fatalf("open session menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("重命名会话"); err != nil {
		t.Fatalf("open rename dialog: %v", err)
	}
	tester.Frame()
	renameDraft.Set("   ")
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("submit blank rename: %v", err)
	}
	if gotName != "" {
		t.Fatalf("blank rename must submit empty name, got %q", gotName)
	}
}

func TestRenameDialogClosesOnConversationSwitch(t *testing.T) {
	tester, _ := setupChat(t)

	if err := tester.RightClick("项目 A"); err != nil {
		t.Fatalf("open session menu: %v", err)
	}
	tester.Frame()
	if err := tester.Click("重命名会话"); err != nil {
		t.Fatalf("open rename dialog: %v", err)
	}
	tester.Frame()
	if !tester.HasText("重命名会话") {
		t.Fatalf("rename dialog must open, texts=%q", tester.Texts())
	}

	selectSessionByID("conv-b")
	tester.Frame()
	if renameOpen.Get() || tester.HasText("重命名会话") {
		t.Fatalf("rename dialog must close on switch, open=%v texts=%q", renameOpen.Get(), tester.Texts())
	}
}
