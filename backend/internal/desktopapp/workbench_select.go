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

// selectConversation 处理会话选择：带未读的会话先记录未读分界（lastReadAt），
// 再异步标记已读（单飞防重）；成功后清除分界并回写快照，失败仅记录日志。
// 语义对齐 v3 AppShell 选中标记已读与 unreadBoundary 时序。
func selectConversation(
	st *store.Store,
	tracker *markReadTracker,
	markRead func(string) (appruntime.ConversationSnapshot, error),
	conversationID string,
) {
	var target *appruntime.ConversationSnapshot
	for _, conversation := range st.Snapshot().Conversations {
		if conversation.ConversationID == conversationID {
			found := conversation
			target = &found
			break
		}
	}
	if target == nil || target.UnreadCount <= 0 {
		return
	}
	if target.LastReadAt != "" {
		st.SetUnreadBoundary(store.UnreadBoundary{
			ConversationID: conversationID,
			LastReadAt:     target.LastReadAt,
		})
	}
	if !tracker.acquire(conversationID) {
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
		st.ClearUnreadBoundary(conversationID)
	}()
}
