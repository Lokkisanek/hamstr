// Package config loads the server configuration from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"net"
	"strings"

	"github.com/Lokkisanek/hamstr/server/internal/clientip"
)

// DefaultPort spells "HAMS" on a phone keypad.
const DefaultPort = "4267"

// Config is the complete server configuration.
type Config struct {
	// ListenAddr is the host:port the HTTP server listens on.
	ListenAddr string
	// DataDir holds the metadata database and other server state.
	DataDir string
	// LogLevel is one of debug, info, warn, error.
	LogLevel slog.Level
	// LogFormat is "text" (human friendly) or "json" (for log collectors).
	LogFormat string
	// TrustedProxies lists reverse proxies whose X-Forwarded-For header is
	// believed, e.g. "private", "cloudflare", "none" or CIDR ranges.
	TrustedProxies string
	// ClientIPs resolves client addresses using TrustedProxies.
	ClientIPs *clientip.Resolver
}

// Load reads the configuration using getenv (usually os.Getenv).
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		ListenAddr: valueOr(getenv("HAMSTR_LISTEN_ADDR"), ":"+DefaultPort),
		DataDir:    valueOr(getenv("HAMSTR_DATA_DIR"), "./data"),
		LogFormat:  strings.ToLower(valueOr(getenv("HAMSTR_LOG_FORMAT"), "text")),

		TrustedProxies: valueOr(getenv("HAMSTR_TRUSTED_PROXIES"), clientip.Default),
	}

	ips, err := clientip.Parse(cfg.TrustedProxies)
	if err != nil {
		return Config{}, fmt.Errorf("HAMSTR_TRUSTED_PROXIES: %w", err)
	}
	cfg.ClientIPs = ips

	if _, _, err := net.SplitHostPort(cfg.ListenAddr); err != nil {
		return Config{}, fmt.Errorf("HAMSTR_LISTEN_ADDR %q is not a valid host:port: %w", cfg.ListenAddr, err)
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(valueOr(getenv("HAMSTR_LOG_LEVEL"), "info"))); err != nil {
		return Config{}, fmt.Errorf("HAMSTR_LOG_LEVEL: %w", err)
	}

	if cfg.LogFormat != "text" && cfg.LogFormat != "json" {
		return Config{}, fmt.Errorf("HAMSTR_LOG_FORMAT must be \"text\" or \"json\", got %q", cfg.LogFormat)
	}

	return cfg, nil
}

// LocalURL returns a URL that reaches the server from the same machine,
// used by the container health check.
func (c Config) LocalURL() string {
	host, port, _ := net.SplitHostPort(c.ListenAddr)
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func valueOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return strings.TrimSpace(v)
}
