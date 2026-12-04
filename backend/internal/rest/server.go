package rest

import (
	"context"
	"crypto/tls"
	"errors"
	"log"
	"net"
	"net/http"
	"sync"

	"shareme/backend/internal/config"
	"shareme/backend/internal/security"

	"github.com/gin-gonic/gin"
	router "github.com/longxi-go/ioc/adaptors/gin/pkg/router"
	managed "github.com/longxi-go/ioc/pkg/context"
)

// Server owns the HTTPS listener, gin engine and bearer authentication for
// the LAN REST API.
type Server struct {
	cfg    config.AppConfig
	cert   tls.Certificate
	token  string
	logger *log.Logger

	mu         sync.Mutex
	httpServer *http.Server
	listener   net.Listener
}

func NewServer(cfg config.AppConfig, cert tls.Certificate, token string, logger *log.Logger) *Server {
	return &Server{cfg: cfg, cert: cert, token: token, logger: logger}
}

// Start registers the generated package routes and serves HTTPS. The ioc
// application must be running because route registration resolves beans.
func (s *Server) Start(ctx context.Context, application *managed.Application) error {
	if !s.cfg.APIEnabled {
		return nil
	}

	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.Use(gin.Recovery(), s.authMiddleware(), s.errorLogMiddleware())
	if err := router.Register(ctx, engine, application, IOCGinPackageRoutes()...); err != nil {
		return err
	}

	listener, err := net.Listen("tcp", s.cfg.APIListenAddr)
	if err != nil {
		return err
	}
	httpServer := &http.Server{Handler: engine}

	s.mu.Lock()
	s.httpServer = httpServer
	s.listener = listener
	s.mu.Unlock()

	if s.logger != nil {
		s.logger.Printf("rest api listening on https://%s", listener.Addr().String())
	}
	go func() {
		err := httpServer.Serve(tls.NewListener(listener, security.NewServerTLSConfig(s.cert)))
		if err != nil && !errors.Is(err, http.ErrServerClosed) && s.logger != nil {
			s.logger.Printf("rest api serve: %v", err)
		}
	}()
	return nil
}

func (s *Server) Addr() string {
	s.mu.Lock()
	listener := s.listener
	s.mu.Unlock()
	if listener == nil {
		return ""
	}
	return listener.Addr().String()
}

func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	httpServer := s.httpServer
	s.httpServer = nil
	s.listener = nil
	s.mu.Unlock()
	if httpServer == nil {
		return nil
	}
	return httpServer.Shutdown(ctx)
}

// errorLogMiddleware records response error details server-side without
// exposing them in the fixed response bodies.
func (s *Server) errorLogMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if s.logger == nil {
			return
		}
		for _, err := range c.Errors {
			s.logger.Printf("rest %s %s: %v", c.Request.Method, c.Request.URL.Path, err.Err)
		}
	}
}
