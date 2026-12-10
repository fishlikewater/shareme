package desktopapp

import (
	"log"
	"sort"
	"sync"
	"time"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

// chatHistory 平移 v3 useConversationHistory 的窗口状态机：
// 会话切换守卫、单飞、过期响应丢弃、older 合并去重与搜索命中跳转。
type chatHistory struct {
	st           *store.Store
	loadPage     func(conversationID, beforeCursor string) (appruntime.MessageHistoryPageSnapshot, error)
	loadEndingAt func(conversationID, endingAtCursor string) (appruntime.MessageHistoryPageSnapshot, error)

	mu sync.Mutex
	// seq 是窗口替换类请求（跳转/重载）的序号：慢响应回来时序号已变
	// 则丢弃，避免同会话快速操作互相覆盖。
	seq int64
}

func newChatHistory(
	st *store.Store,
	loadPage func(conversationID, beforeCursor string) (appruntime.MessageHistoryPageSnapshot, error),
	loadEndingAt func(conversationID, endingAtCursor string) (appruntime.MessageHistoryPageSnapshot, error),
) *chatHistory {
	return &chatHistory{st: st, loadPage: loadPage, loadEndingAt: loadEndingAt}
}

// Open 切换到会话并加载最新一页；会话未变则保留现有窗口。
func (h *chatHistory) Open(conversationID string) {
	if conversationID == "" {
		return
	}
	h.mu.Lock()
	current := h.st.ChatWindow()
	if current.ConversationID == conversationID {
		h.mu.Unlock()
		return
	}
	h.seq++
	requestSeq := h.seq
	h.st.SetChatWindow(store.ChatWindow{ConversationID: conversationID, Loading: true})
	h.mu.Unlock()
	h.loadLatest(conversationID, requestSeq)
}

// ReloadLatest 强制重载当前会话的最新页（回到底部语义）。
func (h *chatHistory) ReloadLatest() {
	conversationID := h.st.ChatWindow().ConversationID
	if conversationID == "" {
		return
	}
	h.mu.Lock()
	h.seq++
	requestSeq := h.seq
	h.st.SetChatWindow(store.ChatWindow{ConversationID: conversationID, Loading: true})
	h.mu.Unlock()
	h.loadLatest(conversationID, requestSeq)
}

// LoadOlder 加载更早一页；loading/无更多/无游标时跳过（单飞由窗口 Loading 保证）。
func (h *chatHistory) LoadOlder() {
	h.mu.Lock()
	window := h.st.ChatWindow()
	if window.ConversationID == "" || window.Loading || !window.HasMore || window.NextCursor == "" {
		h.mu.Unlock()
		return
	}
	requestConversationID := window.ConversationID
	cursor := window.NextCursor
	window.Loading = true
	window.Error = ""
	h.st.SetChatWindow(window)
	h.mu.Unlock()

	go func() {
		page, err := h.loadPage(requestConversationID, cursor)
		h.mu.Lock()
		defer h.mu.Unlock()
		current := h.st.ChatWindow()
		if current.ConversationID != requestConversationID {
			return
		}
		if err != nil {
			log.Printf("load chat history %s: %v", requestConversationID, err)
			current.Loading = false
			current.Error = "加载历史消息失败"
			h.st.SetChatWindow(current)
			return
		}
		current.OlderMessages = mergeOlderMessages(current.OlderMessages, page.Messages)
		current.HasMore = page.HasMore
		current.NextCursor = page.NextCursor
		current.Loading = false
		current.Error = ""
		h.st.SetChatWindow(current)
	}()
}

func (h *chatHistory) loadLatest(conversationID string, requestSeq int64) {
	go func() {
		page, err := h.loadPage(conversationID, "")
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.seq != requestSeq {
			return
		}
		current := h.st.ChatWindow()
		if current.ConversationID != conversationID {
			return
		}
		if err != nil {
			log.Printf("open chat %s: %v", conversationID, err)
			current.Loading = false
			current.Error = "加载历史消息失败"
			h.st.SetChatWindow(current)
			return
		}
		h.st.SetChatWindow(store.ChatWindow{
			ConversationID: conversationID,
			OlderMessages:  page.Messages,
			HasMore:        page.HasMore,
			NextCursor:     page.NextCursor,
		})
	}()
}

// JumpToMessage 以搜索命中游标加载 endingAt 页替换窗口，锚定并高亮目标
// 消息；会话已切换或响应过期时丢弃。语义对齐 v3 history.jumpToMessage。
func (h *chatHistory) JumpToMessage(hit appruntime.MessageSearchHitSnapshot) {
	conversationID := hit.Message.ConversationID
	if conversationID == "" || hit.Cursor == "" {
		return
	}
	h.mu.Lock()
	current := h.st.ChatWindow()
	if current.ConversationID != conversationID {
		h.mu.Unlock()
		return
	}
	h.seq++
	requestSeq := h.seq
	current.Loading = true
	current.Error = ""
	h.st.SetChatWindow(current)
	h.mu.Unlock()

	go func() {
		page, err := h.loadEndingAt(conversationID, hit.Cursor)
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.seq != requestSeq {
			return
		}
		current := h.st.ChatWindow()
		if current.ConversationID != conversationID {
			return
		}
		if err != nil {
			log.Printf("jump to message %s: %v", hit.Message.MessageID, err)
			current.Loading = false
			current.Error = "加载历史消息失败"
			h.st.SetChatWindow(current)
			return
		}
		h.st.SetChatWindow(store.ChatWindow{
			ConversationID:     conversationID,
			OlderMessages:      page.Messages,
			HasMore:            page.HasMore,
			NextCursor:         page.NextCursor,
			Anchored:           true,
			HighlightMessageID: hit.Message.MessageID,
		})
	}()
}

// RemoveMessages 从聊天窗口移除给定消息（批量删除回写）；高亮消息被删时
// 清空高亮，锚定状态保留（窗口仍为跳转页）。
func (h *chatHistory) RemoveMessages(messageIDs []string) {
	if len(messageIDs) == 0 {
		return
	}
	removed := make(map[string]bool, len(messageIDs))
	for _, messageID := range messageIDs {
		removed[messageID] = true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	window := h.st.ChatWindow()
	if len(window.OlderMessages) > 0 {
		older := make([]appruntime.MessageSnapshot, 0, len(window.OlderMessages))
		for _, message := range window.OlderMessages {
			if !removed[message.MessageID] {
				older = append(older, message)
			}
		}
		window.OlderMessages = older
	}
	if removed[window.HighlightMessageID] {
		window.HighlightMessageID = ""
	}
	h.st.SetChatWindow(window)
}

// mergeOlderMessages 对齐 v3：已有消息优先，新增去重后按时间排序。
func mergeOlderMessages(current, incoming []appruntime.MessageSnapshot) []appruntime.MessageSnapshot {
	byID := make(map[string]appruntime.MessageSnapshot, len(current)+len(incoming))
	for _, message := range current {
		byID[message.MessageID] = message
	}
	for _, message := range incoming {
		if _, exists := byID[message.MessageID]; !exists {
			byID[message.MessageID] = message
		}
	}
	merged := make([]appruntime.MessageSnapshot, 0, len(byID))
	for _, message := range byID {
		merged = append(merged, message)
	}
	sort.Slice(merged, func(i, j int) bool {
		return compareChatRecency(merged[i], merged[j]) < 0
	})
	return merged
}

func compareChatRecency(left, right appruntime.MessageSnapshot) int {
	if cmp := compareChatCreatedAt(left.CreatedAt, right.CreatedAt); cmp != 0 {
		return cmp
	}
	if left.MessageID < right.MessageID {
		return -1
	}
	if left.MessageID > right.MessageID {
		return 1
	}
	return 0
}

func compareChatCreatedAt(left, right string) int {
	leftTime, leftOK := parseChatTimestamp(left)
	rightTime, rightOK := parseChatTimestamp(right)
	if leftOK && rightOK {
		return leftTime.Compare(rightTime)
	}
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

func parseChatTimestamp(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}
