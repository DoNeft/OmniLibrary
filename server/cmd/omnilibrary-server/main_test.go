package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/auth"
	"github.com/DoNeft/OmniLibrary/server/internal/httpapi"
	"github.com/DoNeft/OmniLibrary/server/internal/media"
	"github.com/DoNeft/OmniLibrary/server/internal/store"
	"github.com/DoNeft/OmniLibrary/server/internal/tlsconf"
)

// selfSigned returns a server configuration and a client that trusts only its
// certificate, like the app does once the user has confirmed the fingerprint.
func selfSigned(t *testing.T) (*tls.Config, *http.Client, string) {
	t.Helper()
	cfg, fingerprint, err := tlsconf.SelfSigned(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(cfg.Certificates[0].Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	return cfg, client, fingerprint
}

func TestSetupCodeIsPrintedWhateverTheLogLevel(t *testing.T) {
	var out bytes.Buffer
	announceSetupCode(&out, "ABCD-EFGH-JKLM")
	if !strings.Contains(out.String(), "ABCD-EFGH-JKLM") {
		t.Errorf("output %q lacks the code", out.String())
	}

	out.Reset()
	announceSetupCode(&out, "") // administrator already exists
	if out.Len() != 0 {
		t.Errorf("printed %q although there is nothing to set up", out.String())
	}
}

func TestFingerprintIsPrintedOnlyWhenThereIsOne(t *testing.T) {
	var out bytes.Buffer
	announceFingerprint(&out, "AB:CD")
	if !strings.Contains(out.String(), "AB:CD") {
		t.Errorf("output %q lacks the fingerprint", out.String())
	}

	out.Reset()
	announceFingerprint(&out, "") // public certificate: nothing to confirm
	if out.Len() != 0 {
		t.Errorf("printed %q although there is nothing to confirm", out.String())
	}
}

func TestInfoFingerprintIsTheOneTheServerPresents(t *testing.T) {
	cfg, client, fingerprint := selfSigned(t)
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	accounts, err := auth.New(db)
	if err != nil {
		t.Fatal(err)
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	lib, err := media.New(db, dir, quiet, nil)
	if err != nil {
		t.Fatal(err)
	}
	handler := httpapi.NewHandler(httpapi.Info{Name: "OmniLibrary", Version: "test", Fingerprint: fingerprint}, accounts, lib, quiet)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, ln, cfg, handler) }()
	t.Cleanup(func() { cancel(); <-done })

	resp, err := client.Get("https://" + ln.Addr().String() + "/api/v1/info")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct {
		Fingerprint string `json:"cert_fingerprint"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	presented := tlsconf.Fingerprint(resp.TLS.PeerCertificates[0])
	if body.Fingerprint != presented {
		t.Errorf("/info says %s, but the server presented %s", body.Fingerprint, presented)
	}

	plain, err := http.Get("http://" + ln.Addr().String() + "/api/v1/info")
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Body.Close()
	answer, _ := io.ReadAll(plain.Body)
	if plain.StatusCode != http.StatusBadRequest || strings.Contains(string(answer), "setup_required") {
		t.Errorf("plain HTTP got %d %q: the API must not answer without TLS", plain.StatusCode, answer)
	}
}

func TestServeStopsCleanlyWhenContextIsCancelled(t *testing.T) {
	cfg, client, _ := selfSigned(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, ln, cfg, http.NotFoundHandler()) }()

	resp, err := client.Get("https://" + ln.Addr().String() + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve returned %v after a normal stop", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return after cancel")
	}
}

func TestServeReturnsListenerFailureInsteadOfWaiting(t *testing.T) {
	cfg, _, _ := selfSigned(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln.Close() // the server gets a listener that cannot accept

	done := make(chan error, 1)
	go func() { done <- serve(t.Context(), ln, cfg, http.NotFoundHandler()) }()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected an error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve kept waiting for a signal after the listener failed")
	}
}
