package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadPrecedence(t *testing.T) {
	file := writeConfigFile(t, `{"addr":"file:1","data_dir":"file-data","log_level":"warn"}`)

	tests := []struct {
		name string
		args []string
		env  map[string]string
		want Config
	}{
		{
			name: "defaults",
			want: Config{Addr: "127.0.0.1:8080", DataDir: "data", LogLevel: slog.LevelInfo, TLS: TLSPrivate},
		},
		{
			name: "domain mode listens on the HTTPS port by default",
			args: []string{"-tls", "domain", "-domain", "photos.example.org"},
			want: Config{Addr: ":443", DataDir: "data", LogLevel: slog.LevelInfo, TLS: TLSDomain, Domain: "photos.example.org"},
		},
		{
			name: "domain mode keeps an address set on purpose",
			env:  map[string]string{"OMNILIBRARY_TLS": "domain", "OMNILIBRARY_DOMAIN": "photos.example.org", "OMNILIBRARY_ADDR": ":8443"},
			want: Config{Addr: ":8443", DataDir: "data", LogLevel: slog.LevelInfo, TLS: TLSDomain, Domain: "photos.example.org"},
		},
		{
			name: "file over defaults",
			args: []string{"-config", file},
			want: Config{Addr: "file:1", DataDir: "file-data", LogLevel: slog.LevelWarn, TLS: TLSPrivate},
		},
		{
			name: "env over file",
			args: []string{"-config", file},
			env:  map[string]string{"OMNILIBRARY_ADDR": "env:2", "OMNILIBRARY_LOG_LEVEL": "debug"},
			want: Config{Addr: "env:2", DataDir: "file-data", LogLevel: slog.LevelDebug, TLS: TLSPrivate},
		},
		{
			name: "flags over env",
			args: []string{"-addr", "flag:3", "-data", "flag-data"},
			env:  map[string]string{"OMNILIBRARY_ADDR": "env:2", "OMNILIBRARY_DATA": "env-data"},
			want: Config{Addr: "flag:3", DataDir: "flag-data", LogLevel: slog.LevelInfo, TLS: TLSPrivate},
		},
		{
			name: "file path from env",
			env:  map[string]string{"OMNILIBRARY_CONFIG": file},
			want: Config{Addr: "file:1", DataDir: "file-data", LogLevel: slog.LevelWarn, TLS: TLSPrivate},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(tt.args, envOf(tt.env))
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"unknown log level", []string{"-log-level", "loud"}},
		{"missing file", []string{"-config", filepath.Join(t.TempDir(), "absent.json")}},
		{"unknown key in file", []string{"-config", writeConfigFile(t, `{"adr":"typo"}`)}},
		{"invalid json", []string{"-config", writeConfigFile(t, `{`)}},
		{"unknown tls mode", []string{"-tls", "http"}},
		{"domain mode without a domain", []string{"-tls", "domain"}},
		{"domain with a port", []string{"-tls", "domain", "-domain", "photos.example.org:443"}},
		{"domain with a scheme", []string{"-tls", "domain", "-domain", "https://photos.example.org"}},
		{"domain without domain mode", []string{"-domain", "photos.example.org"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Load(tt.args, envOf(nil)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
