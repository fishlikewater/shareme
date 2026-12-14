package workbench

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

var (
	renameOpen     = ui.NewSignal(false)
	renameTargetID = ui.NewSignal("")
	renameDraft    = ui.NewSignal("")
	renameBusy     = ui.NewSignal(false)
	renameError    = ui.NewSignal("")
)

// conversationSnapshot 返回会话快照，未找到为零值。
func conversationSnapshot(st *store.Store, conversationID string) appruntime.ConversationSnapshot {
	for _, conversation := range st.Snapshot().Conversations {
		if conversation.ConversationID == conversationID {
			return conversation
		}
	}
	return appruntime.ConversationSnapshot{}
}

// conversationOwnerLabel 返回「所属设备」文案（对端设备名）。
func conversationOwnerLabel(st *store.Store, conversationID string) string {
	conversation := conversationSnapshot(st, conversationID)
	if strings.TrimSpace(conversation.PeerDeviceName) != "" {
		return conversation.PeerDeviceName
	}
	return "未知设备"
}

// openRenameDialog 从聊天头部发起：目标为当前聊天窗口会话。
func openRenameDialog(st *store.Store) {
	openRenameDialogForID(st, st.ChatWindow().ConversationID)
}

// openRenameDialogForID 用目标会话名预填重命名对话框（对齐 v3
// RenameConversationDialog）：会话行菜单可重命名任意会话，不依赖当前窗口。
func openRenameDialogForID(st *store.Store, conversationID string) {
	if conversationID == "" {
		return
	}
	renameTargetID.Set(conversationID)
	renameDraft.Set(conversationSnapshot(st, conversationID).Name)
	renameError.Set("")
	renameBusy.Set(false)
	renameOpen.Set(true)
}

// clampRenameName 去除首尾空白并截断到 32 个字符（v3 maxLength=32）。
func clampRenameName(raw string) string {
	runes := []rune(strings.TrimSpace(raw))
	if len(runes) > 32 {
		runes = runes[:32]
	}
	return string(runes)
}

// submitRename 提交重命名：留空保存即传空串恢复显示设备名。
func submitRename(st *store.Store) {
	if renameBusy.Get() {
		return
	}
	conversationID := renameTargetID.Get()
	if conversationID == "" || viewHooks.OnRenameConversation == nil {
		return
	}
	renameBusy.Set(true)
	renameError.Set("")
	viewHooks.OnRenameConversation(conversationID, clampRenameName(renameDraft.Get()))
}

// NotifyRenameResult 应用重命名结果：仅在仍以该会话为目标时生效，
// 成功回写会话快照并关闭对话框，失败保留对话框并显示错误行。
func NotifyRenameResult(conversationID string, updated appruntime.ConversationSnapshot, err error) {
	renameBusy.Set(false)
	if renameTargetID.Get() != conversationID {
		return
	}
	if err != nil {
		renameError.Set("重命名会话失败")
		return
	}
	if updated.ConversationID != "" {
		store.Default().UpsertConversation(updated)
	}
	renameOpen.Set(false)
}

// renameDialog 绘制重命名对话框（v3 规格直接套在 Dialog panel 上）。
func renameDialog(st *store.Store) {
	ui.Dialog(renameOpen, func(panel ui.Element) {
		panel.Label("重命名会话确认框").Style(dialogPanelAttrs()...)
		ui.Text("重命名会话").Style(dialogTitleAttrs()...)
		ui.Text(func() string {
			return "所属设备：" + conversationOwnerLabel(st, renameTargetID.Get())
		}).Style(dialogBodyAttrs()...)
		ui.TextInput(renameDraft).
			Placeholder("输入会话名称").
			MaxLength(32).
			ReadOnly(func() bool { return renameBusy.Get() }).
			OnSubmit(func() { submitRename(st) }).
			Style(append(inputAttrs(), s.Width(s.Fill))...)
		ui.Text("留空保存会恢复显示设备名称。").Style(dialogHintAttrs()...)
		ui.Text(func() string {
			return renameError.Get()
		}).Style(dialogErrorAttrs()...)
		ui.Row().
			Style(dialogActionsAttrs()...).
			Children(func() {
				ui.ButtonBase().
					AccessDisabled(func() bool { return renameBusy.Get() }).
					OnClick(func() { renameOpen.Set(false) }).
					Style(controlButtonAttrs(toneSecondary)...).
					Children(func() {
						ui.Text("取消").Style(buttonLabelAttrs(toneSecondary)...)
					})
				ui.ButtonBase().
					AccessDisabled(func() bool { return renameBusy.Get() }).
					OnClick(func() { submitRename(st) }).
					Style(controlButtonAttrs(tonePrimary)...).
					Children(func() {
						ui.Text("保存").Style(buttonLabelAttrs(tonePrimary)...)
					})
			})
	})
}
