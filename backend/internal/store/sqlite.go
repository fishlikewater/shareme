package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
	"shareme/backend/internal/domain"
)

type DB struct {
	raw *sql.DB
}

func Open(dsn string) (*DB, error) {
	if err := ensureSQLiteParentDir(dsn); err != nil {
		return nil, err
	}

	raw, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}

	if err := raw.Ping(); err != nil {
		_ = raw.Close()
		return nil, err
	}

	schema := []string{
		`create table if not exists local_device (device_id text primary key, device_name text not null, public_key_pem text not null, private_key_pem text not null, created_at text not null);`,
		`create table if not exists trusted_peers (device_id text primary key, device_name text not null, pinned_fingerprint text not null, remark_name text not null default '', trusted integer not null, updated_at text not null);`,
		`create table if not exists conversations (conversation_id text primary key, peer_device_id text not null, name text not null default '', updated_at text not null);`,
		`create table if not exists messages (message_id text primary key, conversation_id text not null, direction text not null default 'outgoing', kind text not null, body text not null, status text not null, created_at text not null, local_path text not null default '');`,
		`create index if not exists idx_messages_conversation_created_message on messages (conversation_id, created_at desc, message_id desc);`,
		`create table if not exists transfers (transfer_id text primary key, message_id text not null, file_name text not null, file_size integer not null, state text not null, direction text not null default 'outgoing', bytes_transferred integer not null default 0, created_at text not null);`,
	}

	for _, stmt := range schema {
		if _, err := raw.Exec(stmt); err != nil {
			_ = raw.Close()
			return nil, err
		}
	}

	if _, err := raw.Exec(`alter table messages add column direction text not null default 'outgoing'`); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
		_ = raw.Close()
		return nil, err
	}
	if _, err := raw.Exec(`alter table messages add column local_path text not null default ''`); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
		_ = raw.Close()
		return nil, err
	}
	if _, err := raw.Exec(`alter table transfers add column direction text not null default 'outgoing'`); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
		_ = raw.Close()
		return nil, err
	}
	if _, err := raw.Exec(`alter table transfers add column bytes_transferred integer not null default 0`); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
		_ = raw.Close()
		return nil, err
	}
	if _, err := raw.Exec(`update transfers
		set direction = coalesce(
			(select messages.direction from messages where messages.message_id = transfers.message_id),
			direction,
			'outgoing'
		)`); err != nil {
		_ = raw.Close()
		return nil, err
	}
	if _, err := raw.Exec(`alter table conversations add column last_read_at text not null default ''`); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
		_ = raw.Close()
		return nil, err
	}
	if _, err := raw.Exec(`alter table conversations add column name text not null default ''`); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
		_ = raw.Close()
		return nil, err
	}
	if _, err := raw.Exec(`alter table trusted_peers add column pinned integer not null default 0`); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
		_ = raw.Close()
		return nil, err
	}
	if _, err := raw.Exec(`update conversations
		set last_read_at = coalesce(
			(select max(messages.created_at) from messages where messages.conversation_id = conversations.conversation_id),
			''
		)
		where last_read_at = ''`); err != nil {
		_ = raw.Close()
		return nil, err
	}

	return &DB{raw: raw}, nil
}

func ensureSQLiteParentDir(dsn string) error {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" {
		return nil
	}

	lower := strings.ToLower(trimmed)
	if lower == ":memory:" || strings.HasPrefix(lower, "file:") {
		return nil
	}

	parentDir := filepath.Dir(trimmed)
	if parentDir == "." || parentDir == "" {
		return nil
	}

	return os.MkdirAll(parentDir, 0o755)
}

func (db *DB) Close() error {
	return db.raw.Close()
}

func (db *DB) HasTable(name string) bool {
	row := db.raw.QueryRow(`select count(*) from sqlite_master where type='table' and name=?`, name)
	var count int
	if err := row.Scan(&count); err != nil {
		return false
	}

	return count == 1
}

func (db *DB) SaveLocalDevice(device domain.LocalDevice) error {
	tx, err := db.raw.Begin()
	if err != nil {
		return err
	}

	if _, err := tx.Exec(`delete from local_device`); err != nil {
		_ = tx.Rollback()
		return err
	}

	if _, err := tx.Exec(
		`insert into local_device (device_id, device_name, public_key_pem, private_key_pem, created_at) values (?, ?, ?, ?, ?)`,
		device.DeviceID,
		device.DeviceName,
		device.PublicKeyPEM,
		device.PrivateKeyPEM,
		formatTime(device.CreatedAt),
	); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}

func (db *DB) LoadLocalDevice() (domain.LocalDevice, bool, error) {
	row := db.raw.QueryRow(
		`select device_id, device_name, public_key_pem, private_key_pem, created_at from local_device order by created_at asc limit 1`,
	)

	var createdAt string
	var device domain.LocalDevice
	if err := row.Scan(
		&device.DeviceID,
		&device.DeviceName,
		&device.PublicKeyPEM,
		&device.PrivateKeyPEM,
		&createdAt,
	); err != nil {
		if err == sql.ErrNoRows {
			return domain.LocalDevice{}, false, nil
		}
		return domain.LocalDevice{}, false, err
	}

	device.CreatedAt = parseTime(createdAt)
	return device, true, nil
}

func (db *DB) UpsertTrustedPeer(peer domain.Peer) error {
	_, err := db.raw.Exec(
		`insert into trusted_peers (device_id, device_name, pinned_fingerprint, remark_name, pinned, trusted, updated_at)
		values (?, ?, ?, ?, ?, ?, ?)
		on conflict(device_id) do update set
			device_name = excluded.device_name,
			pinned_fingerprint = excluded.pinned_fingerprint,
			remark_name = excluded.remark_name,
			pinned = excluded.pinned,
			trusted = excluded.trusted,
			updated_at = excluded.updated_at`,
		peer.DeviceID,
		peer.DeviceName,
		peer.PinnedFingerprint,
		peer.RemarkName,
		boolToInt(peer.Pinned),
		boolToInt(peer.Trusted),
		formatTime(peer.UpdatedAt),
	)
	return err
}

func (db *DB) ListTrustedPeers() ([]domain.Peer, error) {
	rows, err := db.raw.Query(
		`select device_id, device_name, pinned_fingerprint, remark_name, pinned, trusted, updated_at
		from trusted_peers
		order by device_name asc, device_id asc`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	peers := make([]domain.Peer, 0)
	for rows.Next() {
		var peer domain.Peer
		var pinned int
		var trusted int
		var updatedAt string
		if err := rows.Scan(
			&peer.DeviceID,
			&peer.DeviceName,
			&peer.PinnedFingerprint,
			&peer.RemarkName,
			&pinned,
			&trusted,
			&updatedAt,
		); err != nil {
			return nil, err
		}
		peer.Pinned = pinned == 1
		peer.Trusted = trusted == 1
		peer.UpdatedAt = parseTime(updatedAt)
		peers = append(peers, peer)
	}

	return peers, rows.Err()
}

func (db *DB) UpdatePeerRemark(deviceID string, remarkName string) error {
	return db.updateTrustedPeerColumn(deviceID, "remark_name", remarkName)
}

func (db *DB) UpdatePeerPinned(deviceID string, pinned bool) error {
	return db.updateTrustedPeerColumn(deviceID, "pinned", boolToInt(pinned))
}

func (db *DB) updateTrustedPeerColumn(deviceID string, column string, value any) error {
	result, err := db.raw.Exec(
		`update trusted_peers set `+column+` = ?, updated_at = ? where device_id = ?`,
		value,
		formatTime(time.Now().UTC()),
		deviceID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("peer %s not found", deviceID)
	}
	return nil
}

func newConversationID() string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("conv-%d", time.Now().UTC().UnixNano())
	}
	return "conv-" + hex.EncodeToString(buffer)
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func formatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

func parseTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return parsed.UTC()
}

func (db *DB) EnsureConversation(peerDeviceID string) (domain.Conversation, error) {
	conversation, found, err := db.latestConversationForPeer(peerDeviceID)
	if err != nil {
		return domain.Conversation{}, err
	}
	if found {
		return conversation, nil
	}
	return db.insertConversation("conv-"+peerDeviceID, peerDeviceID, "")
}

func (db *DB) latestConversationForPeer(peerDeviceID string) (domain.Conversation, bool, error) {
	var conversation domain.Conversation
	var updatedAt string
	var lastReadAt string
	err := db.raw.QueryRow(
		`select conversation_id, peer_device_id, name, updated_at, last_read_at
		from conversations
		where peer_device_id = ?
		order by updated_at desc, conversation_id desc
		limit 1`,
		peerDeviceID,
	).Scan(
		&conversation.ConversationID,
		&conversation.PeerDeviceID,
		&conversation.Name,
		&updatedAt,
		&lastReadAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Conversation{}, false, nil
	}
	if err != nil {
		return domain.Conversation{}, false, err
	}
	conversation.UpdatedAt = parseTime(updatedAt)
	conversation.LastReadAt = parseTime(lastReadAt)
	return conversation, true, nil
}

func (db *DB) insertConversation(conversationID string, peerDeviceID string, name string) (domain.Conversation, error) {
	conversation := domain.Conversation{
		ConversationID: conversationID,
		PeerDeviceID:   peerDeviceID,
		Name:           name,
		UpdatedAt:      time.Now().UTC(),
	}
	if _, err := db.raw.Exec(
		`insert into conversations (conversation_id, peer_device_id, name, updated_at)
		values (?, ?, ?, ?)`,
		conversation.ConversationID,
		conversation.PeerDeviceID,
		conversation.Name,
		formatTime(conversation.UpdatedAt),
	); err != nil {
		return domain.Conversation{}, err
	}
	return conversation, nil
}

func (db *DB) GetConversation(conversationID string) (domain.Conversation, bool, error) {
	var conversation domain.Conversation
	var updatedAt string
	var lastReadAt string
	err := db.raw.QueryRow(
		`select conversation_id, peer_device_id, name, updated_at, last_read_at
		from conversations
		where conversation_id = ?`,
		conversationID,
	).Scan(
		&conversation.ConversationID,
		&conversation.PeerDeviceID,
		&conversation.Name,
		&updatedAt,
		&lastReadAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Conversation{}, false, nil
	}
	if err != nil {
		return domain.Conversation{}, false, err
	}
	conversation.UpdatedAt = parseTime(updatedAt)
	conversation.LastReadAt = parseTime(lastReadAt)
	return conversation, true, nil
}

func (db *DB) CreateConversation(peerDeviceID string, name string) (domain.Conversation, error) {
	return db.insertConversation(newConversationID(), peerDeviceID, name)
}

func (db *DB) RenameConversation(conversationID string, name string) error {
	result, err := db.raw.Exec(
		`update conversations set name = ?, updated_at = ? where conversation_id = ?`,
		name,
		formatTime(time.Now().UTC()),
		conversationID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("conversation %s not found", conversationID)
	}
	return nil
}

func (db *DB) RemoveMessages(_ context.Context, conversationID string, messageIDs []string) error {
	if len(messageIDs) == 0 {
		return nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(messageIDs)), ",")
	args := make([]any, 0, len(messageIDs)+1)
	args = append(args, conversationID)
	for _, messageID := range messageIDs {
		args = append(args, messageID)
	}

	tx, err := db.raw.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(
		`delete from transfers where message_id in (
			select message_id from messages where conversation_id = ? and message_id in (`+placeholders+`)
		)`,
		args...,
	); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec(
		`delete from messages where conversation_id = ? and message_id in (`+placeholders+`)`,
		args...,
	); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (db *DB) ListConversations() ([]domain.Conversation, error) {
	rows, err := db.raw.Query(
		`select conversation_id, peer_device_id, name, updated_at, last_read_at
		from conversations
		order by updated_at asc, conversation_id asc`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	conversations := make([]domain.Conversation, 0)
	for rows.Next() {
		var conversation domain.Conversation
		var updatedAt string
		var lastReadAt string
		if err := rows.Scan(
			&conversation.ConversationID,
			&conversation.PeerDeviceID,
			&conversation.Name,
			&updatedAt,
			&lastReadAt,
		); err != nil {
			return nil, err
		}
		conversation.UpdatedAt = parseTime(updatedAt)
		conversation.LastReadAt = parseTime(lastReadAt)
		conversations = append(conversations, conversation)
	}

	return conversations, rows.Err()
}

func (db *DB) CountUnreadByConversation() (map[string]int, error) {
	rows, err := db.raw.Query(
		`select conversations.conversation_id, count(messages.message_id)
		from conversations
		left join messages
			on messages.conversation_id = conversations.conversation_id
			and messages.direction = 'incoming'
			and messages.created_at > conversations.last_read_at
		group by conversations.conversation_id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make(map[string]int)
	for rows.Next() {
		var conversationID string
		var count int
		if err := rows.Scan(&conversationID, &count); err != nil {
			return nil, err
		}
		counts[conversationID] = count
	}
	return counts, rows.Err()
}

func (db *DB) MarkConversationRead(conversationID string) (time.Time, error) {
	var latest string
	if err := db.raw.QueryRow(
		`select coalesce(max(created_at), '') from messages where conversation_id = ?`,
		conversationID,
	).Scan(&latest); err != nil {
		return time.Time{}, err
	}

	result, err := db.raw.Exec(
		`update conversations set last_read_at = ? where conversation_id = ?`,
		latest,
		conversationID,
	)
	if err != nil {
		return time.Time{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return time.Time{}, err
	}
	if affected == 0 {
		return time.Time{}, fmt.Errorf("conversation %s not found", conversationID)
	}
	return parseTime(latest), nil
}

func (db *DB) SaveMessage(message domain.Message) error {
	_, err := db.raw.Exec(
		`insert into messages (message_id, conversation_id, direction, kind, body, status, created_at, local_path)
		values (?, ?, ?, ?, ?, ?, ?, ?)
		on conflict(message_id) do update set
			conversation_id = excluded.conversation_id,
			direction = excluded.direction,
			kind = excluded.kind,
			body = excluded.body,
			status = excluded.status,
			created_at = excluded.created_at,
			local_path = excluded.local_path`,
		message.MessageID,
		message.ConversationID,
		message.Direction,
		message.Kind,
		message.Body,
		message.Status,
		formatTime(message.CreatedAt),
		message.LocalPath,
	)
	return err
}

func (db *DB) SaveMessageWithTransfer(message domain.Message, transfer domain.Transfer) error {
	tx, err := db.raw.Begin()
	if err != nil {
		return err
	}

	if _, err := tx.Exec(
		`insert into messages (message_id, conversation_id, direction, kind, body, status, created_at, local_path)
		values (?, ?, ?, ?, ?, ?, ?, ?)
		on conflict(message_id) do update set
			conversation_id = excluded.conversation_id,
			direction = excluded.direction,
			kind = excluded.kind,
			body = excluded.body,
			status = excluded.status,
			created_at = excluded.created_at,
			local_path = excluded.local_path`,
		message.MessageID,
		message.ConversationID,
		message.Direction,
		message.Kind,
		message.Body,
		message.Status,
		formatTime(message.CreatedAt),
		message.LocalPath,
	); err != nil {
		_ = tx.Rollback()
		return err
	}

	direction := transfer.Direction
	if strings.TrimSpace(direction) == "" {
		direction = "outgoing"
	}
	if _, err := tx.Exec(
		`insert into transfers (transfer_id, message_id, file_name, file_size, state, direction, bytes_transferred, created_at)
		values (?, ?, ?, ?, ?, ?, ?, ?)`,
		transfer.TransferID,
		transfer.MessageID,
		transfer.FileName,
		transfer.FileSize,
		transfer.State,
		direction,
		transfer.BytesTransferred,
		formatTime(transfer.CreatedAt),
	); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}

func (db *DB) ListMessages(conversationID string) ([]domain.Message, error) {
	rows, err := db.raw.Query(
		`select message_id, conversation_id, direction, kind, body, status, created_at, local_path
		from messages
		where conversation_id = ?
		order by created_at asc`,
		conversationID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := make([]domain.Message, 0)
	for rows.Next() {
		var message domain.Message
		var createdAt string
		if err := rows.Scan(
			&message.MessageID,
			&message.ConversationID,
			&message.Direction,
			&message.Kind,
			&message.Body,
			&message.Status,
			&createdAt,
			&message.LocalPath,
		); err != nil {
			return nil, err
		}
		message.CreatedAt = parseTime(createdAt)
		messages = append(messages, message)
	}

	return messages, rows.Err()
}

func (db *DB) ListMessagesPage(conversationID string, before domain.MessageBoundary, limit int) ([]domain.Message, bool, domain.MessageBoundary, error) {
	return db.listMessagesPage(conversationID, before, limit, false)
}

func (db *DB) ListMessagesEndingAt(conversationID string, ending domain.MessageBoundary, limit int) ([]domain.Message, bool, domain.MessageBoundary, error) {
	return db.listMessagesPage(conversationID, ending, limit, true)
}

func (db *DB) listMessagesPage(conversationID string, before domain.MessageBoundary, limit int, inclusive bool) ([]domain.Message, bool, domain.MessageBoundary, error) {
	if limit <= 0 {
		limit = 10
	}

	query := `select message_id, conversation_id, direction, kind, body, status, created_at, local_path
		from messages
		where conversation_id = ?`
	args := []any{conversationID}

	if !before.CreatedAt.IsZero() && strings.TrimSpace(before.MessageID) != "" {
		boundary := formatTime(before.CreatedAt)
		if inclusive {
			query += `
		and (created_at < ? or (created_at = ? and message_id <= ?))`
		} else {
			query += `
		and (created_at < ? or (created_at = ? and message_id < ?))`
		}
		args = append(args, boundary, boundary, before.MessageID)
	}

	query += `
		order by created_at desc, message_id desc
		limit ?`
	args = append(args, limit+1)

	rows, err := db.raw.Query(query, args...)
	if err != nil {
		return nil, false, domain.MessageBoundary{}, err
	}
	defer rows.Close()

	messages := make([]domain.Message, 0, limit+1)
	for rows.Next() {
		var message domain.Message
		var createdAt string
		if err := rows.Scan(
			&message.MessageID,
			&message.ConversationID,
			&message.Direction,
			&message.Kind,
			&message.Body,
			&message.Status,
			&createdAt,
			&message.LocalPath,
		); err != nil {
			return nil, false, domain.MessageBoundary{}, err
		}
		message.CreatedAt = parseTime(createdAt)
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, false, domain.MessageBoundary{}, err
	}

	hasMore := len(messages) > limit
	if hasMore {
		messages = messages[:limit]
	}

	for left, right := 0, len(messages)-1; left < right; left, right = left+1, right-1 {
		messages[left], messages[right] = messages[right], messages[left]
	}

	var nextBoundary domain.MessageBoundary
	if hasMore && len(messages) > 0 {
		oldest := messages[0]
		nextBoundary = domain.MessageBoundary{
			CreatedAt: oldest.CreatedAt,
			MessageID: oldest.MessageID,
		}
	}

	return messages, hasMore, nextBoundary, nil
}

func (db *DB) SearchMessages(conversationID string, query string, limit int) ([]domain.Message, error) {
	if limit <= 0 {
		limit = 20
	}
	pattern := "%" + escapeLikePattern(query) + "%"
	rows, err := db.raw.Query(
		`select message_id, conversation_id, direction, kind, body, status, created_at, local_path
		from messages
		where conversation_id = ? and body like ? escape '\'
		order by created_at desc, message_id desc
		limit ?`,
		conversationID,
		pattern,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := make([]domain.Message, 0)
	for rows.Next() {
		var message domain.Message
		var createdAt string
		if err := rows.Scan(
			&message.MessageID,
			&message.ConversationID,
			&message.Direction,
			&message.Kind,
			&message.Body,
			&message.Status,
			&createdAt,
			&message.LocalPath,
		); err != nil {
			return nil, err
		}
		message.CreatedAt = parseTime(createdAt)
		messages = append(messages, message)
	}
	return messages, rows.Err()
}

func escapeLikePattern(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func (db *DB) RemovePeerCascade(_ context.Context, deviceID string) ([]string, error) {
	tx, err := db.raw.Begin()
	if err != nil {
		return nil, err
	}

	rows, err := tx.Query(`select conversation_id from conversations where peer_device_id = ?`, deviceID)
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	conversationIDs := make([]string, 0)
	for rows.Next() {
		var conversationID string
		if err := rows.Scan(&conversationID); err != nil {
			_ = rows.Close()
			_ = tx.Rollback()
			return nil, err
		}
		conversationIDs = append(conversationIDs, conversationID)
	}
	if err := rows.Close(); err != nil {
		_ = tx.Rollback()
		return nil, err
	}

	for _, conversationID := range conversationIDs {
		if err := removeConversationData(tx, conversationID); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
	}
	if _, err := tx.Exec(`delete from trusted_peers where device_id = ?`, deviceID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return conversationIDs, nil
}

func (db *DB) RemoveConversationCascade(_ context.Context, conversationID string) error {
	tx, err := db.raw.Begin()
	if err != nil {
		return err
	}
	if err := removeConversationData(tx, conversationID); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func removeConversationData(tx *sql.Tx, conversationID string) error {
	if _, err := tx.Exec(
		`delete from transfers where message_id in (select message_id from messages where conversation_id = ?)`,
		conversationID,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(`delete from messages where conversation_id = ?`, conversationID); err != nil {
		return err
	}
	_, err := tx.Exec(`delete from conversations where conversation_id = ?`, conversationID)
	return err
}

func (db *DB) RemoveMessage(_ context.Context, messageID string) error {
	tx, err := db.raw.Begin()
	if err != nil {
		return err
	}

	if _, err := tx.Exec(`delete from transfers where message_id = ?`, messageID); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`delete from messages where message_id = ?`, messageID); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}

func (db *DB) SaveTransfer(transfer domain.Transfer) error {
	direction := transfer.Direction
	if strings.TrimSpace(direction) == "" {
		direction = "outgoing"
	}
	_, err := db.raw.Exec(
		`insert into transfers (transfer_id, message_id, file_name, file_size, state, direction, bytes_transferred, created_at)
		values (?, ?, ?, ?, ?, ?, ?, ?)`,
		transfer.TransferID,
		transfer.MessageID,
		transfer.FileName,
		transfer.FileSize,
		transfer.State,
		direction,
		transfer.BytesTransferred,
		formatTime(transfer.CreatedAt),
	)
	return err
}

func (db *DB) UpdateTransferState(transferID string, state string) error {
	_, err := db.raw.Exec(`update transfers set state = ? where transfer_id = ?`, state, transferID)
	return err
}

func (db *DB) UpdateTransferProgress(transferID string, state string, bytesTransferred int64) error {
	_, err := db.raw.Exec(
		`update transfers set state = ?, bytes_transferred = ? where transfer_id = ?`,
		state,
		bytesTransferred,
		transferID,
	)
	return err
}

func (db *DB) PersistTransferOutcome(message *domain.Message, transfer domain.Transfer) error {
	tx, err := db.raw.Begin()
	if err != nil {
		return err
	}

	if message != nil {
		if _, err := tx.Exec(
			`insert into messages (message_id, conversation_id, direction, kind, body, status, created_at, local_path)
			values (?, ?, ?, ?, ?, ?, ?, ?)
			on conflict(message_id) do update set
				conversation_id = excluded.conversation_id,
				direction = excluded.direction,
				kind = excluded.kind,
				body = excluded.body,
				status = excluded.status,
				created_at = excluded.created_at,
				local_path = excluded.local_path`,
			message.MessageID,
			message.ConversationID,
			message.Direction,
			message.Kind,
			message.Body,
			message.Status,
			formatTime(message.CreatedAt),
			message.LocalPath,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	direction := transfer.Direction
	if strings.TrimSpace(direction) == "" {
		direction = "outgoing"
	}
	if _, err := tx.Exec(
		`update transfers
			set state = ?, direction = ?, bytes_transferred = ?, file_size = ?
			where transfer_id = ?`,
		transfer.State,
		direction,
		transfer.BytesTransferred,
		transfer.FileSize,
		transfer.TransferID,
	); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}

func (db *DB) ListTransfers() ([]domain.Transfer, error) {
	rows, err := db.raw.Query(
		`select transfer_id, message_id, file_name, file_size, state, direction, bytes_transferred, created_at
		from transfers
		order by created_at asc`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	transfers := make([]domain.Transfer, 0)
	for rows.Next() {
		var transfer domain.Transfer
		var createdAt string
		if err := rows.Scan(
			&transfer.TransferID,
			&transfer.MessageID,
			&transfer.FileName,
			&transfer.FileSize,
			&transfer.State,
			&transfer.Direction,
			&transfer.BytesTransferred,
			&createdAt,
		); err != nil {
			return nil, err
		}
		transfer.CreatedAt = parseTime(createdAt)
		transfers = append(transfers, transfer)
	}

	return transfers, rows.Err()
}
