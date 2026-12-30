// Package config defines the user configuration model, defaults, validation,
// precedence-based loading and atomic persistence for wpa-tui.
package config

import (
	"fmt"
	"time"
)

// Config holds all user-configurable settings for wpa-tui.
// It contains no secrets; sensitive material lives only in the system backend.
type Config struct {
	Theme string
	Color string
	ASCII string

	ScanIntervalSeconds int
	AutoRepair          string

	ConfirmDestructive bool
	ShowConfigPreview  bool
	VerifyInternet     bool

	VerifyDNSHost string
	VerifyHTTPURL string

	Timeouts Timeouts

	LogLevel  string
	LogFile   string
	Backend   string
	Interface string

	Debug bool
}

// Timeouts groups per-stage and per-command durations used by the
// connection pipeline and the system runner.
type Timeouts struct {
	Preflight    time.Duration
	Prepare      time.Duration
	Authenticate time.Duration
	Address      time.Duration
	Resolve      time.Duration
	Verify       time.Duration
	Command      time.Duration
}

// Overrides represents explicit CLI flag values. A nil pointer means the
// flag was not provided and lower-precedence sources apply.
type Overrides struct {
	Backend   *string
	Interface *string
	LogFile   *string
	NoColor   *bool
	ASCII     *bool
	Debug     *bool
}

// Warning describes a non-fatal configuration issue encountered while loading.
type Warning struct {
	Key     string
	Message string
}

// Error implements the error interface so a Warning can be logged directly.
func (w Warning) Error() string {
	return fmt.Sprintf("%s: %s", w.Key, w.Message)
}

// Defaults returns the canonical default configuration.
func Defaults() Config {
	return Config{
		Theme:               "auto",
		Color:               "auto",
		ASCII:               "auto",
		ScanIntervalSeconds: 10,
		AutoRepair:          "ask",
		ConfirmDestructive:  true,
		ShowConfigPreview:   true,
		VerifyInternet:      true,
		VerifyDNSHost:       "example.com",
		VerifyHTTPURL:       "http://connectivitycheck.gstatic.com/generate_204",
		Timeouts: Timeouts{
			Preflight:    5 * time.Second,
			Prepare:      10 * time.Second,
			Authenticate: 20 * time.Second,
			Address:      15 * time.Second,
			Resolve:      5 * time.Second,
			Verify:       5 * time.Second,
			Command:      10 * time.Second,
		},
		LogLevel:  "info",
		LogFile:   "",
		Backend:   "auto",
		Interface: "",
		Debug:     false,
	}
}

// Validate checks the configuration and returns the first error found.
// Error messages are in English and identify the offending key.
func (c Config) Validate() error {
	switch c.Theme {
	case "auto", "dark", "light":
	default:
		return fmt.Errorf("theme: invalid value %q (expected auto, dark or light)", c.Theme)
	}

	switch c.Color {
	case "auto", "always", "never":
	default:
		return fmt.Errorf("color: invalid value %q (expected auto, always or never)", c.Color)
	}

	switch c.ASCII {
	case "auto", "always", "never":
	default:
		return fmt.Errorf("ascii: invalid value %q (expected auto, always or never)", c.ASCII)
	}

	if c.ScanIntervalSeconds < 5 || c.ScanIntervalSeconds > 60 {
		return fmt.Errorf("scan_interval_seconds: value %d out of range (expected 5-60)", c.ScanIntervalSeconds)
	}

	switch c.AutoRepair {
	case "ask", "safe-auto", "off":
	default:
		return fmt.Errorf("auto_repair: invalid value %q (expected ask, safe-auto or off)", c.AutoRepair)
	}

	if c.VerifyInternet {
		if c.VerifyDNSHost == "" {
			return fmt.Errorf("verify_dns_host: must not be empty when verify_internet is enabled")
		}
		if c.VerifyHTTPURL == "" {
			return fmt.Errorf("verify_http_url: must not be empty when verify_internet is enabled")
		}
	}

	if err := validateTimeout("preflight", c.Timeouts.Preflight); err != nil {
		return err
	}
	if err := validateTimeout("prepare", c.Timeouts.Prepare); err != nil {
		return err
	}
	if err := validateTimeout("authenticate", c.Timeouts.Authenticate); err != nil {
		return err
	}
	if err := validateTimeout("address", c.Timeouts.Address); err != nil {
		return err
	}
	if err := validateTimeout("resolve", c.Timeouts.Resolve); err != nil {
		return err
	}
	if err := validateTimeout("verify", c.Timeouts.Verify); err != nil {
		return err
	}
	if err := validateTimeout("command", c.Timeouts.Command); err != nil {
		return err
	}

	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("log_level: invalid value %q (expected debug, info, warn or error)", c.LogLevel)
	}

	switch c.Backend {
	case "auto", "native", "networkmanager", "iwd", "connman":
	default:
		return fmt.Errorf("backend: invalid value %q (expected auto, native, networkmanager, iwd or connman)", c.Backend)
	}

	return nil
}

func validateTimeout(name string, d time.Duration) error {
	if d <= 0 {
		return fmt.Errorf("timeouts.%s: must be a positive duration", name)
	}
	return nil
}
