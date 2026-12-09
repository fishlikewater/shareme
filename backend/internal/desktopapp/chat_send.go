package desktopapp

import (
	"log"
	"strings"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

// sendChatText 异步发送文字消息：成功回写快照并通知视图（清草稿），
// 失败仅记录日志并通知视图保留草稿。通知携带发起会话，视图据此隔离
// 串会话结果。语义对齐 v3 ChatPane 发送流程。
func sendChatText(
	st *store.Store,
	send func(conversationID, body string) (appruntime.MessageSnapshot, error),
	notify func(conversationID string, ok bool, errMsg string),
	conversationID, body string,
) {
	body = strings.TrimSpace(body)
	if conversationID == "" || body == "" {
		return
	}
	go func() {
		message, err := send(conversationID, body)
		if err != nil {
			log.Printf("send text %s: %v", conversationID, err)
			notify(conversationID, false, "发送失败")
			return
		}
		st.UpsertMessage(message)
		notify(conversationID, true, "")
	}()
}
