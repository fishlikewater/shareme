package desktopapp

import (
	"log"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

// deleteChatMessage 异步删除单条消息：成功从快照与聊天窗口移除并通知视图；
// 失败仅记录日志并回调（视图显示「删除消息失败」）。语义对齐 v3
// handleDeleteMessage（无确认对话框）。
func deleteChatMessage(
	st *store.Store,
	remove func(messageID string) error,
	notify func(messageID string, err error),
	messageID string,
) {
	if messageID == "" {
		return
	}
	go func() {
		if err := remove(messageID); err != nil {
			log.Printf("delete message %s: %v", messageID, err)
			notify(messageID, err)
			return
		}
		st.RemoveMessage(messageID)
		notify(messageID, nil)
	}()
}

// deleteChatMessages 批量删除所选消息：成功逐条从快照/聊天窗口移除并回写
// 会话快照，失败仅记录日志并回调（视图显示「批量删除消息失败」）。
func deleteChatMessages(
	st *store.Store,
	history *chatHistory,
	remove func(conversationID string, messageIDs []string) (appruntime.ConversationSnapshot, error),
	notify func(conversationID string, err error),
	conversationID string,
	messageIDs []string,
) {
	if conversationID == "" || len(messageIDs) == 0 {
		return
	}
	ids := append([]string(nil), messageIDs...)
	go func() {
		updated, err := remove(conversationID, ids)
		if err != nil {
			log.Printf("delete messages %s %v: %v", conversationID, ids, err)
			notify(conversationID, err)
			return
		}
		for _, messageID := range ids {
			st.RemoveMessage(messageID)
		}
		if history != nil {
			history.RemoveMessages(ids)
		}
		if updated.ConversationID != "" {
			st.UpsertConversation(updated)
		}
		notify(conversationID, nil)
	}()
}
