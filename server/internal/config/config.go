// Package config resolves the server settings from options, environment and file.
package config

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// The two ways to reach the server, see the design document (section 9).
const (
	TLSPrivate = "private" // self-signed certificate, pinned by the app
	TLSDomain  = "domain"  // Let's Encrypt certificate for Domain
)

// Config holds the settings the server needs to start.
type Config struct {
	Addr     string
	DataDir  string
	LogLevel slog.Level
	TLS      string
	Domain   string
}

// values is one source of settings; an empty field means "not set".
type values struct {
	Addr     string `json:"addr"`
	DataDir  string `json:"data_dir"`
	LogLevel string `json:"log_level"`
	TLS      string `json:"tls"`
	Domain   string `json:"domain"`
}

func (v *values) override(o values) {
	if o.Addr != "" {
		v.Addr = o.Addr
	}
	if o.DataDir != "" {
		v.DataDir = o.DataDir
	}
	if o.LogLevel != "" {
		v.LogLevel = o.LogLevel
	}
	if o.TLS != "" {
		v.TLS = o.TLS
	}
	if o.Domain != "" {
		v.Domain = o.Domain
	}
}

// Load merges the sources, from the weakest to the strongest: defaults,
// config file, OMNILIBRARY_* variables, command-line options.
func Load(args []string, getenv func(string) string) (Config, error) {
	var fromFlags values
	var path string
	fs := flag.NewFlagSet("omnilibrary-server", flag.ContinueOnError)
	fs.StringVar(&path, "config", "", "JSON config file (env OMNILIBRARY_CONFIG)")
	fs.StringVar(&fromFlags.Addr, "addr", "", "address to listen on (env OMNILIBRARY_ADDR, default 127.0.0.1:8080, or :443 with -tls domain)")
	fs.StringVar(&fromFlags.DataDir, "data", "", "folder for the database and files (env OMNILIBRARY_DATA, default data)")
	fs.StringVar(&fromFlags.LogLevel, "log-level", "", "debug, info, warn or error (env OMNILIBRARY_LOG_LEVEL, default info)")
	fs.StringVar(&fromFlags.TLS, "tls", "", "private (self-signed) or domain (Let's Encrypt) (env OMNILIBRARY_TLS, default private)")
	fs.StringVar(&fromFlags.Domain, "domain", "", "name to get a certificate for, with -tls domain; ports 80 and 443 must be reachable (env OMNILIBRARY_DOMAIN)")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if path == "" {
		path = getenv("OMNILIBRARY_CONFIG")
	}

	v := values{DataDir: "data", LogLevel: "info", TLS: TLSPrivate}
	if path != "" {
		fromFile, err := readFile(path)
		if err != nil {
			return Config{}, err
		}
		v.override(fromFile)
	}
	v.override(values{
		Addr:     getenv("OMNILIBRARY_ADDR"),
		DataDir:  getenv("OMNILIBRARY_DATA"),
		LogLevel: getenv("OMNILIBRARY_LOG_LEVEL"),
		TLS:      getenv("OMNILIBRARY_TLS"),
		Domain:   getenv("OMNILIBRARY_DOMAIN"),
	})
	v.override(fromFlags)

	var level slog.Level
	if err := level.UnmarshalText([]byte(v.LogLevel)); err != nil {
		return Config{}, fmt.Errorf("log level %q: %w", v.LogLevel, err)
	}
	if err := checkTLS(v.TLS, v.Domain); err != nil {
		return Config{}, err
	}
	if v.Addr == "" { // the default depends on the mode, so it is set once the mode is known
		v.Addr = "127.0.0.1:8080"
		if v.TLS == TLSDomain {
			v.Addr = ":443"
		}
	}
	return Config{Addr: v.Addr, DataDir: v.DataDir, LogLevel: level, TLS: v.TLS, Domain: v.Domain}, nil
}

// checkTLS refuses the combinations that would otherwise start a server
// quietly doing something else than what was asked.
func checkTLS(mode, domain string) error {
	switch mode {
	case TLSPrivate:
		if domain != "" {
			return errors.New("domain is only used with tls \"domain\"")
		}
	case TLSDomain:
		if domain == "" {
			return errors.New("tls \"domain\" needs a domain")
		}
		if strings.ContainsAny(domain, "/: ") { // a URL or host:port would never match a certificate request
			return fmt.Errorf("domain %q must be a bare host name", domain)
		}
	default:
		return fmt.Errorf("tls %q: expected %q or %q", mode, TLSPrivate, TLSDomain)
	}
	return nil
}

func readFile(path string) (values, error) {
	f, err := os.Open(path)
	if err != nil {
		return values{}, fmt.Errorf("open config file: %w", err)
	}
	defer f.Close()

	var v values
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields() // a typo in a key must not be silently ignored
	if err := dec.Decode(&v); err != nil {
		return values{}, fmt.Errorf("read config file %s: %w", path, err)
	}
	return v, nil
}
