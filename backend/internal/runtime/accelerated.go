package runtime

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"

	"shareme/backend/internal/config"
	"shareme/backend/internal/transfer"
)

// AcceleratedEndpoint owns the accelerated data listener. Beans construct it
// during application start; the host only serves it and reports async errors.
type AcceleratedEndpoint struct {
	mu       sync.Mutex
	listener *transfer.AcceleratedListener
	closed   bool
}

func NewAcceleratedEndpoint(cfg config.AppConfig) (*AcceleratedEndpoint, error) {
	if !cfg.AcceleratedEnabled {
		return &AcceleratedEndpoint{}, nil
	}
	dataListener, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.AcceleratedDataPort))
	if err != nil {
		return nil, fmt.Errorf("listen accelerated data port: %w", err)
	}
	return &AcceleratedEndpoint{listener: transfer.NewAcceleratedListener(dataListener)}, nil
}

func (e *AcceleratedEndpoint) Enabled() bool {
	return e != nil && e.listener != nil
}

// Sessions returns a typed nil when acceleration is disabled, matching the
// value the host used to pass into the runtime service.
func (e *AcceleratedEndpoint) Sessions() *transfer.AcceleratedListener {
	if !e.Enabled() {
		return nil
	}
	return e.listener
}

func (e *AcceleratedEndpoint) Serve(ctx context.Context) error {
	if !e.Enabled() {
		return nil
	}
	return e.listener.Serve(ctx)
}

func (e *AcceleratedEndpoint) Close() error {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.listener == nil {
		e.closed = true
		return nil
	}
	e.closed = true
	if err := e.listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		return err
	}
	return nil
}

// Stop releases the listener when the ioc application closes.
func (e *AcceleratedEndpoint) Stop(context.Context) error {
	return e.Close()
}
