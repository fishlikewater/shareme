package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"shareme/backend/internal/domain"
)

const (
	messageHistoryPageSize = 20
	messageSearchLimit     = 20
)

type MessageHistoryPageSnapshot struct {
	ConversationID string            `json:"conversationId"`
	Messages       []MessageSnapshot `json:"messages"`
	HasMore        bool              `json:"hasMore"`
	NextCursor     string            `json:"nextCursor,omitempty"`
}

type MessageSearchHitSnapshot struct {
	Message MessageSnapshot `json:"message"`
	Cursor  string          `json:"cursor"`
}

type MessageSearchPageSnapshot struct {
	Hits []MessageSearchHitSnapshot `json:"hits"`
}

func (s *RuntimeService) ListMessageHistoryEndingAt(_ context.Context, conversationID string, endingAtCursor string) (MessageHistoryPageSnapshot, error) {
	boundary, err := decodeMessageCursor(endingAtCursor)
	if err != nil {
		return MessageHistoryPageSnapshot{}, fmt.Errorf("decode history cursor: %w", err)
	}

	messages, hasMore, nextBoundary, err := s.store.ListMessagesEndingAt(conversationID, boundary, messageHistoryPageSize)
	if err != nil {
		return MessageHistoryPageSnapshot{}, fmt.Errorf("list history page ending at cursor: %w", err)
	}

	return s.messageHistoryPage(conversationID, messages, hasMore, nextBoundary), nil
}

func (s *RuntimeService) SearchMessages(_ context.Context, conversationID string, query string) (MessageSearchPageSnapshot, error) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return MessageSearchPageSnapshot{}, fmt.Errorf("请输入搜索关键词")
	}

	messages, err := s.store.SearchMessages(conversationID, trimmed, messageSearchLimit)
	if err != nil {
		return MessageSearchPageSnapshot{}, fmt.Errorf("search messages: %w", err)
	}

	hits := make([]MessageSearchHitSnapshot, 0, len(messages))
	peerDeviceID := s.conversationPeerDeviceID(conversationID)
	for _, message := range messages {
		hits = append(hits, MessageSearchHitSnapshot{
			Message: toMessageSnapshot(message, peerDeviceID, s.runtimeDownloadDir()),
			Cursor: encodeMessageCursor(domain.MessageBoundary{
				CreatedAt: message.CreatedAt,
				MessageID: message.MessageID,
			}),
		})
	}
	return MessageSearchPageSnapshot{Hits: hits}, nil
}

func (s *RuntimeService) messageHistoryPage(conversationID string, messages []domain.Message, hasMore bool, nextBoundary domain.MessageBoundary) MessageHistoryPageSnapshot {
	snapshots := make([]MessageSnapshot, 0, len(messages))
	peerDeviceID := s.conversationPeerDeviceID(conversationID)
	for _, message := range messages {
		snapshots = append(snapshots, toMessageSnapshot(message, peerDeviceID, s.runtimeDownloadDir()))
	}

	return MessageHistoryPageSnapshot{
		ConversationID: conversationID,
		Messages:       snapshots,
		HasMore:        hasMore,
		NextCursor:     encodeMessageCursor(nextBoundary),
	}
}

func encodeMessageCursor(boundary domain.MessageBoundary) string {
	if boundary.CreatedAt.IsZero() || strings.TrimSpace(boundary.MessageID) == "" {
		return ""
	}

	raw := boundary.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + boundary.MessageID
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeMessageCursor(value string) (domain.MessageBoundary, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return domain.MessageBoundary{}, nil
	}

	raw, err := base64.RawURLEncoding.DecodeString(trimmed)
	if err != nil {
		return domain.MessageBoundary{}, fmt.Errorf("decode cursor: %w", err)
	}

	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 || strings.TrimSpace(parts[1]) == "" {
		return domain.MessageBoundary{}, fmt.Errorf("invalid cursor")
	}

	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return domain.MessageBoundary{}, fmt.Errorf("parse cursor time: %w", err)
	}

	return domain.MessageBoundary{
		CreatedAt: createdAt.UTC(),
		MessageID: parts[1],
	}, nil
}
