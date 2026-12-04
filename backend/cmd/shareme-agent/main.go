package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/compose"
	"shareme/backend/internal/config"
	"shareme/backend/internal/frontendassets"
	"shareme/backend/internal/localui"
)

const shutdownTimeout = 5 * time.Second

type runtimeProcess interface {
	Close(ctx context.Context) error
	Errors() <-chan error
	RuntimeService() *appruntime.RuntimeService
	Bus() *api.EventBus
	Config() config.AppConfig
}

type bootFunc func(context.Context) (runtimeProcess, error)

type localUIHost interface {
	Start(ctx context.Context) error
	Close(ctx context.Context) error
	URL() string
}

type localUIFactory func(process runtimeProcess, logger *log.Logger) localUIHost

func main() {
	logger := log.New(os.Stderr, "", log.LstdFlags)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, logger, bootProcess, newLocalUIHost); err != nil {
		logger.Fatal(err)
	}
}

func bootProcess(ctx context.Context) (runtimeProcess, error) {
	return compose.Boot(ctx)
}

func run(
	ctx context.Context,
	logger *log.Logger,
	boot bootFunc,
	makeLocalUI localUIFactory,
) error {
	process, err := boot(ctx)
	if err != nil {
		return fmt.Errorf("boot runtime process: %w", err)
	}
	defer shutdownProcess(process, logger)

	localUI := makeLocalUI(process, logger)
	if err := localUI.Start(ctx); err != nil {
		return fmt.Errorf("start localhost web ui: %w", err)
	}
	defer shutdownLocalUI(localUI, logger)

	cfg := process.Config()
	logger.Printf(
		"shareme-agent running: device=%s dataDir=%s tcp=%d discovery=%d accelerated=%d web=%s",
		cfg.DeviceName,
		cfg.DataDir,
		cfg.AgentTCPPort,
		cfg.DiscoveryUDPPort,
		cfg.AcceleratedDataPort,
		localUI.URL(),
	)

	select {
	case <-ctx.Done():
		return nil
	case err := <-process.Errors():
		if err == nil {
			return nil
		}
		return fmt.Errorf("runtime host async error: %w", err)
	}
}

func shutdownProcess(process runtimeProcess, logger *log.Logger) {
	if process == nil {
		return
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := process.Close(shutdownCtx); err != nil && logger != nil {
		logger.Printf("shutdown runtime process: %v", err)
	}
}

func shutdownLocalUI(host localUIHost, logger *log.Logger) {
	if host == nil {
		return
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := host.Close(shutdownCtx); err != nil && logger != nil {
		logger.Printf("shutdown localhost web ui: %v", err)
	}
}

func newLocalUIHost(process runtimeProcess, logger *log.Logger) localUIHost {
	assets, err := frontendassets.Select(embeddedFrontendAssets)
	if err != nil {
		return failedLocalUIHost{err: err}
	}

	return localui.NewHost(localui.HostOptions{
		Config: process.Config(),
		Logger: logger,
		Assets: assets,
		ResolveRuntime: func() localui.RuntimeCommands {
			return process.RuntimeService()
		},
		Bus: process.Bus(),
	})
}

type failedLocalUIHost struct {
	err error
}

func (h failedLocalUIHost) Start(context.Context) error { return h.err }

func (failedLocalUIHost) Close(context.Context) error { return nil }

func (failedLocalUIHost) URL() string { return "" }
