// Package config loads the bootstrap configuration from a TOML file and REQFIRE_* environment variables.
// Everything operational (targets, log connections, limits, branding…) lives in the database and is edited in
// the console's Settings page.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Prefix of the environment variables.
const Prefix = "REQFIRE_"

// Config is the bootstrap configuration; the environment overrides the file.
type Config struct {
	Addr    string `toml:"addr"`
	DataDir string `toml:"data_dir"`
	// RedisAddr enables the Asynq queue (the container). Empty runs the tests inside the serving process.
	RedisAddr     string `toml:"redis_addr"`
	RedisPassword string `toml:"redis_password"`
	SecretKeyFile string `toml:"secret_key_file"`
	SessionHours  int    `toml:"session_hours"`
	// AdminPassword is the first administrator's password (first start only); empty generates one.
	AdminPassword string `toml:"admin_password"`
	// SecureCookie marks the session cookie Secure (HTTPS in front of the console).
	SecureCookie bool `toml:"secure_cookie"`
	// LogLevel: debug, info, warn or error.
	LogLevel string `toml:"log_level"`
	// PublicURL is the console's address as browsers reach it (scheme://host[:port]), behind a proxy; empty uses the
	// address each request arrived on.
	PublicURL string `toml:"public_url"`
}

// Load reads path (optional) and applies the environment.
func Load(path string) (Config, error) {
	c := Config{Addr: "127.0.0.1:8080", DataDir: "data", SessionHours: 12, LogLevel: "info"}
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return c, err
		}
		d := toml.NewDecoder(strings.NewReader(string(b))).DisallowUnknownFields()
		if err := d.Decode(&c); err != nil {
			var sm *toml.StrictMissingError
			if errors.As(err, &sm) {
				return c, fmt.Errorf("%s: unknown key\n%s", path, sm.String())
			}
			return c, fmt.Errorf("%s: %w", path, err)
		}
	}
	str := func(name string, p *string) {
		if v, ok := os.LookupEnv(Prefix + name); ok {
			*p = v
		}
	}
	str("ADDR", &c.Addr)
	str("DATA_DIR", &c.DataDir)
	str("REDIS_ADDR", &c.RedisAddr)
	str("REDIS_PASSWORD", &c.RedisPassword)
	str("SECRET_KEY_FILE", &c.SecretKeyFile)
	str("ADMIN_PASSWORD", &c.AdminPassword)
	str("LOG_LEVEL", &c.LogLevel)
	str("PUBLIC_URL", &c.PublicURL)
	if v, ok := os.LookupEnv(Prefix + "SESSION_HOURS"); ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return c, fmt.Errorf("%sSESSION_HOURS: %q is not a number", Prefix, v)
		}
		c.SessionHours = n
	}
	if v, ok := os.LookupEnv(Prefix + "SECURE_COOKIE"); ok {
		c.SecureCookie = v == "1" || strings.EqualFold(v, "true")
	}
	if c.SecretKeyFile == "" {
		c.SecretKeyFile = filepath.Join(c.DataDir, "reqfire.key")
	}
	if c.PublicURL != "" {
		u, err := url.Parse(c.PublicURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") {
			return c, fmt.Errorf("public_url: %q is not scheme://host[:port]", c.PublicURL)
		}
		c.PublicURL = u.Scheme + "://" + strings.ToLower(u.Host)
	}
	if c.SessionHours < 1 {
		return c, errors.New("session_hours must be at least 1")
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return c, fmt.Errorf("log_level: %q is not debug, info, warn or error", c.LogLevel)
	}
	return c, nil
}

// DBPath is the SQLite file of the application.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "reqfire.db") }

// Queued tells whether runs go through Redis (a separate worker) or run in-process.
func (c Config) Queued() bool { return c.RedisAddr != "" }
