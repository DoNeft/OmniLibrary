package tlsconf

import (
	"crypto/tls"
	"net/http"

	"golang.org/x/crypto/acme/autocert"
)

// Domain serves a Let's Encrypt certificate for domain, obtained and renewed
// by autocert. The handler answers the HTTP-01 challenge and redirects
// everything else to HTTPS: serve it on port 80, never the API.
func Domain(domain, cacheDir string) (*tls.Config, http.Handler) {
	m := &autocert.Manager{
		Prompt: autocert.AcceptTOS,
		// Without this, anyone could point a name at the server and make it
		// spend its Let's Encrypt quota on certificates it should never ask for.
		HostPolicy: autocert.HostWhitelist(domain),
		// Without a cache, every restart asks for a new certificate and the
		// rate limit is reached quickly.
		Cache: autocert.DirCache(cacheDir),
	}
	cfg := m.TLSConfig() // also advertises acme-tls/1, which TLS-ALPN-01 needs
	cfg.MinVersion = tls.VersionTLS12
	return cfg, m.HTTPHandler(nil)
}
