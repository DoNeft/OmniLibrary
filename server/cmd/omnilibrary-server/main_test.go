package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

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

func TestServeStopsCleanlyWhenContextIsCancelled(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, ln, http.NotFoundHandler()) }()

	resp, err := http.Get("http://" + ln.Addr().String() + "/")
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
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln.Close() // the server gets a listener that cannot accept

	done := make(chan error, 1)
	go func() { done <- serve(t.Context(), ln, http.NotFoundHandler()) }()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected an error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve kept waiting for a signal after the listener failed")
	}
}
