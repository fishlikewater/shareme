package desktop

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"shareme/backend/internal/app"
	"shareme/backend/internal/localfile"
)

type RuntimeCommands interface {
	Bootstrap() (app.BootstrapSnapshot, error)
	StartPairing(ctx context.Context, peerDeviceID string) (app.PairingSnapshot, error)
	ConfirmPairing(ctx context.Context, pairingID string) (app.PairingSnapshot, error)
	AcceptPairing(ctx context.Context, pairingID string) (app.PairingSnapshot, error)
	RejectPairing(ctx context.Context, pairingID string) (app.PairingSnapshot, error)
	AddPeerByAddress(ctx context.Context, address string) (app.PeerSnapshot, error)
	CreateConversation(ctx context.Context, peerDeviceID string, name string) (app.ConversationSnapshot, error)
	SetConversationName(ctx context.Context, conversationID string, name string) (app.ConversationSnapshot, error)
	SendTextMessage(ctx context.Context, conversationID string, body string) (app.MessageSnapshot, error)
	SendFile(ctx context.Context, conversationID string, fileName string, fileSize int64, content io.Reader, localPath string) (app.TransferSnapshot, error)
	RegisterLocalFile(ctx context.Context, path string) (app.LocalFileSnapshot, error)
	PickLocalFile(ctx context.Context) (app.LocalFileSnapshot, error)
	SendAcceleratedFile(ctx context.Context, conversationID string, localFileID string) (app.TransferSnapshot, error)
	ListMessageHistory(ctx context.Context, conversationID string, beforeCursor string) (app.MessageHistoryPageSnapshot, error)
	ListMessageHistoryEndingAt(ctx context.Context, conversationID string, endingAtCursor string) (app.MessageHistoryPageSnapshot, error)
	SearchMessages(ctx context.Context, conversationID string, query string) (app.MessageSearchPageSnapshot, error)
	RemoveMessage(ctx context.Context, messageID string) error
	RemoveMessages(ctx context.Context, conversationID string, messageIDs []string) (app.ConversationSnapshot, error)
	DeletePeer(ctx context.Context, deviceID string) error
	DeleteConversation(ctx context.Context, conversationID string) error
	SetPeerRemark(ctx context.Context, deviceID string, remarkName string) (app.PeerSnapshot, error)
	SetPeerPinned(ctx context.Context, deviceID string, pinned bool) (app.PeerSnapshot, error)
	MarkConversationRead(ctx context.Context, conversationID string) (app.ConversationSnapshot, error)
	GetSettings() (app.SettingsSnapshot, error)
	UpdateSettings(settings app.SettingsSnapshot) (app.SettingsSnapshot, error)
}

type ServiceResolver func() RuntimeCommands

type Dialogs interface {
	OpenFile(ctx context.Context) (string, error)
}

type unavailableDialogs struct{}

func (unavailableDialogs) OpenFile(context.Context) (string, error) {
	return "", fmt.Errorf("file dialog is not available")
}

type Bridge struct {
	resolveService ServiceResolver
	dialogs        Dialogs
}

func NewBridge(resolveService ServiceResolver, dialogs Dialogs) *Bridge {
	if dialogs == nil {
		dialogs = unavailableDialogs{}
	}
	return &Bridge{
		resolveService: resolveService,
		dialogs:        dialogs,
	}
}

func (b *Bridge) Bootstrap(_ context.Context) (app.BootstrapSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.BootstrapSnapshot{}, err
	}
	return service.Bootstrap()
}

func (b *Bridge) StartPairing(ctx context.Context, peerDeviceID string) (app.PairingSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.PairingSnapshot{}, err
	}
	return service.StartPairing(ctx, peerDeviceID)
}

func (b *Bridge) ConfirmPairing(ctx context.Context, pairingID string) (app.PairingSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.PairingSnapshot{}, err
	}
	return service.ConfirmPairing(ctx, pairingID)
}

func (b *Bridge) AddPeerByAddress(ctx context.Context, address string) (app.PeerSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.PeerSnapshot{}, err
	}
	return service.AddPeerByAddress(ctx, address)
}

func (b *Bridge) AcceptPairing(ctx context.Context, pairingID string) (app.PairingSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.PairingSnapshot{}, err
	}
	return service.AcceptPairing(ctx, pairingID)
}

func (b *Bridge) RejectPairing(ctx context.Context, pairingID string) (app.PairingSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.PairingSnapshot{}, err
	}
	return service.RejectPairing(ctx, pairingID)
}

func (b *Bridge) CreateConversation(ctx context.Context, peerDeviceID string, name string) (app.ConversationSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.ConversationSnapshot{}, err
	}
	return service.CreateConversation(ctx, peerDeviceID, name)
}

func (b *Bridge) SetConversationName(ctx context.Context, conversationID string, name string) (app.ConversationSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.ConversationSnapshot{}, err
	}
	return service.SetConversationName(ctx, conversationID, name)
}

func (b *Bridge) SendText(ctx context.Context, conversationID string, body string) (app.MessageSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.MessageSnapshot{}, err
	}
	return service.SendTextMessage(ctx, conversationID, body)
}

func (b *Bridge) SendFile(ctx context.Context, conversationID string) (app.TransferSnapshot, error) {
	path, err := b.openFilePath(ctx)
	if err != nil {
		return app.TransferSnapshot{}, err
	}
	return b.SendFilePath(ctx, conversationID, path)
}

func (b *Bridge) SendFilePath(ctx context.Context, conversationID string, path string) (app.TransferSnapshot, error) {
	if strings.TrimSpace(path) == "" {
		return app.TransferSnapshot{}, localfile.ErrPickerCancelled
	}

	service, err := b.service()
	if err != nil {
		return app.TransferSnapshot{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return app.TransferSnapshot{}, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return app.TransferSnapshot{}, err
	}
	return service.SendFile(ctx, conversationID, info.Name(), info.Size(), file, path)
}

func (b *Bridge) PickLocalFile(ctx context.Context) (app.LocalFileSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.LocalFileSnapshot{}, err
	}

	path, err := b.openFilePath(ctx)
	if err != nil {
		return app.LocalFileSnapshot{}, err
	}
	return service.RegisterLocalFile(ctx, path)
}

func (b *Bridge) SendAcceleratedFile(ctx context.Context, conversationID string, localFileID string) (app.TransferSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.TransferSnapshot{}, err
	}
	return service.SendAcceleratedFile(ctx, conversationID, localFileID)
}

func (b *Bridge) RemoveMessage(ctx context.Context, messageID string) error {
	service, err := b.service()
	if err != nil {
		return err
	}
	return service.RemoveMessage(ctx, messageID)
}

func (b *Bridge) RemoveMessages(ctx context.Context, conversationID string, messageIDs []string) (app.ConversationSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.ConversationSnapshot{}, err
	}
	return service.RemoveMessages(ctx, conversationID, messageIDs)
}

func (b *Bridge) ListMessageHistory(ctx context.Context, conversationID string, beforeCursor string) (app.MessageHistoryPageSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.MessageHistoryPageSnapshot{}, err
	}
	return service.ListMessageHistory(ctx, conversationID, beforeCursor)
}

func (b *Bridge) ListMessageHistoryEndingAt(ctx context.Context, conversationID string, endingAtCursor string) (app.MessageHistoryPageSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.MessageHistoryPageSnapshot{}, err
	}
	return service.ListMessageHistoryEndingAt(ctx, conversationID, endingAtCursor)
}

func (b *Bridge) SearchMessages(ctx context.Context, conversationID string, query string) (app.MessageSearchPageSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.MessageSearchPageSnapshot{}, err
	}
	return service.SearchMessages(ctx, conversationID, query)
}

func (b *Bridge) DeletePeer(ctx context.Context, deviceID string) error {
	service, err := b.service()
	if err != nil {
		return err
	}
	return service.DeletePeer(ctx, deviceID)
}

func (b *Bridge) DeleteConversation(ctx context.Context, conversationID string) error {
	service, err := b.service()
	if err != nil {
		return err
	}
	return service.DeleteConversation(ctx, conversationID)
}

func (b *Bridge) SetPeerRemark(ctx context.Context, deviceID string, remarkName string) (app.PeerSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.PeerSnapshot{}, err
	}
	return service.SetPeerRemark(ctx, deviceID, remarkName)
}

func (b *Bridge) SetPeerPinned(ctx context.Context, deviceID string, pinned bool) (app.PeerSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.PeerSnapshot{}, err
	}
	return service.SetPeerPinned(ctx, deviceID, pinned)
}

func (b *Bridge) MarkConversationRead(ctx context.Context, conversationID string) (app.ConversationSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.ConversationSnapshot{}, err
	}
	return service.MarkConversationRead(ctx, conversationID)
}

func (b *Bridge) GetSettings() (app.SettingsSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.SettingsSnapshot{}, err
	}
	return service.GetSettings()
}

func (b *Bridge) UpdateSettings(settings app.SettingsSnapshot) (app.SettingsSnapshot, error) {
	service, err := b.service()
	if err != nil {
		return app.SettingsSnapshot{}, err
	}
	return service.UpdateSettings(settings)
}

func (b *Bridge) service() (RuntimeCommands, error) {
	if b.resolveService == nil {
		return nil, fmt.Errorf("runtime host not started")
	}
	service := b.resolveService()
	if service == nil {
		return nil, fmt.Errorf("runtime host not started")
	}
	return service, nil
}

func (b *Bridge) openFilePath(ctx context.Context) (string, error) {
	path, err := b.dialogs.OpenFile(ctx)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(path) == "" {
		return "", localfile.ErrPickerCancelled
	}
	return path, nil
}
