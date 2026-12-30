package diag

import (
	"testing"
)

// TestAssistantPrioritizesRootCauses verifies blocking layers (radio/interface)
// rank above downstream symptoms (DNS/internet).
func TestAssistantPrioritizesRootCauses(t *testing.T) {
	results := []Result{
		{ID: "network", Title: "Network", Status: StatusWarn, ErrorCode: Code("E012")},     // warning
		{ID: "interface", Title: "Interface", Status: StatusFail, ErrorCode: Code("E003")}, // critical
		{ID: "radio", Title: "Radio", Status: StatusFail, ErrorCode: Code("E001")},         // error
		{ID: "dns", Title: "DNS", Status: StatusWarn, ErrorCode: Code("E011")},             // warning
	}
	suggestions := (Assistant{}).Explain(results)
	if len(suggestions) != 4 {
		t.Fatalf("expected 4 suggestions, got %d", len(suggestions))
	}
	// First must be the critical E003 (no interface).
	if suggestions[0].Code != Code("E003") {
		t.Errorf("top suggestion = %s, want E003 (critical)", suggestions[0].Code)
	}
	// Ranks are sequential from 1.
	for i, s := range suggestions {
		if s.Rank != i+1 {
			t.Errorf("suggestion %d has rank %d", i, s.Rank)
		}
	}
	// Critical (E003) < error (E001) < warning (E011/E012).
	if suggestions[1].Code != Code("E001") {
		t.Errorf("second suggestion = %s, want E001 (error)", suggestions[1].Code)
	}
}

// TestAssistantIncludesCauseAndAction verifies suggestions carry catalog
// cause/action text.
func TestAssistantIncludesCauseAndAction(t *testing.T) {
	results := []Result{
		{ID: "supplicant", Title: "Supplicant", Status: StatusFail, ErrorCode: Code("E005")},
	}
	suggestions := (Assistant{}).Explain(results)
	if len(suggestions) != 1 {
		t.Fatalf("expected 1 suggestion, got %d", len(suggestions))
	}
	spec, _ := Lookup("E005")
	s := suggestions[0]
	if s.Title != spec.Title || s.Cause != spec.Cause || s.Action != spec.Action {
		t.Errorf("suggestion does not match catalog:\n%+v\nwant title=%q cause=%q action=%q", s, spec.Title, spec.Cause, spec.Action)
	}
}

// TestAssistantDeduplicates verifies repeated codes appear once.
func TestAssistantDeduplicates(t *testing.T) {
	results := []Result{
		{ID: "a", Title: "A", Status: StatusFail, ErrorCode: Code("E005")},
		{ID: "b", Title: "B", Status: StatusFail, ErrorCode: Code("E005")},
	}
	suggestions := (Assistant{}).Explain(results)
	if len(suggestions) != 1 {
		t.Errorf("expected dedup to 1 suggestion, got %d", len(suggestions))
	}
}

// TestAssistantHealthy verifies no failures yields no suggestions.
func TestAssistantHealthy(t *testing.T) {
	results := []Result{
		{ID: "radio", Title: "Radio", Status: StatusPass},
		{ID: "network", Title: "Network", Status: StatusPass},
	}
	if s := (Assistant{}).Explain(results); len(s) != 0 {
		t.Errorf("healthy results should yield no suggestions, got %+v", s)
	}
}

// TestAssistantDeterministic verifies stable ordering across runs.
func TestAssistantDeterministic(t *testing.T) {
	results := []Result{
		{ID: "network", Status: StatusWarn, ErrorCode: Code("E012")},
		{ID: "radio", Status: StatusFail, ErrorCode: Code("E001")},
		{ID: "interface", Status: StatusFail, ErrorCode: Code("E003")},
	}
	a := (Assistant{}).Explain(results)
	b := (Assistant{}).Explain(results)
	if len(a) != len(b) {
		t.Fatalf("non-deterministic length")
	}
	for i := range a {
		if a[i].Code != b[i].Code || a[i].Rank != b[i].Rank {
			t.Errorf("non-deterministic ordering at %d", i)
		}
	}
}
