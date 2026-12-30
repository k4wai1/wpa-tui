package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSave_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "subdir", "config.toml")

	original := Defaults()
	original.Theme = "dark"
	original.Color = "never"
	original.ASCII = "always"
	original.ScanIntervalSeconds = 42
	original.AutoRepair = "safe-auto"
	original.ConfirmDestructive = false
	original.ShowConfigPreview = false
	original.VerifyInternet = false
	original.VerifyDNSHost = "dns.test.local"
	original.VerifyHTTPURL = "http://test.local/check"
	original.LogLevel = "debug"
	original.LogFile = "/tmp/test.log"
	original.Backend = "native"
	original.Interface = "wlan9"
	original.Debug = true
	original.Timeouts = Timeouts{
		Preflight:    1 * time.Second,
		Prepare:      2 * time.Second,
		Authenticate: 3 * time.Second,
		Address:      4 * time.Second,
		Resolve:      5 * time.Second,
		Verify:       6 * time.Second,
		Command:      7 * time.Second,
	}

	if err := Save(path, original); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	// Check file permissions.
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o644 {
		t.Errorf("file permissions = %o, want 644", perm)
	}

	// Load it back and compare.
	loaded, warnings, err := Load(path, map[string]string{}, Overrides{})
	if err != nil {
		t.Fatalf("Load() after Save() error = %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("Load() after Save() warnings = %v, want none", warnings)
	}

	if loaded.Theme != original.Theme {
		t.Errorf("Theme = %q, want %q", loaded.Theme, original.Theme)
	}
	if loaded.Color != original.Color {
		t.Errorf("Color = %q, want %q", loaded.Color, original.Color)
	}
	if loaded.ASCII != original.ASCII {
		t.Errorf("ASCII = %q, want %q", loaded.ASCII, original.ASCII)
	}
	if loaded.ScanIntervalSeconds != original.ScanIntervalSeconds {
		t.Errorf("ScanIntervalSeconds = %d, want %d", loaded.ScanIntervalSeconds, original.ScanIntervalSeconds)
	}
	if loaded.AutoRepair != original.AutoRepair {
		t.Errorf("AutoRepair = %q, want %q", loaded.AutoRepair, original.AutoRepair)
	}
	if loaded.ConfirmDestructive != original.ConfirmDestructive {
		t.Errorf("ConfirmDestructive = %v, want %v", loaded.ConfirmDestructive, original.ConfirmDestructive)
	}
	if loaded.ShowConfigPreview != original.ShowConfigPreview {
		t.Errorf("ShowConfigPreview = %v, want %v", loaded.ShowConfigPreview, original.ShowConfigPreview)
	}
	if loaded.VerifyInternet != original.VerifyInternet {
		t.Errorf("VerifyInternet = %v, want %v", loaded.VerifyInternet, original.VerifyInternet)
	}
	if loaded.VerifyDNSHost != original.VerifyDNSHost {
		t.Errorf("VerifyDNSHost = %q, want %q", loaded.VerifyDNSHost, original.VerifyDNSHost)
	}
	if loaded.VerifyHTTPURL != original.VerifyHTTPURL {
		t.Errorf("VerifyHTTPURL = %q, want %q", loaded.VerifyHTTPURL, original.VerifyHTTPURL)
	}
	if loaded.LogLevel != original.LogLevel {
		t.Errorf("LogLevel = %q, want %q", loaded.LogLevel, original.LogLevel)
	}
	if loaded.LogFile != original.LogFile {
		t.Errorf("LogFile = %q, want %q", loaded.LogFile, original.LogFile)
	}
	if loaded.Backend != original.Backend {
		t.Errorf("Backend = %q, want %q", loaded.Backend, original.Backend)
	}
	if loaded.Interface != original.Interface {
		t.Errorf("Interface = %q, want %q", loaded.Interface, original.Interface)
	}
	if loaded.Debug != original.Debug {
		t.Errorf("Debug = %v, want %v", loaded.Debug, original.Debug)
	}
	if loaded.Timeouts != original.Timeouts {
		t.Errorf("Timeouts = %+v, want %+v", loaded.Timeouts, original.Timeouts)
	}
}

func TestSave_CreatesDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a", "b", "c", "config.toml")

	if err := Save(path, Defaults()); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("file not created: %v", err)
	}
}

func TestSave_AtomicOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	// First save.
	cfg1 := Defaults()
	cfg1.Theme = "dark"
	if err := Save(path, cfg1); err != nil {
		t.Fatalf("first Save() error = %v", err)
	}

	// Second save overwrites.
	cfg2 := Defaults()
	cfg2.Theme = "light"
	if err := Save(path, cfg2); err != nil {
		t.Fatalf("second Save() error = %v", err)
	}

	loaded, _, err := Load(path, map[string]string{}, Overrides{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded.Theme != "light" {
		t.Errorf("Theme = %q, want light (second save should win)", loaded.Theme)
	}

	// No leftover temp files.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}
	for _, e := range entries {
		if len(e.Name()) > 0 && e.Name()[0] == '.' {
			t.Errorf("leftover temp file: %s", e.Name())
		}
	}
}

func TestSave_RejectsInvalidConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	cfg := Defaults()
	cfg.Theme = "invalid-theme"

	err := Save(path, cfg)
	if err == nil {
		t.Fatal("Save() with invalid config = nil, want error")
	}

	// File should not have been created.
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("file was created despite invalid config")
	}
}

func TestSave_DefaultsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	def := Defaults()
	if err := Save(path, def); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	loaded, warnings, err := Load(path, map[string]string{}, Overrides{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("Load() warnings = %v, want none", warnings)
	}

	// Every field should match.
	if loaded.Theme != def.Theme ||
		loaded.Color != def.Color ||
		loaded.ASCII != def.ASCII ||
		loaded.ScanIntervalSeconds != def.ScanIntervalSeconds ||
		loaded.AutoRepair != def.AutoRepair ||
		loaded.ConfirmDestructive != def.ConfirmDestructive ||
		loaded.ShowConfigPreview != def.ShowConfigPreview ||
		loaded.VerifyInternet != def.VerifyInternet ||
		loaded.VerifyDNSHost != def.VerifyDNSHost ||
		loaded.VerifyHTTPURL != def.VerifyHTTPURL ||
		loaded.LogLevel != def.LogLevel ||
		loaded.LogFile != def.LogFile ||
		loaded.Backend != def.Backend ||
		loaded.Interface != def.Interface ||
		loaded.Debug != def.Debug ||
		loaded.Timeouts != def.Timeouts {
		t.Error("round-tripped config does not match defaults")
	}
}
