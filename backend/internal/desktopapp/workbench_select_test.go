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
	st := store.New()
	st.Init(appruntime.BootstrapSnapshot{
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "c1", PeerDeviceID: "d1", UnreadCount: unread},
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
