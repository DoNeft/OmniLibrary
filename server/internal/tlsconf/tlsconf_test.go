package tlsconf

import (
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func mustSelfSigned(t *testing.T, dir string) string {
	t.Helper()
	_, fingerprint, err := SelfSigned(dir)
	if err != nil {
		t.Fatal(err)
	}
	return fingerprint
}

func TestSelfSignedKeepsItsFingerprintAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	first := mustSelfSigned(t, dir)
	certBefore, _ := os.ReadFile(filepath.Join(dir, certFile))

	if second := mustSelfSigned(t, dir); second != first {
		t.Errorf("fingerprint changed on restart: %s then %s", first, second)
	}
	if certAfter, _ := os.ReadFile(filepath.Join(dir, certFile)); string(certAfter) != string(certBefore) {
		t.Error("certificate was rewritten on restart")
	}
}

func TestSelfSignedReissuesUnderTheSameKey(t *testing.T) {
	dir := t.TempDir()
	first := mustSelfSigned(t, dir)
	certBefore, _ := os.ReadFile(filepath.Join(dir, certFile))
	if err := os.Remove(filepath.Join(dir, certFile)); err != nil {
		t.Fatal(err)
	}

	if second := mustSelfSigned(t, dir); second != first {
		t.Errorf("pinned devices would break: %s then %s", first, second)
	}
	if certAfter, _ := os.ReadFile(filepath.Join(dir, certFile)); string(certAfter) == string(certBefore) {
		t.Error("certificate was not issued again")
	}
}

func TestSelfSignedReplacesAnExpiredCertificateWithoutChangingTheFingerprint(t *testing.T) {
	dir := t.TempDir()
	first := mustSelfSigned(t, dir)

	// Age the certificate: reissue it with a window that has already closed.
	keyPEM, _ := os.ReadFile(filepath.Join(dir, keyFile))
	key, err := parseKey(keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	old, err := issue(key, time.Now().Add(-2*validity))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, certFile), old, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, second, err := SelfSigned(dir)
	if err != nil {
		t.Fatal(err)
	}
	if second != first {
		t.Errorf("fingerprint changed: %s then %s", first, second)
	}
	leaf, _ := x509.ParseCertificate(cfg.Certificates[0].Certificate[0])
	if time.Now().After(leaf.NotAfter) {
		t.Error("certificate is still expired")
	}
}

func TestSelfSignedNeverReplacesAKeyItCannotUse(t *testing.T) {
	tests := []struct {
		name   string
		damage func(t *testing.T, dir string)
	}{
		{"key missing, certificate present", func(t *testing.T, dir string) {
			os.Remove(filepath.Join(dir, keyFile))
		}},
		{"key unreadable", func(t *testing.T, dir string) {
			os.WriteFile(filepath.Join(dir, keyFile), []byte("garbage"), 0o600)
		}},
		{"certificate unreadable", func(t *testing.T, dir string) {
			os.WriteFile(filepath.Join(dir, certFile), []byte("garbage"), 0o644)
		}},
		{"certificate of another key", func(t *testing.T, dir string) {
			other := t.TempDir()
			mustSelfSigned(t, other)
			data, _ := os.ReadFile(filepath.Join(other, certFile))
			os.WriteFile(filepath.Join(dir, certFile), data, 0o644)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			mustSelfSigned(t, dir)
			tt.damage(t, dir)
			keyBefore, _ := os.ReadFile(filepath.Join(dir, keyFile))

			if _, _, err := SelfSigned(dir); err == nil {
				t.Fatal("expected an error")
			}
			if keyAfter, _ := os.ReadFile(filepath.Join(dir, keyFile)); string(keyAfter) != string(keyBefore) {
				t.Error("key was replaced")
			}
		})
	}
}

func TestSelfSignedCertificateCoversLoopbackAndIsServerOnly(t *testing.T) {
	cfg, _, err := SelfSigned(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(cfg.Certificates[0].Certificate[0])
	if err := leaf.VerifyHostname("localhost"); err != nil {
		t.Error(err)
	}
	if err := leaf.VerifyHostname("127.0.0.1"); err != nil {
		t.Error(err)
	}
	if leaf.IsCA {
		t.Error("the certificate must not be able to sign others")
	}
}

func TestDomainOnlyAnswersForItsOwnName(t *testing.T) {
	cfg, _ := Domain("photos.example.org", t.TempDir())

	_, err := cfg.GetCertificate(&tls.ClientHelloInfo{ServerName: "elsewhere.example.net"})
	if err == nil {
		t.Fatal("a certificate was requested for a foreign name")
	}
	if !slices.Contains(cfg.NextProtos, "acme-tls/1") {
		t.Errorf("TLS-ALPN-01 needs acme-tls/1 in %v", cfg.NextProtos)
	}
}
