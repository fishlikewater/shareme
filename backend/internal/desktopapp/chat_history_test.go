package desktopapp

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

func histMsg(id, conv string, minute int) appruntime.MessageSnapshot {
	return appruntime.MessageSnapshot{
		MessageID: id, ConversationID: conv, Direction: "incoming", Kind: "text",
		Body: id, Status: "sent", CreatedAt: fmt.Sprintf("2026-04-10T08:%02d:00Z", minute),
	}
}

func page(conv string, messages []appruntime.MessageSnapshot, hasMore bool, cursor string) appruntime.MessageHistoryPageSnapshot {
	return appruntime.MessageHistoryPageSnapshot{ConversationID: conv, Messages: messages, HasMore: hasMore, NextCursor: cursor}
}

func TestChatHistoryOpenLoadsLatestPage(t *testing.T) {
	st := store.New()
	var mu sync.Mutex
	var calls []string
	history := newChatHistory(st, func(convID, cursor string) (appruntime.MessageHistoryPageSnapshot, error) {
		mu.Lock()
		calls = append(calls, convID+"|"+cursor)
		mu.Unlock()
		return page(convID, []appruntime.MessageSnapshot{histMsg("m2", convID, 2)}, true, "cur-1"), nil
	})

	history.Open("c1")
	waitUntil(t, "window loaded", func() bool { return !st.ChatWindow().Loading && len(st.ChatWindow().OlderMessages) == 1 })
	w := st.ChatWindow()
	if w.ConversationID != "c1" || !w.HasMore || w.NextCursor != "cur-1" {
		t.Fatalf("window = %+v", w)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 1 || calls[0] != "c1|" {
		t.Fatalf("calls = %v", calls)
	}
}

func TestChatHistoryLoadOlderMergesAndGuards(t *testing.T) {
	st := store.New()
	var mu sync.Mutex
	var olderRequests int
	release := make(chan struct{})
	history := newChatHistory(st, func(convID, cursor string) (appruntime.MessageHistoryPageSnapshot, error) {
		if cursor == "" {
			return page(convID, []appruntime.MessageSnapshot{histMsg("m3", convID, 3)}, true, "cur-1"), nil
		}
		mu.Lock()
		olderRequests++
		mu.Unlock()
		<-release // 在飞阻塞，供单飞断言
		// 第二页只含未见过的更早消息（不含 m3），以区分「合并保留」与「整窗替换」。
		return page(convID, []appruntime.MessageSnapshot{histMsg("m1", convID, 1), histMsg("m2", convID, 2)}, false, ""), nil
	})

	history.Open("c1")
	waitUntil(t, "initial page", func() bool { return !st.ChatWindow().Loading })
	if w := st.ChatWindow(); !w.HasMore || w.NextCursor != "cur-1" {
		t.Fatalf("initial window = %+v", w)
	}

	history.LoadOlder()
	waitUntil(t, "older in flight", func() bool { return st.ChatWindow().Loading })
	history.LoadOlder() // 在飞期间重复调用必须被单飞拦截
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	inflight := olderRequests
	mu.Unlock()
	if inflight != 1 {
		t.Fatalf("older requests = %d, want 1 (single-flight)", inflight)
	}

	close(release)
	waitUntil(t, "older page merged", func() bool {
		w := st.ChatWindow()
		return !w.Loading && !w.HasMore
	})
	w := st.ChatWindow()
	if len(w.OlderMessages) != 3 {
		t.Fatalf("merged = %d, want 3 (window keeps m3)", len(w.OlderMessages))
	}
	if w.OlderMessages[0].MessageID != "m1" || w.OlderMessages[1].MessageID != "m2" || w.OlderMessages[2].MessageID != "m3" {
		t.Fatalf("merged order = %s,%s,%s", w.OlderMessages[0].MessageID, w.OlderMessages[1].MessageID, w.OlderMessages[2].MessageID)
	}
	if w.NextCursor != "" {
		t.Fatalf("cursor must advance to the final page end, got %q", w.NextCursor)
	}

	history.LoadOlder() // hasMore=false 后不得再请求
	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	finalRequests := olderRequests
	mu.Unlock()
	if finalRequests != 1 {
		t.Fatalf("LoadOlder after final page requested again: %d", finalRequests)
	}
}

func TestChatHistoryStaleSessionResponseDropped(t *testing.T) {
	st := store.New()
	release := make(chan struct{})
	history := newChatHistory(st, func(convID, cursor string) (appruntime.MessageHistoryPageSnapshot, error) {
		if convID == "c1" {
			<-release
		}
		return page(convID, []appruntime.MessageSnapshot{histMsg("m-"+convID, convID, 1)}, false, ""), nil
	})

	history.Open("c1")
	waitUntil(t, "loading starts", func() bool { return st.ChatWindow().Loading })
	history.Open("c2")
	close(release)
	waitUntil(t, "c2 loaded", func() bool { return !st.ChatWindow().Loading && st.ChatWindow().ConversationID == "c2" })
	time.Sleep(30 * time.Millisecond)
	w := st.ChatWindow()
	if w.ConversationID != "c2" || len(w.OlderMessages) != 1 || w.OlderMessages[0].MessageID != "m-c2" {
		t.Fatalf("stale response must not overwrite: %+v", w)
	}
}

func TestChatHistoryStaleOlderResponseDropped(t *testing.T) {
	st := store.New()
	release := make(chan struct{})
	history := newChatHistory(st, func(convID, cursor string) (appruntime.MessageHistoryPageSnapshot, error) {
		if cursor == "cur-old" {
			<-release
			return page(convID, []appruntime.MessageSnapshot{histMsg("m-old", convID, 0)}, false, ""), nil
		}
		return page(convID, []appruntime.MessageSnapshot{histMsg("m-latest-"+convID, convID, 5)}, true, "cur-old"), nil
	})

	history.Open("c1")
	waitUntil(t, "c1 latest loaded", func() bool {
		w := st.ChatWindow()
		return w.ConversationID == "c1" && !w.Loading && w.HasMore
	})
	history.LoadOlder()
	waitUntil(t, "older in flight", func() bool { return st.ChatWindow().Loading })

	history.Open("c2")
	waitUntil(t, "c2 loaded", func() bool {
		w := st.ChatWindow()
		return w.ConversationID == "c2" && !w.Loading && w.HasMore
	})
	close(release)
	time.Sleep(50 * time.Millisecond)
	w := st.ChatWindow()
	if w.ConversationID != "c2" || len(w.OlderMessages) != 1 || w.OlderMessages[0].MessageID != "m-latest-c2" || !w.HasMore || w.NextCursor != "cur-old" {
		t.Fatalf("stale older response must be dropped: %+v", w)
	}
}

func TestChatHistoryErrorKeepsRetryableState(t *testing.T) {
	st := store.New()
	var mu sync.Mutex
	failing := true
	history := newChatHistory(st, func(convID, cursor string) (appruntime.MessageHistoryPageSnapshot, error) {
		mu.Lock()
		defer mu.Unlock()
		if failing {
			return appruntime.MessageHistoryPageSnapshot{}, errors.New("boom")
		}
		return page(convID, []appruntime.MessageSnapshot{histMsg("m1", convID, 1)}, false, ""), nil
	})

	history.Open("c1")
	waitUntil(t, "error settled", func() bool { return !st.ChatWindow().Loading && st.ChatWindow().Error != "" })

	time.Sleep(20 * time.Millisecond)
	mu.Lock()
	failing = false
	mu.Unlock()
	history.ReloadLatest()
	waitUntil(t, "recovered", func() bool {
		w := st.ChatWindow()
		return !w.Loading && w.Error == "" && len(w.OlderMessages) == 1
	})
}

func TestChatHistoryReloadLatestResetsWindow(t *testing.T) {
	st := store.New()
	history := newChatHistory(st, func(convID, cursor string) (appruntime.MessageHistoryPageSnapshot, error) {
		if cursor == "" {
			return page(convID, []appruntime.MessageSnapshot{histMsg("m9", convID, 9)}, false, ""), nil
		}
		return page(convID, []appruntime.MessageSnapshot{histMsg("m0", convID, 0)}, false, ""), nil
	})
	st.SetChatWindow(store.ChatWindow{ConversationID: "c1", OlderMessages: []appruntime.MessageSnapshot{histMsg("old", "c1", 5)}, HasMore: true, NextCursor: "cur"})

	history.ReloadLatest()
	waitUntil(t, "reloaded", func() bool { return !st.ChatWindow().Loading && len(st.ChatWindow().OlderMessages) == 1 })
	w := st.ChatWindow()
	if w.OlderMessages[0].MessageID != "m9" || w.HasMore {
		t.Fatalf("reload must reset window: %+v", w)
	}
}
