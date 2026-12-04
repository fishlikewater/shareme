package runtime

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"shareme/backend/internal/app"
	"shareme/backend/internal/config"
	"shareme/backend/internal/discovery"
	"shareme/backend/internal/domain"
	"shareme/backend/internal/protocol"
	"shareme/backend/internal/security"
)

// Deps carries the services the bean graph already constructed. The host only
// opens listeners, runs background loops and sequences shutdown.
type Deps struct {
	Registry        *discovery.Registry
	RuntimeService  *app.RuntimeService
	PeerCertificate tls.Certificate
	LocalDevice     domain.LocalDevice
	Accelerated     *AcceleratedEndpoint
}

type Options struct {
	Config config.AppConfig
	Logger *log.Logger
	Events app.EventPublisher
	Deps   Deps
}

func (d Deps) validate() error {
	var missing []string
	if d.Registry == nil {
		missing = append(missing, "discovery registry")
	}
	if d.RuntimeService == nil {
		missing = append(missing, "runtime service")
	}
	if len(d.PeerCertificate.Certificate) == 0 {
		missing = append(missing, "peer certificate")
	}
	if d.LocalDevice.DeviceID == "" {
		missing = append(missing, "local device")
	}
	if len(missing) > 0 {
		return fmt.Errorf("runtime host missing dependencies: %v", missing)
	}
	return nil
}

type Host struct {
	mu sync.Mutex

	cfg    config.AppConfig
	logger *log.Logger
	events app.EventPublisher
	deps   Deps
	errs   chan error

	runCancel func()
	started   bool

	runtimeService  *app.RuntimeService
	discoveryRunner *discovery.Runner
	peerServer      *http.Server
}

func NewHost(opts Options) *Host {
	if opts.Logger == nil {
		opts.Logger = log.Default()
	}
	return &Host{
		cfg:    opts.Config,
		logger: opts.Logger,
		events: opts.Events,
		deps:   opts.Deps,
		errs:   make(chan error, 2),
	}
}

func (h *Host) Start(ctx context.Context) error {
	if err := h.deps.validate(); err != nil {
		return err
	}

	h.mu.Lock()
	if h.started {
		h.mu.Unlock()
		return nil
	}
	runCtx, runCancel := context.WithCancel(ctx)
	h.runCancel = runCancel
	h.started = true
	h.mu.Unlock()

	started := false
	defer func() {
		if !started {
			_ = h.Close(context.Background())
		}
	}()

	if h.deps.Accelerated.Enabled() {
		go func() {
			if err := h.deps.Accelerated.Serve(runCtx); err != nil && !errors.Is(err, net.ErrClosed) {
				h.logger.Printf("accelerated listener stopped with error: %v", err)
				h.reportAsyncError(fmt.Errorf("accelerated listener stopped: %w", err))
			}
		}()
	}

	registry := h.deps.Registry
	runtimeService := h.deps.RuntimeService
	discoveryRunner := discovery.NewRunner(discovery.RunnerOptions{
		ListenAddr:    h.cfg.DiscoveryListenAddr,
		BroadcastAddr: h.cfg.DiscoveryBroadcastAddr,
		Interval:      h.cfg.DiscoveryInterval,
		LocalAnnouncement: discovery.Announcement{
			ProtocolVersion: discovery.SupportedProtocolVersion,
			DeviceID:        h.deps.LocalDevice.DeviceID,
			DeviceName:      h.deps.LocalDevice.DeviceName,
			AgentTCPPort:    h.cfg.AgentTCPPort,
		},
		OnAnnouncement: func(announcement discovery.Announcement, addr string, seenAt time.Time) {
			registry.Upsert(announcement, addr, seenAt)
			h.publishPeerUpdate(runtimeService, announcement.DeviceID)
		},
	})
	if err := discoveryRunner.Start(runCtx); err != nil {
		return fmt.Errorf("start discovery runner: %w", err)
	}
	runtimeService.SetLocalDeviceNameUpdater(discoveryRunner.SetLocalDeviceName)
	h.mu.Lock()
	h.discoveryRunner = discoveryRunner
	h.mu.Unlock()

	peerServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", h.cfg.AgentTCPPort),
		Handler: protocol.NewPeerHTTPServer(runtimeService),
	}
	peerListener, err := net.Listen("tcp", peerServer.Addr)
	if err != nil {
		return fmt.Errorf("listen peer server: %w", err)
	}
	go func() {
		tlsListener := tls.NewListener(peerListener, security.NewServerTLSConfig(h.deps.PeerCertificate))
		if err := peerServer.Serve(tlsListener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			h.logger.Printf("peer server stopped with error: %v", err)
			h.reportAsyncError(fmt.Errorf("peer server stopped: %w", err))
		}
	}()
	go runtimeService.RunHeartbeatLoop(runCtx)

	h.mu.Lock()
	h.runtimeService = runtimeService
	h.peerServer = peerServer
	h.mu.Unlock()

	started = true
	return nil
}

func (h *Host) Close(ctx context.Context) error {
	h.mu.Lock()
	runCancel := h.runCancel
	peerServer := h.peerServer
	discoveryRunner := h.discoveryRunner

	h.runCancel = nil
	h.peerServer = nil
	h.discoveryRunner = nil
	h.runtimeService = nil
	h.started = false
	h.mu.Unlock()

	if runCancel != nil {
		runCancel()
	}

	var errs []error
	if peerServer != nil {
		if err := peerServer.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs = append(errs, err)
		}
	}
	if err := h.deps.Accelerated.Close(); err != nil {
		errs = append(errs, err)
	}
	if discoveryRunner != nil {
		if err := discoveryRunner.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func (h *Host) RuntimeService() *app.RuntimeService {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.runtimeService
}

func (h *Host) Errors() <-chan error {
	return h.errs
}

func (h *Host) publishPeerUpdate(service *app.RuntimeService, deviceID string) {
	if h.events == nil || service == nil {
		return
	}

	snapshot, err := service.Bootstrap()
	if err != nil {
		h.logger.Printf("build bootstrap after discovery update: %v", err)
		return
	}

	for _, peer := range snapshot.Peers {
		if peer.DeviceID == deviceID {
			h.events.Publish("peer.updated", peer)
			h.events.Publish("health.updated", map[string]any{
				"status":        "ok",
				"localAPIReady": false,
				"agentPort":     h.cfg.AgentTCPPort,
				"discovery":     "broadcast-ok",
			})
			return
		}
	}
}

func (h *Host) reportAsyncError(err error) {
	if err == nil {
		return
	}

	select {
	case h.errs <- err:
	default:
	}
}
