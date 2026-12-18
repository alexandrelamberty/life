// Package config loads lifed.toml (section 14). Environment variables named
// LIFED_<SECTION>_<KEY> override the file.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"life/core/model"
	"life/server/auth"
)

// DefaultFile is where lifed looks when --config is not given.
func DefaultFile() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(programData(), "lifed", "lifed.toml")
	}
	return "/etc/lifed/lifed.toml"
}

func defaultDataDir() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(programData(), "lifed", "data")
	}
	return "/var/lib/lifed"
}

func programData() string {
	if v := os.Getenv("ProgramData"); v != "" {
		return v
	}
	return `C:\ProgramData`
}

type Config struct {
	Listen        string    `toml:"listen"`
	DataDir       string    `toml:"data_dir"`
	TLS           TLS       `toml:"tls"`
	Retention     Retention `toml:"retention"`
	Limits        Limits    `toml:"limits"`
	Feeds         Feeds     `toml:"feeds"`
	MetricsListen string    `toml:"metrics_listen"` // "" = no /metrics
	LogLevel      string    `toml:"log_level"`      // debug, info, warn, error
	// TrustedProxies are the reverse proxies (addresses or networks) whose
	// X-Forwarded-For lifed believes, to see each client's own address
	// behind them (the limiter of failed logins, the request log).
	TrustedProxies []string `toml:"trusted_proxies"`
	// DavTraceDir, when set, receives one file per /dav request and its
	// response, without credentials: for debugging a DAV client and
	// recording test fixtures. Off by default; it stores calendar data.
	DavTraceDir string `toml:"dav_trace_dir"`
	// File is the configuration file that was read ("" = none); backups
	// keep a copy of it (decision 0072).
	File string `toml:"-"`
}

// TLS is always on (section 14). Mode "off" means a reverse proxy on the same
// host terminates TLS, so it is only allowed on a loopback listen address.
type TLS struct {
	Mode     string `toml:"mode"` // off | files
	CertFile string `toml:"cert_file"`
	KeyFile  string `toml:"key_file"`
}

type Retention struct {
	TombstoneDays int `toml:"tombstone_days"`
}

type Limits struct {
	DavObjectBytes int64 `toml:"dav_object_bytes"`
	ItemBodyBytes  int64 `toml:"item_body_bytes"`
	BlobBytes      int64 `toml:"blob_bytes"`
}

// Feeds configure the reading of feed items (decision 0116).
type Feeds struct {
	Enabled bool `toml:"enabled"`
	// RefreshMinutes is how often a feed is read when its refresh field is
	// empty: 15 to 10080.
	RefreshMinutes int `toml:"refresh_minutes"`
	// KeepDays is how long an entry is kept (starred ones always).
	KeepDays int `toml:"keep_days"`
	// Workers is how many feeds are read at the same time.
	Workers int `toml:"workers"`
}

// Default returns the built-in configuration.
func Default() Config {
	return Config{
		Listen:    "127.0.0.1:5232",
		DataDir:   defaultDataDir(),
		TLS:       TLS{Mode: "off"},
		Retention: Retention{TombstoneDays: 180},
		Limits:    Limits{DavObjectBytes: model.MaxDavObjectSize, ItemBodyBytes: model.MaxBodySize, BlobBytes: 50 << 20},
		Feeds:     Feeds{Enabled: true, RefreshMinutes: 60, KeepDays: 90, Workers: 4},
		LogLevel:  "info",
	}
}

func (c *Config) DBPath() string  { return filepath.Join(c.DataDir, "lifed.db") }
func (c *Config) BlobDir() string { return filepath.Join(c.DataDir, "blobs") }

// Options locate the file and the environment.
type Options struct {
	File     string              // "" = no file
	Required bool                // a missing File is an error (set when --config was given)
	Getenv   func(string) string // nil = os.Getenv
}

// Load reads defaults, then the file, then environment overrides, and
// validates the result. Unknown keys are an error: a typo in a TLS or limit
// setting must not be silently ignored on the server.
func Load(opts Options) (*Config, error) {
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	c := Default()
	if opts.File != "" {
		data, err := os.ReadFile(opts.File)
		switch {
		case errors.Is(err, fs.ErrNotExist) && !opts.Required:
		case err != nil:
			return nil, fmt.Errorf("config: %w", err)
		default:
			c.File = opts.File
			dec := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields()
			if err := dec.Decode(&c); err != nil {
				var missing *toml.StrictMissingError
				if errors.As(err, &missing) {
					return nil, fmt.Errorf("config: %s: unknown keys:\n%s", opts.File, missing.String())
				}
				return nil, fmt.Errorf("config: %s: %w", opts.File, err)
			}
		}
	}
	if err := applyEnv(&c, getenv); err != nil {
		return nil, err
	}
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	return &c, nil
}

// envBindings maps each LIFED_* variable to its field.
func envBindings(c *Config) map[string]any {
	return map[string]any{
		"LIFED_LISTEN":                   &c.Listen,
		"LIFED_DATA_DIR":                 &c.DataDir,
		"LIFED_TLS_MODE":                 &c.TLS.Mode,
		"LIFED_TLS_CERT_FILE":            &c.TLS.CertFile,
		"LIFED_TLS_KEY_FILE":             &c.TLS.KeyFile,
		"LIFED_RETENTION_TOMBSTONE_DAYS": &c.Retention.TombstoneDays,
		"LIFED_LIMITS_DAV_OBJECT_BYTES":  &c.Limits.DavObjectBytes,
		"LIFED_LIMITS_ITEM_BODY_BYTES":   &c.Limits.ItemBodyBytes,
		"LIFED_LIMITS_BLOB_BYTES":        &c.Limits.BlobBytes,
		"LIFED_METRICS_LISTEN":           &c.MetricsListen,
		"LIFED_LOG_LEVEL":                &c.LogLevel,
		"LIFED_DAV_TRACE_DIR":            &c.DavTraceDir,
		"LIFED_TRUSTED_PROXIES":          &c.TrustedProxies, // comma-separated
		"LIFED_FEEDS_ENABLED":            &c.Feeds.Enabled,
		"LIFED_FEEDS_REFRESH_MINUTES":    &c.Feeds.RefreshMinutes,
		"LIFED_FEEDS_KEEP_DAYS":          &c.Feeds.KeepDays,
		"LIFED_FEEDS_WORKERS":            &c.Feeds.Workers,
	}
}

func applyEnv(c *Config, getenv func(string) string) error {
	for name, field := range envBindings(c) {
		v := getenv(name)
		if v == "" {
			continue
		}
		switch f := field.(type) {
		case *string:
			*f = v
		case *int:
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("config: %s=%q: not an integer", name, v)
			}
			*f = n
		case *int64:
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return fmt.Errorf("config: %s=%q: not an integer", name, v)
			}
			*f = n
		case *[]string:
			*f = strings.Split(v, ",")
		case *bool:
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("config: %s=%q: want true or false", name, v)
			}
			*f = b
		}
	}
	return nil
}

func invalid(field, format string, args ...any) error {
	return &model.ValidationError{Field: field, Msg: fmt.Sprintf(format, args...)}
}

// Validate checks every field.
func (c *Config) Validate() error {
	host, _, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return invalid("listen", "%q: want host:port", c.Listen)
	}
	if !filepath.IsAbs(c.DataDir) {
		return invalid("data_dir", "%q: want an absolute path", c.DataDir)
	}
	switch c.TLS.Mode {
	case "off":
		if !isLoopback(host) {
			return invalid("tls.mode", `"off" needs a loopback listen address (TLS terminated by a local proxy); listen is %q`, c.Listen)
		}
	case "files":
		if c.TLS.CertFile == "" || c.TLS.KeyFile == "" {
			return invalid("tls", `mode "files" needs cert_file and key_file`)
		}
	default:
		return invalid("tls.mode", "%q: want off or files", c.TLS.Mode)
	}
	if c.DavTraceDir != "" && !filepath.IsAbs(c.DavTraceDir) {
		return invalid("dav_trace_dir", "%q: want an absolute path", c.DavTraceDir)
	}
	if c.Limits.DavObjectBytes > model.MaxDavObjectSize {
		return invalid("limits.dav_object_bytes", "%d: at most %d", c.Limits.DavObjectBytes, model.MaxDavObjectSize)
	}
	if c.Feeds.RefreshMinutes < model.MinFeedRefresh || c.Feeds.RefreshMinutes > model.MaxFeedRefresh {
		return invalid("feeds.refresh_minutes", "%d: want %d to %d", c.Feeds.RefreshMinutes, model.MinFeedRefresh, model.MaxFeedRefresh)
	}
	if c.Feeds.KeepDays < 1 {
		return invalid("feeds.keep_days", "%d: want at least 1", c.Feeds.KeepDays)
	}
	if c.Feeds.Workers < 1 || c.Feeds.Workers > 32 {
		return invalid("feeds.workers", "%d: want 1 to 32", c.Feeds.Workers)
	}
	if c.Retention.TombstoneDays < 1 {
		return invalid("retention.tombstone_days", "%d: want at least 1", c.Retention.TombstoneDays)
	}
	for field, v := range map[string]int64{
		"limits.dav_object_bytes": c.Limits.DavObjectBytes,
		"limits.item_body_bytes":  c.Limits.ItemBodyBytes,
		"limits.blob_bytes":       c.Limits.BlobBytes,
	} {
		if v < 1 {
			return invalid(field, "%d: want a positive byte count", v)
		}
	}
	if c.MetricsListen != "" {
		if _, _, err := net.SplitHostPort(c.MetricsListen); err != nil {
			return invalid("metrics_listen", "%q: want host:port", c.MetricsListen)
		}
		if c.MetricsListen == c.Listen {
			return invalid("metrics_listen", "must differ from listen")
		}
	}
	if _, err := auth.ParseTrustedProxies(c.TrustedProxies); err != nil {
		return invalid("trusted_proxies", "%v", err)
	}
	switch strings.ToLower(c.LogLevel) {
	case "debug", "info", "warn", "error":
	default:
		return invalid("log_level", "%q: want debug, info, warn or error", c.LogLevel)
	}
	return nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
