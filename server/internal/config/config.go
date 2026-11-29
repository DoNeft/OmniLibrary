// Package config resolves the server settings from options, environment and file.
package config

import (
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
)

// Config holds the settings the server needs to start.
type Config struct {
	Addr     string
	DataDir  string
	LogLevel slog.Level
}

// values is one source of settings; an empty field means "not set".
type values struct {
	Addr     string `json:"addr"`
	DataDir  string `json:"data_dir"`
	LogLevel string `json:"log_level"`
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
}

// Load merges the sources, from the weakest to the strongest: defaults,
// config file, OMNILIBRARY_* variables, command-line options.
func Load(args []string, getenv func(string) string) (Config, error) {
	var fromFlags values
	var path string
	fs := flag.NewFlagSet("omnilibrary-server", flag.ContinueOnError)
	fs.StringVar(&path, "config", "", "JSON config file (env OMNILIBRARY_CONFIG)")
	fs.StringVar(&fromFlags.Addr, "addr", "", "address to listen on (env OMNILIBRARY_ADDR, default 127.0.0.1:8080)")
	fs.StringVar(&fromFlags.DataDir, "data", "", "folder for the database and files (env OMNILIBRARY_DATA, default data)")
	fs.StringVar(&fromFlags.LogLevel, "log-level", "", "debug, info, warn or error (env OMNILIBRARY_LOG_LEVEL, default info)")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if path == "" {
		path = getenv("OMNILIBRARY_CONFIG")
	}

	v := values{Addr: "127.0.0.1:8080", DataDir: "data", LogLevel: "info"}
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
	})
	v.override(fromFlags)

	var level slog.Level
	if err := level.UnmarshalText([]byte(v.LogLevel)); err != nil {
		return Config{}, fmt.Errorf("log level %q: %w", v.LogLevel, err)
	}
	return Config{Addr: v.Addr, DataDir: v.DataDir, LogLevel: level}, nil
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
