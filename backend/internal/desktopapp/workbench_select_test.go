package desktopapp

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

func selectTestStore(unread int) *store.Store {
	return selectBoundaryStore(unread, "")
}

func selectBoundaryStore(unread int, lastReadAt string) *store.Store {
	st := store.New()
	st.Init(appruntime.BootstrapSnapshot{
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "c1", PeerDeviceID: "d1", UnreadCount: unread, LastReadAt: lastReadAt},
		},
	}, 1)
	return st
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestSelectConversationMarksUnreadOnce(t *testing.T) {
	st := selectTestStore(2)
	tracker := newMarkReadTracker()

	var calls atomic.Int64
	started := make(chan string, 2)
	release := make(chan struct{})
	markRead := func(id string) (appruntime.ConversationSnapshot, error) {
		calls.Add(1)
		started <- id
		<-release
		return appruntime.ConversationSnapshot{ConversationID: id, PeerDeviceID: "d1", UnreadCount: 0}, nil
	}

	selectConversation(st, tracker, markRead, "c1")
	if got := <-started; got != "c1" {
		t.Fatalf("markRead id = %q", got)
	}
	selectConversation(st, tracker, markRead, "c1")

	select {
	case extra := <-started:
		t.Fatalf("duplicate in-flight markRead: %q", extra)
	case <-time.After(30 * time.Millisecond):
	}

	close(release)
	waitUntil(t, "read response applied", func() bool {
		return st.Snapshot().Conversations[0].UnreadCount == 0
	})
	if got := calls.Load(); got != 1 {
		t.Fatalf("markRead calls = %d, want 1", got)
	}
}

func TestSelectConversationSkipsReadConversation(t *testing.T) {
	st := selectTestStore(0)
	tracker := newMarkReadTracker()

	var calls atomic.Int64
	markRead := func(id string) (appruntime.ConversationSnapshot, error) {
		calls.Add(1)
		return appruntime.ConversationSnapshot{}, nil
	}
	selectConversation(st, tracker, markRead, "c1")
	selectConversation(st, tracker, markRead, "missing")
	time.Sleep(30 * time.Millisecond)
	if got := calls.Load(); got != 0 {
		t.Fatalf("markRead calls = %d, want 0", got)
	}
}

func TestSelectConversationErrorKeepsSnapshotAndReleases(t *testing.T) {
	st := selectTestStore(2)
	tracker := newMarkReadTracker()

	var calls atomic.Int64
	markRead := func(id string) (appruntime.ConversationSnapshot, error) {
		calls.Add(1)
		return appruntime.ConversationSnapshot{}, errors.New("network down")
	}

	selectConversation(st, tracker, markRead, "c1")
	waitUntil(t, "tracker release after error", func() bool { return tracker.acquire("c1") })
	tracker.release("c1")

	if got := calls.Load(); got != 1 {
		t.Fatalf("markRead calls = %d, want 1", got)
	}
	if got := st.Snapshot().Conversations[0].UnreadCount; got != 2 {
		t.Fatalf("unread = %d, want 2 (snapshot must stay)", got)
	}

	selectConversation(st, tracker, markRead, "c1")
	waitUntil(t, "retry after error", func() bool { return calls.Load() == 2 })
}

func TestSelectConversationSetsAndClearsUnreadBoundary(t *testing.T) {
	st := selectBoundaryStore(2, "2026-04-10T07:00:00Z")
	tracker := newMarkReadTracker()

	started := make(chan string, 1)
	release := make(chan struct{})
	markRead := func(id string) (appruntime.ConversationSnapshot, error) {
		started <- id
		<-release
		return appruntime.ConversationSnapshot{ConversationID: id, PeerDeviceID: "d1", UnreadCount: 0}, nil
	}

	selectConversation(st, tracker, markRead, "c1")
	if got := <-started; got != "c1" {
		t.Fatalf("markRead id = %q", got)
	}
	// markRead 在飞：未读分界已按 lastReadAt 设置
	if b := st.UnreadBoundary(); b.ConversationID != "c1" || b.LastReadAt != "2026-04-10T07:00:00Z" {
		t.Fatalf("boundary while in flight = %+v", b)
	}

	close(release)
	waitUntil(t, "boundary cleared after markRead", func() bool {
		return st.UnreadBoundary().ConversationID == ""
	})
	if got := st.Snapshot().Conversations[0].UnreadCount; got != 0 {
		t.Fatalf("unread after markRead = %d, want 0", got)
	}
}

func TestSelectConversationSkipsBoundaryWithoutLastReadAt(t *testing.T) {
	st := selectBoundaryStore(2, "")
	tracker := newMarkReadTracker()
	markRead := func(id string) (appruntime.ConversationSnapshot, error) {
		return appruntime.ConversationSnapshot{ConversationID: id, UnreadCount: 0}, nil
	}

	selectConversation(st, tracker, markRead, "c1")
	waitUntil(t, "read applied", func() bool {
		return st.Snapshot().Conversations[0].UnreadCount == 0
	})
	if b := st.UnreadBoundary(); b.ConversationID != "" {
		t.Fatalf("empty lastReadAt must not set boundary: %+v", b)
	}
}

func TestSelectConversationErrorKeepsBoundary(t *testing.T) {
	st := selectBoundaryStore(2, "2026-04-10T07:00:00Z")
	tracker := newMarkReadTracker()
	markRead := func(id string) (appruntime.ConversationSnapshot, error) {
		return appruntime.ConversationSnapshot{}, errors.New("network down")
	}

	selectConversation(st, tracker, markRead, "c1")
	waitUntil(t, "tracker release after error", func() bool { return tracker.acquire("c1") })
	tracker.release("c1")
	if b := st.UnreadBoundary(); b.ConversationID != "c1" || b.LastReadAt != "2026-04-10T07:00:00Z" {
		t.Fatalf("failed markRead must keep boundary: %+v", b)
	}
}
