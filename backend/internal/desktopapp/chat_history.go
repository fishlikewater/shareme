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
// 会话切换守卫、单飞、过期响应丢弃、older 合并去重。
type chatHistory struct {
	st       *store.Store
	loadPage func(conversationID, beforeCursor string) (appruntime.MessageHistoryPageSnapshot, error)

	mu sync.Mutex
}

func newChatHistory(st *store.Store, loadPage func(conversationID, beforeCursor string) (appruntime.MessageHistoryPageSnapshot, error)) *chatHistory {
	return &chatHistory{st: st, loadPage: loadPage}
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
	h.st.SetChatWindow(store.ChatWindow{ConversationID: conversationID, Loading: true})
	h.mu.Unlock()
	h.loadLatest(conversationID)
}

// ReloadLatest 强制重载当前会话的最新页（回到底部语义）。
func (h *chatHistory) ReloadLatest() {
	conversationID := h.st.ChatWindow().ConversationID
	if conversationID == "" {
		return
	}
	h.mu.Lock()
	h.st.SetChatWindow(store.ChatWindow{ConversationID: conversationID, Loading: true})
	h.mu.Unlock()
	h.loadLatest(conversationID)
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

func (h *chatHistory) loadLatest(conversationID string) {
	go func() {
		page, err := h.loadPage(conversationID, "")
		h.mu.Lock()
		defer h.mu.Unlock()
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
