package version

import (
	"strings"
	"testing"
)

func TestDefaults(t *testing.T) {
	if Version != "dev" {
		t.Errorf("Version = %q, want %q", Version, "dev")
	}
	if Commit != "unknown" {
		t.Errorf("Commit = %q, want %q", Commit, "unknown")
	}
	if Date != "unknown" {
		t.Errorf("Date = %q, want %q", Date, "unknown")
	}
}

func TestString(t *testing.T) {
	// Save originals and restore.
	origV, origC, origD := Version, Commit, Date
	defer func() { Version, Commit, Date = origV, origC, origD }()

	Version = "1.2.3"
	Commit = "abc1234"
	Date = "2026-12-30T00:00:00Z"

	got := String()
	if !strings.Contains(got, "1.2.3") {
		t.Errorf("String() = %q, want it to contain version", got)
	}
	if !strings.Contains(got, "abc1234") {
		t.Errorf("String() = %q, want it to contain commit", got)
	}
	if !strings.Contains(got, "2026-12-30T00:00:00Z") {
		t.Errorf("String() = %q, want it to contain date", got)
	}
	if !strings.Contains(got, "wpa-tui") {
		t.Errorf("String() = %q, want it to contain program name", got)
	}
}

func TestShort(t *testing.T) {
	origV := Version
	defer func() { Version = origV }()

	Version = "2.0.0"
	if got := Short(); got != "2.0.0" {
		t.Errorf("Short() = %q, want %q", got, "2.0.0")
	}
}
