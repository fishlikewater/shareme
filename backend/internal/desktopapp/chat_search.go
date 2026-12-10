package desktopapp

import (
	"log"
	"strings"
	"sync"
	"time"

	appruntime "shareme/backend/internal/app"
)

// chatSearcher 是会话内搜索的防抖协调器：连续输入只执行最后一次，
// 先发出的请求在真正调用前发现序号过期即丢弃；结果回写经 notify
// （壳用 win.Update 投递到 UI 线程）。语义对齐 v3 MessageSearchPanel
// 的 300ms 防抖与 requestId 守卫。
type chatSearcher struct {
	debounce time.Duration

	mu  sync.Mutex
	seq int64
}

func newChatSearcher(debounce time.Duration) *chatSearcher {
	return &chatSearcher{debounce: debounce}
}

func (s *chatSearcher) Search(
	search func(conversationID, query string) (appruntime.MessageSearchPageSnapshot, error),
	notify func(conversationID, query string, hits []appruntime.MessageSearchHitSnapshot, err error),
	conversationID, query string,
) {
	query = strings.TrimSpace(query)
	if conversationID == "" || query == "" {
		return
	}
	s.mu.Lock()
	s.seq++
	requestSeq := s.seq
	s.mu.Unlock()

	go func() {
		time.Sleep(s.debounce)
		s.mu.Lock()
		stale := s.seq != requestSeq
		s.mu.Unlock()
		if stale {
			return
		}
		page, err := search(conversationID, query)
		if err != nil {
			log.Printf("search messages %s %q: %v", conversationID, query, err)
			notify(conversationID, query, nil, err)
			return
		}
		notify(conversationID, query, page.Hits, nil)
	}()
}
