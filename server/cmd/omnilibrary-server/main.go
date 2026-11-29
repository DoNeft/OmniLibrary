// Command omnilibrary-server stores and serves the media library.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/auth"
	"github.com/DoNeft/OmniLibrary/server/internal/config"
	"github.com/DoNeft/OmniLibrary/server/internal/httpapi"
	"github.com/DoNeft/OmniLibrary/server/internal/store"
)

// version is set at build time: go build -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	cfg, err := config.Load(os.Args[1:], os.Getenv)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "omnilibrary-server:", err)
		os.Exit(2)
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err = run(ctx, cfg, log)
	stop()
	if err != nil {
		log.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

// run serves until ctx is cancelled. Plain HTTP for now: TLS arrives with M3.
func run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	db, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer db.Close()

	accounts, err := auth.New(db)
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	log.Info("listening", "addr", ln.Addr().String(), "version", version)
	announceSetupCode(os.Stderr, accounts.SetupCode())

	handler := httpapi.NewHandler(httpapi.Info{Name: "OmniLibrary", Version: version}, accounts, log)
	return serve(ctx, ln, httpapi.Logging(log, handler))
}

// announceSetupCode shows the owner the one-time code, the one secret the
// server prints on purpose: there is no other way for them to read it, and it
// stops working once the administrator exists. It goes straight to stderr, not
// through the logger, so that -log-level error cannot hide it.
func announceSetupCode(w io.Writer, code string) {
	if code != "" {
		fmt.Fprintf(w, "first start: enter this code in the app to create the administrator: %s\n", code)
	}
}

// serve answers on ln until ctx is cancelled, then lets requests in flight
// finish. A failure of the listener itself is returned at once.
func serve(ctx context.Context, ln net.Listener, handler http.Handler) error {
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()

	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	grace, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(grace); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
