package config

import (
	"log/slog"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddr != ":4267" {
		t.Errorf("ListenAddr = %q, want :4267", cfg.ListenAddr)
	}
	if cfg.DataDir != "./data" {
		t.Errorf("DataDir = %q, want ./data", cfg.DataDir)
	}
	if cfg.LogLevel != slog.LevelInfo || cfg.LogFormat != "text" {
		t.Errorf("logging = %v/%q, want info/text", cfg.LogLevel, cfg.LogFormat)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"HAMSTR_LISTEN_ADDR": "127.0.0.1:9000",
		"HAMSTR_DATA_DIR":    "/data",
		"HAMSTR_LOG_LEVEL":   "debug",
		"HAMSTR_LOG_FORMAT":  "JSON",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddr != "127.0.0.1:9000" || cfg.DataDir != "/data" ||
		cfg.LogLevel != slog.LevelDebug || cfg.LogFormat != "json" {
		t.Errorf("unexpected config: %+v", cfg)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	cases := map[string]map[string]string{
		"bad addr":   {"HAMSTR_LISTEN_ADDR": "not-an-address"},
		"bad level":  {"HAMSTR_LOG_LEVEL": "loud"},
		"bad format": {"HAMSTR_LOG_FORMAT": "xml"},
	}
	for name, vars := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(env(vars)); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestLocalURL(t *testing.T) {
	cases := map[string]string{
		":4267":         "http://127.0.0.1:4267",
		"0.0.0.0:4267":  "http://127.0.0.1:4267",
		"[::]:4267":     "http://127.0.0.1:4267",
		"10.0.0.5:8080": "http://10.0.0.5:8080",
		"[::1]:4267":    "http://[::1]:4267",
	}
	for addr, want := range cases {
		if got := (Config{ListenAddr: addr}).LocalURL(); got != want {
			t.Errorf("LocalURL(%q) = %q, want %q", addr, got, want)
		}
	}
}

func TestTrustedProxies(t *testing.T) {
	env := map[string]string{}
	getenv := func(k string) string { return env[k] }

	cfg, err := Load(getenv)
	if err != nil || cfg.TrustedProxies != "private" || cfg.ClientIPs == nil {
		t.Fatalf("default: %+v %v", cfg, err)
	}
	env["HAMSTR_TRUSTED_PROXIES"] = "cloudflare, 10.0.0.0/8"
	if cfg, err = Load(getenv); err != nil || cfg.TrustedProxies != "cloudflare, 10.0.0.0/8" {
		t.Fatalf("override: %+v %v", cfg, err)
	}
	env["HAMSTR_TRUSTED_PROXIES"] = "everyone"
	if _, err := Load(getenv); err == nil {
		t.Fatal("invalid value must be rejected")
	}
}
