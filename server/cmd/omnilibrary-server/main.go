// Command omnilibrary-server stores and serves the media library.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/auth"
	"github.com/DoNeft/OmniLibrary/server/internal/config"
	"github.com/DoNeft/OmniLibrary/server/internal/httpapi"
	"github.com/DoNeft/OmniLibrary/server/internal/jobs"
	"github.com/DoNeft/OmniLibrary/server/internal/media"
	"github.com/DoNeft/OmniLibrary/server/internal/store"
	"github.com/DoNeft/OmniLibrary/server/internal/thumbs"
	"github.com/DoNeft/OmniLibrary/server/internal/tlsconf"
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

// run serves over HTTPS until ctx is cancelled. There is no plain-HTTP API:
// the only thing ever answered over HTTP is the Let's Encrypt challenge, in
// domain mode.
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

	var thumbnailer media.Thumbnailer
	if ff, err := thumbs.New(); err != nil {
		log.Warn("no thumbnails until ffmpeg and ffprobe are installed: new media wait for them", "error", err)
	} else {
		thumbnailer = ff
	}
	lib, err := media.New(db, cfg.DataDir, log, thumbnailer)
	if err != nil {
		return err
	}

	tlsCfg, fingerprint, challenge, err := setupTLS(cfg)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	var challengeLn net.Listener
	if challenge != nil {
		if challengeLn, err = net.Listen("tcp", ":80"); err != nil {
			ln.Close()
			return fmt.Errorf("listen for the certificate challenge: %w", err)
		}
	}
	log.Info("listening", "addr", ln.Addr().String(), "version", version, "tls", cfg.TLS)
	announceSetupCode(os.Stderr, accounts.SetupCode())
	announceFingerprint(os.Stderr, fingerprint)

	// Whatever ends run, the workers are stopped and awaited before the
	// database is closed.
	ctx, stop := context.WithCancel(ctx)
	workersDone, purgeDone := make(chan struct{}), make(chan struct{})
	go func() {
		jobs.New(db, log, lib.Handlers()).Run(ctx, max(1, runtime.NumCPU()-1))
		close(workersDone)
	}()
	go func() {
		lib.RunTrashPurge(ctx)
		close(purgeDone)
	}()
	defer func() { stop(); <-workersDone; <-purgeDone }()

	info := httpapi.Info{Name: "OmniLibrary", Version: version, Fingerprint: fingerprint}
	handler := httpapi.Logging(log, httpapi.NewHandler(info, accounts, lib, log))
	if challenge == nil {
		return serve(ctx, ln, tlsCfg, handler)
	}

	// If one server fails, stop the other so that run does not hang on it.
	errs := make(chan error, 2)
	go func() { errs <- serve(ctx, ln, tlsCfg, handler); stop() }()
	go func() { errs <- serve(ctx, challengeLn, nil, challenge); stop() }()
	return errors.Join(<-errs, <-errs)
}

// setupTLS returns the TLS configuration for the chosen mode. In private mode
// it also returns the fingerprint of the self-signed key; in domain mode, the
// handler to serve on port 80 for the certificate challenge.
func setupTLS(cfg config.Config) (tlsCfg *tls.Config, fingerprint string, challenge http.Handler, err error) {
	if cfg.TLS == config.TLSDomain {
		tlsCfg, challenge = tlsconf.Domain(cfg.Domain, filepath.Join(cfg.DataDir, "autocert"))
		return tlsCfg, "", challenge, nil
	}
	tlsCfg, fingerprint, err = tlsconf.SelfSigned(filepath.Join(cfg.DataDir, "tls"))
	return tlsCfg, fingerprint, nil, err
}

// announceFingerprint shows the owner what to compare with the app on the
// first connection. Like the setup code it bypasses the logger, so that
// -log-level error cannot hide it; unlike the code it is public, not secret.
func announceFingerprint(w io.Writer, fingerprint string) {
	if fingerprint != "" {
		fmt.Fprintf(w, "certificate fingerprint (SHA-256 of the public key), to confirm in the app on first connection: %s\n", fingerprint)
	}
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
// finish. A failure of the listener itself is returned at once. A nil tlsCfg
// means plain HTTP.
func serve(ctx context.Context, ln net.Listener, tlsCfg *tls.Config, handler http.Handler) error {
	srv := &http.Server{Handler: handler, TLSConfig: tlsCfg, ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() {
		if tlsCfg == nil {
			failed <- srv.Serve(ln)
		} else {
			failed <- srv.ServeTLS(ln, "", "") // the certificate comes from tlsCfg
		}
	}()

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
