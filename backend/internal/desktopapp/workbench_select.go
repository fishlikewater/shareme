package desktopapp

import (
	"log"
	"sync"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

// markReadTracker 记录在飞的标记已读请求，避免同一会话重复提交。
type markReadTracker struct {
	mu       sync.Mutex
	inflight map[string]struct{}
}

func newMarkReadTracker() *markReadTracker {
	return &markReadTracker{inflight: make(map[string]struct{})}
}

func (t *markReadTracker) acquire(conversationID string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, busy := t.inflight[conversationID]; busy {
		return false
	}
	t.inflight[conversationID] = struct{}{}
	return true
}

func (t *markReadTracker) release(conversationID string) {
	t.mu.Lock()
	delete(t.inflight, conversationID)
	t.mu.Unlock()
}

// selectConversation 处理会话选择：未读会话异步标记已读（单飞防重），
// 响应回写快照；失败仅记录日志。语义对齐 v3 AppShell 选中标记已读。
func selectConversation(
	st *store.Store,
	tracker *markReadTracker,
	markRead func(string) (appruntime.ConversationSnapshot, error),
	conversationID string,
) {
	unread := 0
	for _, conversation := range st.Snapshot().Conversations {
		if conversation.ConversationID == conversationID {
			unread = conversation.UnreadCount
			break
		}
	}
	if unread <= 0 || !tracker.acquire(conversationID) {
		return
	}
	go func() {
		defer tracker.release(conversationID)
		updated, err := markRead(conversationID)
		if err != nil {
			log.Printf("mark conversation read %s: %v", conversationID, err)
			return
		}
		st.UpsertConversation(updated)
	}()
}
