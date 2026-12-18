package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"life/core/model"
)

func env(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

func writeFile(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "lifed.toml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDefaultsValid(t *testing.T) {
	c, err := Load(Options{Getenv: env(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*c, Default()) {
		t.Fatalf("got %+v", *c)
	}
	if c.Limits.DavObjectBytes != 1<<20 || c.Limits.ItemBodyBytes != 5<<20 || c.Limits.BlobBytes != 50<<20 {
		t.Fatalf("limits differ from section 14: %+v", c.Limits)
	}
	if c.DBPath() != filepath.Join(c.DataDir, "lifed.db") || c.BlobDir() != filepath.Join(c.DataDir, "blobs") {
		t.Fatalf("paths: %s %s", c.DBPath(), c.BlobDir())
	}
}

func TestMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none.toml")
	if _, err := Load(Options{File: missing, Getenv: env(nil)}); err != nil {
		t.Fatalf("optional missing file: %v", err)
	}
	if _, err := Load(Options{File: missing, Required: true, Getenv: env(nil)}); err == nil {
		t.Fatal("required missing file: want error")
	}
}

func TestFileAndEnvPrecedence(t *testing.T) {
	fileDir, envDir := t.TempDir(), t.TempDir()
	file := writeFile(t, `
listen = "100.64.0.1:8443"
data_dir = '`+fileDir+`'
log_level = "debug"

[tls]
mode = "files"
cert_file = "cert.pem"
key_file = "key.pem"

[retention]
tombstone_days = 365

[limits]
blob_bytes = 104857600

[feeds]
keep_days = 30
`)
	c, err := Load(Options{File: file, Getenv: env(map[string]string{
		"LIFED_DATA_DIR":                envDir,
		"LIFED_LIMITS_DAV_OBJECT_BYTES": "524288",
		"LIFED_FEEDS_ENABLED":           "false",
	})})
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Listen:    "100.64.0.1:8443",
		DataDir:   envDir, // env over file
		TLS:       TLS{Mode: "files", CertFile: "cert.pem", KeyFile: "key.pem"},
		Retention: Retention{TombstoneDays: 365},
		Limits:    Limits{DavObjectBytes: 512 << 10, ItemBodyBytes: 5 << 20, BlobBytes: 100 << 20},
		Feeds:     Feeds{Enabled: false, RefreshMinutes: 60, KeepDays: 30, Workers: 4}, // file and env over defaults
		LogLevel:  "debug",
		File:      file, // the file that was read, for backups
	}
	if !reflect.DeepEqual(*c, want) {
		t.Fatalf("got  %+v\nwant %+v", *c, want)
	}
}

func TestEveryEnvBindingApplies(t *testing.T) {
	var c Config
	for name, field := range envBindings(&c) {
		v := "7"
		switch field.(type) {
		case *string:
			v = "x"
		case *bool:
			v = "false"
		}
		if err := applyEnv(&c, env(map[string]string{name: v})); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if len(c.TrustedProxies) != 1 {
		t.Fatalf("trusted proxies: %v", c.TrustedProxies)
	}
	if err := applyEnv(&c, env(map[string]string{"LIFED_TRUSTED_PROXIES": "192.168.1.55,10.0.0.0/8"})); err != nil ||
		len(c.TrustedProxies) != 2 || c.TrustedProxies[1] != "10.0.0.0/8" {
		t.Fatalf("trusted proxies list: %v %v", c.TrustedProxies, err)
	}
	if c.Listen != "x" || c.TLS.KeyFile != "x" || c.LogLevel != "x" || c.Retention.TombstoneDays != 7 || c.Limits.BlobBytes != 7 ||
		c.Feeds.KeepDays != 7 || c.Feeds.Enabled {
		t.Fatalf("not all bindings applied: %+v", c)
	}
	if err := applyEnv(&c, env(map[string]string{"LIFED_RETENTION_TOMBSTONE_DAYS": "lots"})); err == nil {
		t.Fatal("non-integer: want error")
	}
	if err := applyEnv(&c, env(map[string]string{"LIFED_FEEDS_ENABLED": "maybe"})); err == nil {
		t.Fatal("non-bool: want error")
	}
}

func TestUnknownKeysAreErrors(t *testing.T) {
	file := writeFile(t, "listen = \"127.0.0.1:5232\"\n[tls]\nmod = \"files\"\n")
	_, err := Load(Options{File: file, Getenv: env(nil)})
	if err == nil || !strings.Contains(err.Error(), "mod") {
		t.Fatalf("err = %v, want unknown key tls.mod", err)
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
		field  string // "" = valid
	}{
		{"default", func(*Config) {}, ""},
		{"localhost off", func(c *Config) { c.Listen = "localhost:5232" }, ""},
		{"ipv6 loopback off", func(c *Config) { c.Listen = "[::1]:5232" }, ""},
		{"public listen without tls", func(c *Config) { c.Listen = "0.0.0.0:5232" }, "tls.mode"},
		{"empty host without tls", func(c *Config) { c.Listen = ":5232" }, "tls.mode"},
		{"tailnet with files", func(c *Config) {
			c.Listen = "100.64.0.1:443"
			c.TLS = TLS{Mode: "files", CertFile: "/c", KeyFile: "/k"}
		}, ""},
		{"files without key", func(c *Config) { c.TLS = TLS{Mode: "files", CertFile: "/c"} }, "tls"},
		{"unknown tls mode", func(c *Config) { c.TLS.Mode = "acme" }, "tls.mode"},
		{"bad listen", func(c *Config) { c.Listen = "5232" }, "listen"},
		{"relative data dir", func(c *Config) { c.DataDir = "data" }, "data_dir"},
		{"zero retention", func(c *Config) { c.Retention.TombstoneDays = 0 }, "retention.tombstone_days"},
		{"zero limit", func(c *Config) { c.Limits.BlobBytes = 0 }, "limits.blob_bytes"},
		{"dav object over 1 MiB", func(c *Config) { c.Limits.DavObjectBytes = 1<<20 + 1 }, "limits.dav_object_bytes"},
		{"metrics same as listen", func(c *Config) { c.MetricsListen = c.Listen }, "metrics_listen"},
		{"metrics bad", func(c *Config) { c.MetricsListen = "9090" }, "metrics_listen"},
		{"metrics ok", func(c *Config) { c.MetricsListen = "127.0.0.1:9090" }, ""},
		{"log level", func(c *Config) { c.LogLevel = "verbose" }, "log_level"},
		{"trusted proxies", func(c *Config) { c.TrustedProxies = []string{"192.168.1.55", "fd00::/8"} }, ""},
		{"trusted proxy by name", func(c *Config) { c.TrustedProxies = []string{"proxy.lan"} }, "trusted_proxies"},
		{"feeds off", func(c *Config) { c.Feeds.Enabled = false }, ""},
		{"feeds too often", func(c *Config) { c.Feeds.RefreshMinutes = 5 }, "feeds.refresh_minutes"},
		{"feeds kept no day", func(c *Config) { c.Feeds.KeepDays = 0 }, "feeds.keep_days"},
		{"feeds no worker", func(c *Config) { c.Feeds.Workers = 0 }, "feeds.workers"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := Default()
			tc.mutate(&c)
			err := c.Validate()
			if tc.field == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var ve *model.ValidationError
			if !errors.As(err, &ve) || ve.Field != tc.field {
				t.Fatalf("err = %v, want ValidationError on %s", err, tc.field)
			}
		})
	}
}
