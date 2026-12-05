package http

import (
	"io/fs"
	"net"
	"strconv"
	"time"

	"github.com/asaidimu/hestia/core/runtime"
)

type Config struct {
	// Host is the optional bind host. Empty binds all interfaces (the
	// historical default). Local run mode sets it to a loopback address.
	Host              string
	Port              int
	APIPrefix         string
	StaticFS          fs.FS
	Middleware        []Middleware
	CookieConfig      runtime.CookieConfig
	SessionTTL        time.Duration
	IdleTTL           time.Duration
	RefreshTTL        time.Duration
	NoRefreshCommands []string
	AllowedOrigins    []string
	TrustedProxyHops  int
}

// Addr returns the listen address. A negative Port selects the default port;
// Port 0 asks the OS for an ephemeral port (useful for loopback-only shims),
// discoverable through Interface.Addr/BaseURL after Start.
func (c Config) Addr() string {
	port := c.Port
	if port < 0 {
		port = runtime.DefaultPort
	}
	return net.JoinHostPort(c.Host, strconv.Itoa(port))
}

func ConfigFromRuntime(cfg *runtime.Config) Config {
	return Config{
		Port:             cfg.Port,
		APIPrefix:        cfg.APIPrefix,
		StaticFS:         cfg.StaticFS,
		CookieConfig:     cfg.CookieConfig,
		SessionTTL:       cfg.SessionTTL,
		IdleTTL:          cfg.IdleTTL,
		RefreshTTL:       cfg.RefreshTTL,
		TrustedProxyHops: cfg.TrustedProxyHops,
		AllowedOrigins:   cfg.AllowedOrigins,
	}
}
