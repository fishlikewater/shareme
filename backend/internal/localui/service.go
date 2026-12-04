package localui

import (
	"context"
	"fmt"
	"io"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
)

type RuntimeCommands interface {
	Bootstrap() (appruntime.BootstrapSnapshot, error)
	StartPairing(ctx context.Context, peerDeviceID string) (appruntime.PairingSnapshot, error)
	ConfirmPairing(ctx context.Context, pairingID string) (appruntime.PairingSnapshot, error)
	AcceptPairing(ctx context.Context, pairingID string) (appruntime.PairingSnapshot, error)
	RejectPairing(ctx context.Context, pairingID string) (appruntime.PairingSnapshot, error)
	AddPeerByAddress(ctx context.Context, address string) (appruntime.PeerSnapshot, error)
	CreateConversation(ctx context.Context, peerDeviceID string, name string) (appruntime.ConversationSnapshot, error)
	SetConversationName(ctx context.Context, conversationID string, name string) (appruntime.ConversationSnapshot, error)
	SendTextMessage(ctx context.Context, conversationID string, body string) (appruntime.MessageSnapshot, error)
	SendFile(ctx context.Context, conversationID string, fileName string, fileSize int64, content io.Reader) (appruntime.TransferSnapshot, error)
	RegisterLocalFile(ctx context.Context, path string) (appruntime.LocalFileSnapshot, error)
	PickLocalFile(ctx context.Context) (appruntime.LocalFileSnapshot, error)
	SendAcceleratedFile(ctx context.Context, conversationID string, localFileID string) (appruntime.TransferSnapshot, error)
	ListMessageHistory(ctx context.Context, conversationID string, beforeCursor string) (appruntime.MessageHistoryPageSnapshot, error)
	ListMessageHistoryEndingAt(ctx context.Context, conversationID string, endingAtCursor string) (appruntime.MessageHistoryPageSnapshot, error)
	SearchMessages(ctx context.Context, conversationID string, query string) (appruntime.MessageSearchPageSnapshot, error)
	RemoveMessage(ctx context.Context, messageID string) error
	RemoveMessages(ctx context.Context, conversationID string, messageIDs []string) (appruntime.ConversationSnapshot, error)
	DeletePeer(ctx context.Context, deviceID string) error
	DeleteConversation(ctx context.Context, conversationID string) error
	SetPeerRemark(ctx context.Context, deviceID string, remarkName string) (appruntime.PeerSnapshot, error)
	SetPeerPinned(ctx context.Context, deviceID string, pinned bool) (appruntime.PeerSnapshot, error)
	MarkConversationRead(ctx context.Context, conversationID string) (appruntime.ConversationSnapshot, error)
	GetSettings() (appruntime.SettingsSnapshot, error)
	UpdateSettings(settings appruntime.SettingsSnapshot) (appruntime.SettingsSnapshot, error)
}

type Service struct {
	resolveRuntime func() RuntimeCommands
	bus            *api.EventBus
}

func NewService(resolveRuntime func() RuntimeCommands, bus *api.EventBus) *Service {
	if bus == nil {
		bus = api.NewEventBus()
	}
	return &Service{
		resolveRuntime: resolveRuntime,
		bus:            bus,
	}
}

func (s *Service) Bootstrap() (appruntime.BootstrapSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.BootstrapSnapshot{}, err
	}
	return runtime.Bootstrap()
}

func (s *Service) StartPairing(ctx context.Context, peerDeviceID string) (appruntime.PairingSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.PairingSnapshot{}, err
	}
	return runtime.StartPairing(ctx, peerDeviceID)
}

func (s *Service) ConfirmPairing(ctx context.Context, pairingID string) (appruntime.PairingSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.PairingSnapshot{}, err
	}
	return runtime.ConfirmPairing(ctx, pairingID)
}

func (s *Service) AddPeerByAddress(ctx context.Context, address string) (appruntime.PeerSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.PeerSnapshot{}, err
	}
	return runtime.AddPeerByAddress(ctx, address)
}

func (s *Service) AcceptPairing(ctx context.Context, pairingID string) (appruntime.PairingSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.PairingSnapshot{}, err
	}
	return runtime.AcceptPairing(ctx, pairingID)
}

func (s *Service) RejectPairing(ctx context.Context, pairingID string) (appruntime.PairingSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.PairingSnapshot{}, err
	}
	return runtime.RejectPairing(ctx, pairingID)
}

func (s *Service) SendText(ctx context.Context, conversationID string, body string) (appruntime.MessageSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.MessageSnapshot{}, err
	}
	return runtime.SendTextMessage(ctx, conversationID, body)
}

func (s *Service) SendFile(ctx context.Context, conversationID string, fileName string, fileSize int64, content io.Reader) (appruntime.TransferSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.TransferSnapshot{}, err
	}
	return runtime.SendFile(ctx, conversationID, fileName, fileSize, content)
}

func (s *Service) PickLocalFile(ctx context.Context) (appruntime.LocalFileSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.LocalFileSnapshot{}, err
	}
	return runtime.PickLocalFile(ctx)
}

func (s *Service) SendAcceleratedFile(ctx context.Context, conversationID string, localFileID string) (appruntime.TransferSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.TransferSnapshot{}, err
	}
	return runtime.SendAcceleratedFile(ctx, conversationID, localFileID)
}

func (s *Service) CreateConversation(ctx context.Context, peerDeviceID string, name string) (appruntime.ConversationSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.ConversationSnapshot{}, err
	}
	return runtime.CreateConversation(ctx, peerDeviceID, name)
}

func (s *Service) SetConversationName(ctx context.Context, conversationID string, name string) (appruntime.ConversationSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.ConversationSnapshot{}, err
	}
	return runtime.SetConversationName(ctx, conversationID, name)
}

func (s *Service) RemoveMessages(ctx context.Context, conversationID string, messageIDs []string) (appruntime.ConversationSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.ConversationSnapshot{}, err
	}
	return runtime.RemoveMessages(ctx, conversationID, messageIDs)
}

func (s *Service) GetSettings() (appruntime.SettingsSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.SettingsSnapshot{}, err
	}
	return runtime.GetSettings()
}

func (s *Service) UpdateSettings(settings appruntime.SettingsSnapshot) (appruntime.SettingsSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.SettingsSnapshot{}, err
	}
	return runtime.UpdateSettings(settings)
}

func (s *Service) RemoveMessage(ctx context.Context, messageID string) error {
	runtime, err := s.runtime()
	if err != nil {
		return err
	}
	return runtime.RemoveMessage(ctx, messageID)
}

func (s *Service) ListMessageHistory(ctx context.Context, conversationID string, beforeCursor string) (appruntime.MessageHistoryPageSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.MessageHistoryPageSnapshot{}, err
	}
	return runtime.ListMessageHistory(ctx, conversationID, beforeCursor)
}

func (s *Service) ListMessageHistoryEndingAt(ctx context.Context, conversationID string, endingAtCursor string) (appruntime.MessageHistoryPageSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.MessageHistoryPageSnapshot{}, err
	}
	return runtime.ListMessageHistoryEndingAt(ctx, conversationID, endingAtCursor)
}

func (s *Service) SearchMessages(ctx context.Context, conversationID string, query string) (appruntime.MessageSearchPageSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.MessageSearchPageSnapshot{}, err
	}
	return runtime.SearchMessages(ctx, conversationID, query)
}

func (s *Service) DeletePeer(ctx context.Context, deviceID string) error {
	runtime, err := s.runtime()
	if err != nil {
		return err
	}
	return runtime.DeletePeer(ctx, deviceID)
}

func (s *Service) DeleteConversation(ctx context.Context, conversationID string) error {
	runtime, err := s.runtime()
	if err != nil {
		return err
	}
	return runtime.DeleteConversation(ctx, conversationID)
}

func (s *Service) SetPeerRemark(ctx context.Context, deviceID string, remarkName string) (appruntime.PeerSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.PeerSnapshot{}, err
	}
	return runtime.SetPeerRemark(ctx, deviceID, remarkName)
}

func (s *Service) SetPeerPinned(ctx context.Context, deviceID string, pinned bool) (appruntime.PeerSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.PeerSnapshot{}, err
	}
	return runtime.SetPeerPinned(ctx, deviceID, pinned)
}

func (s *Service) MarkConversationRead(ctx context.Context, conversationID string) (appruntime.ConversationSnapshot, error) {
	runtime, err := s.runtime()
	if err != nil {
		return appruntime.ConversationSnapshot{}, err
	}
	return runtime.MarkConversationRead(ctx, conversationID)
}

func (s *Service) EventSeq() int64 {
	if s == nil || s.bus == nil {
		return 0
	}
	return s.bus.LastSeq()
}

func (s *Service) Subscribe(afterSeq int64) ([]api.Event, <-chan api.Event, func()) {
	if s == nil || s.bus == nil {
		stream := make(chan api.Event)
		close(stream)
		return nil, stream, func() {}
	}
	return s.bus.Subscribe(afterSeq)
}

func (s *Service) runtime() (RuntimeCommands, error) {
	if s == nil || s.resolveRuntime == nil {
		return nil, fmt.Errorf("runtime host not started")
	}
	runtime := s.resolveRuntime()
	if runtime == nil {
		return nil, fmt.Errorf("runtime host not started")
	}
	return runtime, nil
}
