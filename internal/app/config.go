package app

import (
	"encoding/hex"
	"errors"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr            string
	DatabaseURL     string
	PublicBaseURL   string
	AppSecret       []byte
	CookieName      string
	CookieSecure    bool
	TrustProxy      bool
	StaticDir       string
	MaxBodyBytes    int64
	RetentionDays   int
	CleanupInterval int
	// DNSZone enables capture on <slug>.<DNSZone> and the signed ingest
	// endpoint. Empty zone disables both; DNSSecret must then be unset too.
	DNSZone   string
	DNSSecret []byte
}

func LoadConfig() (Config, error) {
	cfg := configFromEnv()
	if err := cfg.validate(); err != nil {
		return cfg, err
	}
	if err := cfg.applyDNSPair(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// configFromEnv reads every knob once, at the boundary where it enters.
func configFromEnv() Config {
	return Config{
		Addr:            env("ADDR", ":8080"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		PublicBaseURL:   strings.TrimRight(os.Getenv("PUBLIC_BASE_URL"), "/"),
		CookieName:      env("COOKIE_NAME", "webhook_owner"),
		CookieSecure:    envBool("COOKIE_SECURE", false),
		TrustProxy:      envBool("TRUST_PROXY", false),
		StaticDir:       env("STATIC_DIR", "frontend/dist"),
		MaxBodyBytes:    envInt64("MAX_BODY_BYTES", 2*1024*1024),
		RetentionDays:   envInt("RETENTION_DAYS", 30),
		CleanupInterval: envInt("CLEANUP_INTERVAL_MINUTES", 60),
		DNSZone:         strings.ToLower(strings.Trim(strings.TrimSpace(os.Getenv("DNS_ZONE")), ".")),
	}
}

// validate fills in the required secrets and rejects the values the process
// cannot run with. The checks run in the order an operator reads them.
func (cfg *Config) validate() error {
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	secret := os.Getenv("APP_SECRET")
	if len(secret) < 32 {
		return errors.New("APP_SECRET must be at least 32 characters")
	}
	cfg.AppSecret = []byte(secret)

	if cfg.RetentionDays < 1 {
		return errors.New("RETENTION_DAYS must be at least 1")
	}
	if cfg.CleanupInterval < 1 {
		return errors.New("CLEANUP_INTERVAL_MINUTES must be at least 1")
	}
	if cfg.MaxBodyBytes < 1 || cfg.MaxBodyBytes > 50*1024*1024 {
		return errors.New("MAX_BODY_BYTES must be between 1 byte and 50 MiB")
	}
	return nil
}

// applyDNSPair keeps DNS_ZONE and DNSOOB_SECRET both set or both empty, so the
// ingest endpoint is either fully configured or absent.
func (cfg *Config) applyDNSPair() error {
	secret := strings.TrimSpace(os.Getenv("DNSOOB_SECRET"))
	if secret == "" && cfg.DNSZone == "" {
		return nil
	}
	if cfg.DNSZone == "" {
		return errors.New("DNSOOB_SECRET requires DNS_ZONE")
	}
	if len(secret) < 32 {
		return errors.New("DNSOOB_SECRET must be at least 32 characters")
	}
	cfg.DNSSecret = []byte(secret)
	return nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envInt64(key string, fallback int64) int64 {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func tokenHash(token string) string {
	sum := sha256Bytes([]byte(token))
	return hex.EncodeToString(sum)
}
