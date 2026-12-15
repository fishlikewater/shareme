package app

import (
	"context"
	"fmt"
	"io"
)

type StaticService struct {
	snapshot BootstrapSnapshot
}

func NewStaticService(snapshot BootstrapSnapshot) Service {
	return StaticService{snapshot: snapshot}
}

func (s StaticService) Bootstrap() (BootstrapSnapshot, error) {
	return s.snapshot, nil
}

func (s StaticService) StartPairing(_ context.Context, _ string) (PairingSnapshot, error) {
	return PairingSnapshot{}, fmt.Errorf("pairing not supported by static service")
}

func (s StaticService) ConfirmPairing(_ context.Context, _ string) (PairingSnapshot, error) {
	return PairingSnapshot{}, fmt.Errorf("pairing not supported by static service")
}

func (s StaticService) AcceptPairing(_ context.Context, _ string) (PairingSnapshot, error) {
	return PairingSnapshot{}, fmt.Errorf("pairing not supported by static service")
}

func (s StaticService) RejectPairing(_ context.Context, _ string) (PairingSnapshot, error) {
	return PairingSnapshot{}, fmt.Errorf("pairing not supported by static service")
}

func (s StaticService) SendTextMessage(_ context.Context, _ string, _ string) (MessageSnapshot, error) {
	return MessageSnapshot{}, fmt.Errorf("text messaging not supported by static service")
}

func (s StaticService) SendFile(_ context.Context, _ string, _ string, _ int64, _ io.Reader, _ string) (TransferSnapshot, error) {
	return TransferSnapshot{}, fmt.Errorf("file transfer not supported by static service")
}

func (s StaticService) PickLocalFile(_ context.Context) (LocalFileSnapshot, error) {
	return LocalFileSnapshot{}, fmt.Errorf("local file picking not supported by static service")
}

func (s StaticService) SendAcceleratedFile(_ context.Context, _ string, _ string) (TransferSnapshot, error) {
	return TransferSnapshot{}, fmt.Errorf("accelerated file transfer not supported by static service")
}

func (s StaticService) RemoveMessage(_ context.Context, _ string) error {
	return fmt.Errorf("message history not available")
}

func (s StaticService) ListMessageHistory(_ context.Context, conversationID string, _ string) (MessageHistoryPageSnapshot, error) {
	return MessageHistoryPageSnapshot{
		ConversationID: conversationID,
		Messages:       []MessageSnapshot{},
	}, fmt.Errorf("message history not supported by static service")
}

func (s StaticService) ListMessageHistoryEndingAt(_ context.Context, conversationID string, _ string) (MessageHistoryPageSnapshot, error) {
	return MessageHistoryPageSnapshot{
		ConversationID: conversationID,
		Messages:       []MessageSnapshot{},
	}, fmt.Errorf("message history not supported by static service")
}

func (s StaticService) SearchMessages(_ context.Context, _ string, _ string) (MessageSearchPageSnapshot, error) {
	return MessageSearchPageSnapshot{}, fmt.Errorf("message search not supported by static service")
}

func (s StaticService) DeletePeer(_ context.Context, _ string) error {
	return fmt.Errorf("peer management not supported by static service")
}

func (s StaticService) DeleteConversation(_ context.Context, _ string) error {
	return fmt.Errorf("conversation management not supported by static service")
}

func (s StaticService) CreateConversation(_ context.Context, _ string, _ string) (ConversationSnapshot, error) {
	return ConversationSnapshot{}, fmt.Errorf("conversation management not supported by static service")
}

func (s StaticService) SetConversationName(_ context.Context, _ string, _ string) (ConversationSnapshot, error) {
	return ConversationSnapshot{}, fmt.Errorf("conversation management not supported by static service")
}

func (s StaticService) RemoveMessages(_ context.Context, _ string, _ []string) (ConversationSnapshot, error) {
	return ConversationSnapshot{}, fmt.Errorf("conversation management not supported by static service")
}

func (s StaticService) GetSettings() (SettingsSnapshot, error) {
	return SettingsSnapshot{}, fmt.Errorf("settings not supported by static service")
}

func (s StaticService) UpdateSettings(_ SettingsSnapshot) (SettingsSnapshot, error) {
	return SettingsSnapshot{}, fmt.Errorf("settings not supported by static service")
}

func (s StaticService) SetPeerRemark(_ context.Context, _ string, _ string) (PeerSnapshot, error) {
	return PeerSnapshot{}, fmt.Errorf("peer management not supported by static service")
}

func (s StaticService) SetPeerPinned(_ context.Context, _ string, _ bool) (PeerSnapshot, error) {
	return PeerSnapshot{}, fmt.Errorf("peer management not supported by static service")
}

func (s StaticService) MarkConversationRead(_ context.Context, _ string) (ConversationSnapshot, error) {
	return ConversationSnapshot{}, fmt.Errorf("conversation management not supported by static service")
}
