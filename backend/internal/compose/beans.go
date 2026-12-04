package compose

import (
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"time"

	"shareme/backend/internal/api"
	"shareme/backend/internal/app"
	"shareme/backend/internal/config"
	"shareme/backend/internal/desktop"
	"shareme/backend/internal/device"
	"shareme/backend/internal/discovery"
	"shareme/backend/internal/domain"
	"shareme/backend/internal/localfile"
	"shareme/backend/internal/protocol"
	"shareme/backend/internal/runtime"
	"shareme/backend/internal/security"
	"shareme/backend/internal/session"
	"shareme/backend/internal/store"
	"shareme/backend/internal/transfer"
)

// +at:ioc:Bean
func LoadAppConfig() (config.AppConfig, error) {
	return config.LoadDefault()
}

// +at:ioc:Bean
func NewLogger() *log.Logger {
	return log.Default()
}

// +at:ioc:Bean
func NewClock() func() time.Time {
	return time.Now
}

// +at:ioc:Bean
func NewEventBus() *api.EventBus {
	return api.NewEventBus()
}

// +at:ioc:Bean
func NewEventForwarder(bus *api.EventBus) *desktop.EventForwarder {
	return desktop.NewEventForwarder(bus, nil)
}

// StoreHandle owns the sqlite database and closes it when the application
// closes, replacing the former host-level close.
type StoreHandle struct {
	DB *store.DB
}

func (h *StoreHandle) Stop(context.Context) error {
	if h == nil || h.DB == nil {
		return nil
	}
	return h.DB.Close()
}

// +at:ioc:Bean
func OpenStore(cfg config.AppConfig) (*StoreHandle, error) {
	dbPath := cfg.DatabasePath
	if dbPath == "" {
		dbPath = filepath.Join(cfg.DataDir, "shareme.db")
	}
	db, err := store.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite store: %w", err)
	}
	return &StoreHandle{DB: db}, nil
}

// +at:ioc:Bean
func LoadLocalDevice(cfg config.AppConfig, store *StoreHandle) (domain.LocalDevice, error) {
	localDevice, err := device.EnsureLocalDevice(cfg.IdentityFilePath, cfg.DeviceName)
	if err != nil {
		return domain.LocalDevice{}, fmt.Errorf("ensure local device: %w", err)
	}
	if err := store.DB.SaveLocalDevice(localDevice); err != nil {
		return domain.LocalDevice{}, fmt.Errorf("persist local device: %w", err)
	}
	return localDevice, nil
}

// +at:ioc:Bean
func BuildPeerCertificate(localDevice domain.LocalDevice) (tls.Certificate, error) {
	certificate, err := security.BuildTLSCertificate(localDevice)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("build peer tls certificate: %w", err)
	}
	return certificate, nil
}

// +at:ioc:Bean
func NewDiscoveryRegistry() *discovery.Registry {
	return discovery.NewRegistry()
}

// +at:ioc:Bean
func NewPairingService() *session.Service {
	return session.NewService()
}

// +at:ioc:Bean
func NewLocalFileManager(clock func() time.Time) *localfile.Manager {
	return localfile.NewManager(localfile.NewPicker(), localfile.DefaultLeaseTTL, clock)
}

// +at:ioc:Bean
func NewPeerTransport(certificate tls.Certificate) *protocol.HTTPPeerTransport {
	return protocol.NewHTTPPeerTransport(protocol.HTTPPeerTransportOptions{
		Scheme: "https",
		ClientFactory: func(expectedFingerprint string) *http.Client {
			return protocol.NewPeerHTTPClient(security.NewClientTLSConfig(certificate, expectedFingerprint))
		},
		TransferClientFactory: func(expectedFingerprint string) *http.Client {
			return protocol.NewLANPeerHTTPClient(security.NewClientTLSConfig(certificate, expectedFingerprint))
		},
	})
}

// TransferRegistry wraps transfer.Registry because Registry.Start is a
// telemetry API; the bean analyzer would otherwise read it as a lifecycle hook.
type TransferRegistry struct {
	Registry *transfer.Registry
}

// +at:ioc:Bean
func NewTransferRegistry() *TransferRegistry {
	return &TransferRegistry{Registry: transfer.NewRegistry()}
}

// +at:ioc:Bean
func OpenAcceleratedEndpoint(cfg config.AppConfig) (*runtime.AcceleratedEndpoint, error) {
	return runtime.NewAcceleratedEndpoint(cfg)
}

// +at:ioc:Bean
func NewRuntimeService(
	cfg config.AppConfig,
	store *StoreHandle,
	registry *discovery.Registry,
	pairings *session.Service,
	forwarder *desktop.EventForwarder,
	transport *protocol.HTTPPeerTransport,
	transfers *TransferRegistry,
	files *localfile.Manager,
	accelerated *runtime.AcceleratedEndpoint,
) *app.RuntimeService {
	return app.NewRuntimeService(app.RuntimeDeps{
		Config:              cfg,
		Store:               store.DB,
		Discovery:           registry,
		Pairings:            pairings,
		Events:              forwarder,
		Transport:           transport,
		Transfers:           transfers.Registry,
		LocalFiles:          files,
		AcceleratedSessions: accelerated.Sessions(),
	})
}
