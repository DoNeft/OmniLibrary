// Package tlsconf builds the TLS configuration of the server: a self-signed
// certificate for private networks, or Let's Encrypt for a public domain.
package tlsconf

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	certFile = "cert.pem"
	keyFile  = "key.pem"
	validity = 10 * 365 * 24 * time.Hour
)

// SelfSigned loads the certificate stored in dir and creates it on first start.
// It returns the TLS configuration and the fingerprint devices pin.
//
// The fingerprint covers the public key, not the certificate: deleting
// cert.pem (to add an address to it, say) issues a new one under the same key
// and every pinned device stays valid. A key that cannot be read is never
// replaced silently, since that would break all of them without a word.
func SelfSigned(dir string) (*tls.Config, string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, "", fmt.Errorf("create TLS folder: %w", err)
	}
	certPath, keyPath := filepath.Join(dir, certFile), filepath.Join(dir, keyFile)

	certPEM, err := readOptional(certPath)
	if err != nil {
		return nil, "", err
	}
	keyPEM, err := readOptional(keyPath)
	if err != nil {
		return nil, "", err
	}
	if keyPEM == nil {
		if certPEM != nil {
			return nil, "", fmt.Errorf("%s has no key: restore %s, or delete the certificate to start over with a new key (devices will have to confirm the new fingerprint)", certPath, keyPath)
		}
		if keyPEM, err = newKey(keyPath); err != nil {
			return nil, "", err
		}
	}
	key, err := parseKey(keyPEM)
	if err != nil {
		return nil, "", fmt.Errorf("read %s: %w", keyPath, err)
	}

	if certPEM != nil {
		leaf, err := parseCertificate(certPEM)
		if err != nil {
			return nil, "", fmt.Errorf("read %s: %w", certPath, err)
		}
		if time.Now().After(leaf.NotAfter) {
			certPEM = nil // same key, so pinned devices do not notice
		}
	}
	if certPEM == nil {
		if certPEM, err = issue(key, time.Now()); err != nil {
			return nil, "", err
		}
		if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
			return nil, "", fmt.Errorf("write certificate: %w", err)
		}
	}

	pair, err := tls.X509KeyPair(certPEM, keyPEM) // also checks that the two match
	if err != nil {
		return nil, "", fmt.Errorf("load %s and %s: %w", certPath, keyPath, err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, "", err
	}
	return &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}, Fingerprint(leaf), nil
}

// Fingerprint is the SHA-256 of the certificate's public key, in uppercase
// hexadecimal separated by colons, the way people compare it by eye.
func Fingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

func readOptional(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return data, nil
}

func newKey(path string) ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate key: %w", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if err := os.WriteFile(path, keyPEM, 0o600); err != nil {
		return nil, fmt.Errorf("write key: %w", err)
	}
	return keyPEM, nil
}

func parseKey(keyPEM []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(keyPEM)
	if block == nil {
		return nil, errors.New("not a PEM file")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("not an ECDSA key")
	}
	return key, nil
}

func parseCertificate(certPEM []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return nil, errors.New("not a PEM file")
	}
	return x509.ParseCertificate(block.Bytes)
}

// issue signs a certificate for the names this machine answers to. Devices pin
// the key, but a player that checks host names (mpv, see the design document)
// needs the address it connects to to be listed.
func issue(key *ecdsa.PrivateKey, now time.Time) ([]byte, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, err
	}
	names, ips := localNames()
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "OmniLibrary"},
		NotBefore:             now.Add(-time.Hour), // tolerate a client clock slightly behind
		NotAfter:              now.Add(validity),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              names,
		IPAddresses:           ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("create certificate: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

func localNames() ([]string, []net.IP) {
	names := []string{"localhost"}
	ips := []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	if host, err := os.Hostname(); err == nil && host != "" {
		names = append(names, host)
	}
	// Best effort: without the interface addresses, the certificate still
	// covers localhost and the host name.
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.IsGlobalUnicast() {
			ips = append(ips, n.IP)
		}
	}
	return names, ips
}
