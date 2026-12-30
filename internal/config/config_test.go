package config

import (
	"strings"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	cfg := Defaults()
	if cfg.Timeouts.Preflight != 5*time.Second || cfg.Timeouts.Prepare != 10*time.Second || cfg.Timeouts.Authenticate != 20*time.Second || cfg.Timeouts.Address != 15*time.Second || cfg.Timeouts.Resolve != 5*time.Second || cfg.Timeouts.Verify != 5*time.Second || cfg.Timeouts.Command != 10*time.Second {
		t.Fatalf("timeouts do not match spec 003/005 defaults: %+v", cfg.Timeouts)
	}

	if cfg.Theme != "auto" {
		t.Errorf("Theme = %q, want %q", cfg.Theme, "auto")
	}
	if cfg.Color != "auto" {
		t.Errorf("Color = %q, want %q", cfg.Color, "auto")
	}
	if cfg.ASCII != "auto" {
		t.Errorf("ASCII = %q, want %q", cfg.ASCII, "auto")
	}
	if cfg.ScanIntervalSeconds != 10 {
		t.Errorf("ScanIntervalSeconds = %d, want 10", cfg.ScanIntervalSeconds)
	}
	if cfg.AutoRepair != "ask" {
		t.Errorf("AutoRepair = %q, want %q", cfg.AutoRepair, "ask")
	}
	if !cfg.ConfirmDestructive {
		t.Error("ConfirmDestructive = false, want true")
	}
	if !cfg.ShowConfigPreview {
		t.Error("ShowConfigPreview = false, want true")
	}
	if !cfg.VerifyInternet {
		t.Error("VerifyInternet = false, want true")
	}
	if cfg.VerifyDNSHost != "example.com" {
		t.Errorf("VerifyDNSHost = %q, want %q", cfg.VerifyDNSHost, "example.com")
	}
	if cfg.VerifyHTTPURL != "http://connectivitycheck.gstatic.com/generate_204" {
		t.Errorf("VerifyHTTPURL = %q", cfg.VerifyHTTPURL)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, "info")
	}
	if cfg.LogFile != "" {
		t.Errorf("LogFile = %q, want empty", cfg.LogFile)
	}
	if cfg.Backend != "auto" {
		t.Errorf("Backend = %q, want %q", cfg.Backend, "auto")
	}
	if cfg.Interface != "" {
		t.Errorf("Interface = %q, want empty", cfg.Interface)
	}
	if cfg.Debug {
		t.Error("Debug = true, want false")
	}

	// Timeouts must all be positive.
	timeouts := map[string]time.Duration{
		"Preflight":    cfg.Timeouts.Preflight,
		"Prepare":      cfg.Timeouts.Prepare,
		"Authenticate": cfg.Timeouts.Authenticate,
		"Address":      cfg.Timeouts.Address,
		"Resolve":      cfg.Timeouts.Resolve,
		"Verify":       cfg.Timeouts.Verify,
		"Command":      cfg.Timeouts.Command,
	}
	for name, d := range timeouts {
		if d <= 0 {
			t.Errorf("Timeouts.%s = %v, want positive", name, d)
		}
	}
}

func TestDefaultsAreValid(t *testing.T) {
	if err := Defaults().Validate(); err != nil {
		t.Errorf("Defaults().Validate() = %v, want nil", err)
	}
}

func TestValidate_ValidConfigs(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{"theme dark", func(c *Config) { c.Theme = "dark" }},
		{"theme light", func(c *Config) { c.Theme = "light" }},
		{"color always", func(c *Config) { c.Color = "always" }},
		{"color never", func(c *Config) { c.Color = "never" }},
		{"ascii always", func(c *Config) { c.ASCII = "always" }},
		{"ascii never", func(c *Config) { c.ASCII = "never" }},
		{"scan min", func(c *Config) { c.ScanIntervalSeconds = 5 }},
		{"scan max", func(c *Config) { c.ScanIntervalSeconds = 60 }},
		{"auto_repair safe-auto", func(c *Config) { c.AutoRepair = "safe-auto" }},
		{"auto_repair off", func(c *Config) { c.AutoRepair = "off" }},
		{"log debug", func(c *Config) { c.LogLevel = "debug" }},
		{"log warn", func(c *Config) { c.LogLevel = "warn" }},
		{"log error", func(c *Config) { c.LogLevel = "error" }},
		{"backend native", func(c *Config) { c.Backend = "native" }},
		{"backend networkmanager", func(c *Config) { c.Backend = "networkmanager" }},
		{"backend iwd", func(c *Config) { c.Backend = "iwd" }},
		{"backend connman", func(c *Config) { c.Backend = "connman" }},
		{"verify off empty hosts", func(c *Config) {
			c.VerifyInternet = false
			c.VerifyDNSHost = ""
			c.VerifyHTTPURL = ""
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Defaults()
			tt.mutate(&cfg)
			if err := cfg.Validate(); err != nil {
				t.Errorf("Validate() = %v, want nil", err)
			}
		})
	}
}

func TestValidate_InvalidConfigs(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Config)
		wantErr string
	}{
		{"bad theme", func(c *Config) { c.Theme = "blue" }, "theme"},
		{"bad color", func(c *Config) { c.Color = "sometimes" }, "color"},
		{"bad ascii", func(c *Config) { c.ASCII = "maybe" }, "ascii"},
		{"scan too low", func(c *Config) { c.ScanIntervalSeconds = 4 }, "scan_interval_seconds"},
		{"scan too high", func(c *Config) { c.ScanIntervalSeconds = 61 }, "scan_interval_seconds"},
		{"scan zero", func(c *Config) { c.ScanIntervalSeconds = 0 }, "scan_interval_seconds"},
		{"bad auto_repair", func(c *Config) { c.AutoRepair = "always" }, "auto_repair"},
		{"bad log_level", func(c *Config) { c.LogLevel = "trace" }, "log_level"},
		{"bad backend", func(c *Config) { c.Backend = "invented" }, "backend"},
		{"empty dns when verifying", func(c *Config) { c.VerifyDNSHost = "" }, "verify_dns_host"},
		{"empty http when verifying", func(c *Config) { c.VerifyHTTPURL = "" }, "verify_http_url"},
		{"zero preflight", func(c *Config) { c.Timeouts.Preflight = 0 }, "preflight"},
		{"negative prepare", func(c *Config) { c.Timeouts.Prepare = -time.Second }, "prepare"},
		{"zero authenticate", func(c *Config) { c.Timeouts.Authenticate = 0 }, "authenticate"},
		{"zero address", func(c *Config) { c.Timeouts.Address = 0 }, "address"},
		{"zero resolve", func(c *Config) { c.Timeouts.Resolve = 0 }, "resolve"},
		{"zero verify", func(c *Config) { c.Timeouts.Verify = 0 }, "verify"},
		{"zero command", func(c *Config) { c.Timeouts.Command = 0 }, "command"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Defaults()
			tt.mutate(&cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatal("Validate() = nil, want error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Validate() error = %q, want it to mention %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestWarning_Error(t *testing.T) {
	w := Warning{Key: "theme", Message: "invalid value"}
	got := w.Error()
	if !strings.Contains(got, "theme") || !strings.Contains(got, "invalid value") {
		t.Errorf("Warning.Error() = %q, want it to contain key and message", got)
	}
}
