// Command api starts the KAGE HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/PIYUSH-NEXTGEN/KAGE/backend/go-api/internal/config"
	"github.com/PIYUSH-NEXTGEN/KAGE/backend/go-api/internal/httpapi"
)

const (
	// Slow-header protection: a client must send request headers quickly.
	readHeaderTimeout = 5 * time.Second
	// Upper bound for reading a full request and writing a full response.
	readTimeout  = 15 * time.Second
	writeTimeout = 15 * time.Second
	// Keep idle connections open briefly for reuse.
	idleTimeout = 60 * time.Second
)

func main() {
	if err := run(); err != nil {
		// Config and listen errors contain variable names or addresses only,
		// never submitted text or secrets.
		fmt.Fprintln(os.Stderr, "api failed:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	api := httpapi.New(cfg, logger)

	server := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           api.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.Serve(listener)
	}()

	logger.Info("server_started",
		slog.Int("port", cfg.Port),
		slog.String("env", cfg.Env),
	)

	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	// Stop reporting ready first, then stop accepting connections and wait for
	// in-flight requests until the shutdown timeout.
	api.SetReady(false)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		_ = server.Close()
		return fmt.Errorf("shutdown: %w", err)
	}
	logger.Info("server_stopped")
	return nil
}
