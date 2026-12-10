package desktopapp

import (
	"errors"
	"sync"
	"testing"
	"time"

	appruntime "shareme/backend/internal/app"
)

type searchResult struct {
	conv  string
	query string
	hits  []appruntime.MessageSearchHitSnapshot
	err   error
}

func hitPage(conv, query string) appruntime.MessageSearchPageSnapshot {
	return appruntime.MessageSearchPageSnapshot{
		Hits: []appruntime.MessageSearchHitSnapshot{{
			Message: appruntime.MessageSnapshot{
				MessageID: "m-" + query, ConversationID: conv, Direction: "incoming", Body: "hit " + query,
			},
			Cursor: "cur-" + query,
		}},
	}
}

func TestChatSearcherDebouncesToLatestQuery(t *testing.T) {
	searcher := newChatSearcher(30 * time.Millisecond)
	results := make(chan searchResult, 4)
	var mu sync.Mutex
	var searched []string
	search := func(conv, query string) (appruntime.MessageSearchPageSnapshot, error) {
		mu.Lock()
		searched = append(searched, query)
		mu.Unlock()
		return hitPage(conv, query), nil
	}
	notify := func(conv, query string, hits []appruntime.MessageSearchHitSnapshot, err error) {
		results <- searchResult{conv, query, hits, err}
	}

	searcher.Search(search, notify, "c1", "a")
	searcher.Search(search, notify, "c1", "ab")

	result := <-results
	if result.conv != "c1" || result.query != "ab" || len(result.hits) != 1 || result.err != nil {
		t.Fatalf("result = %+v, want latest query ab", result)
	}
	select {
	case extra := <-results:
		t.Fatalf("stale query notified: %+v", extra)
	case <-time.After(120 * time.Millisecond):
	}
	mu.Lock()
	defer mu.Unlock()
	if len(searched) != 1 || searched[0] != "ab" {
		t.Fatalf("searched = %v, want only [ab]", searched)
	}
}

func TestChatSearcherReportsError(t *testing.T) {
	searcher := newChatSearcher(5 * time.Millisecond)
	results := make(chan searchResult, 1)
	search := func(conv, query string) (appruntime.MessageSearchPageSnapshot, error) {
		return appruntime.MessageSearchPageSnapshot{}, errors.New("search down")
	}
	notify := func(conv, query string, hits []appruntime.MessageSearchHitSnapshot, err error) {
		results <- searchResult{conv, query, hits, err}
	}

	searcher.Search(search, notify, "c1", "boom")
	result := <-results
	if result.err == nil || result.query != "boom" || len(result.hits) != 0 {
		t.Fatalf("result = %+v, want error for boom", result)
	}
}

func TestChatSearcherSkipsEmptyInput(t *testing.T) {
	searcher := newChatSearcher(5 * time.Millisecond)
	results := make(chan searchResult, 1)
	search := func(conv, query string) (appruntime.MessageSearchPageSnapshot, error) {
		t.Errorf("search must not run for empty input")
		return appruntime.MessageSearchPageSnapshot{}, nil
	}
	notify := func(conv, query string, hits []appruntime.MessageSearchHitSnapshot, err error) {
		results <- searchResult{conv, query, hits, err}
	}

	searcher.Search(search, notify, "", "q")
	searcher.Search(search, notify, "c1", "   ")
	select {
	case r := <-results:
		t.Fatalf("unexpected notify %+v", r)
	case <-time.After(50 * time.Millisecond):
	}
}
