package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing temp config: %v", err)
	}
	return path
}

func TestDefaultConfigPath(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "XDG_CONFIG_HOME set",
			env:  map[string]string{"XDG_CONFIG_HOME": "/tmp/xdg", "HOME": "/home/user"},
			want: "/tmp/xdg/wpa-tui/config.toml",
		},
		{
			name: "only HOME set",
			env:  map[string]string{"HOME": "/home/user"},
			want: "/home/user/.config/wpa-tui/config.toml",
		},
		{
			name: "empty env falls back to /root",
			env:  map[string]string{},
			want: "/root/.config/wpa-tui/config.toml",
		},
		{
			name: "empty XDG ignored",
			env:  map[string]string{"XDG_CONFIG_HOME": "", "HOME": "/home/user"},
			want: "/home/user/.config/wpa-tui/config.toml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DefaultConfigPath(tt.env)
			if got != tt.want {
				t.Errorf("DefaultConfigPath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoad_AbsentFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonexistent", "config.toml")
	cfg, warnings, err := Load(path, map[string]string{}, Overrides{})
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
	if len(warnings) != 0 {
		t.Errorf("Load() warnings = %v, want none", warnings)
	}
	def := Defaults()
	if cfg.Theme != def.Theme || cfg.ScanIntervalSeconds != def.ScanIntervalSeconds {
		t.Errorf("Load() with absent file did not return defaults")
	}
}

func TestLoad_EmptyPath(t *testing.T) {
	// Empty path should use DefaultConfigPath; with empty env that points to
	// /root/.config/... which likely doesn't exist in test env. We just check
	// it doesn't crash and returns defaults or a readable file.
	cfg, _, err := Load("", map[string]string{"HOME": t.TempDir()}, Overrides{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Theme != "auto" {
		t.Errorf("Theme = %q, want auto", cfg.Theme)
	}
}

func TestLoad_FileValues(t *testing.T) {
	content := `
theme = "dark"
color = "never"
ascii = "always"
scan_interval_seconds = 30
auto_repair = "safe-auto"
confirm_destructive = false
show_config_preview = false
verify_internet = false
verify_dns_host = "dns.example.org"
verify_http_url = "http://example.org/check"
log_level = "debug"
log_file = "/tmp/wpa-tui.log"
backend = "native"
interface = "wlan0"
debug = true

[timeouts]
preflight = "5s"
prepare = "20s"
authenticate = "45s"
address = "25s"
resolve = "8s"
verify = "12s"
command = "3s"
`
	path := writeTempConfig(t, content)
	cfg, warnings, err := Load(path, map[string]string{}, Overrides{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("Load() warnings = %v, want none", warnings)
	}

	if cfg.Theme != "dark" {
		t.Errorf("Theme = %q, want dark", cfg.Theme)
	}
	if cfg.Color != "never" {
		t.Errorf("Color = %q, want never", cfg.Color)
	}
	if cfg.ASCII != "always" {
		t.Errorf("ASCII = %q, want always", cfg.ASCII)
	}
	if cfg.ScanIntervalSeconds != 30 {
		t.Errorf("ScanIntervalSeconds = %d, want 30", cfg.ScanIntervalSeconds)
	}
	if cfg.AutoRepair != "safe-auto" {
		t.Errorf("AutoRepair = %q, want safe-auto", cfg.AutoRepair)
	}
	if cfg.ConfirmDestructive {
		t.Error("ConfirmDestructive = true, want false")
	}
	if cfg.ShowConfigPreview {
		t.Error("ShowConfigPreview = true, want false")
	}
	if cfg.VerifyInternet {
		t.Error("VerifyInternet = true, want false")
	}
	if cfg.VerifyDNSHost != "dns.example.org" {
		t.Errorf("VerifyDNSHost = %q", cfg.VerifyDNSHost)
	}
	if cfg.VerifyHTTPURL != "http://example.org/check" {
		t.Errorf("VerifyHTTPURL = %q", cfg.VerifyHTTPURL)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want debug", cfg.LogLevel)
	}
	if cfg.LogFile != "/tmp/wpa-tui.log" {
		t.Errorf("LogFile = %q", cfg.LogFile)
	}
	if cfg.Backend != "native" {
		t.Errorf("Backend = %q, want native", cfg.Backend)
	}
	if cfg.Interface != "wlan0" {
		t.Errorf("Interface = %q, want wlan0", cfg.Interface)
	}
	if !cfg.Debug {
		t.Error("Debug = false, want true")
	}

	if cfg.Timeouts.Preflight != 5*time.Second {
		t.Errorf("Timeouts.Preflight = %v, want 5s", cfg.Timeouts.Preflight)
	}
	if cfg.Timeouts.Prepare != 20*time.Second {
		t.Errorf("Timeouts.Prepare = %v, want 20s", cfg.Timeouts.Prepare)
	}
	if cfg.Timeouts.Authenticate != 45*time.Second {
		t.Errorf("Timeouts.Authenticate = %v, want 45s", cfg.Timeouts.Authenticate)
	}
	if cfg.Timeouts.Address != 25*time.Second {
		t.Errorf("Timeouts.Address = %v, want 25s", cfg.Timeouts.Address)
	}
	if cfg.Timeouts.Resolve != 8*time.Second {
		t.Errorf("Timeouts.Resolve = %v, want 8s", cfg.Timeouts.Resolve)
	}
	if cfg.Timeouts.Verify != 12*time.Second {
		t.Errorf("Timeouts.Verify = %v, want 12s", cfg.Timeouts.Verify)
	}
	if cfg.Timeouts.Command != 3*time.Second {
		t.Errorf("Timeouts.Command = %v, want 3s", cfg.Timeouts.Command)
	}
}

func TestLoad_UnknownKeysWarn(t *testing.T) {
	content := `
theme = "dark"
unknown_key = "value"
another_unknown = 42

[timeouts]
preflight = "5s"
bogus_timeout = "1s"

[unknown_table]
foo = "bar"
`
	path := writeTempConfig(t, content)
	cfg, warnings, err := Load(path, map[string]string{}, Overrides{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Theme != "dark" {
		t.Errorf("Theme = %q, want dark (valid keys still applied)", cfg.Theme)
	}
	if cfg.Timeouts.Preflight != 5*time.Second {
		t.Errorf("Timeouts.Preflight = %v, want 5s", cfg.Timeouts.Preflight)
	}

	// Should have warnings for: unknown_key, another_unknown, bogus_timeout, unknown_table
	if len(warnings) < 3 {
		t.Errorf("Load() produced %d warnings, want at least 3: %v", len(warnings), warnings)
	}

	foundUnknown := false
	foundTable := false
	foundTimeout := false
	for _, w := range warnings {
		if strings.Contains(w.Key, "unknown_key") {
			foundUnknown = true
		}
		if strings.Contains(w.Message, "unknown table") {
			foundTable = true
		}
		if strings.Contains(w.Key, "bogus_timeout") {
			foundTimeout = true
		}
	}
	if !foundUnknown {
		t.Error("expected a warning for unknown_key")
	}
	if !foundTable {
		t.Error("expected a warning for unknown table")
	}
	if !foundTimeout {
		t.Error("expected a warning for bogus_timeout")
	}
}

func TestLoad_InvalidValuesWarnAndFallback(t *testing.T) {
	content := `
theme = "purple"
scan_interval_seconds = 999
auto_repair = "sometimes"
log_level = "verbose"
backend = "invented"
confirm_destructive = "notabool"

[timeouts]
preflight = "notaduration"
prepare = "-5s"
`
	path := writeTempConfig(t, content)
	cfg, warnings, err := Load(path, map[string]string{}, Overrides{})
	if err != nil {
		t.Fatalf("Load() error = %v, want nil (invalid values should warn, not error)", err)
	}

	def := Defaults()
	// All invalid values should have fallen back to defaults.
	if cfg.Theme != def.Theme {
		t.Errorf("Theme = %q, want default %q", cfg.Theme, def.Theme)
	}
	if cfg.ScanIntervalSeconds != def.ScanIntervalSeconds {
		t.Errorf("ScanIntervalSeconds = %d, want default %d", cfg.ScanIntervalSeconds, def.ScanIntervalSeconds)
	}
	if cfg.AutoRepair != def.AutoRepair {
		t.Errorf("AutoRepair = %q, want default %q", cfg.AutoRepair, def.AutoRepair)
	}
	if cfg.LogLevel != def.LogLevel {
		t.Errorf("LogLevel = %q, want default %q", cfg.LogLevel, def.LogLevel)
	}
	if cfg.Backend != def.Backend {
		t.Errorf("Backend = %q, want default %q", cfg.Backend, def.Backend)
	}
	if cfg.ConfirmDestructive != def.ConfirmDestructive {
		t.Errorf("ConfirmDestructive = %v, want default %v", cfg.ConfirmDestructive, def.ConfirmDestructive)
	}
	if cfg.Timeouts.Preflight != def.Timeouts.Preflight {
		t.Errorf("Timeouts.Preflight = %v, want default %v", cfg.Timeouts.Preflight, def.Timeouts.Preflight)
	}
	if cfg.Timeouts.Prepare != def.Timeouts.Prepare {
		t.Errorf("Timeouts.Prepare = %v, want default %v", cfg.Timeouts.Prepare, def.Timeouts.Prepare)
	}

	if len(warnings) < 6 {
		t.Errorf("Load() produced %d warnings, want at least 6: %v", len(warnings), warnings)
	}
}

func TestLoad_Precedence_OverridesOverEnvOverFile(t *testing.T) {
	content := `
theme = "dark"
backend = "native"
interface = "wlan0"
log_level = "warn"
debug = false
`
	path := writeTempConfig(t, content)

	env := map[string]string{
		"WPA_TUI_BACKEND":   "iwd",
		"WPA_TUI_INTERFACE": "wlp2s0",
		"WPA_TUI_DEBUG":     "true",
		"WPA_TUI_LOG_LEVEL": "error",
	}

	backend := "connman"
	iface := "eth0"
	debug := false
	overrides := Overrides{
		Backend:   &backend,
		Interface: &iface,
		Debug:     &debug,
	}

	cfg, _, err := Load(path, env, overrides)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	// Overrides win over env and file.
	if cfg.Backend != "connman" {
		t.Errorf("Backend = %q, want connman (override)", cfg.Backend)
	}
	if cfg.Interface != "eth0" {
		t.Errorf("Interface = %q, want eth0 (override)", cfg.Interface)
	}
	if cfg.Debug {
		t.Error("Debug = true, want false (override)")
	}

	// Env wins over file when no override.
	if cfg.LogLevel != "error" {
		t.Errorf("LogLevel = %q, want error (env over file)", cfg.LogLevel)
	}

	// File wins over defaults when no env or override.
	if cfg.Theme != "dark" {
		t.Errorf("Theme = %q, want dark (file over default)", cfg.Theme)
	}
}

func TestLoad_EnvOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonexistent.toml")
	env := map[string]string{
		"NO_COLOR":          "1",
		"WPA_TUI_BACKEND":   "native",
		"WPA_TUI_INTERFACE": "wlan1",
		"WPA_TUI_DEBUG":     "1",
		"WPA_TUI_LOG_FILE":  "/tmp/test.log",
		"WPA_TUI_LOG_LEVEL": "debug",
	}

	cfg, warnings, err := Load(path, env, Overrides{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("Load() warnings = %v, want none", warnings)
	}

	if cfg.Color != "never" {
		t.Errorf("Color = %q, want never (NO_COLOR)", cfg.Color)
	}
	if cfg.Backend != "native" {
		t.Errorf("Backend = %q, want native", cfg.Backend)
	}
	if cfg.Interface != "wlan1" {
		t.Errorf("Interface = %q, want wlan1", cfg.Interface)
	}
	if !cfg.Debug {
		t.Error("Debug = false, want true")
	}
	if cfg.LogFile != "/tmp/test.log" {
		t.Errorf("LogFile = %q", cfg.LogFile)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want debug", cfg.LogLevel)
	}
}

func TestLoad_EnvInvalidValuesWarn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonexistent.toml")
	env := map[string]string{
		"WPA_TUI_BACKEND":   "bogus",
		"WPA_TUI_DEBUG":     "maybe",
		"WPA_TUI_LOG_LEVEL": "trace",
	}

	cfg, warnings, err := Load(path, env, Overrides{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	def := Defaults()
	if cfg.Backend != def.Backend {
		t.Errorf("Backend = %q, want default %q", cfg.Backend, def.Backend)
	}
	if cfg.Debug != def.Debug {
		t.Errorf("Debug = %v, want default %v", cfg.Debug, def.Debug)
	}
	if cfg.LogLevel != def.LogLevel {
		t.Errorf("LogLevel = %q, want default %q", cfg.LogLevel, def.LogLevel)
	}

	if len(warnings) != 3 {
		t.Errorf("Load() produced %d warnings, want 3: %v", len(warnings), warnings)
	}
}

func TestLoad_NoColorOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonexistent.toml")
	noColor := true
	cfg, _, err := Load(path, map[string]string{}, Overrides{NoColor: &noColor})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Color != "never" {
		t.Errorf("Color = %q, want never", cfg.Color)
	}
}

func TestLoad_ASCIIOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonexistent.toml")

	asciiTrue := true
	cfg, _, err := Load(path, map[string]string{}, Overrides{ASCII: &asciiTrue})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.ASCII != "always" {
		t.Errorf("ASCII = %q, want always", cfg.ASCII)
	}

	asciiFalse := false
	cfg, _, err = Load(path, map[string]string{}, Overrides{ASCII: &asciiFalse})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.ASCII != "never" {
		t.Errorf("ASCII = %q, want never", cfg.ASCII)
	}
}

func TestLoad_MalformedLinesWarn(t *testing.T) {
	content := `
theme = "dark"
this line has no equals sign
= "empty key"
[broken table
`
	path := writeTempConfig(t, content)
	cfg, warnings, err := Load(path, map[string]string{}, Overrides{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Theme != "dark" {
		t.Errorf("Theme = %q, want dark", cfg.Theme)
	}
	if len(warnings) < 2 {
		t.Errorf("Load() produced %d warnings, want at least 2: %v", len(warnings), warnings)
	}
}

func TestLoad_CommentsAndBlankLines(t *testing.T) {
	content := `
# This is a comment
theme = "light"  # inline comment

# Another comment
color = "always"
`
	path := writeTempConfig(t, content)
	cfg, warnings, err := Load(path, map[string]string{}, Overrides{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("Load() warnings = %v, want none", warnings)
	}
	if cfg.Theme != "light" {
		t.Errorf("Theme = %q, want light", cfg.Theme)
	}
	if cfg.Color != "always" {
		t.Errorf("Color = %q, want always", cfg.Color)
	}
}
