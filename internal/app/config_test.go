package app

import (
	"strings"
	"testing"
)

// A minimal, valid environment: DATABASE_URL and APP_SECRET are the only
// required values; everything else has a default.
func setMinimalConfigEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://owner:pw@127.0.0.1:5432/db?sslmode=disable")
	t.Setenv("APP_SECRET", strings.Repeat("s", 32))
	t.Setenv("DNS_ZONE", "")
	t.Setenv("DNSOOB_SECRET", "")
}

func TestLoadConfigDefaults(t *testing.T) {
	setMinimalConfigEnv(t)

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() error = %v, want nil", err)
	}
	if cfg.Addr != ":8080" {
		t.Errorf("Addr = %q, want %q", cfg.Addr, ":8080")
	}
	if cfg.CookieName != "webhook_owner" {
		t.Errorf("CookieName = %q, want %q", cfg.CookieName, "webhook_owner")
	}
	if cfg.RetentionDays != 30 {
		t.Errorf("RetentionDays = %d, want 30", cfg.RetentionDays)
	}
	if cfg.MaxBodyBytes != 2*1024*1024 {
		t.Errorf("MaxBodyBytes = %d, want 2 MiB", cfg.MaxBodyBytes)
	}
	if cfg.DNSZone != "" || cfg.DNSSecret != nil {
		t.Errorf("DNS config = (%q, %v), want empty without DNS_ZONE", cfg.DNSZone, cfg.DNSSecret)
	}
}

// The loader's contract is DATABASE_URL, APP_SECRET and the DNS pair. An
// unrelated variable left over from an older deployment must not decide
// whether the process starts.
func TestLoadConfigIgnoresUnrelatedEnv(t *testing.T) {
	setMinimalConfigEnv(t)
	t.Setenv("CAPTURE_STATUS_CODE", "999")

	if _, err := LoadConfig(); err != nil {
		t.Fatalf("LoadConfig() error = %v, want nil when only CAPTURE_STATUS_CODE is set", err)
	}
}

func TestLoadConfigRequiresDatabaseURLAndAppSecret(t *testing.T) {
	setMinimalConfigEnv(t)
	t.Setenv("DATABASE_URL", "")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("LoadConfig() error = nil, want an error without DATABASE_URL")
	}

	setMinimalConfigEnv(t)
	t.Setenv("APP_SECRET", "too-short")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("LoadConfig() error = nil, want an error with a short APP_SECRET")
	}
}

func TestLoadConfigRejectsUnpairedDNSZone(t *testing.T) {
	setMinimalConfigEnv(t)
	t.Setenv("DNSOOB_SECRET", strings.Repeat("d", 32))
	if _, err := LoadConfig(); err == nil {
		t.Fatal("LoadConfig() error = nil, want an error for a secret without a zone")
	}
}

func TestLoadConfigRejectsOutOfRangeWindows(t *testing.T) {
	cases := []struct{ name, key, value string }{
		{"retention below one day", "RETENTION_DAYS", "0"},
		{"cleanup below one minute", "CLEANUP_INTERVAL_MINUTES", "0"},
		{"body limit of zero", "MAX_BODY_BYTES", "0"},
		{"body limit above fifty MiB", "MAX_BODY_BYTES", "52428801"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setMinimalConfigEnv(t)
			t.Setenv(tc.key, tc.value)
			if _, err := LoadConfig(); err == nil {
				t.Fatalf("LoadConfig() error = nil, want an error for %s=%s", tc.key, tc.value)
			}
		})
	}
}

func TestLoadConfigRejectsAShortDNSSecret(t *testing.T) {
	setMinimalConfigEnv(t)
	t.Setenv("DNS_ZONE", "oob.example.com")
	t.Setenv("DNSOOB_SECRET", "short")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("LoadConfig() error = nil, want an error for a short DNSOOB_SECRET")
	}
}

func TestLoadConfigAcceptsTheDNSPairAndNormalisesTheZone(t *testing.T) {
	setMinimalConfigEnv(t)
	t.Setenv("DNS_ZONE", ".OOB.Example.COM.")
	t.Setenv("DNSOOB_SECRET", strings.Repeat("d", 32))

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() error = %v, want nil", err)
	}
	if cfg.DNSZone != "oob.example.com" {
		t.Errorf("DNSZone = %q, want %q", cfg.DNSZone, "oob.example.com")
	}
	if string(cfg.DNSSecret) != strings.Repeat("d", 32) {
		t.Errorf("DNSSecret = %q, want the configured secret", cfg.DNSSecret)
	}
}
