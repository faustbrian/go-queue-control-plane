// Package server composes explicit authentication/browser admission and an HTTP
// server lifecycle. New takes a preconfigured listener and handler; Run owns one
// Serve loop and bounded graceful shutdown on cancellation, with force-close
// fallback. It does not supply TLS, supervise workers or shut down borrowed
// application/telemetry/database collaborators.
package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"reflect"
	"time"
)

// ErrInvalidConfiguration reports an invalid listener, handler or timeout bound.
var ErrInvalidConfiguration = errors.New("server: invalid configuration")

const (
	defaultReadHeaderTimeout = 5 * time.Second
	defaultReadTimeout       = 15 * time.Second
	defaultWriteTimeout      = 30 * time.Second
	defaultIdleTimeout       = 60 * time.Second
	defaultShutdownTimeout   = 10 * time.Second
	defaultMaxHeaderBytes    = 1 << 20
)

// Config bounds HTTP admission and graceful shutdown.
type Config struct {
	// ReadHeaderTimeout bounds header reads; zero selects five seconds and
	// negative values fail.
	ReadHeaderTimeout time.Duration
	// ReadTimeout bounds request reads; zero selects fifteen seconds and
	// negative values fail.
	ReadTimeout time.Duration
	// WriteTimeout bounds response writes; zero selects thirty seconds and
	// negative values fail.
	WriteTimeout time.Duration
	// IdleTimeout bounds keep-alive waits; zero selects sixty seconds and
	// negative values fail.
	IdleTimeout time.Duration
	// ShutdownTimeout bounds graceful shutdown after cancellation; zero selects
	// ten seconds before force-close fallback.
	ShutdownTimeout time.Duration
	// MaxHeaderBytes bounds accepted headers; zero selects 1 MiB and negative
	// values fail.
	MaxHeaderBytes int
}

// Server serves one preconfigured listener without supervising other
// processes.
type Server struct {
	listener        net.Listener
	http            *http.Server
	shutdownTimeout time.Duration
}

// New creates a bounded administrative HTTP server.
func New(listener net.Listener, handler http.Handler, config Config) (*Server, error) {
	if nilInterface(listener) || nilInterface(handler) || invalidConfig(config) {
		return nil, ErrInvalidConfiguration
	}
	applyDefaults(&config)

	return &Server{
		listener: listener,
		http: &http.Server{
			Handler:           handler,
			ReadHeaderTimeout: config.ReadHeaderTimeout,
			ReadTimeout:       config.ReadTimeout,
			WriteTimeout:      config.WriteTimeout,
			IdleTimeout:       config.IdleTimeout,
			MaxHeaderBytes:    config.MaxHeaderBytes,
		},
		shutdownTimeout: config.ShutdownTimeout,
	}, nil
}

// Run serves until listener failure or ctx cancellation. Use one nonnil context
// and one Run invocation per Server; zero values and concurrent Run calls are
// unsupported. Cancellation starts a fresh background shutdown budget, then
// force-closes on failure and joins the Serve loop, not arbitrary handler work.
func (server *Server) Run(ctx context.Context) error {
	served := make(chan error, 1)
	go func() {
		err := server.http.Serve(server.listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		served <- err
	}()

	select {
	case err := <-served:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), server.shutdownTimeout) //glippy:ignore-line context/no-background -- graceful shutdown bounded by its configured timeout after the serve context is canceled
		defer cancel()
		shutdownErr := server.http.Shutdown(shutdownCtx)
		if shutdownErr != nil {
			_ = server.http.Close()
		}

		return errors.Join(shutdownErr, <-served)
	}
}

func invalidConfig(config Config) bool {
	return config.ReadHeaderTimeout < 0 || config.ReadTimeout < 0 ||
		config.WriteTimeout < 0 || config.IdleTimeout < 0 ||
		config.ShutdownTimeout < 0 || config.MaxHeaderBytes < 0
}

func applyDefaults(config *Config) {
	if config.ReadHeaderTimeout == 0 {
		config.ReadHeaderTimeout = defaultReadHeaderTimeout
	}
	if config.ReadTimeout == 0 {
		config.ReadTimeout = defaultReadTimeout
	}
	if config.WriteTimeout == 0 {
		config.WriteTimeout = defaultWriteTimeout
	}
	if config.IdleTimeout == 0 {
		config.IdleTimeout = defaultIdleTimeout
	}
	if config.ShutdownTimeout == 0 {
		config.ShutdownTimeout = defaultShutdownTimeout
	}
	if config.MaxHeaderBytes == 0 {
		config.MaxHeaderBytes = defaultMaxHeaderBytes
	}
}

func nilInterface(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)

	return reflected.Kind() == reflect.Pointer && reflected.IsNil()
}
