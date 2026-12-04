package localui

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
)

type fakeCommands struct{}

func (fakeCommands) Bootstrap() (appruntime.BootstrapSnapshot, error) {
	return appruntime.BootstrapSnapshot{
		LocalDeviceName: "office-pc",
		Health: map[string]any{
			"status":        "ok",
			"discovery":     "broadcast-ok",
			"localAPIReady": true,
			"agentPort":     19090,
		},
		Peers:         []appruntime.PeerSnapshot{},
		Pairings:      []appruntime.PairingSnapshot{},
		Conversations: []appruntime.ConversationSnapshot{},
		Messages:      []appruntime.MessageSnapshot{},
		Transfers:     []appruntime.TransferSnapshot{},
	}, nil
}

func (fakeCommands) StartPairing(context.Context, string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{}, nil
}

func (fakeCommands) ConfirmPairing(context.Context, string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{}, nil
}

func (fakeCommands) AcceptPairing(context.Context, string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{}, nil
}

func (fakeCommands) RejectPairing(context.Context, string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{}, nil
}

func (fakeCommands) AddPeerByAddress(context.Context, string) (appruntime.PeerSnapshot, error) {
	return appruntime.PeerSnapshot{DeviceID: "manual-peer", DeviceName: "manual"}, nil
}

func (fakeCommands) CreateConversation(context.Context, string, string) (appruntime.ConversationSnapshot, error) {
	return appruntime.ConversationSnapshot{}, nil
}

func (fakeCommands) SetConversationName(context.Context, string, string) (appruntime.ConversationSnapshot, error) {
	return appruntime.ConversationSnapshot{}, nil
}

func (fakeCommands) SendTextMessage(context.Context, string, string) (appruntime.MessageSnapshot, error) {
	return appruntime.MessageSnapshot{}, nil
}

func (fakeCommands) SendFile(context.Context, string, string, int64, io.Reader) (appruntime.TransferSnapshot, error) {
	return appruntime.TransferSnapshot{}, nil
}

func (fakeCommands) RegisterLocalFile(context.Context, string) (appruntime.LocalFileSnapshot, error) {
	return appruntime.LocalFileSnapshot{}, nil
}

func (fakeCommands) PickLocalFile(context.Context) (appruntime.LocalFileSnapshot, error) {
	return appruntime.LocalFileSnapshot{}, nil
}

func (fakeCommands) SendAcceleratedFile(context.Context, string, string) (appruntime.TransferSnapshot, error) {
	return appruntime.TransferSnapshot{}, nil
}

func (fakeCommands) ListMessageHistory(context.Context, string, string) (appruntime.MessageHistoryPageSnapshot, error) {
	return appruntime.MessageHistoryPageSnapshot{}, nil
}

func (fakeCommands) ListMessageHistoryEndingAt(context.Context, string, string) (appruntime.MessageHistoryPageSnapshot, error) {
	return appruntime.MessageHistoryPageSnapshot{}, nil
}

func (fakeCommands) SearchMessages(context.Context, string, string) (appruntime.MessageSearchPageSnapshot, error) {
	return appruntime.MessageSearchPageSnapshot{}, nil
}

func (fakeCommands) DeletePeer(context.Context, string) error {
	return nil
}

func (fakeCommands) DeleteConversation(context.Context, string) error {
	return nil
}

func (fakeCommands) SetPeerRemark(context.Context, string, string) (appruntime.PeerSnapshot, error) {
	return appruntime.PeerSnapshot{}, nil
}

func (fakeCommands) SetPeerPinned(context.Context, string, bool) (appruntime.PeerSnapshot, error) {
	return appruntime.PeerSnapshot{}, nil
}

func (fakeCommands) MarkConversationRead(context.Context, string) (appruntime.ConversationSnapshot, error) {
	return appruntime.ConversationSnapshot{}, nil
}

func (fakeCommands) RemoveMessage(context.Context, string) error {
	return nil
}

func (fakeCommands) RemoveMessages(context.Context, string, []string) (appruntime.ConversationSnapshot, error) {
	return appruntime.ConversationSnapshot{}, nil
}

func (fakeCommands) GetSettings() (appruntime.SettingsSnapshot, error) {
	return appruntime.SettingsSnapshot{}, nil
}

func (fakeCommands) UpdateSettings(appruntime.SettingsSnapshot) (appruntime.SettingsSnapshot, error) {
	return appruntime.SettingsSnapshot{}, nil
}

func TestBootstrapRejectsNonLoopback(t *testing.T) {
	service := NewService(func() RuntimeCommands { return fakeCommands{} }, api.NewEventBus())
	server := NewServer(ServiceDeps{Service: service})

	req := httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil)
	req.RemoteAddr = "192.168.1.10:45678"
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestBootstrapReturnsSnapshotAndEventSeq(t *testing.T) {
	bus := api.NewEventBus()
	bus.Publish("peer.updated", map[string]any{"deviceId": "peer-1"})

	service := NewService(func() RuntimeCommands { return fakeCommands{} }, bus)
	server := NewServer(ServiceDeps{Service: service})

	req := httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil)
	req.RemoteAddr = "127.0.0.1:45678"
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}

	var payload struct {
		LocalDeviceName string `json:"localDeviceName"`
		EventSeq        int64  `json:"eventSeq"`
	}
	if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&payload); err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if payload.LocalDeviceName != "office-pc" {
		t.Fatalf("expected office-pc, got %q", payload.LocalDeviceName)
	}
	if payload.EventSeq != 1 {
		t.Fatalf("expected event seq 1, got %d", payload.EventSeq)
	}
}

type routingCommands struct {
	startPairingCalls []string
	confirmCalls      []string
	sendTextCalls     []struct {
		ConversationID string
		Body           string
	}
	acceleratedCalls []struct {
		ConversationID string
		LocalFileID    string
	}
	createConversationCalls []struct {
		PeerDeviceID string
		Name         string
	}
	setConversationNameCalls []struct {
		ConversationID string
		Name           string
	}
	removeMessagesCalls []struct {
		ConversationID string
		MessageIDs     []string
	}
	getSettingsCalls    int
	updateSettingsCalls []appruntime.SettingsSnapshot
	settings            appruntime.SettingsSnapshot
	historyCalls        []struct {
		ConversationID string
		BeforeCursor   string
	}
	historyEndingAtCalls []struct {
		ConversationID string
		EndingAtCursor string
	}
	searchCalls []struct {
		ConversationID string
		Query          string
	}
	deletePeerCalls         []string
	deleteConversationCalls []string
	remarkCalls             []struct {
		PeerDeviceID string
		RemarkName   string
	}
	pinnedCalls []struct {
		PeerDeviceID string
		Pinned       bool
	}
	markReadCalls      []string
	removeMessageCalls []string
}

func (c *routingCommands) Bootstrap() (appruntime.BootstrapSnapshot, error) {
	return fakeCommands{}.Bootstrap()
}

func (c *routingCommands) StartPairing(_ context.Context, peerDeviceID string) (appruntime.PairingSnapshot, error) {
	c.startPairingCalls = append(c.startPairingCalls, peerDeviceID)
	return appruntime.PairingSnapshot{PairingID: "pair-1", PeerDeviceID: peerDeviceID}, nil
}

func (c *routingCommands) ConfirmPairing(_ context.Context, pairingID string) (appruntime.PairingSnapshot, error) {
	c.confirmCalls = append(c.confirmCalls, pairingID)
	return appruntime.PairingSnapshot{PairingID: pairingID, Status: "confirmed"}, nil
}

func (c *routingCommands) AddPeerByAddress(_ context.Context, address string) (appruntime.PeerSnapshot, error) {
	return appruntime.PeerSnapshot{DeviceID: "manual-peer", DeviceName: address, Compatible: true}, nil
}

func (c *routingCommands) AcceptPairing(_ context.Context, pairingID string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{PairingID: pairingID, Status: "pending"}, nil
}

func (c *routingCommands) RejectPairing(_ context.Context, pairingID string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{PairingID: pairingID, Status: "rejected"}, nil
}

func (c *routingCommands) CreateConversation(_ context.Context, peerDeviceID string, name string) (appruntime.ConversationSnapshot, error) {
	c.createConversationCalls = append(c.createConversationCalls, struct {
		PeerDeviceID string
		Name         string
	}{PeerDeviceID: peerDeviceID, Name: name})
	return appruntime.ConversationSnapshot{ConversationID: "conv-new", PeerDeviceID: peerDeviceID, Name: name}, nil
}

func (c *routingCommands) SetConversationName(_ context.Context, conversationID string, name string) (appruntime.ConversationSnapshot, error) {
	c.setConversationNameCalls = append(c.setConversationNameCalls, struct {
		ConversationID string
		Name           string
	}{ConversationID: conversationID, Name: name})
	return appruntime.ConversationSnapshot{ConversationID: conversationID, Name: name}, nil
}

func (c *routingCommands) SendTextMessage(_ context.Context, conversationID string, body string) (appruntime.MessageSnapshot, error) {
	c.sendTextCalls = append(c.sendTextCalls, struct {
		ConversationID string
		Body           string
	}{ConversationID: conversationID, Body: body})
	return appruntime.MessageSnapshot{MessageID: "msg-1", Body: body}, nil
}

func (c *routingCommands) SendFile(context.Context, string, string, int64, io.Reader) (appruntime.TransferSnapshot, error) {
	return appruntime.TransferSnapshot{}, nil
}

func (c *routingCommands) RegisterLocalFile(context.Context, string) (appruntime.LocalFileSnapshot, error) {
	return appruntime.LocalFileSnapshot{}, nil
}

func (c *routingCommands) PickLocalFile(context.Context) (appruntime.LocalFileSnapshot, error) {
	return appruntime.LocalFileSnapshot{}, nil
}

func (c *routingCommands) SendAcceleratedFile(_ context.Context, conversationID string, localFileID string) (appruntime.TransferSnapshot, error) {
	c.acceleratedCalls = append(c.acceleratedCalls, struct {
		ConversationID string
		LocalFileID    string
	}{ConversationID: conversationID, LocalFileID: localFileID})
	return appruntime.TransferSnapshot{TransferID: "tx-acc-1"}, nil
}

func (c *routingCommands) RemoveMessages(_ context.Context, conversationID string, messageIDs []string) (appruntime.ConversationSnapshot, error) {
	c.removeMessagesCalls = append(c.removeMessagesCalls, struct {
		ConversationID string
		MessageIDs     []string
	}{ConversationID: conversationID, MessageIDs: messageIDs})
	return appruntime.ConversationSnapshot{ConversationID: conversationID, UnreadCount: 0}, nil
}

func (c *routingCommands) GetSettings() (appruntime.SettingsSnapshot, error) {
	c.getSettingsCalls++
	return c.settings, nil
}

func (c *routingCommands) UpdateSettings(settings appruntime.SettingsSnapshot) (appruntime.SettingsSnapshot, error) {
	c.updateSettingsCalls = append(c.updateSettingsCalls, settings)
	c.settings = settings
	return settings, nil
}

func (c *routingCommands) ListMessageHistory(_ context.Context, conversationID string, beforeCursor string) (appruntime.MessageHistoryPageSnapshot, error) {
	c.historyCalls = append(c.historyCalls, struct {
		ConversationID string
		BeforeCursor   string
	}{ConversationID: conversationID, BeforeCursor: beforeCursor})
	return appruntime.MessageHistoryPageSnapshot{
		ConversationID: conversationID,
		Messages: []appruntime.MessageSnapshot{
			{MessageID: "msg-older"},
		},
		HasMore:    false,
		NextCursor: "",
	}, nil
}

func (c *routingCommands) RemoveMessage(_ context.Context, messageID string) error {
	c.removeMessageCalls = append(c.removeMessageCalls, messageID)
	return nil
}

func (c *routingCommands) ListMessageHistoryEndingAt(_ context.Context, conversationID string, endingAtCursor string) (appruntime.MessageHistoryPageSnapshot, error) {
	c.historyEndingAtCalls = append(c.historyEndingAtCalls, struct {
		ConversationID string
		EndingAtCursor string
	}{ConversationID: conversationID, EndingAtCursor: endingAtCursor})
	return appruntime.MessageHistoryPageSnapshot{
		ConversationID: conversationID,
		Messages: []appruntime.MessageSnapshot{
			{MessageID: "msg-hit"},
		},
	}, nil
}

func (c *routingCommands) SearchMessages(_ context.Context, conversationID string, query string) (appruntime.MessageSearchPageSnapshot, error) {
	c.searchCalls = append(c.searchCalls, struct {
		ConversationID string
		Query          string
	}{ConversationID: conversationID, Query: query})
	return appruntime.MessageSearchPageSnapshot{
		Hits: []appruntime.MessageSearchHitSnapshot{
			{Message: appruntime.MessageSnapshot{MessageID: "msg-search"}, Cursor: "cursor-search"},
		},
	}, nil
}

func (c *routingCommands) DeletePeer(_ context.Context, deviceID string) error {
	c.deletePeerCalls = append(c.deletePeerCalls, deviceID)
	return nil
}

func (c *routingCommands) DeleteConversation(_ context.Context, conversationID string) error {
	c.deleteConversationCalls = append(c.deleteConversationCalls, conversationID)
	return nil
}

func (c *routingCommands) SetPeerRemark(_ context.Context, deviceID string, remarkName string) (appruntime.PeerSnapshot, error) {
	c.remarkCalls = append(c.remarkCalls, struct {
		PeerDeviceID string
		RemarkName   string
	}{PeerDeviceID: deviceID, RemarkName: remarkName})
	return appruntime.PeerSnapshot{DeviceID: deviceID, DeviceName: remarkName, RemarkName: remarkName}, nil
}

func (c *routingCommands) SetPeerPinned(_ context.Context, deviceID string, pinned bool) (appruntime.PeerSnapshot, error) {
	c.pinnedCalls = append(c.pinnedCalls, struct {
		PeerDeviceID string
		Pinned       bool
	}{PeerDeviceID: deviceID, Pinned: pinned})
	return appruntime.PeerSnapshot{DeviceID: deviceID, Pinned: pinned}, nil
}

func (c *routingCommands) MarkConversationRead(_ context.Context, conversationID string) (appruntime.ConversationSnapshot, error) {
	c.markReadCalls = append(c.markReadCalls, conversationID)
	return appruntime.ConversationSnapshot{ConversationID: conversationID, UnreadCount: 0}, nil
}

func TestCommandRoutesMapToRuntimeService(t *testing.T) {
	testCases := []struct {
		Name       string
		Method     string
		Path       string
		Body       string
		Check      func(t *testing.T, commands *routingCommands)
		WantStatus int
	}{
		{
			Name:       "start pairing",
			Method:     http.MethodPost,
			Path:       "/api/pairings",
			Body:       `{"peerDeviceId":"peer-1"}`,
			WantStatus: http.StatusOK,
			Check: func(t *testing.T, commands *routingCommands) {
				t.Helper()
				if len(commands.startPairingCalls) != 1 || commands.startPairingCalls[0] != "peer-1" {
					t.Fatalf("unexpected start pairing calls: %#v", commands.startPairingCalls)
				}
			},
		},
		{
			Name:       "confirm pairing",
			Method:     http.MethodPost,
			Path:       "/api/pairings/pair-1/confirm",
			WantStatus: http.StatusOK,
			Check: func(t *testing.T, commands *routingCommands) {
				t.Helper()
				if len(commands.confirmCalls) != 1 || commands.confirmCalls[0] != "pair-1" {
					t.Fatalf("unexpected confirm calls: %#v", commands.confirmCalls)
				}
			},
		},
		{
			Name:       "send text",
			Method:     http.MethodPost,
			Path:       "/api/conversations/conv-1/messages/text",
			Body:       `{"body":"hello"}`,
			WantStatus: http.StatusOK,
			Check: func(t *testing.T, commands *routingCommands) {
				t.Helper()
				if len(commands.sendTextCalls) != 1 {
					t.Fatalf("unexpected send text calls: %#v", commands.sendTextCalls)
				}
				if commands.sendTextCalls[0].ConversationID != "conv-1" || commands.sendTextCalls[0].Body != "hello" {
					t.Fatalf("unexpected send text payload: %#v", commands.sendTextCalls[0])
				}
			},
		},
		{
			Name:       "accelerated file",
			Method:     http.MethodPost,
			Path:       "/api/conversations/conv-1/transfers/accelerated",
			Body:       `{"localFileId":"lf-1"}`,
			WantStatus: http.StatusOK,
			Check: func(t *testing.T, commands *routingCommands) {
				t.Helper()
				if len(commands.acceleratedCalls) != 1 {
					t.Fatalf("unexpected accelerated calls: %#v", commands.acceleratedCalls)
				}
				if commands.acceleratedCalls[0].ConversationID != "conv-1" || commands.acceleratedCalls[0].LocalFileID != "lf-1" {
					t.Fatalf("unexpected accelerated payload: %#v", commands.acceleratedCalls[0])
				}
			},
		},
		{
			Name:       "history",
			Method:     http.MethodGet,
			Path:       "/api/conversations/conv-1/messages?beforeCursor=cursor-1",
			WantStatus: http.StatusOK,
			Check: func(t *testing.T, commands *routingCommands) {
				t.Helper()
				if len(commands.historyCalls) != 1 {
					t.Fatalf("unexpected history calls: %#v", commands.historyCalls)
				}
				if commands.historyCalls[0].ConversationID != "conv-1" || commands.historyCalls[0].BeforeCursor != "cursor-1" {
					t.Fatalf("unexpected history payload: %#v", commands.historyCalls[0])
				}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			commands := &routingCommands{}
			service := NewService(func() RuntimeCommands { return commands }, api.NewEventBus())
			server := NewServer(ServiceDeps{Service: service})

			var body io.Reader
			if strings.TrimSpace(tc.Body) != "" {
				body = strings.NewReader(tc.Body)
			}
			req := httptest.NewRequest(tc.Method, tc.Path, body)
			req.RemoteAddr = "127.0.0.1:45678"
			if strings.TrimSpace(tc.Body) != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()

			server.Handler().ServeHTTP(rec, req)

			if rec.Code != tc.WantStatus {
				t.Fatalf("expected %d, got %d body=%s", tc.WantStatus, rec.Code, rec.Body.String())
			}
			tc.Check(t, commands)
		})
	}
}

func TestAddPeerByAddressRoute(t *testing.T) {
	service := NewService(func() RuntimeCommands { return fakeCommands{} }, api.NewEventBus())
	server := NewServer(ServiceDeps{Service: service})

	body := bytes.NewBufferString(`{"address":"192.168.1.30:19090"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/peers/manual", body)
	req.RemoteAddr = "127.0.0.1:45678"
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	var peer appruntime.PeerSnapshot
	if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&peer); err != nil {
		t.Fatalf("decode peer: %v", err)
	}
	if peer.DeviceID != "manual-peer" {
		t.Fatalf("unexpected peer: %#v", peer)
	}
}

func TestAddPeerByAddressRequiresAddress(t *testing.T) {
	service := NewService(func() RuntimeCommands { return fakeCommands{} }, api.NewEventBus())
	server := NewServer(ServiceDeps{Service: service})

	req := httptest.NewRequest(http.MethodPost, "/api/peers/manual", bytes.NewBufferString(`{}`))
	req.RemoteAddr = "127.0.0.1:45678"
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestPairingAcceptRejectRoutes(t *testing.T) {
	service := NewService(func() RuntimeCommands { return fakeCommands{} }, api.NewEventBus())
	server := NewServer(ServiceDeps{Service: service})

	for _, path := range []string{"/api/pairings/pair-1/accept", "/api/pairings/pair-1/reject"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.RemoteAddr = "127.0.0.1:45678"
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d body=%s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestPeerManagementRoutesMapToRuntimeService(t *testing.T) {
	testCases := []struct {
		Name       string
		Method     string
		Path       string
		Body       string
		WantStatus int
		Check      func(t *testing.T, commands *routingCommands, rec *httptest.ResponseRecorder)
	}{
		{
			Name:       "delete peer",
			Method:     http.MethodDelete,
			Path:       "/api/peers/peer-1",
			WantStatus: http.StatusNoContent,
			Check: func(t *testing.T, commands *routingCommands, rec *httptest.ResponseRecorder) {
				t.Helper()
				if len(commands.deletePeerCalls) != 1 || commands.deletePeerCalls[0] != "peer-1" {
					t.Fatalf("unexpected delete peer calls: %#v", commands.deletePeerCalls)
				}
			},
		},
		{
			Name:       "set remark",
			Method:     http.MethodPost,
			Path:       "/api/peers/peer-1/remark",
			Body:       `{"remarkName":"老板"}`,
			WantStatus: http.StatusOK,
			Check: func(t *testing.T, commands *routingCommands, rec *httptest.ResponseRecorder) {
				t.Helper()
				if len(commands.remarkCalls) != 1 {
					t.Fatalf("unexpected remark calls: %#v", commands.remarkCalls)
				}
				if commands.remarkCalls[0].PeerDeviceID != "peer-1" || commands.remarkCalls[0].RemarkName != "老板" {
					t.Fatalf("unexpected remark payload: %#v", commands.remarkCalls[0])
				}
				var peer appruntime.PeerSnapshot
				if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&peer); err != nil {
					t.Fatalf("decode peer: %v", err)
				}
				if peer.RemarkName != "老板" {
					t.Fatalf("unexpected peer snapshot: %#v", peer)
				}
			},
		},
		{
			Name:       "set pinned",
			Method:     http.MethodPost,
			Path:       "/api/peers/peer-1/pinned",
			Body:       `{"pinned":true}`,
			WantStatus: http.StatusOK,
			Check: func(t *testing.T, commands *routingCommands, rec *httptest.ResponseRecorder) {
				t.Helper()
				if len(commands.pinnedCalls) != 1 {
					t.Fatalf("unexpected pinned calls: %#v", commands.pinnedCalls)
				}
				if commands.pinnedCalls[0].PeerDeviceID != "peer-1" || !commands.pinnedCalls[0].Pinned {
					t.Fatalf("unexpected pinned payload: %#v", commands.pinnedCalls[0])
				}
				var peer appruntime.PeerSnapshot
				if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&peer); err != nil {
					t.Fatalf("decode peer: %v", err)
				}
				if !peer.Pinned {
					t.Fatalf("unexpected peer snapshot: %#v", peer)
				}
			},
		},
		{
			Name:       "remark rejects wrong method",
			Method:     http.MethodGet,
			Path:       "/api/peers/peer-1/remark",
			WantStatus: http.StatusMethodNotAllowed,
			Check: func(t *testing.T, commands *routingCommands, rec *httptest.ResponseRecorder) {
				t.Helper()
				if len(commands.remarkCalls) != 0 {
					t.Fatalf("expected no remark calls, got %#v", commands.remarkCalls)
				}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			commands := &routingCommands{}
			service := NewService(func() RuntimeCommands { return commands }, api.NewEventBus())
			server := NewServer(ServiceDeps{Service: service})

			var body io.Reader
			if strings.TrimSpace(tc.Body) != "" {
				body = strings.NewReader(tc.Body)
			}
			req := httptest.NewRequest(tc.Method, tc.Path, body)
			req.RemoteAddr = "127.0.0.1:45678"
			if strings.TrimSpace(tc.Body) != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()

			server.Handler().ServeHTTP(rec, req)

			if rec.Code != tc.WantStatus {
				t.Fatalf("expected %d, got %d body=%s", tc.WantStatus, rec.Code, rec.Body.String())
			}
			if tc.Check != nil {
				tc.Check(t, commands, rec)
			}
		})
	}
}

func TestConversationManagementRoutesMapToRuntimeService(t *testing.T) {
	testCases := []struct {
		Name       string
		Method     string
		Path       string
		WantStatus int
		Check      func(t *testing.T, commands *routingCommands, rec *httptest.ResponseRecorder)
	}{
		{
			Name:       "delete conversation",
			Method:     http.MethodDelete,
			Path:       "/api/conversations/conv-1",
			WantStatus: http.StatusNoContent,
			Check: func(t *testing.T, commands *routingCommands, rec *httptest.ResponseRecorder) {
				t.Helper()
				if len(commands.deleteConversationCalls) != 1 || commands.deleteConversationCalls[0] != "conv-1" {
					t.Fatalf("unexpected delete conversation calls: %#v", commands.deleteConversationCalls)
				}
			},
		},
		{
			Name:       "mark read",
			Method:     http.MethodPost,
			Path:       "/api/conversations/conv-1/read",
			WantStatus: http.StatusOK,
			Check: func(t *testing.T, commands *routingCommands, rec *httptest.ResponseRecorder) {
				t.Helper()
				if len(commands.markReadCalls) != 1 || commands.markReadCalls[0] != "conv-1" {
					t.Fatalf("unexpected mark read calls: %#v", commands.markReadCalls)
				}
				var conversation appruntime.ConversationSnapshot
				if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&conversation); err != nil {
					t.Fatalf("decode conversation: %v", err)
				}
				if conversation.ConversationID != "conv-1" || conversation.UnreadCount != 0 {
					t.Fatalf("unexpected conversation snapshot: %#v", conversation)
				}
			},
		},
		{
			Name:       "search messages",
			Method:     http.MethodGet,
			Path:       "/api/conversations/conv-1/messages/search?q=hello",
			WantStatus: http.StatusOK,
			Check: func(t *testing.T, commands *routingCommands, rec *httptest.ResponseRecorder) {
				t.Helper()
				if len(commands.searchCalls) != 1 {
					t.Fatalf("unexpected search calls: %#v", commands.searchCalls)
				}
				if commands.searchCalls[0].ConversationID != "conv-1" || commands.searchCalls[0].Query != "hello" {
					t.Fatalf("unexpected search payload: %#v", commands.searchCalls[0])
				}
				var page appruntime.MessageSearchPageSnapshot
				if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&page); err != nil {
					t.Fatalf("decode search page: %v", err)
				}
				if len(page.Hits) != 1 || page.Hits[0].Message.MessageID != "msg-search" || page.Hits[0].Cursor != "cursor-search" {
					t.Fatalf("unexpected search page: %#v", page)
				}
			},
		},
		{
			Name:       "search requires query",
			Method:     http.MethodGet,
			Path:       "/api/conversations/conv-1/messages/search",
			WantStatus: http.StatusBadRequest,
			Check: func(t *testing.T, commands *routingCommands, rec *httptest.ResponseRecorder) {
				t.Helper()
				if len(commands.searchCalls) != 0 {
					t.Fatalf("expected no search calls, got %#v", commands.searchCalls)
				}
			},
		},
		{
			Name:       "history ending at cursor",
			Method:     http.MethodGet,
			Path:       "/api/conversations/conv-1/messages?endingAtCursor=cursor-2",
			WantStatus: http.StatusOK,
			Check: func(t *testing.T, commands *routingCommands, rec *httptest.ResponseRecorder) {
				t.Helper()
				if len(commands.historyEndingAtCalls) != 1 {
					t.Fatalf("unexpected ending-at calls: %#v", commands.historyEndingAtCalls)
				}
				if commands.historyEndingAtCalls[0].ConversationID != "conv-1" || commands.historyEndingAtCalls[0].EndingAtCursor != "cursor-2" {
					t.Fatalf("unexpected ending-at payload: %#v", commands.historyEndingAtCalls[0])
				}
				if len(commands.historyCalls) != 0 {
					t.Fatalf("expected beforeCursor history not to be called, got %#v", commands.historyCalls)
				}
				var page appruntime.MessageHistoryPageSnapshot
				if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&page); err != nil {
					t.Fatalf("decode history page: %v", err)
				}
				if len(page.Messages) != 1 || page.Messages[0].MessageID != "msg-hit" {
					t.Fatalf("unexpected history page: %#v", page)
				}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			commands := &routingCommands{}
			service := NewService(func() RuntimeCommands { return commands }, api.NewEventBus())
			server := NewServer(ServiceDeps{Service: service})

			req := httptest.NewRequest(tc.Method, tc.Path, nil)
			req.RemoteAddr = "127.0.0.1:45678"
			rec := httptest.NewRecorder()

			server.Handler().ServeHTTP(rec, req)

			if rec.Code != tc.WantStatus {
				t.Fatalf("expected %d, got %d body=%s", tc.WantStatus, rec.Code, rec.Body.String())
			}
			if tc.Check != nil {
				tc.Check(t, commands, rec)
			}
		})
	}
}

func TestConversationHistoryRejectsMixedCursors(t *testing.T) {
	commands := &routingCommands{}
	service := NewService(func() RuntimeCommands { return commands }, api.NewEventBus())
	server := NewServer(ServiceDeps{Service: service})

	req := httptest.NewRequest(http.MethodGet, "/api/conversations/conv-1/messages?beforeCursor=cursor-1&endingAtCursor=cursor-2", nil)
	req.RemoteAddr = "127.0.0.1:45678"
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for mixed cursors, got %d body=%s", rec.Code, rec.Body.String())
	}
	if len(commands.historyCalls) != 0 || len(commands.historyEndingAtCalls) != 0 {
		t.Fatalf("expected no history calls, got before=%#v endingAt=%#v", commands.historyCalls, commands.historyEndingAtCalls)
	}
}

func TestConversationScopedSendRoutes(t *testing.T) {
	commands := &routingCommands{}
	service := NewService(func() RuntimeCommands { return commands }, api.NewEventBus())
	server := NewServer(ServiceDeps{Service: service})

	post := func(path string, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:45678"
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, req)
		return rec
	}

	if rec := post("/api/conversations/conv-1/messages/text", `{"body":"hello"}`); rec.Code != http.StatusOK {
		t.Fatalf("conversation send text: expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if len(commands.sendTextCalls) != 1 || commands.sendTextCalls[0].ConversationID != "conv-1" {
		t.Fatalf("unexpected conversation send text calls: %#v", commands.sendTextCalls)
	}

	if rec := post("/api/conversations/conv-1/transfers/accelerated", `{"localFileId":"lf-1"}`); rec.Code != http.StatusOK {
		t.Fatalf("conversation accelerated: expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if len(commands.acceleratedCalls) != 1 || commands.acceleratedCalls[0].ConversationID != "conv-1" {
		t.Fatalf("unexpected conversation accelerated calls: %#v", commands.acceleratedCalls)
	}

	legacyPaths := []string{
		"/api/peers/peer-1/messages/text",
		"/api/peers/peer-1/transfers/accelerated",
		"/api/peers/peer-1/transfers/browser-upload",
	}
	for _, path := range legacyPaths {
		if rec := post(path, `{}`); rec.Code != http.StatusNotFound {
			t.Fatalf("%s: expected 404 after peer send route removal, got %d body=%s", path, rec.Code, rec.Body.String())
		}
	}
	if len(commands.sendTextCalls) != 1 || len(commands.acceleratedCalls) != 1 {
		t.Fatalf("legacy routes must not reach runtime: sendText=%#v accelerated=%#v", commands.sendTextCalls, commands.acceleratedCalls)
	}
}

func TestConversationCreateAndRenameRoutes(t *testing.T) {
	commands := &routingCommands{}
	service := NewService(func() RuntimeCommands { return commands }, api.NewEventBus())
	server := NewServer(ServiceDeps{Service: service})

	createReq := httptest.NewRequest(http.MethodPost, "/api/conversations", strings.NewReader(`{"peerDeviceId":"peer-1","name":"项目讨论"}`))
	createReq.RemoteAddr = "127.0.0.1:45678"
	createRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(createRec, createReq)

	if createRec.Code != http.StatusOK {
		t.Fatalf("create conversation: expected 200, got %d body=%s", createRec.Code, createRec.Body.String())
	}
	if len(commands.createConversationCalls) != 1 || commands.createConversationCalls[0].PeerDeviceID != "peer-1" || commands.createConversationCalls[0].Name != "项目讨论" {
		t.Fatalf("unexpected create conversation calls: %#v", commands.createConversationCalls)
	}
	var created appruntime.ConversationSnapshot
	if err := json.NewDecoder(bytes.NewReader(createRec.Body.Bytes())).Decode(&created); err != nil {
		t.Fatalf("decode created conversation: %v", err)
	}
	if created.ConversationID != "conv-new" || created.Name != "项目讨论" {
		t.Fatalf("unexpected created conversation: %#v", created)
	}

	renameReq := httptest.NewRequest(http.MethodPost, "/api/conversations/conv-1/name", strings.NewReader(`{"name":"改名"}`))
	renameReq.RemoteAddr = "127.0.0.1:45678"
	renameRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(renameRec, renameReq)

	if renameRec.Code != http.StatusOK {
		t.Fatalf("rename conversation: expected 200, got %d body=%s", renameRec.Code, renameRec.Body.String())
	}
	if len(commands.setConversationNameCalls) != 1 || commands.setConversationNameCalls[0].ConversationID != "conv-1" || commands.setConversationNameCalls[0].Name != "改名" {
		t.Fatalf("unexpected rename calls: %#v", commands.setConversationNameCalls)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/conversations", nil)
	getReq.RemoteAddr = "127.0.0.1:45678"
	getRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/conversations: expected 405, got %d", getRec.Code)
	}
}

func TestBatchDeleteMessagesRoute(t *testing.T) {
	commands := &routingCommands{}
	service := NewService(func() RuntimeCommands { return commands }, api.NewEventBus())
	server := NewServer(ServiceDeps{Service: service})

	req := httptest.NewRequest(http.MethodPost, "/api/conversations/conv-1/messages/delete", strings.NewReader(`{"messageIds":["msg-1","msg-2"]}`))
	req.RemoteAddr = "127.0.0.1:45678"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if len(commands.removeMessagesCalls) != 1 {
		t.Fatalf("unexpected remove messages calls: %#v", commands.removeMessagesCalls)
	}
	call := commands.removeMessagesCalls[0]
	if call.ConversationID != "conv-1" || len(call.MessageIDs) != 2 || call.MessageIDs[0] != "msg-1" || call.MessageIDs[1] != "msg-2" {
		t.Fatalf("unexpected remove messages payload: %#v", call)
	}

	var conversation appruntime.ConversationSnapshot
	if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&conversation); err != nil {
		t.Fatalf("decode conversation: %v", err)
	}
	if conversation.ConversationID != "conv-1" || conversation.UnreadCount != 0 {
		t.Fatalf("unexpected conversation snapshot: %#v", conversation)
	}
}

func TestSettingsRoutesRoundTrip(t *testing.T) {
	commands := &routingCommands{
		settings: appruntime.SettingsSnapshot{
			DeviceName:          "office-pc",
			DownloadDir:         "/data/downloads",
			MaxAutoAcceptFileMB: 32,
		},
	}
	service := NewService(func() RuntimeCommands { return commands }, api.NewEventBus())
	server := NewServer(ServiceDeps{Service: service})

	getReq := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	getReq.RemoteAddr = "127.0.0.1:45678"
	getRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("GET /api/settings: expected 200, got %d body=%s", getRec.Code, getRec.Body.String())
	}
	var current appruntime.SettingsSnapshot
	if err := json.NewDecoder(bytes.NewReader(getRec.Body.Bytes())).Decode(&current); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if current.DeviceName != "office-pc" || current.DownloadDir != "/data/downloads" || current.MaxAutoAcceptFileMB != 32 {
		t.Fatalf("unexpected settings: %#v", current)
	}

	postReq := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(`{"deviceName":"living-room-pc","downloadDir":"/data/downloads-2","maxAutoAcceptFileMB":128}`))
	postReq.RemoteAddr = "127.0.0.1:45678"
	postReq.Header.Set("Content-Type", "application/json")
	postRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(postRec, postReq)

	if postRec.Code != http.StatusOK {
		t.Fatalf("POST /api/settings: expected 200, got %d body=%s", postRec.Code, postRec.Body.String())
	}
	if len(commands.updateSettingsCalls) != 1 {
		t.Fatalf("unexpected update settings calls: %#v", commands.updateSettingsCalls)
	}
	updated := commands.updateSettingsCalls[0]
	if updated.DeviceName != "living-room-pc" || updated.DownloadDir != "/data/downloads-2" || updated.MaxAutoAcceptFileMB != 128 {
		t.Fatalf("unexpected updated settings payload: %#v", updated)
	}

	getAgainReq := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	getAgainReq.RemoteAddr = "127.0.0.1:45678"
	getAgainRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(getAgainRec, getAgainReq)

	var reread appruntime.SettingsSnapshot
	if err := json.NewDecoder(bytes.NewReader(getAgainRec.Body.Bytes())).Decode(&reread); err != nil {
		t.Fatalf("decode reread settings: %v", err)
	}
	if reread.DeviceName != "living-room-pc" || reread.DownloadDir != "/data/downloads-2" || reread.MaxAutoAcceptFileMB != 128 {
		t.Fatalf("expected updated settings after POST, got %#v", reread)
	}
}
