package main

import (
	"io"
	"strings"
	"testing"
)

func TestParseOptions(t *testing.T) {
	opts, err := parseOptions([]string{"--backend", "native", "--interface", "wlan0", "--no-color", "--ascii", "--debug", "--no-tui"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if opts.Backend != "native" || opts.Interface != "wlan0" || !opts.NoColor || !opts.ASCII || !opts.Debug || !opts.NoTUI {
		t.Fatalf("unexpected options: %+v", opts)
	}
}

func TestParseOptionsRejectsInvalid(t *testing.T) {
	for _, args := range [][]string{{"--backend", "invented"}, {"--unknown"}, {"extra"}, {"--export-diagnostics-json"}} {
		if _, err := parseOptions(args, io.Discard); err == nil {
			t.Fatalf("expected error for %v", args)
		}
	}
}

func TestHelpDocumentsFlagsAndPrivacy(t *testing.T) {
	help := helpText()
	for _, expected := range []string{"--export-diagnostics", "--no-tui", "WPA_TUI_BACKEND", "WPA_TUI_LOG_FILE", "WPA_TUI_LOG_LEVEL", "Exit codes", "no telemetry", "verify_internet=false"} {
		if !strings.Contains(help, expected) {
			t.Errorf("help missing %q", expected)
		}
	}
}
