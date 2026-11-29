// Command omnilibrary-server stores and serves the media library.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/httpapi"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on")
	flag.Parse()

	// Plain HTTP on loopback only: TLS arrives with milestone M3.
	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.NewHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("listening on %s", *addr)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
