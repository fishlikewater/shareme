package desktopapp

import (
	"errors"
	"sync/atomic"
	"testing"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

type deleteResult struct {
	id  string
	err error
}

func deleteTestStore() *store.Store {
	st := store.New()
	st.Init(appruntime.BootstrapSnapshot{
		Messages: []appruntime.MessageSnapshot{
			{MessageID: "m1", ConversationID: "c1", Direction: "incoming", Body: "first"},
			{MessageID: "m2", ConversationID: "c1", Direction: "incoming", Body: "second"},
		},
	}, 1)
	st.SetChatWindow(store.ChatWindow{
		ConversationID: "c1",
		OlderMessages: []appruntime.MessageSnapshot{
			{MessageID: "old1", ConversationID: "c1"},
			{MessageID: "m1", ConversationID: "c1"},
		},
	})
	return st
}

func TestDeleteChatMessageSuccessRemovesSnapshotAndWindow(t *testing.T) {
	st := deleteTestStore()
	results := make(chan deleteResult, 1)
	var calls atomic.Int64
	remove := func(messageID string) error {
		calls.Add(1)
		if messageID != "m1" {
			t.Errorf("remove(%q), want m1", messageID)
		}
		return nil
	}
	deleteChatMessage(st, remove, func(messageID string, err error) {
		results <- deleteResult{messageID, err}
	}, "m1")

	result := <-results
	if result.id != "m1" || result.err != nil {
		t.Fatalf("notify = %+v, want m1 ok", result)
	}
	sn := st.Snapshot()
	if len(sn.Messages) != 1 || sn.Messages[0].MessageID != "m2" {
		t.Fatalf("snapshot after delete = %+v, want only m2", sn.Messages)
	}
	window := st.ChatWindow()
	if len(window.OlderMessages) != 1 || window.OlderMessages[0].MessageID != "old1" {
		t.Fatalf("older messages after delete = %+v, want only old1", window.OlderMessages)
	}
	if calls.Load() != 1 {
		t.Fatalf("remove calls = %d, want 1", calls.Load())
	}
}

func TestDeleteChatMessageFailureKeepsDataAndNotifies(t *testing.T) {
	st := deleteTestStore()
	results := make(chan deleteResult, 1)
	remove := func(messageID string) error {
		return errors.New("disk gone")
	}
	deleteChatMessage(st, remove, func(messageID string, err error) {
		results <- deleteResult{messageID, err}
	}, "m1")

	result := <-results
	if result.id != "m1" || result.err == nil {
		t.Fatalf("notify = %+v, want m1 failure", result)
	}
	sn := st.Snapshot()
	if len(sn.Messages) != 2 {
		t.Fatalf("failed delete must keep snapshot messages: %+v", sn.Messages)
	}
	if got := len(st.ChatWindow().OlderMessages); got != 2 {
		t.Fatalf("failed delete must keep window older messages: %d", got)
	}
}

func TestDeleteChatMessageSkipsEmptyID(t *testing.T) {
	st := deleteTestStore()
	var calls atomic.Int64
	results := make(chan deleteResult, 1)
	remove := func(messageID string) error {
		calls.Add(1)
		return nil
	}
	notify := func(messageID string, err error) { results <- deleteResult{messageID, err} }

	deleteChatMessage(st, remove, notify, "")
	if calls.Load() != 0 {
		t.Fatalf("empty id must not call remove")
	}
	select {
	case r := <-results:
		t.Fatalf("unexpected notify %+v", r)
	default:
	}
	if got := len(st.Snapshot().Messages); got != 2 {
		t.Fatalf("empty id must not touch snapshot: %d", got)
	}
}

func TestDeleteChatMessagesSuccessRemovesAndUpserts(t *testing.T) {
	st := deleteTestStore()
	st.SetChatWindow(store.ChatWindow{
		ConversationID: "c1",
		OlderMessages: []appruntime.MessageSnapshot{
			histMsg("m1", "c1", 1),
			histMsg("m2", "c1", 2),
			histMsg("m3", "c1", 3),
		},
		HighlightMessageID: "m2",
	})
	history := newChatHistory(st, nil, nil)
	var gotConv string
	var gotIDs []string
	results := make(chan error, 1)
	deleteChatMessages(st, history,
		func(conversationID string, messageIDs []string) (appruntime.ConversationSnapshot, error) {
			gotConv, gotIDs = conversationID, messageIDs
			return appruntime.ConversationSnapshot{ConversationID: conversationID, Name: "更新后"}, nil
		},
		func(_ string, err error) { results <- err },
		"c1", []string{"m1", "m2"},
	)
	if err := <-results; err != nil {
		t.Fatalf("notify err = %v", err)
	}
	if gotConv != "c1" || len(gotIDs) != 2 || gotIDs[0] != "m1" || gotIDs[1] != "m2" {
		t.Fatalf("remove call = (%q, %v)", gotConv, gotIDs)
	}
	waitUntil(t, "messages removed from snapshot", func() bool {
		for _, message := range st.Snapshot().Messages {
			if message.MessageID == "m1" || message.MessageID == "m2" {
				return false
			}
		}
		return true
	})
	w := st.ChatWindow()
	if len(w.OlderMessages) != 1 || w.OlderMessages[0].MessageID != "m3" {
		t.Fatalf("window older = %+v", w.OlderMessages)
	}
	if w.HighlightMessageID != "" {
		t.Fatalf("removed highlight must clear, got %q", w.HighlightMessageID)
	}
	conversations := st.Snapshot().Conversations
	if len(conversations) != 1 || conversations[0].Name != "更新后" {
		t.Fatalf("conversation not upserted: %+v", conversations)
	}
}

func TestDeleteChatMessagesFailureKeepsMessages(t *testing.T) {
	st := deleteTestStore()
	results := make(chan error, 1)
	deleteChatMessages(st, nil,
		func(string, []string) (appruntime.ConversationSnapshot, error) {
			return appruntime.ConversationSnapshot{}, errors.New("boom")
		},
		func(_ string, err error) { results <- err },
		"c1", []string{"m1"},
	)
	if err := <-results; err == nil {
		t.Fatalf("failure must notify error")
	}
	found := false
	for _, message := range st.Snapshot().Messages {
		if message.MessageID == "m1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("failed delete must keep message")
	}
}

func TestDeleteChatMessagesSkipsEmptyInput(t *testing.T) {
	called := int32(0)
	deleteChatMessages(nil, nil,
		func(string, []string) (appruntime.ConversationSnapshot, error) {
			atomic.AddInt32(&called, 1)
			return appruntime.ConversationSnapshot{}, nil
		},
		func(string, error) {},
		"", []string{"m1"},
	)
	deleteChatMessages(nil, nil,
		func(string, []string) (appruntime.ConversationSnapshot, error) {
			atomic.AddInt32(&called, 1)
			return appruntime.ConversationSnapshot{}, nil
		},
		func(string, error) {},
		"c1", nil,
	)
	if atomic.LoadInt32(&called) != 0 {
		t.Fatalf("empty input must not call remove")
	}
}
