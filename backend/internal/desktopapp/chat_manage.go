package desktopapp

import (
	"log"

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
