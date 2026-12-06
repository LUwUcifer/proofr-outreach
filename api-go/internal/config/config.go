// Package config reads service settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
)

type Config struct {
	Addr          string
	DBPath        string
	MLURL         string
	AllowedOrigin string
	SMTPHost      string
	SMTPPort      string
	TestRecipient string
	ShutdownGrace time.Duration
}

// Load reads configuration from the environment and validates it.
func Load() (Config, error) {
	c := Config{
		Addr:          get("ADDR", ":8080"),
		DBPath:        get("DB_PATH", "data/outreach.db"),
		MLURL:         strings.TrimRight(get("ML_URL", "http://localhost:8000"), "/"),
		AllowedOrigin: get("ALLOWED_ORIGIN", "http://localhost:3000"),
		SMTPHost:      get("SMTP_HOST", "localhost"),
		SMTPPort:      get("SMTP_PORT", "1025"),
		TestRecipient: get("TEST_RECIPIENT", ""),
		ShutdownGrace: 10 * time.Second,
	}
	// Safety: the assignment forbids emailing real founders. Refuse to start
	// if someone tries to turn real sending on.
	if strings.EqualFold(os.Getenv("ALLOW_REAL_SEND"), "true") {
		return c, errors.New("config: ALLOW_REAL_SEND=true is not permitted in this project")
	}
	if u, err := url.Parse(c.MLURL); err != nil || u.Scheme == "" || u.Host == "" {
		return c, fmt.Errorf("config: ML_URL %q is not a valid URL", c.MLURL)
	}
	if c.AllowedOrigin == "*" {
		return c, errors.New("config: ALLOWED_ORIGIN must be a specific origin, not *")
	}
	return c, nil
}

func get(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
