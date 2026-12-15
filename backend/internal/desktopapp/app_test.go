package desktopapp

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/config"
	"shareme/backend/internal/desktop"
)

type fakeDesktopProcess struct {
	closeErr     error
	runtimeSvc   *appruntime.RuntimeService
	cfg          config.AppConfig
	errorsStream chan error
	forwarder    *desktop.EventForwarder
	closeCalls   int
}

func (p *fakeDesktopProcess) Close(context.Context) error {
	p.closeCalls++
	return p.closeErr
}

func (p *fakeDesktopProcess) Errors() <-chan error {
	return p.errorsStream
}

func (p *fakeDesktopProcess) RuntimeService() *appruntime.RuntimeService {
	return p.runtimeSvc
}

func (p *fakeDesktopProcess) Config() config.AppConfig {
	return p.cfg
}

func (p *fakeDesktopProcess) Forwarder() *desktop.EventForwarder {
	return p.forwarder
}

func TestDesktopAppStartupQuitsWhenRuntimeReportsAsyncError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	process := &fakeDesktopProcess{
		errorsStream: make(chan error, 1),
		forwarder:    desktop.NewEventForwarder(nil, nil),
	}
	quitCalled := make(chan struct{}, 1)
	app := newDesktopApp(desktopAppDeps{
		quit: func(context.Context) {
			quitCalled <- struct{}{}
		},
	})
	app.openProcess = func(context.Context) (desktopProcess, error) {
		return process, nil
	}

	app.Startup(ctx)
	process.errorsStream <- errors.New("peer server stopped")

	select {
	case <-quitCalled:
	case <-time.After(time.Second):
		t.Fatal("expected desktop app to quit after async runtime host error")
	}

	if err := app.StartupError(); err == nil {
		t.Fatal("expected startup error to be recorded after async runtime host error")
	}
}

func TestDesktopAppStartupQuitsWhenBootFails(t *testing.T) {
	bootErr := errors.New("boot failed")
	quitCalled := make(chan struct{}, 1)
	app := newDesktopApp(desktopAppDeps{
		quit: func(context.Context) {
			quitCalled <- struct{}{}
		},
	})
	app.openProcess = func(context.Context) (desktopProcess, error) {
		return nil, bootErr
	}

	app.Startup(context.Background())

	select {
	case <-quitCalled:
	case <-time.After(time.Second):
		t.Fatal("expected desktop app to quit after boot failure")
	}
	if err := app.StartupError(); !errors.Is(err, bootErr) {
		t.Fatalf("expected startup error %v, got %v", bootErr, err)
	}

	app.Shutdown(context.Background())
	if got := app.Config(); got != (config.AppConfig{}) {
		t.Fatalf("expected zero config after boot failure, got %#v", got)
	}
}

func TestDesktopAppShutdownClosesBootedProcess(t *testing.T) {
	process := &fakeDesktopProcess{
		errorsStream: make(chan error),
		forwarder:    desktop.NewEventForwarder(nil, nil),
	}
	app := newDesktopApp(desktopAppDeps{quit: func(context.Context) {}})
	app.openProcess = func(context.Context) (desktopProcess, error) {
		return process, nil
	}

	app.Startup(context.Background())
	app.Shutdown(context.Background())

	if process.closeCalls != 1 {
		t.Fatalf("expected process.Close to be called once, got %d", process.closeCalls)
	}
}

type recordingDialogs struct {
	calls int
}

func (d *recordingDialogs) OpenFile(context.Context) (string, error) {
	d.calls++
	return "", errors.New("dialog used")
}

func TestNewDesktopAppUsesInjectedDependencies(t *testing.T) {
	var emitted []string
	dialogs := &recordingDialogs{}
	quitCalls := 0

	app := newDesktopApp(desktopAppDeps{
		emitter: desktop.EventEmitterFunc(func(_ context.Context, eventName string, payload ...any) {
			emitted = append(emitted, eventName)
		}),
		dialogs: dialogs,
		quit: func(context.Context) {
			quitCalls++
		},
	})

	// The bean graph attaches the real forwarder during Startup; mirror that
	// hand-off here to assert the injected emitter receives forwarded events.
	forwarder := desktop.NewEventForwarder(nil, nil)
	process := &fakeDesktopProcess{
		errorsStream: make(chan error),
		forwarder:    forwarder,
	}
	app.openProcess = func(context.Context) (desktopProcess, error) {
		return process, nil
	}
	app.Startup(context.Background())

	forwarder.Publish("peer.updated", map[string]any{"peerDeviceId": "peer-1"})
	if len(emitted) != 1 || emitted[0] != desktop.EventName {
		t.Fatalf("expected injected emitter to receive %q, got %#v", desktop.EventName, emitted)
	}

	if _, err := app.bridge.SendFile(context.Background(), "conv-1"); err == nil {
		t.Fatal("expected SendFile to fail without an available runtime service")
	}
	if dialogs.calls != 1 {
		t.Fatalf("expected injected dialogs to be used, got %d calls", dialogs.calls)
	}

	app.quit(context.Background())
	if quitCalls != 1 {
		t.Fatalf("expected injected quit to be called once, got %d", quitCalls)
	}
}

func TestDesktopAppBootstrapKeepsEventSeqCompatibility(t *testing.T) {
	forwarder := desktop.NewEventForwarder(api.NewEventBus(), nil)
	forwarder.Publish("peer.updated", map[string]any{"peerDeviceId": "peer-1"})

	app := &DesktopApp{
		events: forwarder,
		bridge: desktop.NewBridge(func() desktop.RuntimeCommands {
			return &desktopBridgeRuntimeStub{
				bootstrap: appruntime.BootstrapSnapshot{LocalDeviceName: "office-pc"},
			}
		}, nil),
	}

	snapshot, err := app.Bootstrap()
	if err != nil {
		t.Fatalf("Bootstrap() error = %v", err)
	}
	if snapshot.LocalDeviceName != "office-pc" {
		t.Fatalf("unexpected bootstrap snapshot: %#v", snapshot)
	}
	if snapshot.EventSeq != 1 {
		t.Fatalf("expected EventSeq to reflect forwarded desktop events, got %d", snapshot.EventSeq)
	}
}

func TestDesktopAppReplayEventsReturnsBacklogAfterSeq(t *testing.T) {
	bus := api.NewEventBus()
	forwarder := desktop.NewEventForwarder(bus, nil)
	forwarder.Publish("peer.updated", map[string]any{"peerDeviceId": "peer-1"})
	forwarder.Publish("transfer.updated", map[string]any{"transferId": "tx-1"})

	app := &DesktopApp{
		events: forwarder,
	}

	events, err := app.ReplayEvents(1)
	if err != nil {
		t.Fatalf("ReplayEvents() error = %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 replayed event, got %d", len(events))
	}
	if events[0].EventSeq != 2 || events[0].Kind != "transfer.updated" {
		t.Fatalf("unexpected replayed event: %#v", events[0])
	}
}

func TestDesktopAppUiReadyWritesMarkerWhenConfigured(t *testing.T) {
	markerPath := filepath.Join(t.TempDir(), "ui-ready", "marker.txt")
	t.Setenv("SHAREME_UI_READY_MARKER", markerPath)

	app := &DesktopApp{
		runtime: &fakeDesktopProcess{
			cfg: config.AppConfig{
				AgentTCPPort:        52350,
				AcceleratedDataPort: 52351,
				DiscoveryUDPPort:    52352,
			},
		},
	}
	if err := app.UiReady(); err != nil {
		t.Fatalf("UiReady() error = %v", err)
	}
	if err := app.UiReady(); err != nil {
		t.Fatalf("UiReady() second call error = %v", err)
	}

	content, err := os.ReadFile(markerPath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	marker := string(content)
	if !strings.Contains(marker, "readyAt=") {
		t.Fatalf("expected readyAt marker, got %q", marker)
	}
	if !strings.Contains(marker, "agentTcpPort=52350") {
		t.Fatalf("expected agent port marker, got %q", marker)
	}
	if !strings.Contains(marker, "acceleratedDataPort=52351") {
		t.Fatalf("expected accelerated port marker, got %q", marker)
	}
	if !strings.Contains(marker, "discoveryUdpPort=52352") {
		t.Fatalf("expected discovery port marker, got %q", marker)
	}
}

type desktopBridgeRuntimeStub struct {
	bootstrap appruntime.BootstrapSnapshot
}

func (s *desktopBridgeRuntimeStub) Bootstrap() (appruntime.BootstrapSnapshot, error) {
	return s.bootstrap, nil
}

func (s *desktopBridgeRuntimeStub) StartPairing(context.Context, string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) ConfirmPairing(context.Context, string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) AcceptPairing(context.Context, string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) RejectPairing(context.Context, string) (appruntime.PairingSnapshot, error) {
	return appruntime.PairingSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) AddPeerByAddress(context.Context, string) (appruntime.PeerSnapshot, error) {
	return appruntime.PeerSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) CreateConversation(context.Context, string, string) (appruntime.ConversationSnapshot, error) {
	return appruntime.ConversationSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) SetConversationName(context.Context, string, string) (appruntime.ConversationSnapshot, error) {
	return appruntime.ConversationSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) SendTextMessage(context.Context, string, string) (appruntime.MessageSnapshot, error) {
	return appruntime.MessageSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) SendFile(context.Context, string, string, int64, io.Reader, string) (appruntime.TransferSnapshot, error) {
	return appruntime.TransferSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) RegisterLocalFile(context.Context, string) (appruntime.LocalFileSnapshot, error) {
	return appruntime.LocalFileSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) PickLocalFile(context.Context) (appruntime.LocalFileSnapshot, error) {
	return appruntime.LocalFileSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) SendAcceleratedFile(context.Context, string, string) (appruntime.TransferSnapshot, error) {
	return appruntime.TransferSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) ListMessageHistory(context.Context, string, string) (appruntime.MessageHistoryPageSnapshot, error) {
	return appruntime.MessageHistoryPageSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) ListMessageHistoryEndingAt(context.Context, string, string) (appruntime.MessageHistoryPageSnapshot, error) {
	return appruntime.MessageHistoryPageSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) SearchMessages(context.Context, string, string) (appruntime.MessageSearchPageSnapshot, error) {
	return appruntime.MessageSearchPageSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) DeletePeer(context.Context, string) error {
	return nil
}

func (s *desktopBridgeRuntimeStub) DeleteConversation(context.Context, string) error {
	return nil
}

func (s *desktopBridgeRuntimeStub) SetPeerRemark(context.Context, string, string) (appruntime.PeerSnapshot, error) {
	return appruntime.PeerSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) SetPeerPinned(context.Context, string, bool) (appruntime.PeerSnapshot, error) {
	return appruntime.PeerSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) MarkConversationRead(context.Context, string) (appruntime.ConversationSnapshot, error) {
	return appruntime.ConversationSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) RemoveMessage(context.Context, string) error {
	return nil
}

func (s *desktopBridgeRuntimeStub) RemoveMessages(context.Context, string, []string) (appruntime.ConversationSnapshot, error) {
	return appruntime.ConversationSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) GetSettings() (appruntime.SettingsSnapshot, error) {
	return appruntime.SettingsSnapshot{}, nil
}

func (s *desktopBridgeRuntimeStub) UpdateSettings(appruntime.SettingsSnapshot) (appruntime.SettingsSnapshot, error) {
	return appruntime.SettingsSnapshot{}, nil
}

func TestDesktopAppManagementBindingsRejectAfterStartupError(t *testing.T) {
	startupErr := errors.New("boot failed")
	app := &DesktopApp{
		startupErr: startupErr,
		bridge: desktop.NewBridge(func() desktop.RuntimeCommands {
			return &desktopBridgeRuntimeStub{}
		}, nil),
	}

	if err := app.DeletePeer("peer-1"); !errors.Is(err, startupErr) {
		t.Fatalf("expected DeletePeer() startup error, got %v", err)
	}
	if err := app.DeleteConversation("conv-1"); !errors.Is(err, startupErr) {
		t.Fatalf("expected DeleteConversation() startup error, got %v", err)
	}
	if _, err := app.SetPeerRemark("peer-1", "老板"); !errors.Is(err, startupErr) {
		t.Fatalf("expected SetPeerRemark() startup error, got %v", err)
	}
	if _, err := app.SetPeerPinned("peer-1", true); !errors.Is(err, startupErr) {
		t.Fatalf("expected SetPeerPinned() startup error, got %v", err)
	}
	if _, err := app.MarkConversationRead("conv-1"); !errors.Is(err, startupErr) {
		t.Fatalf("expected MarkConversationRead() startup error, got %v", err)
	}
	if _, err := app.SearchMessages("conv-1", "hello"); !errors.Is(err, startupErr) {
		t.Fatalf("expected SearchMessages() startup error, got %v", err)
	}
	if _, err := app.ListMessageHistoryEndingAt("conv-1", "cursor-2"); !errors.Is(err, startupErr) {
		t.Fatalf("expected ListMessageHistoryEndingAt() startup error, got %v", err)
	}
	if _, err := app.CreateConversation("peer-1", "项目讨论"); !errors.Is(err, startupErr) {
		t.Fatalf("expected CreateConversation() startup error, got %v", err)
	}
	if _, err := app.SetConversationName("conv-1", "改名"); !errors.Is(err, startupErr) {
		t.Fatalf("expected SetConversationName() startup error, got %v", err)
	}
	if _, err := app.RemoveMessages("conv-1", []string{"msg-1"}); !errors.Is(err, startupErr) {
		t.Fatalf("expected RemoveMessages() startup error, got %v", err)
	}
	if _, err := app.AcceptPairing("pair-1"); !errors.Is(err, startupErr) {
		t.Fatalf("expected AcceptPairing() startup error, got %v", err)
	}
	if _, err := app.RejectPairing("pair-1"); !errors.Is(err, startupErr) {
		t.Fatalf("expected RejectPairing() startup error, got %v", err)
	}
	if _, err := app.AddPeerByAddress("192.168.1.30:19090"); !errors.Is(err, startupErr) {
		t.Fatalf("expected AddPeerByAddress() startup error, got %v", err)
	}
	if _, err := app.GetSettings(); !errors.Is(err, startupErr) {
		t.Fatalf("expected GetSettings() startup error, got %v", err)
	}
	if _, err := app.UpdateSettings(appruntime.SettingsSnapshot{DeviceName: "新名字"}); !errors.Is(err, startupErr) {
		t.Fatalf("expected UpdateSettings() startup error, got %v", err)
	}
}

type desktopBridgeRecordingStub struct {
	desktopBridgeRuntimeStub
	gotAddress string
	gotPairing string
	peer       appruntime.PeerSnapshot
	pairing    appruntime.PairingSnapshot
	err        error
}

func (s *desktopBridgeRecordingStub) AddPeerByAddress(_ context.Context, address string) (appruntime.PeerSnapshot, error) {
	s.gotAddress = address
	return s.peer, s.err
}

func (s *desktopBridgeRecordingStub) AcceptPairing(_ context.Context, pairingID string) (appruntime.PairingSnapshot, error) {
	s.gotPairing = pairingID
	return s.pairing, s.err
}

func (s *desktopBridgeRecordingStub) RejectPairing(_ context.Context, pairingID string) (appruntime.PairingSnapshot, error) {
	s.gotPairing = pairingID
	return s.pairing, s.err
}

func TestDesktopAppDeviceBindingsPassThrough(t *testing.T) {
	stub := &desktopBridgeRecordingStub{
		peer:    appruntime.PeerSnapshot{DeviceID: "peer-9", DeviceName: "手动设备", LastKnownAddr: "192.168.1.30:19090"},
		pairing: appruntime.PairingSnapshot{PairingID: "pair-1", Status: "pending"},
	}
	app := &DesktopApp{
		bridge: desktop.NewBridge(func() desktop.RuntimeCommands { return stub }, nil),
	}

	peer, err := app.AddPeerByAddress("192.168.1.30:19090")
	if err != nil || stub.gotAddress != "192.168.1.30:19090" || peer.DeviceID != "peer-9" {
		t.Fatalf("AddPeerByAddress pass-through failed: peer=%+v addr=%q err=%v", peer, stub.gotAddress, err)
	}
	accepted, err := app.AcceptPairing("pair-1")
	if err != nil || stub.gotPairing != "pair-1" || accepted.Status != "pending" {
		t.Fatalf("AcceptPairing pass-through failed: %+v err=%v", accepted, err)
	}
	rejected, err := app.RejectPairing("pair-1")
	if err != nil || rejected.PairingID != "pair-1" {
		t.Fatalf("RejectPairing pass-through failed: %+v err=%v", rejected, err)
	}

	commandErr := errors.New("无法连接该地址: timeout")
	stub.err = commandErr
	if _, err := app.AddPeerByAddress("10.0.0.1"); !errors.Is(err, commandErr) {
		t.Fatalf("expected AddPeerByAddress error propagation, got %v", err)
	}
	if _, err := app.AcceptPairing("pair-2"); !errors.Is(err, commandErr) {
		t.Fatalf("expected AcceptPairing error propagation, got %v", err)
	}
	if _, err := app.RejectPairing("pair-2"); !errors.Is(err, commandErr) {
		t.Fatalf("expected RejectPairing error propagation, got %v", err)
	}
}
