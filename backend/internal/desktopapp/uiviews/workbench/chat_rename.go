package workbench

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

var (
	renameOpen  = ui.NewSignal(false)
	renameDraft = ui.NewSignal("")
	renameBusy  = ui.NewSignal(false)
	renameError = ui.NewSignal("")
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

// openRenameDialog 用当前会话名预填重命名对话框（对齐 v3 RenameConversationDialog）。
func openRenameDialog(st *store.Store) {
	conversationID := st.ChatWindow().ConversationID
	if conversationID == "" {
		return
	}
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
	conversationID := st.ChatWindow().ConversationID
	if conversationID == "" || viewHooks.OnRenameConversation == nil {
		return
	}
	renameBusy.Set(true)
	renameError.Set("")
	viewHooks.OnRenameConversation(conversationID, clampRenameName(renameDraft.Get()))
}

// NotifyRenameResult 应用重命名结果：仅在发起会话仍为当前窗口时生效，
// 成功回写会话快照并关闭对话框，失败保留对话框并显示错误行。
func NotifyRenameResult(conversationID string, updated appruntime.ConversationSnapshot, err error) {
	renameBusy.Set(false)
	st := store.Default()
	if st.ChatWindow().ConversationID != conversationID {
		return
	}
	if err != nil {
		renameError.Set("重命名会话失败")
		return
	}
	if updated.ConversationID != "" {
		st.UpsertConversation(updated)
	}
	renameOpen.Set(false)
}

// renameDialog 绘制重命名对话框。
func renameDialog(st *store.Store) {
	ui.Dialog(renameOpen, func(panel ui.Element) {
		ui.Column().
			Style(s.Gap(8), s.Width(380), s.Padding(16), s.Radius(12), s.Background(fileCardBg)).
			Children(func() {
				ui.Text("重命名会话").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(textColor))
				ui.Text(func() string {
					return "所属设备：" + conversationOwnerLabel(st, st.ChatWindow().ConversationID)
				}).Style(s.FontSize(11), s.TextColor(mutedColor))
				ui.TextInput(renameDraft).
					Placeholder("输入会话名称").
					MaxLength(32).
					ReadOnly(func() bool { return renameBusy.Get() }).
					OnSubmit(func() { submitRename(st) }).
					Style(s.Width(s.Fill))
				ui.Text("留空保存会恢复显示设备名称。").Style(s.FontSize(10), s.TextColor(mutedColor))
				ui.Text(func() string {
					return renameError.Get()
				}).Style(s.FontSize(10), s.TextColor(s.RGB(180, 35, 24)))
				ui.Row().
					Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).
					Children(func() {
						ui.ButtonBase().
							AccessDisabled(func() bool { return renameBusy.Get() }).
							OnClick(func() { renameOpen.Set(false) }).
							Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(navActiveBg)).
							Children(func() {
								ui.Text("取消").Style(s.FontSize(10), s.TextColor(secondaryColor))
							})
						ui.ButtonBase().
							AccessDisabled(func() bool { return renameBusy.Get() }).
							OnClick(func() { submitRename(st) }).
							Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(tealColor)).
							Children(func() {
								ui.Text("保存").Style(s.FontSize(10), s.TextColor(onAccent))
							})
					})
			})
	})
}
