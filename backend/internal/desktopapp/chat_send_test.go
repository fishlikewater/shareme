package desktopapp

import (
	"errors"
	"sync/atomic"
	"testing"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

type sendResult struct {
	conv string
	ok   bool
	err  string
}

func TestSendChatTextSuccessUpsertsAndNotifies(t *testing.T) {
	st := store.New()
	results := make(chan sendResult, 1)
	var calls atomic.Int64
	send := func(convID, body string) (appruntime.MessageSnapshot, error) {
		calls.Add(1)
		if convID != "c1" || body != "你好" {
			t.Errorf("send(%q,%q)", convID, body)
		}
		return appruntime.MessageSnapshot{MessageID: "m1", ConversationID: convID, Direction: "outgoing", Body: body, Status: "sent", CreatedAt: "2026-04-10T08:00:00Z"}, nil
	}
	sendChatText(st, send, func(convID string, ok bool, errMsg string) { results <- sendResult{convID, ok, errMsg} }, "c1", "  你好  ")

	result := <-results
	if result.conv != "c1" || !result.ok || result.err != "" {
		t.Fatalf("notify = %+v, want c1 ok", result)
	}
	sn := st.Snapshot()
	if len(sn.Messages) != 1 || sn.Messages[0].Body != "你好" {
		t.Fatalf("message not upserted: %+v", sn.Messages)
	}
	if calls.Load() != 1 {
		t.Fatalf("send calls = %d", calls.Load())
	}
}

func TestSendChatTextFailureKeepsSnapshot(t *testing.T) {
	st := store.New()
	results := make(chan sendResult, 1)
	send := func(convID, body string) (appruntime.MessageSnapshot, error) {
		return appruntime.MessageSnapshot{}, errors.New("network down")
	}
	sendChatText(st, send, func(convID string, ok bool, errMsg string) { results <- sendResult{convID, ok, errMsg} }, "c1", "hello")

	result := <-results
	if result.conv != "c1" || result.ok || result.err != "发送失败" {
		t.Fatalf("notify = %+v, want c1 failure", result)
	}
	if len(st.Snapshot().Messages) != 0 {
		t.Fatalf("failed send must not upsert")
	}
}

func TestSendChatTextSkipsEmpty(t *testing.T) {
	st := store.New()
	var calls atomic.Int64
	results := make(chan sendResult, 1)
	send := func(convID, body string) (appruntime.MessageSnapshot, error) {
		calls.Add(1)
		return appruntime.MessageSnapshot{}, nil
	}
	notify := func(convID string, ok bool, errMsg string) { results <- sendResult{convID, ok, errMsg} }

	sendChatText(st, send, notify, "", "hi")
	sendChatText(st, send, notify, "c1", "   ")
	if calls.Load() != 0 {
		t.Fatalf("empty inputs must not call send")
	}
	select {
	case r := <-results:
		t.Fatalf("unexpected notify %+v", r)
	default:
	}
}
