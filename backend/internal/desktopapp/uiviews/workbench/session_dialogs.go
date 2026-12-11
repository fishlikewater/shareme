package workbench

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/desktopapp/uiviews/store"
)

var (
	deleteConversationConfirmOpen = ui.NewSignal(false)
	deleteConversationTargetID    = ui.NewSignal("")
	deleteConversationBusy        = ui.NewSignal(false)
)

// conversationDisplayLabel 删除确认中的会话展示名：与侧栏行一致
// （自定义名→设备备注/名）。
func conversationDisplayLabel(st *store.Store, conversationID string) string {
	for _, item := range BuildSessionItems(st.Snapshot()) {
		if item.ConversationID == conversationID {
			return SessionLabel(item)
		}
	}
	return "未知会话"
}

func openDeleteConversationConfirm(st *store.Store, conversationID string) {
	if conversationID == "" || deleteConversationBusy.Get() {
		return
	}
	deleteConversationTargetID.Set(conversationID)
	sessionCommandError.Set("")
	deleteConversationConfirmOpen.Set(true)
}

func confirmDeleteConversation() {
	conversationID := deleteConversationTargetID.Get()
	if conversationID == "" || deleteConversationBusy.Get() || viewHooks.OnDeleteConversation == nil {
		return
	}
	deleteConversationBusy.Set(true)
	sessionCommandError.Set("")
	viewHooks.OnDeleteConversation(conversationID)
}

// NotifyDeleteConversationResult 应用删除会话结果：成功级联移除快照、
// 清空选中并关闭对话框（仅当目标仍一致）；失败保留对话框并显示错误行。
func NotifyDeleteConversationResult(conversationID string, err error) {
	deleteConversationBusy.Set(false)
	if err != nil {
		sessionCommandError.Set("删除会话失败")
		return
	}
	sessionCommandError.Set("")
	store.Default().RemoveConversation(conversationID)
	if selectedConversationID.Get() == conversationID {
		selectedConversationID.Set("")
	}
	if deleteConversationTargetID.Get() == conversationID {
		deleteConversationConfirmOpen.Set(false)
	}
}

// deleteConversationDialog 删除会话确认框（对齐 v3 ConfirmDialog 的
// busy 语义：操作期间对话框保持打开）。
func deleteConversationDialog(st *store.Store) {
	ui.Dialog(deleteConversationConfirmOpen, func(panel ui.Element) {
		ui.Column().
			Style(s.Gap(8), s.Width(420), s.Padding(16), s.Radius(12), s.Background(fileCardBg)).
			Children(func() {
				ui.Text("删除会话").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(textColor))
				ui.Text(func() string {
					return fmt.Sprintf("删除后，本机将清空「%s」的会话记录，但保留设备。",
						conversationDisplayLabel(st, deleteConversationTargetID.Get()))
				}).Style(s.FontSize(11), s.TextColor(secondaryColor))
				ui.Text(func() string {
					return sessionCommandError.Get()
				}).Style(s.FontSize(10), s.TextColor(errorColor))
				ui.Row().
					Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).
					Children(func() {
						ui.ButtonBase().
							AccessDisabled(func() bool { return deleteConversationBusy.Get() }).
							OnClick(func() {
								if !deleteConversationBusy.Get() {
									deleteConversationConfirmOpen.Set(false)
								}
							}).
							Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(navActiveBg)).
							Children(func() {
								ui.Text("取消").Style(s.FontSize(10), s.TextColor(secondaryColor))
							})
						ui.ButtonBase().
							AccessDisabled(func() bool { return deleteConversationBusy.Get() }).
							OnClick(func() { confirmDeleteConversation() }).
							Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(errorColor)).
							Children(func() {
								ui.Text(func() string {
									if deleteConversationBusy.Get() {
										return "处理中…"
									}
									return "删除"
								}).Style(s.FontSize(10), s.TextColor(onAccent))
							})
					})
			})
	})
}
