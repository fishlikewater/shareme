package store

import (
	"sync"
	"testing"
	"time"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
)

func newTestStore(seq int64) *Store {
	s := &Store{}
	s.Init(appruntime.BootstrapSnapshot{}, seq)
	return s
}

func ev(seq int64, kind string, payload any) api.Event {
	return api.Event{EventSeq: seq, Kind: kind, Payload: payload}
}

func TestMessageUpsertUnreadAndEnsureConversation(t *testing.T) {
	s := newTestStore(0)
	msg := appruntime.MessageSnapshot{MessageID: "m1", ConversationID: "c1", PeerDeviceID: "d1", Direction: "incoming"}

	s.Apply(ev(1, "message.upserted", msg))
	sn := s.Snapshot()
	if len(sn.Conversations) != 1 || sn.Conversations[0].UnreadCount != 1 {
		t.Fatalf("conversations=%+v, want one with unread 1", sn.Conversations)
	}
	if sn.Conversations[0].PeerDeviceName != "d1" {
		t.Fatalf("unknown peer must fall back to device id: %+v", sn.Conversations[0])
	}
	if len(sn.Messages) != 1 {
		t.Fatalf("messages=%d, want 1", len(sn.Messages))
	}

	s.Apply(ev(2, "message.upserted", msg))
	sn = s.Snapshot()
	if sn.Conversations[0].UnreadCount != 1 || len(sn.Messages) != 1 {
		t.Fatalf("duplicate upsert must not double count: unread=%d messages=%d",
			sn.Conversations[0].UnreadCount, len(sn.Messages))
	}

	s.Apply(ev(3, "message.upserted", appruntime.MessageSnapshot{
		MessageID: "m2", ConversationID: "c1", PeerDeviceID: "d1", Direction: "outgoing",
	}))
	if sn = s.Snapshot(); sn.Conversations[0].UnreadCount != 1 || len(sn.Messages) != 2 {
		t.Fatalf("outgoing message must not change unread: %+v", sn.Conversations[0])
	}

	withPeer := newTestStore(0)
	withPeer.Apply(ev(1, "peer.updated", appruntime.PeerSnapshot{DeviceID: "d1", DeviceName: "Peer A"}))
	withPeer.Apply(ev(2, "message.upserted", msg))
	if got := withPeer.Snapshot().Conversations[0].PeerDeviceName; got != "Peer A" {
		t.Fatalf("ensureConversation must copy peer name: got %q", got)
	}
}

func TestPairingUpsert(t *testing.T) {
	s := newTestStore(0)
	s.Apply(ev(1, "pairing.updated", appruntime.PairingSnapshot{
		PairingID: "p1", PeerDeviceID: "d1", ShortCode: "123456", Status: "waiting",
	}))
	s.Apply(ev(2, "pairing.updated", appruntime.PairingSnapshot{
		PairingID: "p1", PeerDeviceID: "d1", ShortCode: "123456", Status: "confirmed",
	}))

	sn := s.Snapshot()
	if len(sn.Pairings) != 1 {
		t.Fatalf("pairings=%d, want 1", len(sn.Pairings))
	}
	if p := sn.Pairings[0]; p.PairingID != "p1" || p.Status != "confirmed" {
		t.Fatalf("pairing upsert failed: %+v", p)
	}
}

func TestTransferUpsert(t *testing.T) {
	s := newTestStore(0)
	s.Apply(ev(1, "transfer.updated", appruntime.TransferSnapshot{
		TransferID: "t1", MessageID: "m1", State: "transferring", ProgressPercent: 10,
	}))
	s.Apply(ev(2, "transfer.updated", appruntime.TransferSnapshot{
		TransferID: "t1", MessageID: "m1", State: "completed", ProgressPercent: 100,
	}))

	sn := s.Snapshot()
	if len(sn.Transfers) != 1 {
		t.Fatalf("transfers=%d, want 1", len(sn.Transfers))
	}
	if tr := sn.Transfers[0]; tr.State != "completed" || tr.ProgressPercent != 100 {
		t.Fatalf("transfer upsert failed: %+v", tr)
	}
}

func TestConversationUpdatedUpsert(t *testing.T) {
	s := newTestStore(0)
	s.Apply(ev(1, "conversation.updated", appruntime.ConversationSnapshot{ConversationID: "c1", Name: "n1"}))
	s.Apply(ev(2, "conversation.updated", appruntime.ConversationSnapshot{ConversationID: "c1", Name: "n2"}))

	sn := s.Snapshot()
	if len(sn.Conversations) != 1 || sn.Conversations[0].Name != "n2" {
		t.Fatalf("conversation update-by-id failed: %+v", sn.Conversations)
	}
}

func TestConversationRemovedCascade(t *testing.T) {
	s := newTestStore(0)
	s.Apply(ev(1, "message.upserted", appruntime.MessageSnapshot{
		MessageID: "m1", ConversationID: "c1", PeerDeviceID: "d1", Direction: "incoming",
	}))
	s.Apply(ev(2, "transfer.updated", appruntime.TransferSnapshot{TransferID: "t1", MessageID: "m1"}))
	s.Apply(ev(3, "conversation.removed", appruntime.ConversationRemovedSnapshot{ConversationID: "c1"}))

	sn := s.Snapshot()
	if len(sn.Conversations) != 0 || len(sn.Messages) != 0 || len(sn.Transfers) != 0 {
		t.Fatalf("cascade remove failed: %d conversations, %d messages, %d transfers",
			len(sn.Conversations), len(sn.Messages), len(sn.Transfers))
	}
}

func TestPeerRemovedCascade(t *testing.T) {
	s := newTestStore(0)
	s.Apply(ev(1, "peer.updated", appruntime.PeerSnapshot{DeviceID: "d1", DeviceName: "A"}))
	s.Apply(ev(2, "message.upserted", appruntime.MessageSnapshot{
		MessageID: "m1", ConversationID: "c1", PeerDeviceID: "d1", Direction: "incoming",
	}))
	s.Apply(ev(3, "peer.removed", appruntime.PeerRemovedSnapshot{DeviceID: "d1"}))

	sn := s.Snapshot()
	if len(sn.Peers) != 0 || len(sn.Conversations) != 0 || len(sn.Messages) != 0 {
		t.Fatalf("peer removal cascade failed: %+v", sn)
	}
}

func TestExportedUpsertMethodsMatchEventReduction(t *testing.T) {
	peer := appruntime.PeerSnapshot{DeviceID: "d1", DeviceName: "A2", RemarkName: "老板", Pinned: true}
	pairing := appruntime.PairingSnapshot{PairingID: "p1", PeerDeviceID: "d1", Status: "pending", ShortCode: "123456"}

	viaEvent := newTestStore(1)
	viaEvent.Apply(ev(2, "peer.updated", appruntime.PeerSnapshot{DeviceID: "d1", DeviceName: "A"}))
	viaEvent.Apply(ev(3, "peer.updated", peer))
	viaEvent.Apply(ev(4, "pairing.updated", pairing))

	viaMethod := newTestStore(0)
	viaMethod.UpsertPeer(appruntime.PeerSnapshot{DeviceID: "d1", DeviceName: "A"})
	viaMethod.UpsertPeer(peer)
	viaMethod.UpsertPairing(pairing)

	got, want := viaMethod.Snapshot(), viaEvent.Snapshot()
	if len(got.Peers) != 1 || got.Peers[0] != want.Peers[0] {
		t.Fatalf("UpsertPeer mismatch: got %+v want %+v", got.Peers, want.Peers)
	}
	if len(got.Pairings) != 1 || got.Pairings[0] != want.Pairings[0] {
		t.Fatalf("UpsertPairing mismatch: got %+v want %+v", got.Pairings, want.Pairings)
	}

	// RemovePeer 与 peer.removed 事件同样级联删除会话与消息。
	for _, s := range []*Store{viaEvent, viaMethod} {
		s.Apply(ev(s.CurrentSeq()+1, "conversation.updated", appruntime.ConversationSnapshot{ConversationID: "c1", PeerDeviceID: "d1"}))
		s.Apply(ev(s.CurrentSeq()+1, "message.upserted", appruntime.MessageSnapshot{MessageID: "m1", ConversationID: "c1", PeerDeviceID: "d1"}))
	}
	viaEvent.Apply(ev(viaEvent.CurrentSeq()+1, "peer.removed", appruntime.PeerRemovedSnapshot{DeviceID: "d1"}))
	viaMethod.RemovePeer("d1")

	got, want = viaMethod.Snapshot(), viaEvent.Snapshot()
	if len(got.Peers) != 0 || len(got.Conversations) != 0 || len(got.Messages) != 0 {
		t.Fatalf("RemovePeer cascade failed: %+v", got)
	}
	if len(want.Peers) != 0 || len(want.Conversations) != 0 || len(want.Messages) != 0 {
		t.Fatalf("event cascade baseline failed: %+v", want)
	}

	// 空 ID 直接忽略，不写快照。
	before := viaMethod.Snapshot()
	viaMethod.UpsertPeer(appruntime.PeerSnapshot{})
	viaMethod.UpsertPairing(appruntime.PairingSnapshot{})
	viaMethod.RemovePeer("")
	after := viaMethod.Snapshot()
	if len(after.Peers) != len(before.Peers) || len(after.Pairings) != len(before.Pairings) {
		t.Fatalf("empty ids must be ignored")
	}
}

func TestPeerAndConversationAndHealthUpsert(t *testing.T) {
	s := newTestStore(0)
	s.Apply(ev(1, "peer.updated", appruntime.PeerSnapshot{DeviceID: "d1", DeviceName: "A"}))
	s.Apply(ev(2, "peer.updated", appruntime.PeerSnapshot{DeviceID: "d1", DeviceName: "A2"}))
	s.Apply(ev(3, "conversation.updated", appruntime.ConversationSnapshot{ConversationID: "c1", Name: "n1"}))
	s.Apply(ev(4, "health.updated", map[string]any{"status": "ok"}))

	sn := s.Snapshot()
	if len(sn.Peers) != 1 || sn.Peers[0].DeviceName != "A2" {
		t.Fatalf("peer upsert failed: %+v", sn.Peers)
	}
	if len(sn.Conversations) != 1 || sn.Conversations[0].Name != "n1" {
		t.Fatalf("conversation upsert failed: %+v", sn.Conversations)
	}
	if sn.Health["status"] != "ok" {
		t.Fatalf("health merge failed: %+v", sn.Health)
	}
}

func TestSinceCatchesUpInOrderAndDedupes(t *testing.T) {
	s := newTestStore(1)
	s.Since([]api.Event{
		ev(2, "peer.updated", appruntime.PeerSnapshot{DeviceID: "d1"}),
		ev(2, "peer.updated", appruntime.PeerSnapshot{DeviceID: "d1"}),
		ev(3, "peer.updated", appruntime.PeerSnapshot{DeviceID: "d2"}),
	})
	sn := s.Snapshot()
	if len(sn.Peers) != 2 {
		t.Fatalf("peers=%d, want 2", len(sn.Peers))
	}
	if s.CurrentSeq() != 3 {
		t.Fatalf("seq=%d, want 3", s.CurrentSeq())
	}
	if len(s.RecentEvents()) != 2 {
		t.Fatalf("recent=%d, want 2", len(s.RecentEvents()))
	}
}

func TestChainDropsStaleResults(t *testing.T) {
	chain := NewChain()
	var mu sync.Mutex
	var applied []string

	releaseFirst := make(chan struct{})
	firstStarted := make(chan struct{})
	firstPosted := make(chan struct{})
	secondApplied := make(chan struct{})

	post := func(fn func()) { fn() }

	go Run(chain, func(fn func()) { defer close(firstPosted); fn() }, func() (string, error) {
		close(firstStarted)
		<-releaseFirst
		return "first", nil
	}, func(v string, _ error) {
		mu.Lock()
		applied = append(applied, v)
		mu.Unlock()
	})

	<-firstStarted
	go Run(chain, post, func() (string, error) { return "second", nil }, func(v string, _ error) {
		mu.Lock()
		applied = append(applied, v)
		mu.Unlock()
		close(secondApplied)
	})
	<-secondApplied
	close(releaseFirst)
	<-firstPosted

	mu.Lock()
	defer mu.Unlock()
	if len(applied) != 1 || applied[0] != "second" {
		t.Fatalf("applied=%v, want only [second]", applied)
	}
}

func TestRefreshDropsStaleSnapshotAndAppliesNewer(t *testing.T) {
	s := newTestStore(1)
	s.Apply(ev(2, "message.upserted", appruntime.MessageSnapshot{
		MessageID: "m1", ConversationID: "c1", PeerDeviceID: "d1", Direction: "incoming",
	}))

	stale := appruntime.BootstrapSnapshot{LocalDeviceName: "stale"}
	s.Refresh(stale, 1)
	sn := s.Snapshot()
	if sn.LocalDeviceName != "" || len(sn.Messages) != 1 {
		t.Fatalf("stale refresh must not roll back realtime events: %+v", sn)
	}
	if got := s.CurrentSeq(); got != 2 {
		t.Fatalf("seq=%d, want 2", got)
	}

	equal := appruntime.BootstrapSnapshot{LocalDeviceName: "equal"}
	s.Refresh(equal, 2)
	if got := s.Snapshot().LocalDeviceName; got != "equal" {
		t.Fatalf("equal-seq refresh must apply, got %q", got)
	}

	newer := appruntime.BootstrapSnapshot{LocalDeviceName: "newer"}
	s.Refresh(newer, 4)
	if got := s.Snapshot().LocalDeviceName; got != "newer" || s.CurrentSeq() != 4 {
		t.Fatalf("newer refresh must apply: name=%q seq=%d", got, s.CurrentSeq())
	}
}

func TestUpsertConversationBypassesSeqGate(t *testing.T) {
	s := newTestStore(5)
	s.Init(appruntime.BootstrapSnapshot{Conversations: []appruntime.ConversationSnapshot{
		{ConversationID: "c1", PeerDeviceID: "d1", UnreadCount: 2},
	}}, 5)

	s.UpsertConversation(appruntime.ConversationSnapshot{ConversationID: "c1", PeerDeviceID: "d1", UnreadCount: 0})
	sn := s.Snapshot()
	if sn.Conversations[0].UnreadCount != 0 {
		t.Fatalf("upsert must overwrite conversation: %+v", sn.Conversations[0])
	}
	if got := s.CurrentSeq(); got != 5 {
		t.Fatalf("upsert must not move seq: %d", got)
	}
}

func TestSyncErrorSetAndClear(t *testing.T) {
	s := newTestStore(0)
	if got := s.SyncError(); got != "" {
		t.Fatalf("initial sync error = %q, want empty", got)
	}
	s.SetSyncError("无法连接本机服务")
	if got := s.SyncError(); got != "无法连接本机服务" {
		t.Fatalf("sync error = %q", got)
	}
	s.SetSyncError("")
	if got := s.SyncError(); got != "" {
		t.Fatalf("sync error must clear, got %q", got)
	}
}

func TestChatWindowSetAndGet(t *testing.T) {
	s := newTestStore(0)
	if w := s.ChatWindow(); w.ConversationID != "" {
		t.Fatalf("initial chat window = %+v, want zero", w)
	}
	s.SetChatWindow(ChatWindow{ConversationID: "c1", HasMore: true, NextCursor: "cur"})
	w := s.ChatWindow()
	if w.ConversationID != "c1" || !w.HasMore || w.NextCursor != "cur" {
		t.Fatalf("chat window = %+v", w)
	}
}

func TestUpsertMessageBypassesSeqGate(t *testing.T) {
	s := newTestStore(5)
	s.UpsertMessage(appruntime.MessageSnapshot{
		MessageID: "m1", ConversationID: "c1", PeerDeviceID: "d1", Direction: "outgoing", Body: "hi",
	})
	sn := s.Snapshot()
	if len(sn.Messages) != 1 || sn.Messages[0].MessageID != "m1" {
		t.Fatalf("messages = %+v", sn.Messages)
	}
	if len(sn.Conversations) != 1 {
		t.Fatalf("conversation must be ensured: %+v", sn.Conversations)
	}
	if got := s.CurrentSeq(); got != 5 {
		t.Fatalf("seq must stay 5, got %d", got)
	}
}

func TestRemoveMessageFiltersSnapshotAndWindow(t *testing.T) {
	s := newTestStore(0)
	s.Init(appruntime.BootstrapSnapshot{
		Messages: []appruntime.MessageSnapshot{
			{MessageID: "m1", ConversationID: "c1", Body: "a"},
			{MessageID: "m2", ConversationID: "c1", Body: "b"},
			{MessageID: "m3", ConversationID: "c2", Body: "c"},
		},
	}, 0)
	s.SetChatWindow(ChatWindow{
		ConversationID: "c1",
		OlderMessages: []appruntime.MessageSnapshot{
			{MessageID: "old1", ConversationID: "c1"},
			{MessageID: "m2", ConversationID: "c1"},
		},
	})

	s.RemoveMessage("m2")
	sn := s.Snapshot()
	if len(sn.Messages) != 2 || sn.Messages[0].MessageID != "m1" || sn.Messages[1].MessageID != "m3" {
		t.Fatalf("snapshot after remove = %+v", sn.Messages)
	}
	window := s.ChatWindow()
	if len(window.OlderMessages) != 1 || window.OlderMessages[0].MessageID != "old1" {
		t.Fatalf("window older after remove = %+v", window.OlderMessages)
	}
	if window.ConversationID != "c1" {
		t.Fatalf("window identity must stay, got %+v", window)
	}

	s.RemoveMessage("missing")
	if got := len(s.Snapshot().Messages); got != 2 {
		t.Fatalf("removing unknown id must not change snapshot: %d", got)
	}

	s.RemoveMessage("")
	if got := len(s.Snapshot().Messages); got != 2 {
		t.Fatalf("empty id must be a no-op: %d", got)
	}
}

func TestUnreadBoundarySetAndClearScoped(t *testing.T) {
	s := newTestStore(0)
	s.SetUnreadBoundary(UnreadBoundary{ConversationID: "c1", LastReadAt: "2026-04-10T07:00:00Z"})
	if b := s.UnreadBoundary(); b.ConversationID != "c1" || b.LastReadAt != "2026-04-10T07:00:00Z" {
		t.Fatalf("boundary = %+v", b)
	}

	s.ClearUnreadBoundary("c2")
	if b := s.UnreadBoundary(); b.ConversationID != "c1" {
		t.Fatalf("foreign conversation clear must not touch boundary: %+v", b)
	}

	s.ClearUnreadBoundary("c1")
	if b := s.UnreadBoundary(); b != (UnreadBoundary{}) {
		t.Fatalf("boundary must clear for matching conversation: %+v", b)
	}

	s.ClearUnreadBoundary("")
	if b := s.UnreadBoundary(); b != (UnreadBoundary{}) {
		t.Fatalf("empty clear must be a no-op: %+v", b)
	}
}

func TestCopiedMessageSetAndExpire(t *testing.T) {
	s := newTestStore(0)
	if id, at := s.CopiedMessage(); id != "" || !at.IsZero() {
		t.Fatalf("initial copied = (%q,%v)", id, at)
	}
	before := time.Now()
	s.SetCopiedMessage("m1", before)
	id, at := s.CopiedMessage()
	if id != "m1" || !at.Equal(before) {
		t.Fatalf("copied = (%q,%v), want m1 at %v", id, at, before)
	}
	s.SetCopiedMessage("", time.Time{})
	if id, at := s.CopiedMessage(); id != "" || !at.IsZero() {
		t.Fatalf("copied reset = (%q,%v)", id, at)
	}
}

func TestChatWindowHighlightMessageIDRoundTrip(t *testing.T) {
	s := newTestStore(1)
	s.SetChatWindow(ChatWindow{ConversationID: "c1", HighlightMessageID: "m1"})
	if got := s.ChatWindow().HighlightMessageID; got != "m1" {
		t.Fatalf("HighlightMessageID = %q, want m1", got)
	}
	s.SetChatWindow(ChatWindow{ConversationID: "c1"})
	if got := s.ChatWindow().HighlightMessageID; got != "" {
		t.Fatalf("HighlightMessageID = %q, want cleared", got)
	}
}

func TestSetLocalDeviceNameUpdatesSnapshot(t *testing.T) {
	s := newTestStore(1)
	s.Init(appruntime.BootstrapSnapshot{LocalDeviceName: "旧名字"}, 1)
	s.SetLocalDeviceName("新名字")
	if got := s.Snapshot().LocalDeviceName; got != "新名字" {
		t.Fatalf("LocalDeviceName = %q, want 新名字", got)
	}
	s.SetLocalDeviceName("")
	if got := s.Snapshot().LocalDeviceName; got != "新名字" {
		t.Fatalf("empty name must be ignored, got %q", got)
	}
}

func TestRemoveConversationCascadesAndClearsWindow(t *testing.T) {
	s := newTestStore(1)
	s.Init(appruntime.BootstrapSnapshot{
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "c1", PeerDeviceID: "d1", Name: "目标"},
			{ConversationID: "c2", PeerDeviceID: "d1", Name: "保留"},
		},
		Messages: []appruntime.MessageSnapshot{
			{MessageID: "m1", ConversationID: "c1"},
			{MessageID: "m2", ConversationID: "c2"},
		},
		Transfers: []appruntime.TransferSnapshot{
			{TransferID: "t1", MessageID: "m1"},
			{TransferID: "t2", MessageID: "m2"},
		},
	}, 1)
	s.SetChatWindow(ChatWindow{ConversationID: "c1", NextCursor: "cursor"})
	s.SetUnreadBoundary(UnreadBoundary{ConversationID: "c1", LastReadAt: "2026-04-10T08:00:00Z"})

	s.RemoveConversation("c1")

	sn := s.Snapshot()
	if len(sn.Conversations) != 1 || sn.Conversations[0].ConversationID != "c2" {
		t.Fatalf("conversations = %+v, want only c2", sn.Conversations)
	}
	if len(sn.Messages) != 1 || sn.Messages[0].MessageID != "m2" {
		t.Fatalf("messages = %+v, want only m2", sn.Messages)
	}
	if len(sn.Transfers) != 1 || sn.Transfers[0].TransferID != "t2" {
		t.Fatalf("transfers = %+v, want only t2", sn.Transfers)
	}
	if window := s.ChatWindow(); window.ConversationID != "" || window.NextCursor != "" {
		t.Fatalf("chat window must reset, got %+v", window)
	}
	if boundary := s.UnreadBoundary(); boundary.ConversationID != "" {
		t.Fatalf("unread boundary must reset, got %+v", boundary)
	}

	// 非目标会话的聊天窗口不受影响；不存在的 ID 无副作用。
	s.SetChatWindow(ChatWindow{ConversationID: "c2"})
	s.RemoveConversation("missing")
	if window := s.ChatWindow(); window.ConversationID != "c2" {
		t.Fatalf("chat window must keep c2, got %+v", window)
	}
	s.RemoveConversation("")
	if len(s.Snapshot().Conversations) != 1 {
		t.Fatalf("empty id must be ignored")
	}
}
