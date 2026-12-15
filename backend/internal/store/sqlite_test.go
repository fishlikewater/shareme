package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"shareme/backend/internal/domain"
)

func TestOpenCreatesCoreTables(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	for _, table := range []string{"local_device", "trusted_peers", "conversations", "messages", "transfers"} {
		if !db.HasTable(table) {
			t.Fatalf("expected table %s", table)
		}

		row := db.raw.QueryRow(`select count(*) from sqlite_master where type='table' and name=?`, table)
		var count int
		if err := row.Scan(&count); err != nil {
			t.Fatalf("unexpected scan error for %s: %v", table, err)
		}
		if count != 1 {
			t.Fatalf("expected sqlite_master to contain %s, got %d", table, count)
		}
	}
}

func TestOpenReusesDiskDatabaseSchema(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "shareme.db")

	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("unexpected open error: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("unexpected close error: %v", err)
	}

	reopened, err := Open(dbPath)
	if err != nil {
		t.Fatalf("unexpected reopen error: %v", err)
	}
	defer reopened.Close()

	for _, table := range []string{"local_device", "trusted_peers", "conversations", "messages", "transfers"} {
		if !reopened.HasTable(table) {
			t.Fatalf("expected reopened database to keep table %s", table)
		}
	}
}

func TestOpenCreatesMissingParentDirectory(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "level1", "level2", "shareme.db")

	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("expected missing parent directories to be created, got error: %v", err)
	}
	defer db.Close()

	if !db.HasTable("local_device") {
		t.Fatal("expected sqlite schema to be initialized after creating parent directories")
	}
}

func TestSaveAndLoadLocalDevice(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	device := domain.LocalDevice{
		DeviceID:      "device-1",
		DeviceName:    "我的电脑",
		PublicKeyPEM:  "public",
		PrivateKeyPEM: "private",
		CreatedAt:     time.Date(2026, 4, 10, 8, 0, 0, 0, time.UTC),
	}

	if err := db.SaveLocalDevice(device); err != nil {
		t.Fatalf("unexpected save error: %v", err)
	}

	loaded, ok, err := db.LoadLocalDevice()
	if err != nil {
		t.Fatalf("unexpected load error: %v", err)
	}
	if !ok {
		t.Fatal("expected local device to exist")
	}
	if loaded.DeviceID != device.DeviceID || loaded.DeviceName != device.DeviceName {
		t.Fatalf("unexpected local device: %#v", loaded)
	}
}

func TestUpsertAndListTrustedPeers(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	peer := domain.Peer{
		DeviceID:          "peer-1",
		DeviceName:        "会议室电脑",
		PinnedFingerprint: "fingerprint-a",
		RemarkName:        "会议室",
		Trusted:           true,
		UpdatedAt:         time.Date(2026, 4, 10, 8, 5, 0, 0, time.UTC),
	}

	if err := db.UpsertTrustedPeer(peer); err != nil {
		t.Fatalf("unexpected upsert error: %v", err)
	}

	peers, err := db.ListTrustedPeers()
	if err != nil {
		t.Fatalf("unexpected list error: %v", err)
	}
	if len(peers) != 1 {
		t.Fatalf("expected one trusted peer, got %#v", peers)
	}
	if peers[0].DeviceID != peer.DeviceID || peers[0].RemarkName != peer.RemarkName || !peers[0].Trusted {
		t.Fatalf("unexpected peer: %#v", peers[0])
	}
}

func TestEnsureConversationAndListMessages(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	conversation, err := db.EnsureConversation("peer-1")
	if err != nil {
		t.Fatalf("unexpected ensure conversation error: %v", err)
	}
	if conversation.PeerDeviceID != "peer-1" {
		t.Fatalf("unexpected conversation: %#v", conversation)
	}

	message := domain.Message{
		MessageID:      "msg-1",
		ConversationID: conversation.ConversationID,
		Direction:      "outgoing",
		Kind:           "text",
		Body:           "hello",
		Status:         "sent",
		CreatedAt:      time.Date(2026, 4, 10, 8, 10, 0, 0, time.UTC),
	}
	if err := db.SaveMessage(message); err != nil {
		t.Fatalf("unexpected save message error: %v", err)
	}

	messages, err := db.ListMessages(conversation.ConversationID)
	if err != nil {
		t.Fatalf("unexpected list message error: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("expected one message, got %#v", messages)
	}
	if messages[0].MessageID != "msg-1" || messages[0].Direction != "outgoing" || messages[0].Body != "hello" {
		t.Fatalf("unexpected message: %#v", messages[0])
	}

	conversations, err := db.ListConversations()
	if err != nil {
		t.Fatalf("unexpected list conversation error: %v", err)
	}
	if len(conversations) != 1 || conversations[0].ConversationID != conversation.ConversationID {
		t.Fatalf("unexpected conversations: %#v", conversations)
	}
}

func TestOpenCreatesMessageHistoryPagingIndex(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	row := db.raw.QueryRow(`select count(*) from sqlite_master where type='index' and name='idx_messages_conversation_created_message'`)
	var count int
	if err := row.Scan(&count); err != nil {
		t.Fatalf("scan index count: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected paging index to exist, got count=%d", count)
	}
}

func TestListMessagesPageUsesStableCursorBoundary(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	conversation, err := db.EnsureConversation("peer-paging")
	if err != nil {
		t.Fatalf("ensure conversation: %v", err)
	}

	createdAt := time.Date(2026, 4, 17, 9, 0, 0, 0, time.UTC)
	for i := 0; i < 11; i++ {
		if err := db.SaveMessage(domain.Message{
			MessageID:      fmt.Sprintf("msg-%02d", i),
			ConversationID: conversation.ConversationID,
			Direction:      "incoming",
			Kind:           "text",
			Body:           fmt.Sprintf("body-%02d", i),
			Status:         "sent",
			CreatedAt:      createdAt,
		}); err != nil {
			t.Fatalf("save message %d: %v", i, err)
		}
	}

	page, hasMore, nextBoundary, err := db.ListMessagesPage(conversation.ConversationID, domain.MessageBoundary{}, 10)
	if err != nil {
		t.Fatalf("ListMessagesPage() error = %v", err)
	}
	if !hasMore {
		t.Fatalf("expected more history after first page")
	}
	if len(page) != 10 {
		t.Fatalf("expected first page to contain 10 messages, got %d", len(page))
	}
	if page[0].MessageID != "msg-01" || page[9].MessageID != "msg-10" {
		t.Fatalf("unexpected first page window: %#v", page)
	}
	if nextBoundary.MessageID != "msg-01" || !nextBoundary.CreatedAt.Equal(createdAt) {
		t.Fatalf("unexpected next boundary: %#v", nextBoundary)
	}

	olderPage, hasMoreOlder, olderBoundary, err := db.ListMessagesPage(conversation.ConversationID, nextBoundary, 10)
	if err != nil {
		t.Fatalf("ListMessagesPage() older error = %v", err)
	}
	if hasMoreOlder {
		t.Fatalf("expected second page to exhaust history")
	}
	if len(olderPage) != 1 || olderPage[0].MessageID != "msg-00" {
		t.Fatalf("unexpected older page: %#v", olderPage)
	}
	if !olderBoundary.CreatedAt.IsZero() || olderBoundary.MessageID != "" {
		t.Fatalf("expected empty boundary when history exhausted, got %#v", olderBoundary)
	}
}

func TestSaveTransferAndUpdateState(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	transfer := domain.Transfer{
		TransferID: "transfer-1",
		MessageID:  "msg-1",
		FileName:   "hello.txt",
		FileSize:   5,
		State:      "sending",
		CreatedAt:  time.Date(2026, 4, 10, 8, 12, 0, 0, time.UTC),
	}

	if err := db.SaveTransfer(transfer); err != nil {
		t.Fatalf("unexpected save transfer error: %v", err)
	}
	if err := db.UpdateTransferState("transfer-1", "done"); err != nil {
		t.Fatalf("unexpected update transfer error: %v", err)
	}

	transfers, err := db.ListTransfers()
	if err != nil {
		t.Fatalf("unexpected list transfer error: %v", err)
	}
	if len(transfers) != 1 {
		t.Fatalf("expected one transfer, got %#v", transfers)
	}
	if transfers[0].TransferID != "transfer-1" || transfers[0].State != "done" || transfers[0].FileName != "hello.txt" {
		t.Fatalf("unexpected transfer: %#v", transfers[0])
	}
}

func TestSaveTransferPersistsDirectionAndProgress(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	transfer := domain.Transfer{
		TransferID:       "transfer-progress",
		MessageID:        "msg-progress",
		FileName:         "draft.zip",
		FileSize:         16,
		State:            "sending",
		Direction:        "outgoing",
		BytesTransferred: 0,
		ProgressPercent:  0,
		RateBytesPerSec:  0,
		EtaSeconds:       nil,
		CreatedAt:        time.Date(2026, 4, 10, 8, 15, 0, 0, time.UTC),
	}

	if err := db.SaveTransfer(transfer); err != nil {
		t.Fatalf("unexpected save transfer error: %v", err)
	}
	if err := db.UpdateTransferProgress("transfer-progress", "sending", 9); err != nil {
		t.Fatalf("unexpected update transfer progress error: %v", err)
	}

	transfers, err := db.ListTransfers()
	if err != nil {
		t.Fatalf("unexpected list transfer error: %v", err)
	}
	if len(transfers) != 1 {
		t.Fatalf("expected one transfer, got %#v", transfers)
	}
	if transfers[0].Direction != "outgoing" || transfers[0].BytesTransferred != 9 {
		t.Fatalf("unexpected persisted transfer progress: %#v", transfers[0])
	}
}

func TestOpenBackfillsLegacyTransferDirectionFromMessage(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")

	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("unexpected raw open error: %v", err)
	}
	defer raw.Close()

	schema := []string{
		`create table messages (
			message_id text primary key,
			conversation_id text not null,
			direction text not null,
			kind text not null,
			body text not null,
			status text not null,
			created_at text not null
		);`,
		`create table transfers (
			transfer_id text primary key,
			message_id text not null,
			file_name text not null,
			file_size integer not null,
			state text not null,
			created_at text not null
		);`,
	}
	for _, stmt := range schema {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatalf("unexpected schema exec error: %v", err)
		}
	}
	if _, err := raw.Exec(
		`insert into messages (message_id, conversation_id, direction, kind, body, status, created_at)
		 values (?, ?, ?, ?, ?, ?, ?)`,
		"msg-legacy",
		"conv-peer-legacy",
		"incoming",
		"file",
		"hello.txt",
		"sent",
		time.Date(2026, 4, 10, 8, 0, 0, 0, time.UTC).Format(time.RFC3339Nano),
	); err != nil {
		t.Fatalf("unexpected insert message error: %v", err)
	}
	if _, err := raw.Exec(
		`insert into transfers (transfer_id, message_id, file_name, file_size, state, created_at)
		 values (?, ?, ?, ?, ?, ?)`,
		"transfer-legacy",
		"msg-legacy",
		"hello.txt",
		5,
		"done",
		time.Date(2026, 4, 10, 8, 0, 1, 0, time.UTC).Format(time.RFC3339Nano),
	); err != nil {
		t.Fatalf("unexpected insert transfer error: %v", err)
	}

	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("unexpected migrated open error: %v", err)
	}
	defer db.Close()

	transfers, err := db.ListTransfers()
	if err != nil {
		t.Fatalf("unexpected list transfer error: %v", err)
	}
	if len(transfers) != 1 {
		t.Fatalf("expected one migrated transfer, got %#v", transfers)
	}
	if transfers[0].Direction != "incoming" {
		t.Fatalf("expected migrated transfer direction to follow message direction, got %#v", transfers[0])
	}
}

func TestMessageLocalPathRoundTrip(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "shareme.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	conversation, err := db.EnsureConversation("peer-1")
	if err != nil {
		t.Fatalf("ensure conversation: %v", err)
	}
	createdAt := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	message := domain.Message{
		MessageID:      "msg-local",
		ConversationID: conversation.ConversationID,
		Direction:      "outgoing",
		Kind:           "file",
		Body:           "report.pdf",
		Status:         "sending",
		CreatedAt:      createdAt,
		LocalPath:      "/home/user/report.pdf",
	}
	transfer := domain.Transfer{
		TransferID:       "tr-local",
		MessageID:        message.MessageID,
		FileName:         message.Body,
		FileSize:         10,
		State:            "sending",
		Direction:        "outgoing",
		BytesTransferred: 0,
		CreatedAt:        createdAt,
	}
	if err := db.SaveMessageWithTransfer(message, transfer); err != nil {
		t.Fatalf("SaveMessageWithTransfer: %v", err)
	}

	listed, err := db.ListMessages(conversation.ConversationID)
	if err != nil || len(listed) != 1 || listed[0].LocalPath != message.LocalPath {
		t.Fatalf("ListMessages = %#v, err = %v", listed, err)
	}
	page, _, _, err := db.ListMessagesPage(conversation.ConversationID, domain.MessageBoundary{}, 10)
	if err != nil || len(page) != 1 || page[0].LocalPath != message.LocalPath {
		t.Fatalf("ListMessagesPage = %#v, err = %v", page, err)
	}
	hits, err := db.SearchMessages(conversation.ConversationID, "report", 10)
	if err != nil || len(hits) != 1 || hits[0].LocalPath != message.LocalPath {
		t.Fatalf("SearchMessages = %#v, err = %v", hits, err)
	}

	message.Status = "sent"
	transfer.State = "done"
	transfer.BytesTransferred = 10
	if err := db.PersistTransferOutcome(&message, transfer); err != nil {
		t.Fatalf("PersistTransferOutcome: %v", err)
	}
	listed, err = db.ListMessages(conversation.ConversationID)
	if err != nil || len(listed) != 1 || listed[0].LocalPath != message.LocalPath || listed[0].Status != "sent" {
		t.Fatalf("ListMessages after outcome = %#v, err = %v", listed, err)
	}
}

func TestSaveMessageWithTransferRollsBackWhenTransferInsertFails(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	conversation, err := db.EnsureConversation("peer-atomic")
	if err != nil {
		t.Fatalf("unexpected ensure conversation error: %v", err)
	}
	if err := db.SaveTransfer(domain.Transfer{
		TransferID: "transfer-duplicate",
		MessageID:  "msg-existing",
		FileName:   "existing.txt",
		FileSize:   4,
		State:      "done",
		CreatedAt:  time.Date(2026, 4, 10, 8, 20, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("unexpected seed transfer error: %v", err)
	}

	message := domain.Message{
		MessageID:      "msg-atomic",
		ConversationID: conversation.ConversationID,
		Direction:      "outgoing",
		Kind:           "file",
		Body:           "draft.zip",
		Status:         "sending",
		CreatedAt:      time.Date(2026, 4, 10, 8, 21, 0, 0, time.UTC),
	}
	transfer := domain.Transfer{
		TransferID:       "transfer-duplicate",
		MessageID:        message.MessageID,
		FileName:         "draft.zip",
		FileSize:         8,
		State:            "sending",
		Direction:        "outgoing",
		BytesTransferred: 0,
		CreatedAt:        message.CreatedAt,
	}

	if err := db.SaveMessageWithTransfer(message, transfer); err == nil {
		t.Fatal("expected duplicate transfer insert to fail")
	}

	messages, err := db.ListMessages(conversation.ConversationID)
	if err != nil {
		t.Fatalf("unexpected list message error: %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("expected message insert to roll back with transfer failure, got %#v", messages)
	}
}

func TestRemoveMessageDeletesMessageAndAssociatedTransfer(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	conversation, err := db.EnsureConversation("peer-remove")
	if err != nil {
		t.Fatalf("ensure conversation: %v", err)
	}

	message := domain.Message{
		MessageID:      "msg-remove",
		ConversationID: conversation.ConversationID,
		Direction:      "incoming",
		Kind:           "file",
		Body:           "photo.png",
		Status:         "sent",
		CreatedAt:      time.Date(2026, 4, 10, 8, 30, 0, 0, time.UTC),
	}
	transfer := domain.Transfer{
		TransferID:       "tx-remove",
		MessageID:        message.MessageID,
		FileName:         "photo.png",
		FileSize:         7,
		State:            "done",
		Direction:        "incoming",
		BytesTransferred: 7,
		CreatedAt:        message.CreatedAt,
	}
	if err := db.SaveMessageWithTransfer(message, transfer); err != nil {
		t.Fatalf("save message with transfer: %v", err)
	}

	if err := db.RemoveMessage(context.Background(), message.MessageID); err != nil {
		t.Fatalf("RemoveMessage() error = %v", err)
	}

	messages, err := db.ListMessages(conversation.ConversationID)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("expected messages to be deleted, got %#v", messages)
	}

	transfers, err := db.ListTransfers()
	if err != nil {
		t.Fatalf("list transfers: %v", err)
	}
	if len(transfers) != 0 {
		t.Fatalf("expected transfers to be deleted with message, got %#v", transfers)
	}
}

func TestOpenMigratesLegacySchemaWithLastReadBackfillAndPinnedColumn(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open legacy database: %v", err)
	}

	legacySchema := []string{
		`create table trusted_peers (device_id text primary key, device_name text not null, pinned_fingerprint text not null, remark_name text not null default '', trusted integer not null, updated_at text not null)`,
		`create table conversations (conversation_id text primary key, peer_device_id text not null, updated_at text not null)`,
		`create table messages (message_id text primary key, conversation_id text not null, kind text not null, body text not null, status text not null, created_at text not null)`,
	}
	for _, stmt := range legacySchema {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatalf("create legacy schema: %v", err)
		}
	}

	earlier := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	latest := earlier.Add(2 * time.Minute)
	legacyRows := []struct {
		statement string
		args      []any
	}{
		{
			statement: `insert into trusted_peers (device_id, device_name, pinned_fingerprint, remark_name, trusted, updated_at) values (?, ?, ?, '', 1, ?)`,
			args:      []any{"peer-legacy", "Legacy Peer", "fp-legacy", formatTime(earlier)},
		},
		{
			statement: `insert into conversations (conversation_id, peer_device_id, updated_at) values (?, ?, ?)`,
			args:      []any{"conv-peer-legacy", "peer-legacy", formatTime(earlier)},
		},
		{
			statement: `insert into messages (message_id, conversation_id, kind, body, status, created_at) values (?, ?, 'text', ?, 'sent', ?)`,
			args:      []any{"msg-legacy-1", "conv-peer-legacy", "old", formatTime(earlier)},
		},
		{
			statement: `insert into messages (message_id, conversation_id, kind, body, status, created_at) values (?, ?, 'text', ?, 'sent', ?)`,
			args:      []any{"msg-legacy-2", "conv-peer-legacy", "newest", formatTime(latest)},
		},
	}
	for _, row := range legacyRows {
		if _, err := raw.Exec(row.statement, row.args...); err != nil {
			t.Fatalf("seed legacy data: %v", err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close legacy database: %v", err)
	}

	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open migrated database: %v", err)
	}

	conversations, err := db.ListConversations()
	if err != nil {
		t.Fatalf("list migrated conversations: %v", err)
	}
	if len(conversations) != 1 {
		t.Fatalf("expected one migrated conversation, got %#v", conversations)
	}
	if !conversations[0].LastReadAt.Equal(latest) {
		t.Fatalf("expected last_read_at backfilled to newest message time %v, got %v", latest, conversations[0].LastReadAt)
	}
	if conversations[0].Name != "" {
		t.Fatalf("expected migrated conversation to default to empty name, got %#v", conversations[0])
	}

	peers, err := db.ListTrustedPeers()
	if err != nil {
		t.Fatalf("list migrated peers: %v", err)
	}
	if len(peers) != 1 {
		t.Fatalf("expected one migrated peer, got %#v", peers)
	}
	if peers[0].Pinned {
		t.Fatalf("expected migrated peer to default to unpinned, got %#v", peers[0])
	}
	if err := db.UpdatePeerPinned("peer-legacy", true); err != nil {
		t.Fatalf("update pinned on migrated database: %v", err)
	}
	peers, err = db.ListTrustedPeers()
	if err != nil {
		t.Fatalf("list peers after pin update: %v", err)
	}
	if !peers[0].Pinned {
		t.Fatalf("expected pinned column to be writable after migration, got %#v", peers[0])
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close migrated database: %v", err)
	}

	reopened, err := Open(dbPath)
	if err != nil {
		t.Fatalf("reopen migrated database: %v", err)
	}
	defer reopened.Close()

	conversations, err = reopened.ListConversations()
	if err != nil {
		t.Fatalf("list conversations after reopen: %v", err)
	}
	if len(conversations) != 1 || !conversations[0].LastReadAt.Equal(latest) {
		t.Fatalf("expected backfill to stay stable after reopen, got %#v", conversations)
	}
	peers, err = reopened.ListTrustedPeers()
	if err != nil {
		t.Fatalf("list peers after reopen: %v", err)
	}
	if len(peers) != 1 || !peers[0].Pinned {
		t.Fatalf("expected pinned state to survive reopen, got %#v", peers)
	}
}

func TestCountUnreadByConversationRespectsLastReadAndDirection(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	conversation, err := db.EnsureConversation("peer-unread")
	if err != nil {
		t.Fatalf("ensure conversation: %v", err)
	}
	t1 := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Minute)
	t3 := t2.Add(time.Minute)
	messages := []domain.Message{
		{MessageID: "msg-in-1", ConversationID: conversation.ConversationID, Direction: "incoming", Kind: "text", Body: "one", Status: "sent", CreatedAt: t1},
		{MessageID: "msg-out-1", ConversationID: conversation.ConversationID, Direction: "outgoing", Kind: "text", Body: "two", Status: "sent", CreatedAt: t2},
		{MessageID: "msg-in-2", ConversationID: conversation.ConversationID, Direction: "incoming", Kind: "text", Body: "three", Status: "sent", CreatedAt: t3},
	}
	for _, message := range messages {
		if err := db.SaveMessage(message); err != nil {
			t.Fatalf("save message %s: %v", message.MessageID, err)
		}
	}

	counts, err := db.CountUnreadByConversation()
	if err != nil {
		t.Fatalf("count unread: %v", err)
	}
	if counts[conversation.ConversationID] != 2 {
		t.Fatalf("expected 2 unread incoming messages before any read mark, got %d", counts[conversation.ConversationID])
	}

	if _, err := db.raw.Exec(
		`update conversations set last_read_at = ? where conversation_id = ?`,
		formatTime(t2),
		conversation.ConversationID,
	); err != nil {
		t.Fatalf("advance last_read_at: %v", err)
	}
	counts, err = db.CountUnreadByConversation()
	if err != nil {
		t.Fatalf("count unread after read mark: %v", err)
	}
	if counts[conversation.ConversationID] != 1 {
		t.Fatalf("expected only the incoming message newer than last_read_at to count, got %d", counts[conversation.ConversationID])
	}

	empty, err := db.EnsureConversation("peer-empty")
	if err != nil {
		t.Fatalf("ensure empty conversation: %v", err)
	}
	counts, err = db.CountUnreadByConversation()
	if err != nil {
		t.Fatalf("count unread with empty conversation: %v", err)
	}
	if count, ok := counts[empty.ConversationID]; !ok || count != 0 {
		t.Fatalf("expected empty conversation to report zero unread, got %d (present=%v)", count, ok)
	}
}

func TestMarkConversationReadAdvancesToLatestMessage(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	conversation, err := db.EnsureConversation("peer-mark-read")
	if err != nil {
		t.Fatalf("ensure conversation: %v", err)
	}
	earlier := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	latest := earlier.Add(time.Minute)
	for _, message := range []domain.Message{
		{MessageID: "msg-read-1", ConversationID: conversation.ConversationID, Direction: "incoming", Kind: "text", Body: "first", Status: "sent", CreatedAt: earlier},
		{MessageID: "msg-read-2", ConversationID: conversation.ConversationID, Direction: "outgoing", Kind: "text", Body: "second", Status: "sent", CreatedAt: latest},
	} {
		if err := db.SaveMessage(message); err != nil {
			t.Fatalf("save message %s: %v", message.MessageID, err)
		}
	}

	readAt, err := db.MarkConversationRead(conversation.ConversationID)
	if err != nil {
		t.Fatalf("mark conversation read: %v", err)
	}
	if !readAt.Equal(latest) {
		t.Fatalf("expected read mark at newest message time %v, got %v", latest, readAt)
	}

	counts, err := db.CountUnreadByConversation()
	if err != nil {
		t.Fatalf("count unread after mark read: %v", err)
	}
	if counts[conversation.ConversationID] != 0 {
		t.Fatalf("expected zero unread after mark read, got %d", counts[conversation.ConversationID])
	}

	if _, err := db.MarkConversationRead("conv-missing"); err == nil {
		t.Fatal("expected marking an unknown conversation read to fail")
	}
}

func TestListMessagesEndingAtIncludesBoundaryMessage(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	conversation, err := db.EnsureConversation("peer-page")
	if err != nil {
		t.Fatalf("ensure conversation: %v", err)
	}
	base := time.Date(2026, 12, 2, 11, 0, 0, 0, time.UTC)
	for index := 1; index <= 5; index++ {
		message := domain.Message{
			MessageID:      fmt.Sprintf("msg-%d", index),
			ConversationID: conversation.ConversationID,
			Direction:      "outgoing",
			Kind:           "text",
			Body:           fmt.Sprintf("body-%d", index),
			Status:         "sent",
			CreatedAt:      base.Add(time.Duration(index) * time.Minute),
		}
		if err := db.SaveMessage(message); err != nil {
			t.Fatalf("save message %s: %v", message.MessageID, err)
		}
	}

	boundary := domain.MessageBoundary{CreatedAt: base.Add(3 * time.Minute), MessageID: "msg-3"}
	page, hasMore, next, err := db.ListMessagesEndingAt(conversation.ConversationID, boundary, 2)
	if err != nil {
		t.Fatalf("list messages ending at boundary: %v", err)
	}
	if len(page) != 2 || page[0].MessageID != "msg-2" || page[1].MessageID != "msg-3" {
		t.Fatalf("expected inclusive page [msg-2 msg-3], got %#v", messageIDs(page))
	}
	if !hasMore || next.MessageID != "msg-2" {
		t.Fatalf("expected hasMore with next boundary msg-2, got hasMore=%v next=%#v", hasMore, next)
	}

	older, hasMoreOlder, _, err := db.ListMessagesPage(conversation.ConversationID, boundary, 2)
	if err != nil {
		t.Fatalf("list messages before boundary: %v", err)
	}
	if len(older) != 2 || older[0].MessageID != "msg-1" || older[1].MessageID != "msg-2" {
		t.Fatalf("expected exclusive page [msg-1 msg-2], got %#v", messageIDs(older))
	}
	if hasMoreOlder {
		t.Fatal("expected no older page beyond two messages")
	}

	latestPage, hasMoreLatest, latestNext, err := db.ListMessagesEndingAt(conversation.ConversationID, domain.MessageBoundary{}, 2)
	if err != nil {
		t.Fatalf("list latest messages ending at open boundary: %v", err)
	}
	if len(latestPage) != 2 || latestPage[0].MessageID != "msg-4" || latestPage[1].MessageID != "msg-5" {
		t.Fatalf("expected latest page [msg-4 msg-5], got %#v", messageIDs(latestPage))
	}
	if !hasMoreLatest || latestNext.MessageID != "msg-4" {
		t.Fatalf("expected hasMore with next boundary msg-4, got hasMore=%v next=%#v", hasMoreLatest, latestNext)
	}
}

func TestSearchMessagesEscapesLikeWildcardsAndScopesConversation(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	conversationA, err := db.EnsureConversation("peer-search-a")
	if err != nil {
		t.Fatalf("ensure conversation a: %v", err)
	}
	conversationB, err := db.EnsureConversation("peer-search-b")
	if err != nil {
		t.Fatalf("ensure conversation b: %v", err)
	}
	base := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	bodies := []struct {
		conversationID string
		messageID      string
		body           string
	}{
		{conversationA.ConversationID, "msg-a-1", "100% done"},
		{conversationA.ConversationID, "msg-a-2", "100 percent"},
		{conversationA.ConversationID, "msg-a-3", "under_score"},
		{conversationA.ConversationID, "msg-a-4", "plain under score"},
		{conversationA.ConversationID, "msg-a-5", `back\slash`},
		{conversationB.ConversationID, "msg-b-1", "100% done"},
	}
	for index, entry := range bodies {
		message := domain.Message{
			MessageID:      entry.messageID,
			ConversationID: entry.conversationID,
			Direction:      "incoming",
			Kind:           "text",
			Body:           entry.body,
			Status:         "sent",
			CreatedAt:      base.Add(time.Duration(index) * time.Minute),
		}
		if err := db.SaveMessage(message); err != nil {
			t.Fatalf("save message %s: %v", entry.messageID, err)
		}
	}

	search := func(conversationID string, query string) []domain.Message {
		hits, err := db.SearchMessages(conversationID, query, 0)
		if err != nil {
			t.Fatalf("search %q: %v", query, err)
		}
		return hits
	}

	hits := search(conversationA.ConversationID, "100%")
	if len(hits) != 1 || hits[0].Body != "100% done" {
		t.Fatalf("expected escaped %% to match only the literal body, got %#v", messageBodies(hits))
	}

	hits = search(conversationA.ConversationID, "_")
	if len(hits) != 1 || hits[0].Body != "under_score" {
		t.Fatalf("expected escaped _ to match only underscores, got %#v", messageBodies(hits))
	}

	hits = search(conversationA.ConversationID, `\`)
	if len(hits) != 1 || hits[0].Body != `back\slash` {
		t.Fatalf("expected escaped backslash search to match the literal message, got %#v", messageBodies(hits))
	}

	hits = search(conversationA.ConversationID, "done")
	if len(hits) != 1 || hits[0].MessageID != "msg-a-1" {
		t.Fatalf("expected search to stay scoped to conversation a, got %#v", messageBodies(hits))
	}

	if hits := search(conversationA.ConversationID, "absent"); len(hits) != 0 {
		t.Fatalf("expected no hits for absent text, got %#v", messageBodies(hits))
	}

	hits = search(conversationB.ConversationID, "100%")
	if len(hits) != 1 || hits[0].MessageID != "msg-b-1" {
		t.Fatalf("expected conversation b search to find its own message, got %#v", messageBodies(hits))
	}
}

func TestRemovePeerCascadeDeletesLocalConversationData(t *testing.T) {
	ctx := context.Background()
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 12, 2, 13, 0, 0, 0, time.UTC)
	for _, peer := range []domain.Peer{
		{DeviceID: "peer-a", DeviceName: "Peer A", PinnedFingerprint: "fp-a", Trusted: true, UpdatedAt: now},
		{DeviceID: "peer-b", DeviceName: "Peer B", PinnedFingerprint: "fp-b", Trusted: true, UpdatedAt: now},
	} {
		if err := db.UpsertTrustedPeer(peer); err != nil {
			t.Fatalf("upsert peer %s: %v", peer.DeviceID, err)
		}
	}

	conversationA, err := db.EnsureConversation("peer-a")
	if err != nil {
		t.Fatalf("ensure conversation a: %v", err)
	}
	conversationB, err := db.EnsureConversation("peer-b")
	if err != nil {
		t.Fatalf("ensure conversation b: %v", err)
	}

	saveWithTransfer := func(conversationID string, suffix string, createdAt time.Time) {
		message := domain.Message{
			MessageID:      "msg-" + suffix,
			ConversationID: conversationID,
			Direction:      "outgoing",
			Kind:           "file",
			Body:           suffix + ".txt",
			Status:         "sent",
			CreatedAt:      createdAt,
		}
		transfer := domain.Transfer{
			TransferID:       "tr-" + suffix,
			MessageID:        message.MessageID,
			FileName:         suffix + ".txt",
			FileSize:         3,
			State:            "done",
			Direction:        "outgoing",
			BytesTransferred: 3,
			CreatedAt:        createdAt,
		}
		if err := db.SaveMessageWithTransfer(message, transfer); err != nil {
			t.Fatalf("save message with transfer %s: %v", suffix, err)
		}
	}
	saveWithTransfer(conversationA.ConversationID, "a", now)
	saveWithTransfer(conversationB.ConversationID, "b", now.Add(time.Minute))

	removed, err := db.RemovePeerCascade(ctx, "peer-a")
	if err != nil {
		t.Fatalf("remove peer cascade: %v", err)
	}
	if len(removed) != 1 || removed[0] != conversationA.ConversationID {
		t.Fatalf("expected removed conversation %s, got %#v", conversationA.ConversationID, removed)
	}

	conversations, err := db.ListConversations()
	if err != nil {
		t.Fatalf("list conversations after peer removal: %v", err)
	}
	if len(conversations) != 1 || conversations[0].ConversationID != conversationB.ConversationID {
		t.Fatalf("expected only conversation b to remain, got %#v", conversations)
	}

	messages, err := db.ListMessages(conversationA.ConversationID)
	if err != nil {
		t.Fatalf("list messages of removed peer: %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("expected peer a messages to be deleted, got %#v", messageIDs(messages))
	}

	transfers, err := db.ListTransfers()
	if err != nil {
		t.Fatalf("list transfers after peer removal: %v", err)
	}
	if len(transfers) != 1 || transfers[0].TransferID != "tr-b" {
		t.Fatalf("expected only transfer b to remain, got %#v", transfers)
	}

	peers, err := db.ListTrustedPeers()
	if err != nil {
		t.Fatalf("list peers after peer removal: %v", err)
	}
	if len(peers) != 1 || peers[0].DeviceID != "peer-b" {
		t.Fatalf("expected only peer b to remain, got %#v", peers)
	}

	if err := db.RemoveConversationCascade(ctx, conversationB.ConversationID); err != nil {
		t.Fatalf("remove conversation cascade: %v", err)
	}
	messages, err = db.ListMessages(conversationB.ConversationID)
	if err != nil {
		t.Fatalf("list messages of removed conversation: %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("expected conversation b messages to be deleted, got %#v", messageIDs(messages))
	}
	transfers, err = db.ListTransfers()
	if err != nil {
		t.Fatalf("list transfers after conversation removal: %v", err)
	}
	if len(transfers) != 0 {
		t.Fatalf("expected conversation transfers to be deleted, got %#v", transfers)
	}
	peers, err = db.ListTrustedPeers()
	if err != nil {
		t.Fatalf("list peers after conversation removal: %v", err)
	}
	if len(peers) != 1 || peers[0].DeviceID != "peer-b" {
		t.Fatalf("expected conversation removal to keep the peer, got %#v", peers)
	}
}

func TestUpdatePeerRemarkAndPinnedPersist(t *testing.T) {
	db, err := Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

	peer := domain.Peer{
		DeviceID:          "peer-manage",
		DeviceName:        "Manage Peer",
		PinnedFingerprint: "fp-manage",
		Trusted:           true,
		UpdatedAt:         time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC),
	}
	if err := db.UpsertTrustedPeer(peer); err != nil {
		t.Fatalf("upsert peer: %v", err)
	}

	if err := db.UpdatePeerRemark(peer.DeviceID, "同事"); err != nil {
		t.Fatalf("update peer remark: %v", err)
	}
	peers, err := db.ListTrustedPeers()
	if err != nil {
		t.Fatalf("list peers after remark update: %v", err)
	}
	if len(peers) != 1 || peers[0].RemarkName != "同事" {
		t.Fatalf("expected remark to persist, got %#v", peers)
	}

	if err := db.UpdatePeerPinned(peer.DeviceID, true); err != nil {
		t.Fatalf("update peer pinned: %v", err)
	}
	peers, err = db.ListTrustedPeers()
	if err != nil {
		t.Fatalf("list peers after pinned update: %v", err)
	}
	if len(peers) != 1 || !peers[0].Pinned {
		t.Fatalf("expected pinned to persist, got %#v", peers)
	}

	if err := db.UpdatePeerRemark("peer-missing", "x"); err == nil {
		t.Fatal("expected remark update for unknown peer to fail")
	}
	if err := db.UpdatePeerPinned("peer-missing", true); err == nil {
		t.Fatal("expected pinned update for unknown peer to fail")
	}
}

func TestEnsureConversationReturnsLatestConversationForPeer(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "shareme.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("unexpected open error: %v", err)
	}
	defer db.Close()

	legacy, err := db.EnsureConversation("peer-multi")
	if err != nil {
		t.Fatalf("ensure legacy conversation: %v", err)
	}
	if legacy.ConversationID != "conv-peer-multi" || legacy.Name != "" {
		t.Fatalf("expected legacy conversation with empty name, got %#v", legacy)
	}

	latest, err := db.CreateConversation("peer-multi", "二手交易")
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	if latest.ConversationID == legacy.ConversationID || latest.Name != "二手交易" {
		t.Fatalf("expected independent named conversation, got %#v", latest)
	}

	found, err := db.EnsureConversation("peer-multi")
	if err != nil {
		t.Fatalf("ensure latest conversation: %v", err)
	}
	if found.ConversationID != latest.ConversationID || found.Name != "二手交易" {
		t.Fatalf("expected ensure to keep returning the newest conversation, got %#v", found)
	}

	other, err := db.EnsureConversation("peer-other")
	if err != nil {
		t.Fatalf("ensure other peer conversation: %v", err)
	}
	if other.ConversationID != "conv-peer-other" {
		t.Fatalf("expected legacy id for fresh peer, got %#v", other)
	}

	conversations, err := db.ListConversations()
	if err != nil {
		t.Fatalf("list conversations: %v", err)
	}
	if len(conversations) != 3 {
		t.Fatalf("expected three conversations, got %#v", conversations)
	}
	names := make(map[string]string, len(conversations))
	for _, conversation := range conversations {
		names[conversation.ConversationID] = conversation.Name
	}
	if names[latest.ConversationID] != "二手交易" || names[legacy.ConversationID] != "" {
		t.Fatalf("expected list to preserve names, got %#v", conversations)
	}
}

func TestRenameConversationPersistsName(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "shareme.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("unexpected open error: %v", err)
	}

	conversation, err := db.CreateConversation("peer-rename", "")
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	if conversation.Name != "" {
		t.Fatalf("expected unnamed conversation, got %#v", conversation)
	}

	if err := db.RenameConversation(conversation.ConversationID, "项目组"); err != nil {
		t.Fatalf("rename conversation: %v", err)
	}
	renamed, ok, err := db.GetConversation(conversation.ConversationID)
	if err != nil || !ok {
		t.Fatalf("get renamed conversation: ok=%v err=%v", ok, err)
	}
	if renamed.Name != "项目组" {
		t.Fatalf("expected renamed conversation, got %#v", renamed)
	}

	if err := db.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}
	reopened, err := Open(dbPath)
	if err != nil {
		t.Fatalf("reopen database: %v", err)
	}
	defer reopened.Close()

	persisted, ok, err := reopened.GetConversation(conversation.ConversationID)
	if err != nil || !ok {
		t.Fatalf("get persisted conversation: ok=%v err=%v", ok, err)
	}
	if persisted.Name != "项目组" {
		t.Fatalf("expected name to persist after reopen, got %#v", persisted)
	}

	if err := reopened.RenameConversation("conv-missing", "x"); err == nil {
		t.Fatal("expected rename of unknown conversation to fail")
	}
	if _, ok, err := reopened.GetConversation("conv-missing"); ok || err != nil {
		t.Fatalf("expected unknown conversation lookup to miss without error, ok=%v err=%v", ok, err)
	}
}

func TestRemoveMessagesDeletesOnlyRequestedConversationMessages(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "shareme.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("unexpected open error: %v", err)
	}
	defer db.Close()

	conversationA, err := db.CreateConversation("peer-batch", "A")
	if err != nil {
		t.Fatalf("create conversation A: %v", err)
	}
	conversationB, err := db.CreateConversation("peer-batch", "B")
	if err != nil {
		t.Fatalf("create conversation B: %v", err)
	}

	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	if err := db.SaveMessageWithTransfer(
		domain.Message{MessageID: "msg-a1", ConversationID: conversationA.ConversationID, Direction: "outgoing", Kind: "file", Body: "a1", Status: "sent", CreatedAt: now},
		domain.Transfer{TransferID: "tr-a1", MessageID: "msg-a1", FileName: "a1.txt", FileSize: 4, State: "done", Direction: "outgoing", CreatedAt: now},
	); err != nil {
		t.Fatalf("save message a1: %v", err)
	}
	if err := db.SaveMessage(domain.Message{MessageID: "msg-a2", ConversationID: conversationA.ConversationID, Direction: "outgoing", Kind: "text", Body: "a2", Status: "sent", CreatedAt: now.Add(time.Second)}); err != nil {
		t.Fatalf("save message a2: %v", err)
	}
	if err := db.SaveMessage(domain.Message{MessageID: "msg-b1", ConversationID: conversationB.ConversationID, Direction: "outgoing", Kind: "text", Body: "b1", Status: "sent", CreatedAt: now.Add(2 * time.Second)}); err != nil {
		t.Fatalf("save message b1: %v", err)
	}

	if err := db.RemoveMessages(context.Background(), conversationA.ConversationID, []string{"msg-a1"}); err != nil {
		t.Fatalf("remove messages: %v", err)
	}

	leftA, err := db.ListMessages(conversationA.ConversationID)
	if err != nil {
		t.Fatalf("list conversation A messages: %v", err)
	}
	if got := messageIDs(leftA); len(got) != 1 || got[0] != "msg-a2" {
		t.Fatalf("expected only msg-a2 to remain in conversation A, got %v", got)
	}
	var transferCount int
	if err := db.raw.QueryRow(`select count(*) from transfers where message_id = 'msg-a1'`).Scan(&transferCount); err != nil {
		t.Fatalf("count removed transfer: %v", err)
	}
	if transferCount != 0 {
		t.Fatalf("expected transfer of removed message to be deleted, got %d", transferCount)
	}

	if err := db.RemoveMessages(context.Background(), conversationA.ConversationID, []string{"msg-b1"}); err != nil {
		t.Fatalf("remove foreign message id: %v", err)
	}
	leftB, err := db.ListMessages(conversationB.ConversationID)
	if err != nil {
		t.Fatalf("list conversation B messages: %v", err)
	}
	if got := messageIDs(leftB); len(got) != 1 || got[0] != "msg-b1" {
		t.Fatalf("expected foreign conversation message to survive, got %v", got)
	}

	if err := db.RemoveMessages(context.Background(), conversationA.ConversationID, nil); err != nil {
		t.Fatalf("empty batch should be a no-op: %v", err)
	}
	if err := db.RemoveMessages(context.Background(), "conv-missing", []string{"msg-a2"}); err != nil {
		t.Fatalf("missing conversation batch should be a no-op: %v", err)
	}
}

func TestRemoveConversationCascadeKeepsPeersAndSiblingConversations(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "shareme.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("unexpected open error: %v", err)
	}
	defer db.Close()

	keep, err := db.CreateConversation("peer-del", "保留")
	if err != nil {
		t.Fatalf("create kept conversation: %v", err)
	}
	drop, err := db.CreateConversation("peer-del", "删除")
	if err != nil {
		t.Fatalf("create dropped conversation: %v", err)
	}

	now := time.Date(2026, 12, 3, 11, 0, 0, 0, time.UTC)
	if err := db.SaveMessage(domain.Message{MessageID: "msg-keep", ConversationID: keep.ConversationID, Direction: "outgoing", Kind: "text", Body: "keep", Status: "sent", CreatedAt: now}); err != nil {
		t.Fatalf("save kept message: %v", err)
	}
	if err := db.SaveMessage(domain.Message{MessageID: "msg-drop", ConversationID: drop.ConversationID, Direction: "outgoing", Kind: "text", Body: "drop", Status: "sent", CreatedAt: now}); err != nil {
		t.Fatalf("save dropped message: %v", err)
	}

	if err := db.RemoveConversationCascade(context.Background(), drop.ConversationID); err != nil {
		t.Fatalf("remove conversation: %v", err)
	}

	if _, ok, err := db.GetConversation(drop.ConversationID); ok || err != nil {
		t.Fatalf("expected dropped conversation to be gone, ok=%v err=%v", ok, err)
	}
	if _, ok, err := db.GetConversation(keep.ConversationID); !ok || err != nil {
		t.Fatalf("expected sibling conversation to remain, ok=%v err=%v", ok, err)
	}
	messages, err := db.ListMessages(keep.ConversationID)
	if err != nil {
		t.Fatalf("list kept conversation messages: %v", err)
	}
	if got := messageIDs(messages); len(got) != 1 || got[0] != "msg-keep" {
		t.Fatalf("expected kept conversation messages to survive, got %v", got)
	}

	latest, err := db.EnsureConversation("peer-del")
	if err != nil {
		t.Fatalf("ensure conversation after delete: %v", err)
	}
	if latest.ConversationID != keep.ConversationID {
		t.Fatalf("expected remaining conversation to stay the peer entry point, got %#v", latest)
	}
}

func messageIDs(messages []domain.Message) []string {
	ids := make([]string, 0, len(messages))
	for _, message := range messages {
		ids = append(ids, message.MessageID)
	}
	return ids
}

func messageBodies(messages []domain.Message) []string {
	bodies := make([]string, 0, len(messages))
	for _, message := range messages {
		bodies = append(bodies, message.Body)
	}
	return bodies
}
