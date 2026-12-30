package config

import (
	"strings"
	"testing"
	"time"
)

func TestParseTOML_SimpleKeyValues(t *testing.T) {
	data := []byte(`
theme = "dark"
color = "never"
scan_interval_seconds = 30
confirm_destructive = false
debug = true
`)
	entries, warnings, err := parseTOML(data)
	if err != nil {
		t.Fatalf("parseTOML() error = %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("parseTOML() warnings = %v, want none", warnings)
	}
	if len(entries) != 5 {
		t.Fatalf("parseTOML() returned %d entries, want 5", len(entries))
	}

	byKey := map[string]tomlEntry{}
	for _, e := range entries {
		byKey[e.key] = e
	}

	if byKey["theme"].value != `"dark"` {
		t.Errorf("theme value = %q", byKey["theme"].value)
	}
	if byKey["scan_interval_seconds"].value != "30" {
		t.Errorf("scan_interval_seconds value = %q", byKey["scan_interval_seconds"].value)
	}
	if byKey["confirm_destructive"].value != "false" {
		t.Errorf("confirm_destructive value = %q", byKey["confirm_destructive"].value)
	}
}

func TestParseTOML_TimeoutsTable(t *testing.T) {
	data := []byte(`
theme = "auto"

[timeouts]
preflight = "5s"
command = "10s"
`)
	entries, warnings, err := parseTOML(data)
	if err != nil {
		t.Fatalf("parseTOML() error = %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("parseTOML() warnings = %v, want none", warnings)
	}

	var timeoutEntries []tomlEntry
	for _, e := range entries {
		if e.section == "timeouts" {
			timeoutEntries = append(timeoutEntries, e)
		}
	}
	if len(timeoutEntries) != 2 {
		t.Fatalf("got %d timeout entries, want 2", len(timeoutEntries))
	}
}

func TestParseTOML_CommentsAndBlankLines(t *testing.T) {
	data := []byte(`
# Full line comment
theme = "dark"  # inline comment

# Another comment
color = "always"
`)
	entries, warnings, err := parseTOML(data)
	if err != nil {
		t.Fatalf("parseTOML() error = %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("parseTOML() warnings = %v, want none", warnings)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2", len(entries))
	}
}

func TestParseTOML_MalformedLines(t *testing.T) {
	data := []byte(`
no equals sign here
= "empty key"
[broken
`)
	_, warnings, err := parseTOML(data)
	if err != nil {
		t.Fatalf("parseTOML() error = %v", err)
	}
	if len(warnings) < 3 {
		t.Errorf("got %d warnings, want at least 3: %v", len(warnings), warnings)
	}
}

func TestParseTOML_UnknownTable(t *testing.T) {
	data := []byte(`
[unknown_section]
foo = "bar"

[timeouts]
preflight = "5s"
`)
	entries, warnings, err := parseTOML(data)
	if err != nil {
		t.Fatalf("parseTOML() error = %v", err)
	}

	// Should warn about the unknown table.
	found := false
	for _, w := range warnings {
		if strings.Contains(w.Message, "unknown table") {
			found = true
		}
	}
	if !found {
		t.Error("expected warning about unknown table")
	}

	// Keys under the unknown table should be skipped.
	for _, e := range entries {
		if e.key == "foo" {
			t.Error("key 'foo' from unknown table should have been skipped")
		}
	}
}

func TestUnquote(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{`"hello"`, "hello"},
		{`"he\"llo"`, `he"llo`},
		{`"he\\llo"`, `he\llo`},
		{`"line\nbreak"`, "line\nbreak"},
		{`bare`, "bare"},
		{`""`, ""},
	}
	for _, tt := range tests {
		got, err := unquote(tt.input)
		if err != nil {
			t.Errorf("unquote(%q) error = %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("unquote(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestQuote(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"hello", `"hello"`},
		{`he"llo`, `"he\"llo"`},
		{`he\llo`, `"he\\llo"`},
		{"line\nbreak", `"line\nbreak"`},
		{"", `""`},
	}
	for _, tt := range tests {
		got := quote(tt.input)
		if got != tt.want {
			t.Errorf("quote(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestQuoteUnquoteRoundTrip(t *testing.T) {
	inputs := []string{
		"simple",
		`with "quotes"`,
		`with \ backslash`,
		"with\ttab",
		"with\nnewline",
		"http://example.com/path?query=1&other=2",
		"",
	}
	for _, input := range inputs {
		quoted := quote(input)
		got, err := unquote(quoted)
		if err != nil {
			t.Errorf("unquote(quote(%q)) error = %v", input, err)
			continue
		}
		if got != input {
			t.Errorf("unquote(quote(%q)) = %q, want %q", input, got, input)
		}
	}
}

func TestParseBoolValue(t *testing.T) {
	tests := []struct {
		input   string
		want    bool
		wantErr bool
	}{
		{"true", true, false},
		{"false", false, false},
		{"True", true, false},
		{"FALSE", false, false},
		{"yes", false, true},
		{"1", false, true},
		{"", false, true},
	}
	for _, tt := range tests {
		got, err := parseBoolValue(tt.input)
		if tt.wantErr {
			if err == nil {
				t.Errorf("parseBoolValue(%q) = %v, want error", tt.input, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseBoolValue(%q) error = %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("parseBoolValue(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestParseIntValue(t *testing.T) {
	tests := []struct {
		input   string
		want    int
		wantErr bool
	}{
		{"42", 42, false},
		{"0", 0, false},
		{"-5", -5, false},
		{"abc", 0, true},
		{"3.14", 0, true},
		{"", 0, true},
	}
	for _, tt := range tests {
		got, err := parseIntValue(tt.input)
		if tt.wantErr {
			if err == nil {
				t.Errorf("parseIntValue(%q) = %v, want error", tt.input, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseIntValue(%q) error = %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("parseIntValue(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestParseDurationValue(t *testing.T) {
	tests := []struct {
		input   string
		want    time.Duration
		wantErr bool
	}{
		{`"10s"`, 10 * time.Second, false},
		{`"5m"`, 5 * time.Minute, false},
		{`"1h30m"`, 90 * time.Minute, false},
		{`"100ms"`, 100 * time.Millisecond, false},
		{`10s`, 10 * time.Second, false}, // bare value accepted
		{`"notaduration"`, 0, true},
		{`""`, 0, true},
	}
	for _, tt := range tests {
		got, err := parseDurationValue(tt.input)
		if tt.wantErr {
			if err == nil {
				t.Errorf("parseDurationValue(%q) = %v, want error", tt.input, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseDurationValue(%q) error = %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("parseDurationValue(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestMarshalTOML_ProducesParseableOutput(t *testing.T) {
	cfg := Defaults()
	cfg.Theme = "dark"
	cfg.Interface = "wlan0"
	cfg.Timeouts.Command = 3 * time.Second

	data := marshalTOML(cfg)
	entries, warnings, err := parseTOML(data)
	if err != nil {
		t.Fatalf("parseTOML(marshalTOML()) error = %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("parseTOML(marshalTOML()) warnings = %v, want none", warnings)
	}
	if len(entries) == 0 {
		t.Error("parseTOML(marshalTOML()) returned no entries")
	}
}

func TestMarshalTOML_ContainsAllKeys(t *testing.T) {
	cfg := Defaults()
	data := string(marshalTOML(cfg))

	expectedKeys := []string{
		"theme", "color", "ascii",
		"scan_interval_seconds", "auto_repair",
		"confirm_destructive", "show_config_preview", "verify_internet",
		"verify_dns_host", "verify_http_url",
		"log_level", "log_file", "backend", "interface", "debug",
		"[timeouts]",
		"preflight", "prepare", "authenticate", "address",
		"resolve", "verify", "command",
	}
	for _, key := range expectedKeys {
		if !strings.Contains(data, key) {
			t.Errorf("marshalTOML() output missing key %q", key)
		}
	}
}
