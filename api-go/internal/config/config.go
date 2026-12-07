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
	FromAddress   string
	TestRecipient string
	MailpitUIURL  string
	EnableOllama  bool
	OllamaURL     string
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
		TestRecipient: get("TEST_RECIPIENT", ""), // ← this line was missing
		ShutdownGrace: 10 * time.Second,

		FromAddress:  get("FROM_ADDRESS", "demo@proofr.local"),
		MailpitUIURL: get("MAILPIT_UI_URL", "http://localhost:8025"),
		EnableOllama: strings.EqualFold(os.Getenv("ENABLE_OLLAMA"), "true"),
		OllamaURL:    get("OLLAMA_URL", "http://localhost:11434"),
	}
	// Safety: the assignment forbids emailing real founders.
	if strings.EqualFold(os.Getenv("ALLOW_REAL_SEND"), "true") {
		return c, errors.New("config: ALLOW_REAL_SEND=true is not permitted in this project")
	}
	if u, err := url.Parse(c.MLURL); err != nil || u.Scheme == "" || u.Host == "" {
		return c, fmt.Errorf("config: ML_URL %q is not a valid URL", c.MLURL)
	}
	if c.AllowedOrigin == "*" {
		return c, errors.New("config: ALLOWED_ORIGIN must be a specific origin, not *")
	}
	if c.TestRecipient == "" {
		return c, errors.New("config: TEST_RECIPIENT must be set")
	}
	return c, nil
}

func get(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
