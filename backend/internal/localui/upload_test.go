package localui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
)

type uploadCommands struct{}

func (uploadCommands) Bootstrap() (appruntime.BootstrapSnapshot, error) {
	return fakeCommands{}.Bootstrap()
}

func (uploadCommands) StartPairing(context.Context, string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{}, nil
}

func (uploadCommands) ConfirmPairing(context.Context, string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{}, nil
}

func (uploadCommands) AcceptPairing(context.Context, string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{}, nil
}

func (uploadCommands) RejectPairing(context.Context, string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{}, nil
}

func (uploadCommands) AddPeerByAddress(context.Context, string) (appruntime.PeerSnapshot, error) {
	return appruntime.PeerSnapshot{}, nil
}

func (uploadCommands) CreateConversation(context.Context, string, string) (appruntime.ConversationSnapshot, error) {
	return appruntime.ConversationSnapshot{}, nil
}

func (uploadCommands) SetConversationName(context.Context, string, string) (appruntime.ConversationSnapshot, error) {
	return appruntime.ConversationSnapshot{}, nil
}

func (uploadCommands) SendTextMessage(context.Context, string, string) (appruntime.MessageSnapshot, error) {
	return appruntime.MessageSnapshot{}, nil
}

func (uploadCommands) RegisterLocalFile(context.Context, string) (appruntime.LocalFileSnapshot, error) {
	return appruntime.LocalFileSnapshot{}, nil
}

func (uploadCommands) PickLocalFile(context.Context) (appruntime.LocalFileSnapshot, error) {
	return appruntime.LocalFileSnapshot{LocalFileID: "lf-1", DisplayName: "demo.bin"}, nil
}

func (uploadCommands) SendAcceleratedFile(context.Context, string, string) (appruntime.TransferSnapshot, error) {
	return appruntime.TransferSnapshot{TransferID: "tx-acc-1"}, nil
}

func (uploadCommands) ListMessageHistory(context.Context, string, string) (appruntime.MessageHistoryPageSnapshot, error) {
	return appruntime.MessageHistoryPageSnapshot{}, nil
}

func (uploadCommands) ListMessageHistoryEndingAt(context.Context, string, string) (appruntime.MessageHistoryPageSnapshot, error) {
	return appruntime.MessageHistoryPageSnapshot{}, nil
}

func (uploadCommands) SearchMessages(context.Context, string, string) (appruntime.MessageSearchPageSnapshot, error) {
	return appruntime.MessageSearchPageSnapshot{}, nil
}

func (uploadCommands) DeletePeer(context.Context, string) error {
	return nil
}

func (uploadCommands) DeleteConversation(context.Context, string) error {
	return nil
}

func (uploadCommands) SetPeerRemark(context.Context, string, string) (appruntime.PeerSnapshot, error) {
	return appruntime.PeerSnapshot{}, nil
}

func (uploadCommands) SetPeerPinned(context.Context, string, bool) (appruntime.PeerSnapshot, error) {
	return appruntime.PeerSnapshot{}, nil
}

func (uploadCommands) MarkConversationRead(context.Context, string) (appruntime.ConversationSnapshot, error) {
	return appruntime.ConversationSnapshot{}, nil
}

func (uploadCommands) RemoveMessage(context.Context, string) error {
	return nil
}

func (uploadCommands) RemoveMessages(context.Context, string, []string) (appruntime.ConversationSnapshot, error) {
	return appruntime.ConversationSnapshot{}, nil
}

func (uploadCommands) GetSettings() (appruntime.SettingsSnapshot, error) {
	return appruntime.SettingsSnapshot{}, nil
}

func (uploadCommands) UpdateSettings(appruntime.SettingsSnapshot) (appruntime.SettingsSnapshot, error) {
	return appruntime.SettingsSnapshot{}, nil
}

func (uploadCommands) SendFile(_ context.Context, conversationID string, fileName string, fileSize int64, content io.Reader) (appruntime.TransferSnapshot, error) {
	body, err := io.ReadAll(content)
	if err != nil {
		return appruntime.TransferSnapshot{}, err
	}
	if conversationID != "conv-1" || fileName != "demo.txt" || fileSize != 5 || string(body) != "hello" {
		panic("unexpected upload payload")
	}
	return appruntime.TransferSnapshot{TransferID: "tx-1", FileName: fileName}, nil
}

func TestBrowserUploadStreamsMultipartFileToRuntimeService(t *testing.T) {
	service := NewService(func() RuntimeCommands { return uploadCommands{} }, api.NewEventBus())
	server := NewServer(ServiceDeps{Service: service})

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("fileSize", "5"); err != nil {
		t.Fatalf("WriteField() error = %v", err)
	}
	part, err := writer.CreateFormFile("file", "demo.txt")
	if err != nil {
		t.Fatalf("CreateFormFile() error = %v", err)
	}
	if _, err := part.Write([]byte("hello")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/conversations/conv-1/transfers/browser-upload", &body)
	req.RemoteAddr = "127.0.0.1:34567"
	req.Header.Set("Content-Type", writer.FormDataContentType())

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
}

type unsupportedPickCommands struct{ uploadCommands }

func (unsupportedPickCommands) PickLocalFile(context.Context) (appruntime.LocalFileSnapshot, error) {
	return appruntime.LocalFileSnapshot{}, errors.New("local file picker unsupported on linux")
}

func TestPickLocalFileReturnsUnsupportedErrorVerbatim(t *testing.T) {
	service := NewService(func() RuntimeCommands { return unsupportedPickCommands{} }, api.NewEventBus())
	server := NewServer(ServiceDeps{Service: service})

	req := httptest.NewRequest(http.MethodPost, "/api/local-files/pick", nil)
	req.RemoteAddr = "127.0.0.1:34567"
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "unsupported") {
		t.Fatalf("expected unsupported message, got %q", rec.Body.String())
	}
}
