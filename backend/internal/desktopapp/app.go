package desktopapp

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/compose"
	"shareme/backend/internal/config"
	"shareme/backend/internal/desktop"
	"shareme/backend/internal/updater"
)

type DesktopApp struct {
	mu sync.RWMutex

	ctx         context.Context
	startupErr  error
	runtime     desktopProcess
	events      *desktop.EventForwarder
	emitter     desktop.EventEmitter
	bridge      *desktop.Bridge
	quit        func(context.Context)
	openProcess func(context.Context) (desktopProcess, error)
	watching    bool
	uiReadyOnce sync.Once
	uiReadyErr  error

	updaterMu       sync.Mutex
	updaterSvc      *updater.Service
	updaterListener func(updater.Status)
}

type desktopProcess interface {
	Close(ctx context.Context) error
	Errors() <-chan error
	RuntimeService() *appruntime.RuntimeService
	Config() config.AppConfig
	Forwarder() *desktop.EventForwarder
}

type desktopAppDeps struct {
	emitter desktop.EventEmitter
	dialogs desktop.Dialogs
	quit    func(context.Context)
}

func NewDesktopApp() *DesktopApp {
	return newDesktopApp(defaultDesktopDeps())
}

func newDesktopApp(deps desktopAppDeps) *DesktopApp {
	desktopApp := &DesktopApp{
		emitter: deps.emitter,
		quit:    deps.quit,
		openProcess: func(ctx context.Context) (desktopProcess, error) {
			return compose.Boot(ctx)
		},
	}
	desktopApp.bridge = desktop.NewBridge(func() desktop.RuntimeCommands {
		process := desktopApp.process()
		if process == nil {
			return nil
		}
		return process.RuntimeService()
	}, deps.dialogs)
	return desktopApp
}

func (a *DesktopApp) Startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	a.mu.Unlock()

	process, err := a.openProcess(ctx)
	if err != nil {
		a.setStartupErr(err)
		log.Printf("start runtime host: %v", err)
		a.quit(ctx)
		return
	}
	process.Forwarder().SetEmitter(a.emitter)
	process.Forwarder().SetContext(ctx)

	a.mu.Lock()
	a.runtime = process
	a.events = process.Forwarder()
	a.mu.Unlock()

	a.startWatchingRuntimeErrors(ctx)
}

func (a *DesktopApp) Shutdown(ctx context.Context) {
	process := a.process()
	if process == nil {
		return
	}
	if err := process.Close(ctx); err != nil {
		log.Printf("shutdown runtime host: %v", err)
	}
}

// Config returns the booted runtime configuration. It is only meaningful
// after Startup succeeds; before that it returns a zero value.
func (a *DesktopApp) Config() config.AppConfig {
	process := a.process()
	if process == nil {
		return config.AppConfig{}
	}
	return process.Config()
}

func (a *DesktopApp) Bootstrap() (DesktopBootstrapSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return DesktopBootstrapSnapshot{}, err
	}

	snapshot, err := a.bridge.Bootstrap(a.commandContext())
	if err != nil {
		return DesktopBootstrapSnapshot{}, err
	}
	return DesktopBootstrapSnapshot{
		BootstrapSnapshot: snapshot,
		EventSeq:          a.lastEventSeq(),
	}, nil
}

func (a *DesktopApp) StartPairing(peerDeviceID string) (appruntime.PairingSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.PairingSnapshot{}, err
	}
	return a.bridge.StartPairing(a.commandContext(), peerDeviceID)
}

func (a *DesktopApp) ConfirmPairing(pairingID string) (appruntime.PairingSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.PairingSnapshot{}, err
	}
	return a.bridge.ConfirmPairing(a.commandContext(), pairingID)
}

func (a *DesktopApp) AcceptPairing(pairingID string) (appruntime.PairingSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.PairingSnapshot{}, err
	}
	return a.bridge.AcceptPairing(a.commandContext(), pairingID)
}

func (a *DesktopApp) RejectPairing(pairingID string) (appruntime.PairingSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.PairingSnapshot{}, err
	}
	return a.bridge.RejectPairing(a.commandContext(), pairingID)
}

func (a *DesktopApp) AddPeerByAddress(address string) (appruntime.PeerSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.PeerSnapshot{}, err
	}
	return a.bridge.AddPeerByAddress(a.commandContext(), address)
}

func (a *DesktopApp) CreateConversation(peerDeviceID string, name string) (appruntime.ConversationSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.ConversationSnapshot{}, err
	}
	return a.bridge.CreateConversation(a.commandContext(), peerDeviceID, name)
}

func (a *DesktopApp) SetConversationName(conversationID string, name string) (appruntime.ConversationSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.ConversationSnapshot{}, err
	}
	return a.bridge.SetConversationName(a.commandContext(), conversationID, name)
}

func (a *DesktopApp) SendText(conversationID string, body string) (appruntime.MessageSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.MessageSnapshot{}, err
	}
	return a.bridge.SendText(a.commandContext(), conversationID, body)
}

func (a *DesktopApp) SendFile(conversationID string) (appruntime.TransferSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.TransferSnapshot{}, err
	}
	return a.bridge.SendFile(a.commandContext(), conversationID)
}

func (a *DesktopApp) SendFilePath(conversationID string, path string) (appruntime.TransferSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.TransferSnapshot{}, err
	}
	return a.bridge.SendFilePath(a.commandContext(), conversationID, path)
}

func (a *DesktopApp) PickLocalFile() (appruntime.LocalFileSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.LocalFileSnapshot{}, err
	}
	return a.bridge.PickLocalFile(a.commandContext())
}

func (a *DesktopApp) SendAcceleratedFile(conversationID string, localFileID string) (appruntime.TransferSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.TransferSnapshot{}, err
	}
	return a.bridge.SendAcceleratedFile(a.commandContext(), conversationID, localFileID)
}

func (a *DesktopApp) RemoveMessage(messageID string) error {
	if err := a.StartupError(); err != nil {
		return err
	}
	return a.bridge.RemoveMessage(a.commandContext(), messageID)
}

func (a *DesktopApp) RemoveMessages(conversationID string, messageIDs []string) (appruntime.ConversationSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.ConversationSnapshot{}, err
	}
	return a.bridge.RemoveMessages(a.commandContext(), conversationID, messageIDs)
}

func (a *DesktopApp) ListMessageHistory(conversationID string, beforeCursor string) (appruntime.MessageHistoryPageSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.MessageHistoryPageSnapshot{}, err
	}
	return a.bridge.ListMessageHistory(a.commandContext(), conversationID, beforeCursor)
}

func (a *DesktopApp) ListMessageHistoryEndingAt(conversationID string, endingAtCursor string) (appruntime.MessageHistoryPageSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.MessageHistoryPageSnapshot{}, err
	}
	return a.bridge.ListMessageHistoryEndingAt(a.commandContext(), conversationID, endingAtCursor)
}

func (a *DesktopApp) SearchMessages(conversationID string, query string) (appruntime.MessageSearchPageSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.MessageSearchPageSnapshot{}, err
	}
	return a.bridge.SearchMessages(a.commandContext(), conversationID, query)
}

func (a *DesktopApp) DeletePeer(deviceID string) error {
	if err := a.StartupError(); err != nil {
		return err
	}
	return a.bridge.DeletePeer(a.commandContext(), deviceID)
}

func (a *DesktopApp) DeleteConversation(conversationID string) error {
	if err := a.StartupError(); err != nil {
		return err
	}
	return a.bridge.DeleteConversation(a.commandContext(), conversationID)
}

func (a *DesktopApp) SetPeerRemark(deviceID string, remarkName string) (appruntime.PeerSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.PeerSnapshot{}, err
	}
	return a.bridge.SetPeerRemark(a.commandContext(), deviceID, remarkName)
}

func (a *DesktopApp) SetPeerPinned(deviceID string, pinned bool) (appruntime.PeerSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.PeerSnapshot{}, err
	}
	return a.bridge.SetPeerPinned(a.commandContext(), deviceID, pinned)
}

func (a *DesktopApp) MarkConversationRead(conversationID string) (appruntime.ConversationSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.ConversationSnapshot{}, err
	}
	return a.bridge.MarkConversationRead(a.commandContext(), conversationID)
}

func (a *DesktopApp) GetSettings() (appruntime.SettingsSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.SettingsSnapshot{}, err
	}
	return a.bridge.GetSettings()
}

func (a *DesktopApp) UpdateSettings(settings appruntime.SettingsSnapshot) (appruntime.SettingsSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return appruntime.SettingsSnapshot{}, err
	}
	return a.bridge.UpdateSettings(settings)
}

func (a *DesktopApp) ReplayEvents(afterSeq int64) ([]api.Event, error) {
	if err := a.StartupError(); err != nil {
		return nil, err
	}
	events := a.eventForwarder()
	if events == nil {
		return []api.Event{}, nil
	}
	return events.Since(afterSeq), nil
}

func (a *DesktopApp) UiReady() error {
	if err := a.StartupError(); err != nil {
		return err
	}

	cfg := a.Config()
	a.uiReadyOnce.Do(func() {
		a.uiReadyErr = writeUIReadyMarker(uiReadyMarkerPayload{
			ReadyAt:             time.Now().UTC().Format(time.RFC3339Nano),
			AgentTCPPort:        cfg.AgentTCPPort,
			AcceleratedDataPort: cfg.AcceleratedDataPort,
			DiscoveryUDPPort:    cfg.DiscoveryUDPPort,
		})
	})
	return a.uiReadyErr
}

func (a *DesktopApp) StartupError() error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.startupErr
}

func (a *DesktopApp) setStartupErr(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.startupErr = err
}

func (a *DesktopApp) process() desktopProcess {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.runtime
}

func (a *DesktopApp) eventForwarder() *desktop.EventForwarder {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.events
}

type DesktopBootstrapSnapshot struct {
	appruntime.BootstrapSnapshot
	EventSeq int64 `json:"eventSeq"`
}

func (a *DesktopApp) startWatchingRuntimeErrors(ctx context.Context) {
	a.mu.Lock()
	if a.watching {
		a.mu.Unlock()
		return
	}
	a.watching = true
	a.mu.Unlock()

	process := a.process()
	if process == nil {
		return
	}

	go func() {
		select {
		case <-ctx.Done():
			return
		case err := <-process.Errors():
			if err == nil {
				return
			}
			a.setStartupErr(err)
			log.Printf("runtime host async error: %v", err)
			a.quit(ctx)
		}
	}()
}

func (a *DesktopApp) commandContext() context.Context {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func (a *DesktopApp) lastEventSeq() int64 {
	events := a.eventForwarder()
	if events == nil {
		return 0
	}
	return events.LastSeq()
}

type uiReadyMarkerPayload struct {
	ReadyAt             string
	AgentTCPPort        int
	AcceleratedDataPort int
	DiscoveryUDPPort    int
}

func writeUIReadyMarker(payload uiReadyMarkerPayload) error {
	markerPath := strings.TrimSpace(os.Getenv("SHAREME_UI_READY_MARKER"))
	if markerPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(markerPath), 0o755); err != nil {
		return err
	}
	content := strings.Join([]string{
		fmt.Sprintf("readyAt=%s", payload.ReadyAt),
		fmt.Sprintf("agentTcpPort=%d", payload.AgentTCPPort),
		fmt.Sprintf("acceleratedDataPort=%d", payload.AcceleratedDataPort),
		fmt.Sprintf("discoveryUdpPort=%d", payload.DiscoveryUDPPort),
		"",
	}, "\n")
	return os.WriteFile(markerPath, []byte(content), 0o600)
}
