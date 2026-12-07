package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shareme/backend/internal/api"
	"shareme/backend/internal/app"
	"shareme/backend/internal/compose"
	"shareme/backend/internal/config"
	"shareme/backend/internal/device"
	"shareme/backend/internal/discovery"
	"shareme/backend/internal/domain"
	"shareme/backend/internal/protocol"
	"shareme/backend/internal/security"
	"shareme/backend/internal/store"

	managed "github.com/longxi-go/ioc/pkg/context"
)

func TestComposeBootConfigAndBus(t *testing.T) {
	setBootTestEnv(t)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	app, err := managed.NewApplicationContext(ctx)
	if err != nil {
		t.Fatalf("NewApplicationContext() error = %v", err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	t.Cleanup(func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer closeCancel()
		if err := app.Close(closeCtx); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})

	cfg, err := app.GetBean[config.AppConfig](ctx)
	if err != nil {
		t.Fatalf("GetBean[config.AppConfig]() error = %v", err)
	}
	if cfg.DataDir == "" {
		t.Fatalf("GetBean[config.AppConfig]() returned empty DataDir")
	}

	bus, err := app.GetBean[*api.EventBus](ctx)
	if err != nil {
		t.Fatalf("GetBean[*api.EventBus]() error = %v", err)
	}
	if bus == nil {
		t.Fatalf("GetBean[*api.EventBus]() returned nil")
	}
	again, err := app.GetBean[*api.EventBus](ctx)
	if err != nil {
		t.Fatalf("second GetBean[*api.EventBus]() error = %v", err)
	}
	if bus != again {
		t.Fatalf("EventBus is not a singleton: %p != %p", bus, again)
	}
	if event := bus.Publish("compose.integration", nil); event.EventSeq != 1 {
		t.Fatalf("Publish() EventSeq = %d, want 1", event.EventSeq)
	}
}

func setBootTestEnv(t *testing.T) {
	t.Helper()
	t.Setenv("SHAREME_DATA_DIR", t.TempDir())
	t.Setenv("SHAREME_AGENT_TCP_PORT", "0")
	t.Setenv("SHAREME_ACCELERATED_DATA_PORT", "0")
	t.Setenv("SHAREME_ACCELERATED_ENABLED", "true")
	t.Setenv("SHAREME_DISCOVERY_UDP_PORT", "0")
	t.Setenv("SHAREME_DISCOVERY_LISTEN_ADDR", "127.0.0.1:0")
	t.Setenv("SHAREME_API_LISTEN_ADDR", "127.0.0.1:0")
}

func TestComposeBootStartsHost(t *testing.T) {
	setBootTestEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	process, err := compose.Boot(ctx)
	if err != nil {
		t.Fatalf("compose.Boot() error = %v", err)
	}
	t.Cleanup(func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer closeCancel()
		if err := process.Close(closeCtx); err != nil {
			t.Errorf("process.Close() error = %v", err)
		}
	})

	if process.RuntimeService() == nil {
		t.Fatal("expected runtime service to be initialized")
	}
	if process.Forwarder() == nil || process.Bus() == nil {
		t.Fatal("expected event beans to be initialized")
	}
	if process.Config().DataDir == "" {
		t.Fatal("expected resolved config on the process")
	}
}

func TestRESTHealthAndAuth(t *testing.T) {
	setBootTestEnv(t)
	t.Setenv("SHAREME_API_TOKEN", "test-token")
	t.Setenv("SHAREME_API_LISTEN_ADDR", "127.0.0.1:0")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	process, err := compose.Boot(ctx)
	if err != nil {
		t.Fatalf("compose.Boot() error = %v", err)
	}
	t.Cleanup(func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer closeCancel()
		if err := process.Close(closeCtx); err != nil {
			t.Errorf("process.Close() error = %v", err)
		}
	})

	addr := process.APIAddr()
	if addr == "" {
		t.Fatal("expected rest api listener address")
	}
	client := newRESTTestClient(t)

	health := doRESTRequest(t, client, http.MethodGet, "https://"+addr+"/v1/health", "", "")
	if health.status != http.StatusOK || !strings.Contains(health.body, "ok") {
		t.Fatalf("expected unauthenticated health 200, got %d %q", health.status, health.body)
	}

	unauthorized := doRESTRequest(t, client, http.MethodGet, "https://"+addr+"/v1/bootstrap", "", "")
	if unauthorized.status != http.StatusUnauthorized || unauthorized.body != `{"error":"unauthorized"}` {
		t.Fatalf("expected bootstrap without token to be 401 with fixed error body, got %d %q", unauthorized.status, unauthorized.body)
	}

	wrongToken := doRESTRequest(t, client, http.MethodGet, "https://"+addr+"/v1/bootstrap", "wrong-token", "")
	if wrongToken.status != http.StatusUnauthorized || wrongToken.body != `{"error":"unauthorized"}` {
		t.Fatalf("expected bootstrap with wrong token to be 401 with fixed error body, got %d %q", wrongToken.status, wrongToken.body)
	}

	bootstrap := doRESTRequest(t, client, http.MethodGet, "https://"+addr+"/v1/bootstrap", "test-token", "")
	if bootstrap.status != http.StatusOK {
		t.Fatalf("expected authenticated bootstrap 200, got %d %q", bootstrap.status, bootstrap.body)
	}
	if !strings.Contains(bootstrap.body, "localDeviceName") {
		t.Fatalf("expected bootstrap snapshot body, got %q", bootstrap.body)
	}
}

func TestRESTBindErrorAndPeerUnavailable(t *testing.T) {
	setBootTestEnv(t)
	t.Setenv("SHAREME_API_TOKEN", "test-token")
	t.Setenv("SHAREME_API_LISTEN_ADDR", "127.0.0.1:0")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	process, err := compose.Boot(ctx)
	if err != nil {
		t.Fatalf("compose.Boot() error = %v", err)
	}
	t.Cleanup(func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer closeCancel()
		if err := process.Close(closeCtx); err != nil {
			t.Errorf("process.Close() error = %v", err)
		}
	})

	client := newRESTTestClient(t)
	base := "https://" + process.APIAddr()

	unauthorized := doRESTRequest(t, client, http.MethodPost, base+"/v1/peers", "", `{"address":"127.0.0.1:1"}`)
	if unauthorized.status != http.StatusUnauthorized {
		t.Fatalf("expected write without token to be 401, got %d %q", unauthorized.status, unauthorized.body)
	}

	invalid := doRESTRequest(t, client, http.MethodPost, base+"/v1/peers", "test-token", "{invalid-json")
	if invalid.status != http.StatusBadRequest || invalid.body != `{"error":"invalid_request"}` {
		t.Fatalf("expected invalid JSON to be 400 with fixed error body, got %d %q", invalid.status, invalid.body)
	}

	unreachable := doRESTRequest(t, client, http.MethodPost, base+"/v1/peers", "test-token", `{"address":"127.0.0.1:1"}`)
	if unreachable.status != http.StatusBadGateway || unreachable.body != `{"error":"peer_unavailable"}` {
		t.Fatalf("expected unreachable peer to be 502 with fixed error body, got %d %q", unreachable.status, unreachable.body)
	}
}

type stubPeer struct {
	addr        string
	deviceID    string
	fingerprint string
}

// newStubPeer serves the peer identity and text message endpoints over TLS so
// the shipped peer transport can add and message it without a real remote app.
func newStubPeer(t *testing.T) stubPeer {
	t.Helper()

	stubDevice, err := device.EnsureLocalDevice(filepath.Join(t.TempDir(), "stub-peer.json"), "stub-peer")
	if err != nil {
		t.Fatalf("ensure stub device: %v", err)
	}
	stubCert, err := security.BuildTLSCertificate(stubDevice)
	if err != nil {
		t.Fatalf("build stub certificate: %v", err)
	}
	fingerprint, err := security.FingerprintLeafDER(stubCert.Certificate[0])
	if err != nil {
		t.Fatalf("compute stub fingerprint: %v", err)
	}

	identity := protocol.IdentityResponse{
		ProtocolVersion: discovery.SupportedProtocolVersion,
		DeviceID:        stubDevice.DeviceID,
		DeviceName:      stubDevice.DeviceName,
		Fingerprint:     fingerprint,
		AgentTCPPort:    19090,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/peer/identity", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(identity)
	})
	mux.HandleFunc("/peer/messages/text", func(w http.ResponseWriter, r *http.Request) {
		var request protocol.TextMessageRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(protocol.AckResponse{RequestID: request.MessageID, Status: "accepted"})
	})
	mux.HandleFunc("/peer/pairings/start", func(w http.ResponseWriter, r *http.Request) {
		var request protocol.PairingStartRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(protocol.PairingStartResponse{
			ProtocolVersion:      discovery.SupportedProtocolVersion,
			Status:               "pending",
			PairingID:            request.PairingID,
			ResponderDeviceID:    stubDevice.DeviceID,
			ResponderDeviceName:  stubDevice.DeviceName,
			ResponderFingerprint: fingerprint,
			ResponderNonce:       "stub-responder-nonce",
		})
	})
	mux.HandleFunc("/peer/pairings/confirm", func(w http.ResponseWriter, r *http.Request) {
		var request protocol.PairingConfirmRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(protocol.PairingConfirmResponse{
			PairingID:       request.PairingID,
			Status:          "confirmed",
			RemoteConfirmed: request.Confirmed,
		})
	})

	server := httptest.NewUnstartedServer(mux)
	server.TLS = security.NewServerTLSConfig(stubCert)
	server.StartTLS()
	t.Cleanup(server.Close)

	return stubPeer{
		addr:        server.Listener.Addr().String(),
		deviceID:    stubDevice.DeviceID,
		fingerprint: fingerprint,
	}
}

func TestRESTMessageSendAndHistory(t *testing.T) {
	setBootTestEnv(t)
	dataDir := t.TempDir()
	t.Setenv("SHAREME_DATA_DIR", dataDir)
	t.Setenv("SHAREME_API_TOKEN", "test-token")
	t.Setenv("SHAREME_API_LISTEN_ADDR", "127.0.0.1:0")

	stub := newStubPeer(t)

	// Preseed the trust row the pairing flow would normally create; sending
	// requires a trusted peer while discovery comes from POST /v1/peers.
	db, err := store.Open(filepath.Join(dataDir, "shareme.db"))
	if err != nil {
		t.Fatalf("open store for trust seed: %v", err)
	}
	if err := db.UpsertTrustedPeer(domain.Peer{
		DeviceID:          stub.deviceID,
		DeviceName:        "stub-peer",
		PinnedFingerprint: stub.fingerprint,
		Trusted:           true,
		UpdatedAt:         time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed trusted peer: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close seed store: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	process, err := compose.Boot(ctx)
	if err != nil {
		t.Fatalf("compose.Boot() error = %v", err)
	}
	t.Cleanup(func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer closeCancel()
		if err := process.Close(closeCtx); err != nil {
			t.Errorf("process.Close() error = %v", err)
		}
	})

	client := newRESTTestClient(t)
	base := "https://" + process.APIAddr()

	added := doRESTRequest(t, client, http.MethodPost, base+"/v1/peers", "test-token", `{"address":"`+stub.addr+`"}`)
	if added.status != http.StatusOK || !strings.Contains(added.body, stub.deviceID) {
		t.Fatalf("expected peer add 200 with stub device, got %d %q", added.status, added.body)
	}

	sent := doRESTRequest(t, client, http.MethodPost, base+"/v1/peers/"+stub.deviceID+"/messages", "test-token", `{"body":"hello rest"}`)
	if sent.status != http.StatusOK {
		t.Fatalf("expected message send 200, got %d %q", sent.status, sent.body)
	}
	var message app.MessageSnapshot
	if err := json.Unmarshal([]byte(sent.body), &message); err != nil {
		t.Fatalf("decode message snapshot: %v", err)
	}
	if message.MessageID == "" || message.ConversationID == "" || message.Body != "hello rest" {
		t.Fatalf("unexpected message snapshot: %#v", message)
	}

	historyURL := base + "/v1/conversations/" + message.ConversationID + "/messages"
	history := doRESTRequest(t, client, http.MethodGet, historyURL, "test-token", "")
	if history.status != http.StatusOK || !strings.Contains(history.body, message.MessageID) || !strings.Contains(history.body, "hello rest") {
		t.Fatalf("expected history to contain the sent message, got %d %q", history.status, history.body)
	}

	deleted := doRESTRequest(t, client, http.MethodDelete, base+"/v1/messages/"+message.MessageID, "test-token", "")
	if deleted.status != http.StatusNoContent {
		t.Fatalf("expected message delete 204, got %d %q", deleted.status, deleted.body)
	}

	after := doRESTRequest(t, client, http.MethodGet, historyURL, "test-token", "")
	if after.status != http.StatusOK || strings.Contains(after.body, message.MessageID) {
		t.Fatalf("expected history to drop the deleted message, got %d %q", after.status, after.body)
	}
}

func TestRESTIdentityAndPairings(t *testing.T) {
	setBootTestEnv(t)
	t.Setenv("SHAREME_API_TOKEN", "test-token")

	stub := newStubPeer(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	process, err := compose.Boot(ctx)
	if err != nil {
		t.Fatalf("compose.Boot() error = %v", err)
	}
	t.Cleanup(func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer closeCancel()
		if err := process.Close(closeCtx); err != nil {
			t.Errorf("process.Close() error = %v", err)
		}
	})

	client := newRESTTestClient(t)
	base := "https://" + process.APIAddr()

	identity := doRESTRequest(t, client, http.MethodGet, base+"/v1/identity", "test-token", "")
	if identity.status != http.StatusOK || !strings.Contains(identity.body, `"deviceId"`) {
		t.Fatalf("expected identity 200 with deviceId, got %d %q", identity.status, identity.body)
	}

	added := doRESTRequest(t, client, http.MethodPost, base+"/v1/peers", "test-token", `{"address":"`+stub.addr+`"}`)
	if added.status != http.StatusOK || !strings.Contains(added.body, stub.deviceID) {
		t.Fatalf("expected peer add 200 with stub device, got %d %q", added.status, added.body)
	}

	invalid := doRESTRequest(t, client, http.MethodPost, base+"/v1/pairings", "test-token", `{"peerDeviceId":""}`)
	if invalid.status != http.StatusBadRequest || invalid.body != `{"error":"invalid_request"}` {
		t.Fatalf("expected empty peer id to be 400 with fixed error body, got %d %q", invalid.status, invalid.body)
	}

	unknownPeer := doRESTRequest(t, client, http.MethodPost, base+"/v1/pairings", "test-token", `{"peerDeviceId":"missing-device"}`)
	if unknownPeer.status != http.StatusInternalServerError || unknownPeer.body != `{"error":"internal_error"}` {
		t.Fatalf("expected unknown peer to be 500 with fixed error body, got %d %q", unknownPeer.status, unknownPeer.body)
	}

	started := doRESTRequest(t, client, http.MethodPost, base+"/v1/pairings", "test-token", `{"peerDeviceId":"`+stub.deviceID+`"}`)
	if started.status != http.StatusOK {
		t.Fatalf("expected pairing start 200, got %d %q", started.status, started.body)
	}
	var pairing app.PairingSnapshot
	if err := json.Unmarshal([]byte(started.body), &pairing); err != nil {
		t.Fatalf("decode pairing snapshot: %v", err)
	}
	if pairing.PairingID == "" || pairing.PeerDeviceID != stub.deviceID || pairing.Status != "pending" {
		t.Fatalf("unexpected pairing snapshot: %#v", pairing)
	}

	missing := doRESTRequest(t, client, http.MethodPost, base+"/v1/pairings/pair-does-not-exist/confirm", "test-token", "")
	if missing.status != http.StatusNotFound || missing.body != `{"error":"not_found"}` {
		t.Fatalf("expected unknown pairing confirm to be 404 with fixed error body, got %d %q", missing.status, missing.body)
	}

	confirmed := doRESTRequest(t, client, http.MethodPost, base+"/v1/pairings/"+pairing.PairingID+"/confirm", "test-token", "")
	if confirmed.status != http.StatusOK {
		t.Fatalf("expected pairing confirm 200, got %d %q", confirmed.status, confirmed.body)
	}
	var confirmedPairing app.PairingSnapshot
	if err := json.Unmarshal([]byte(confirmed.body), &confirmedPairing); err != nil {
		t.Fatalf("decode confirmed pairing snapshot: %v", err)
	}
	if confirmedPairing.Status != "confirmed" || !confirmedPairing.LocalAccepted {
		t.Fatalf("unexpected confirmed pairing snapshot: %#v", confirmedPairing)
	}
}

func TestRESTDisabledDoesNotListen(t *testing.T) {
	setBootTestEnv(t)
	t.Setenv("SHAREME_API_ENABLED", "false")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	process, err := compose.Boot(ctx)
	if err != nil {
		t.Fatalf("compose.Boot() error = %v", err)
	}
	t.Cleanup(func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer closeCancel()
		if err := process.Close(closeCtx); err != nil {
			t.Errorf("process.Close() error = %v", err)
		}
	})

	if addr := process.APIAddr(); addr != "" {
		t.Fatalf("expected no rest api listener when disabled, got %q", addr)
	}
	if process.Config().APIEnabled {
		t.Fatal("expected resolved config to disable the api")
	}
}

type restResponse struct {
	status int
	body   string
}

// newRESTTestClient presents a client certificate because the REST listener
// requires any client certificate and skips chain verification by design.
func newRESTTestClient(t *testing.T) *http.Client {
	t.Helper()
	clientDevice, err := device.EnsureLocalDevice(filepath.Join(t.TempDir(), "rest-client.json"), "rest-test-client")
	if err != nil {
		t.Fatalf("ensure client device: %v", err)
	}
	clientCert, err := security.BuildTLSCertificate(clientDevice)
	if err != nil {
		t.Fatalf("build client certificate: %v", err)
	}
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: security.NewClientTLSConfig(clientCert, ""),
		},
	}
}

func doRESTRequest(t *testing.T, client *http.Client, method string, url string, token string, payload string) restResponse {
	t.Helper()
	var payloadReader io.Reader
	if payload != "" {
		payloadReader = strings.NewReader(payload)
	}
	request, err := http.NewRequest(method, url, payloadReader)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	if payload != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s error = %v", method, url, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	return restResponse{status: response.StatusCode, body: string(body)}
}

func TestComposeBootFailsWhenPeerPortUnavailable(t *testing.T) {
	occupied, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("listen occupied port: %v", err)
	}
	port := occupied.Addr().(*net.TCPAddr).Port

	setBootTestEnv(t)
	t.Setenv("SHAREME_AGENT_TCP_PORT", fmt.Sprintf("%d", port))
	t.Setenv("SHAREME_ACCELERATED_ENABLED", "false")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if _, err := compose.Boot(ctx); err == nil {
		t.Fatal("expected boot to fail when the peer port is unavailable")
	}
	if err := occupied.Close(); err != nil {
		t.Fatalf("close occupied listener: %v", err)
	}
	rebound, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		t.Fatalf("expected failed boot to release listeners, rebind error = %v", err)
	}
	if err := rebound.Close(); err != nil {
		t.Fatalf("close rebound listener: %v", err)
	}
}
