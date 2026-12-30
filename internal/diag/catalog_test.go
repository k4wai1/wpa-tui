package diag

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestCatalogComplete verifies every code E001-E019 exists, is unique, and has
// complete metadata (FR-003, FR-004).
func TestCatalogComplete(t *testing.T) {
	all := All()
	if len(all) != 19 {
		t.Fatalf("expected 19 catalog entries, got %d", len(all))
	}
	seen := make(map[string]bool)
	for i := 1; i <= 19; i++ {
		want := fmt.Sprintf("WPA-TUI-E%03d", i)
		spec, ok := Lookup(want)
		if !ok {
			t.Errorf("missing catalog entry %s", want)
			continue
		}
		if seen[spec.Code] {
			t.Errorf("duplicate catalog code %s", spec.Code)
		}
		seen[spec.Code] = true
		if err := spec.Validate(); err != nil {
			t.Errorf("%s invalid: %v", want, err)
		}
		if spec.Code != want {
			t.Errorf("Lookup(%q) returned code %q", want, spec.Code)
		}
	}
	if len(seen) != len(all) {
		t.Errorf("catalog has %d unique codes but %d entries", len(seen), len(all))
	}
}

// TestCatalogLookupShortForms verifies codes resolve with or without prefix.
func TestCatalogLookupShortForms(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"E001", "WPA-TUI-E001"},
		{"WPA-TUI-E009", "WPA-TUI-E009"},
		{"e018", "WPA-TUI-e018"}, // unknown short codes are passed through prefixed
	} {
		if got := Code(tc.in); got != tc.want {
			t.Errorf("Code(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if spec, ok := Lookup("E005"); !ok || spec.Title != "Supplicant unavailable" {
		t.Errorf("Lookup(E005) = %+v, %t", spec, ok)
	}
	if _, ok := Lookup("E999"); ok {
		t.Errorf("Lookup(E999) should not exist")
	}
}

// TestCatalogSeverities verifies the severity of each code matches the
// documented catalog conceptually.
func TestCatalogSeverities(t *testing.T) {
	want := map[string]Severity{
		"WPA-TUI-E001": SeverityError, "WPA-TUI-E002": SeverityError,
		"WPA-TUI-E003": SeverityCritical, "WPA-TUI-E004": SeverityError,
		"WPA-TUI-E005": SeverityError, "WPA-TUI-E006": SeverityError,
		"WPA-TUI-E007": SeverityError, "WPA-TUI-E008": SeverityWarning,
		"WPA-TUI-E009": SeverityError, "WPA-TUI-E010": SeverityError,
		"WPA-TUI-E011": SeverityWarning, "WPA-TUI-E012": SeverityWarning,
		"WPA-TUI-E013": SeverityInfo, "WPA-TUI-E014": SeverityWarning,
		"WPA-TUI-E015": SeverityError, "WPA-TUI-E016": SeverityError,
		"WPA-TUI-E017": SeverityError, "WPA-TUI-E018": SeverityError, "WPA-TUI-E019": SeverityError,
	}
	for code, sev := range want {
		spec, ok := Lookup(code)
		if !ok {
			t.Errorf("missing %s", code)
			continue
		}
		if spec.Severity != sev {
			t.Errorf("%s severity = %s, want %s", code, spec.Severity, sev)
		}
	}
}

// TestCatalogRemedyClassification verifies remedy kinds and that codes which
// docs mark as having no automatic remedy indeed have none (FR-004, FR-005).
func TestCatalogRemedyClassification(t *testing.T) {
	// Codes with no automatic remedy (guided/physical actions only).
	for _, code := range []string{"E002", "E003", "E013", "E015", "E016", "E018", "E019"} {
		spec, _ := Lookup(code)
		if len(spec.Remedies) != 0 {
			t.Errorf("%s should have no automatic remedies, got %d", code, len(spec.Remedies))
		}
	}
	// Every remedy kind must be a known class and destructive must never be
	// marked safe.
	for _, spec := range All() {
		for i, r := range spec.Remedies {
			switch r.Kind {
			case RemedySafe, RemedyDisruptive, RemedyDestructive:
			default:
				t.Errorf("%s remedy %d has unknown kind %q", spec.Code, i, r.Kind)
			}
			if r.MaxAttempts < 1 {
				t.Errorf("%s remedy %d has MaxAttempts < 1", spec.Code, i)
			}
		}
	}
	// Spot-check documented classifications.
	cases := []struct {
		code  string
		index int
		kind  RemedyKind
	}{
		{"E001", 0, RemedySafe},
		{"E004", 0, RemedyDisruptive},
		{"E005", 0, RemedySafe},
		{"E005", 1, RemedyDisruptive},
		{"E009", 0, RemedySafe},
		{"E009", 1, RemedyDisruptive},
		{"E014", 0, RemedyDisruptive},
		{"E017", 0, RemedySafe},
	}
	for _, tc := range cases {
		spec, _ := Lookup(tc.code)
		if tc.index >= len(spec.Remedies) {
			t.Errorf("%s has no remedy %d", tc.code, tc.index)
			continue
		}
		if spec.Remedies[tc.index].Kind != tc.kind {
			t.Errorf("%s remedy %d kind = %s, want %s", tc.code, tc.index, spec.Remedies[tc.index].Kind, tc.kind)
		}
	}
}

// TestCatalogNeedsConfirmation verifies confirmation detection.
func TestCatalogNeedsConfirmation(t *testing.T) {
	if spec, _ := Lookup("E001"); spec.NeedsConfirmation() {
		t.Errorf("E001 (safe only) should not require confirmation")
	}
	if spec, _ := Lookup("E014"); !spec.NeedsConfirmation() {
		t.Errorf("E014 (disruptive) should require confirmation")
	}
	if spec, _ := Lookup("E005"); !spec.NeedsConfirmation() {
		t.Errorf("E005 (safe + disruptive) should require confirmation")
	}
}

// TestEveryCodeExercised runs every code E001-E019 through lookup, validation
// and the remediation engine so no catalog entry is dead (FR-003/FR-004 and the
// spec-006 acceptance criterion that each code has a classification test).
func TestEveryCodeExercised(t *testing.T) {
	for i := 1; i <= 19; i++ {
		code := fmt.Sprintf("E%03d", i)
		spec, ok := Lookup(code)
		if !ok {
			t.Errorf("%s missing from catalog", code)
			continue
		}
		if err := spec.Validate(); err != nil {
			t.Errorf("%s invalid: %v", code, err)
		}
		// Run the remediation ladder for the code with a permissive fake. Codes
		// with remedies must attempt them; codes without must be safe no-ops.
		b := &fakeBackend{}
		r := NewRemediator(b, PolicySafeAuto)
		r.Confirm = func(context.Context, string, int, Remedy) bool { return true }
		r.Sleep = func(context.Context, time.Duration) error { return nil }
		res := r.Remediate(context.Background(), code)
		if len(spec.Remedies) == 0 {
			if res.Applied || b.remedyCallCount() != 0 {
				t.Errorf("%s has no remedies but remediation acted", code)
			}
		} else if b.remedyCallCount() == 0 {
			t.Errorf("%s has remedies but none were attempted", code)
		}
		// The assistant must be able to explain a failure for this code.
		suggestions := (Assistant{}).Explain([]Result{{
			ID: "test", Title: spec.Title, Status: StatusFail, ErrorCode: spec.Code,
		}})
		if len(suggestions) != 1 || suggestions[0].Code != spec.Code {
			t.Errorf("%s not explainable by assistant: %+v", code, suggestions)
		}
	}
}

// TestCatalogTitlesEnglish verifies UI-facing catalog text is English (no
// Spanish-only words) per the constitution.
func TestCatalogTitlesEnglish(t *testing.T) {
	spanish := []string{"Configuración", "Interfaz", "Autenticación", "Direccionamiento", "Verificación", "Privilegios", "Sistema", "Señal"}
	for _, spec := range All() {
		joined := spec.Title + " " + spec.Layer + " " + spec.Cause + " " + spec.Action
		for _, word := range spanish {
			if strings.Contains(joined, word) {
				t.Errorf("%s contains Spanish UI text %q", spec.Code, word)
			}
		}
	}
}
