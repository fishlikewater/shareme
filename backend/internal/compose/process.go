package compose

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"shareme/backend/internal/api"
	"shareme/backend/internal/app"
	"shareme/backend/internal/config"
	"shareme/backend/internal/desktop"
	"shareme/backend/internal/discovery"
	"shareme/backend/internal/domain"
	"shareme/backend/internal/rest"
	"shareme/backend/internal/runtime"
	"shareme/backend/internal/security"

	managed "github.com/longxi-go/ioc/pkg/context"
)

const shutdownTimeout = 5 * time.Second

// Process owns the booted ioc application and the runtime host. Entries see
// only this facade; beans are resolved from the generated plan after Start.
type Process struct {
	mu      sync.Mutex
	started bool

	application *managed.Application
	host        *runtime.Host
	api         *rest.Server
	cfg         config.AppConfig
	logger      *log.Logger
	bus         *api.EventBus
	forwarder   *desktop.EventForwarder
}

func NewProcess() *Process {
	return &Process{}
}

// Boot constructs and starts the ioc application and the runtime host.
func Boot(ctx context.Context) (*Process, error) {
	process := NewProcess()
	if err := process.Start(ctx); err != nil {
		return nil, err
	}
	return process, nil
}

func (p *Process) Start(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.started {
		return nil
	}

	if err := sanitizeProcessEnv(); err != nil {
		return fmt.Errorf("sanitize process environment: %w", err)
	}

	application, err := managed.NewApplicationContext(ctx)
	if err != nil {
		return fmt.Errorf("build ioc application: %w", err)
	}
	if err := application.Start(ctx); err != nil {
		closeApplication(application)
		return fmt.Errorf("start ioc application: %w", err)
	}

	cfg, err := fetchBean[config.AppConfig](ctx, application)
	if err == nil {
		err = p.startHost(ctx, application, cfg)
	}
	if err == nil {
		err = p.startAPI(ctx, application, cfg)
	}
	if err != nil {
		p.closeHostLocked()
		closeApplication(application)
		return err
	}

	p.started = true
	return nil
}

// startAPI loads the bearer token and starts the LAN REST server. It runs
// after the runtime host so a failed API start can release host resources.
func (p *Process) startAPI(ctx context.Context, application *managed.Application, cfg config.AppConfig) error {
	if !cfg.APIEnabled {
		return nil
	}

	token, err := security.LoadOrCreateAPIToken(cfg.DataDir)
	if err != nil {
		return fmt.Errorf("load api token: %w", err)
	}
	certificate, err := fetchBean[tls.Certificate](ctx, application)
	if err != nil {
		return beanError("peer certificate", err)
	}

	apiServer := rest.NewServer(cfg, certificate, token, p.logger)
	if err := apiServer.Start(ctx, application); err != nil {
		return fmt.Errorf("start rest api: %w", err)
	}
	p.api = apiServer
	return nil
}

// closeHostLocked releases a partially started host during Start failure
// handling. The caller must hold p.mu.
func (p *Process) closeHostLocked() {
	host := p.host
	p.host = nil
	if host == nil {
		return
	}
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(context.Background()), shutdownTimeout)
	defer cancel()
	if err := host.Close(closeCtx); err != nil {
		log.Printf("close runtime host after startup failure: %v", err)
	}
}

func (p *Process) startHost(ctx context.Context, application *managed.Application, cfg config.AppConfig) error {
	logger, err := fetchBean[*log.Logger](ctx, application)
	if err != nil {
		return beanError("logger", err)
	}
	bus, err := fetchBean[*api.EventBus](ctx, application)
	if err != nil {
		return beanError("event bus", err)
	}
	forwarder, err := fetchBean[*desktop.EventForwarder](ctx, application)
	if err != nil {
		return beanError("event forwarder", err)
	}
	registry, err := fetchBean[*discovery.Registry](ctx, application)
	if err != nil {
		return beanError("discovery registry", err)
	}
	runtimeService, err := fetchBean[*app.RuntimeService](ctx, application)
	if err != nil {
		return beanError("runtime service", err)
	}
	certificate, err := fetchBean[tls.Certificate](ctx, application)
	if err != nil {
		return beanError("peer certificate", err)
	}
	localDevice, err := fetchBean[domain.LocalDevice](ctx, application)
	if err != nil {
		return beanError("local device", err)
	}
	accelerated, err := fetchBean[*runtime.AcceleratedEndpoint](ctx, application)
	if err != nil {
		return beanError("accelerated endpoint", err)
	}

	forwarder.SetContext(ctx)
	host := runtime.NewHost(runtime.Options{
		Config: cfg,
		Logger: logger,
		Events: forwarder,
		Deps: runtime.Deps{
			Registry:        registry,
			RuntimeService:  runtimeService,
			PeerCertificate: certificate,
			LocalDevice:     localDevice,
			Accelerated:     accelerated,
		},
	})
	if err := host.Start(ctx); err != nil {
		return fmt.Errorf("start runtime host: %w", err)
	}

	p.application = application
	p.host = host
	p.cfg = cfg
	p.logger = logger
	p.bus = bus
	p.forwarder = forwarder
	return nil
}

func (p *Process) Close(ctx context.Context) error {
	p.mu.Lock()
	api := p.api
	host := p.host
	application := p.application
	p.api = nil
	p.host = nil
	p.application = nil
	p.started = false
	p.mu.Unlock()

	if api == nil && host == nil && application == nil {
		return nil
	}

	var errs []error
	if api != nil {
		if err := api.Stop(ctx); err != nil {
			errs = append(errs, fmt.Errorf("stop rest api: %w", err))
		}
	}
	if host != nil {
		if err := host.Close(ctx); err != nil {
			errs = append(errs, fmt.Errorf("close runtime host: %w", err))
		}
	}
	if application != nil {
		if err := application.Close(ctx); err != nil {
			errs = append(errs, fmt.Errorf("close ioc application: %w", err))
		}
	}
	return errors.Join(errs...)
}

func (p *Process) Config() config.AppConfig {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cfg
}

func (p *Process) Logger() *log.Logger {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.logger
}

func (p *Process) Bus() *api.EventBus {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.bus
}

func (p *Process) Forwarder() *desktop.EventForwarder {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.forwarder
}

// APIAddr reports the bound REST listener address, or "" when the API is
// disabled or not started.
func (p *Process) APIAddr() string {
	p.mu.Lock()
	api := p.api
	p.mu.Unlock()
	if api == nil {
		return ""
	}
	return api.Addr()
}

func (p *Process) RuntimeService() *app.RuntimeService {
	p.mu.Lock()
	host := p.host
	p.mu.Unlock()
	if host == nil {
		return nil
	}
	return host.RuntimeService()
}

func (p *Process) Errors() <-chan error {
	p.mu.Lock()
	host := p.host
	p.mu.Unlock()
	if host == nil {
		return nil
	}
	return host.Errors()
}

func fetchBean[T any](ctx context.Context, application *managed.Application) (T, error) {
	return application.GetBean[T](ctx)
}

func beanError(name string, err error) error {
	return fmt.Errorf("resolve bean %s: %w", name, err)
}

func closeApplication(application *managed.Application) {
	if application == nil {
		return
	}
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(context.Background()), shutdownTimeout)
	defer cancel()
	if err := application.Close(closeCtx); err != nil {
		log.Printf("close ioc application after startup failure: %v", err)
	}
}
