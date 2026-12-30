package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultConfigPath returns the user configuration file path based on the
// XDG Base Directory specification. It honours XDG_CONFIG_HOME when set and
// falls back to $HOME/.config/wpa-tui/config.toml.
func DefaultConfigPath(env map[string]string) string {
	if xdg, ok := env["XDG_CONFIG_HOME"]; ok && xdg != "" {
		return filepath.Join(xdg, "wpa-tui", "config.toml")
	}
	home := env["HOME"]
	if home == "" {
		home = "/root"
	}
	return filepath.Join(home, ".config", "wpa-tui", "config.toml")
}

// Load resolves the effective configuration applying the precedence:
//
//	overrides (CLI flags) > environment > config file > defaults.
//
// A missing config file is not an error. Unknown keys and invalid values in
// the file produce warnings and fall back to lower-precedence sources.
// The returned error is reserved for unrecoverable problems (e.g. the file
// exists but cannot be read, or the final config fails validation).
func Load(path string, env map[string]string, overrides Overrides) (Config, []Warning, error) {
	cfg := Defaults()
	var warnings []Warning

	// --- File layer ---
	if path == "" {
		path = DefaultConfigPath(env)
	}
	fileCfg, fileWarnings, err := loadFile(path)
	if err != nil {
		return Config{}, nil, err
	}
	warnings = append(warnings, fileWarnings...)
	mergeWarnings := mergeFile(&cfg, fileCfg)
	warnings = append(warnings, mergeWarnings...)

	// --- Environment layer ---
	envWarnings := applyEnv(&cfg, env)
	warnings = append(warnings, envWarnings...)

	// --- Overrides layer (highest precedence) ---
	applyOverrides(&cfg, overrides)

	// --- Final validation ---
	if err := cfg.Validate(); err != nil {
		return cfg, warnings, fmt.Errorf("invalid configuration: %w", err)
	}

	return cfg, warnings, nil
}

// fileConfig mirrors Config but uses pointers so we can distinguish
// "absent in file" from "present with zero value".
type fileConfig struct {
	Theme               *string
	Color               *string
	ASCII               *string
	ScanIntervalSeconds *int
	AutoRepair          *string
	ConfirmDestructive  *bool
	ShowConfigPreview   *bool
	VerifyInternet      *bool
	VerifyDNSHost       *string
	VerifyHTTPURL       *string
	LogLevel            *string
	LogFile             *string
	Backend             *string
	Interface           *string
	Debug               *bool
	Timeouts            timeoutsFile
}

type timeoutsFile struct {
	Preflight    *string
	Prepare      *string
	Authenticate *string
	Address      *string
	Resolve      *string
	Verify       *string
	Command      *string
}

func loadFile(path string) (fileConfig, []Warning, error) {
	var fc fileConfig
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fc, nil, nil // absent file is valid
		}
		return fc, nil, fmt.Errorf("reading config file %s: %w", path, err)
	}

	entries, warnings, err := parseTOML(data)
	if err != nil {
		return fc, warnings, fmt.Errorf("parsing config file %s: %w", path, err)
	}

	for _, e := range entries {
		applyEntry(&fc, e, &warnings)
	}

	return fc, warnings, nil
}

// applyEntry maps a single parsed TOML entry onto the fileConfig,
// appending a warning and skipping the value when the key is unknown
// or the value cannot be parsed.
func applyEntry(fc *fileConfig, e tomlEntry, warnings *[]Warning) {
	warn := func(msg string) {
		*warnings = append(*warnings, Warning{Key: e.key, Message: msg})
	}

	if e.section == "timeouts" {
		applyTimeoutEntry(&fc.Timeouts, e, warnings)
		return
	}

	switch e.key {
	case "theme":
		v, err := parseStringValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.Theme = &v
	case "color":
		v, err := parseStringValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.Color = &v
	case "ascii":
		v, err := parseStringValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.ASCII = &v
	case "scan_interval_seconds":
		v, err := parseIntValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.ScanIntervalSeconds = &v
	case "auto_repair":
		v, err := parseStringValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.AutoRepair = &v
	case "confirm_destructive":
		v, err := parseBoolValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.ConfirmDestructive = &v
	case "show_config_preview":
		v, err := parseBoolValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.ShowConfigPreview = &v
	case "verify_internet":
		v, err := parseBoolValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.VerifyInternet = &v
	case "verify_dns_host":
		v, err := parseStringValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.VerifyDNSHost = &v
	case "verify_http_url":
		v, err := parseStringValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.VerifyHTTPURL = &v
	case "log_level":
		v, err := parseStringValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.LogLevel = &v
	case "log_file":
		v, err := parseStringValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.LogFile = &v
	case "backend":
		v, err := parseStringValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.Backend = &v
	case "interface":
		v, err := parseStringValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.Interface = &v
	case "debug":
		v, err := parseBoolValue(e.value)
		if err != nil {
			warn(fmt.Sprintf("invalid value %q: %v", e.value, err))
			return
		}
		fc.Debug = &v
	default:
		warn(fmt.Sprintf("unknown key %q ignored", e.key))
	}
}

func applyTimeoutEntry(tf *timeoutsFile, e tomlEntry, warnings *[]Warning) {
	warn := func(msg string) {
		*warnings = append(*warnings, Warning{Key: "timeouts." + e.key, Message: msg})
	}

	switch e.key {
	case "preflight":
		tf.Preflight = strPtr(e.value)
	case "prepare":
		tf.Prepare = strPtr(e.value)
	case "authenticate":
		tf.Authenticate = strPtr(e.value)
	case "address":
		tf.Address = strPtr(e.value)
	case "resolve":
		tf.Resolve = strPtr(e.value)
	case "verify":
		tf.Verify = strPtr(e.value)
	case "command":
		tf.Command = strPtr(e.value)
	default:
		warn(fmt.Sprintf("unknown key %q ignored", e.key))
	}
}

func strPtr(s string) *string {
	return &s
}

// mergeFile overlays file values onto the config. Values that fail semantic
// validation (invalid enum, out-of-range integer, non-positive duration)
// produce a warning and are skipped so the field keeps its default.
func mergeFile(cfg *Config, fc fileConfig) []Warning {
	var warnings []Warning

	mergeEnum := func(dst *string, src *string, key string, valid []string) {
		if src == nil {
			return
		}
		if !contains(valid, *src) {
			warnings = append(warnings, Warning{
				Key:     key,
				Message: fmt.Sprintf("invalid value %q ignored (expected one of: %s)", *src, strings.Join(valid, ", ")),
			})
			return
		}
		*dst = *src
	}

	mergeEnum(&cfg.Theme, fc.Theme, "theme", []string{"auto", "dark", "light"})
	mergeEnum(&cfg.Color, fc.Color, "color", []string{"auto", "always", "never"})
	mergeEnum(&cfg.ASCII, fc.ASCII, "ascii", []string{"auto", "always", "never"})
	mergeEnum(&cfg.AutoRepair, fc.AutoRepair, "auto_repair", []string{"ask", "safe-auto", "off"})
	mergeEnum(&cfg.LogLevel, fc.LogLevel, "log_level", []string{"debug", "info", "warn", "error"})
	mergeEnum(&cfg.Backend, fc.Backend, "backend", []string{"auto", "native", "networkmanager", "iwd", "connman"})

	if fc.ScanIntervalSeconds != nil {
		v := *fc.ScanIntervalSeconds
		if v < 5 || v > 60 {
			warnings = append(warnings, Warning{
				Key:     "scan_interval_seconds",
				Message: fmt.Sprintf("value %d out of range ignored (expected 5-60)", v),
			})
		} else {
			cfg.ScanIntervalSeconds = v
		}
	}

	if fc.ConfirmDestructive != nil {
		cfg.ConfirmDestructive = *fc.ConfirmDestructive
	}
	if fc.ShowConfigPreview != nil {
		cfg.ShowConfigPreview = *fc.ShowConfigPreview
	}
	if fc.VerifyInternet != nil {
		cfg.VerifyInternet = *fc.VerifyInternet
	}
	if fc.VerifyDNSHost != nil {
		cfg.VerifyDNSHost = *fc.VerifyDNSHost
	}
	if fc.VerifyHTTPURL != nil {
		cfg.VerifyHTTPURL = *fc.VerifyHTTPURL
	}
	if fc.LogFile != nil {
		cfg.LogFile = *fc.LogFile
	}
	if fc.Interface != nil {
		cfg.Interface = *fc.Interface
	}
	if fc.Debug != nil {
		cfg.Debug = *fc.Debug
	}

	mergeTimeout := func(dst *time.Duration, src *string, key string) {
		if src == nil {
			return
		}
		d, err := parseDurationValue(*src)
		if err != nil {
			warnings = append(warnings, Warning{
				Key:     "timeouts." + key,
				Message: fmt.Sprintf("invalid duration %q ignored: %v", *src, err),
			})
			return
		}
		if d <= 0 {
			warnings = append(warnings, Warning{
				Key:     "timeouts." + key,
				Message: fmt.Sprintf("non-positive duration %q ignored", *src),
			})
			return
		}
		*dst = d
	}
	mergeTimeout(&cfg.Timeouts.Preflight, fc.Timeouts.Preflight, "preflight")
	mergeTimeout(&cfg.Timeouts.Prepare, fc.Timeouts.Prepare, "prepare")
	mergeTimeout(&cfg.Timeouts.Authenticate, fc.Timeouts.Authenticate, "authenticate")
	mergeTimeout(&cfg.Timeouts.Address, fc.Timeouts.Address, "address")
	mergeTimeout(&cfg.Timeouts.Resolve, fc.Timeouts.Resolve, "resolve")
	mergeTimeout(&cfg.Timeouts.Verify, fc.Timeouts.Verify, "verify")
	mergeTimeout(&cfg.Timeouts.Command, fc.Timeouts.Command, "command")

	return warnings
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// applyEnv overlays recognised environment variables onto the config.
// Invalid values produce warnings and are ignored.
func applyEnv(cfg *Config, env map[string]string) []Warning {
	var warnings []Warning

	if v, ok := env["NO_COLOR"]; ok && v != "" {
		cfg.Color = "never"
	}

	if v, ok := env["WPA_TUI_BACKEND"]; ok && v != "" {
		if validBackend(v) {
			cfg.Backend = v
		} else {
			warnings = append(warnings, Warning{
				Key:     "WPA_TUI_BACKEND",
				Message: fmt.Sprintf("invalid value %q ignored (expected auto, native, networkmanager, iwd or connman)", v),
			})
		}
	}

	if v, ok := env["WPA_TUI_INTERFACE"]; ok && v != "" {
		cfg.Interface = v
	}

	if v, ok := env["WPA_TUI_DEBUG"]; ok && v != "" {
		switch strings.ToLower(v) {
		case "1", "true", "yes", "on":
			cfg.Debug = true
		case "0", "false", "no", "off":
			cfg.Debug = false
		default:
			warnings = append(warnings, Warning{
				Key:     "WPA_TUI_DEBUG",
				Message: fmt.Sprintf("invalid value %q ignored (expected a boolean)", v),
			})
		}
	}

	if v, ok := env["WPA_TUI_LOG_FILE"]; ok {
		cfg.LogFile = v
	}

	if v, ok := env["WPA_TUI_LOG_LEVEL"]; ok && v != "" {
		switch v {
		case "debug", "info", "warn", "error":
			cfg.LogLevel = v
		default:
			warnings = append(warnings, Warning{
				Key:     "WPA_TUI_LOG_LEVEL",
				Message: fmt.Sprintf("invalid value %q ignored (expected debug, info, warn or error)", v),
			})
		}
	}

	return warnings
}

func validBackend(s string) bool {
	switch s {
	case "auto", "native", "networkmanager", "iwd", "connman":
		return true
	}
	return false
}

// applyOverrides overlays explicit CLI flag values (highest precedence).
func applyOverrides(cfg *Config, o Overrides) {
	if o.Backend != nil {
		cfg.Backend = *o.Backend
	}
	if o.Interface != nil {
		cfg.Interface = *o.Interface
	}
	if o.LogFile != nil {
		cfg.LogFile = *o.LogFile
	}
	if o.NoColor != nil && *o.NoColor {
		cfg.Color = "never"
	}
	if o.ASCII != nil {
		if *o.ASCII {
			cfg.ASCII = "always"
		} else {
			cfg.ASCII = "never"
		}
	}
	if o.Debug != nil {
		cfg.Debug = *o.Debug
	}
}
