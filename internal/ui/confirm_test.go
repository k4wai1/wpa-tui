package ui

import (
	"strings"
	"testing"
)

func TestConfirmDialogDefaultsAndDetails(t *testing.T) {
	dialog := NewConfirmDialog("Forget network?", "This removes the profile.", "Forget network", "forget", true)
	if dialog.Focus != 0 {
		t.Fatalf("focus = %d, want 0 (safe option)", dialog.Focus)
	}
	focused, ok := dialog.Focused()
	if !ok || focused.Action != "cancel" {
		t.Fatalf("focused = %+v, %v", focused, ok)
	}
	dialog.MoveFocus(1)
	focused, _ = dialog.Focused()
	if focused.Action != "forget" || !focused.Danger {
		t.Fatalf("confirm option = %+v", focused)
	}
	dialog.MoveFocus(1)
	if focused, _ = dialog.Focused(); focused.Action != "cancel" {
		t.Fatalf("focus did not wrap: %+v", focused)
	}

	rendered := dialog.Render(80)
	for _, want := range []string{"┌ Forget network? ─", "This removes the profile.", "> [ Cancel ]", "[ Forget network ]", "└─"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("render missing %q:\n%s", want, rendered)
		}
	}
}

func TestConfirmDialogOptionalDetailsAndSmallWidth(t *testing.T) {
	dialog := ConfirmDialog{
		Title:   "Restore interrupted operation?",
		Summary: "An operation was interrupted.",
		Details: "Restoring overwrites the affected configuration files and reloads services.",
		Options: []ConfirmOption{
			{Label: "Decline", Action: "recovery-decline"},
			{Label: "Restore", Action: "recovery-restore"},
			{Label: "Details", Action: "recovery-details"},
		},
		Focus: 2,
	}
	if strings.Contains(dialog.Render(60), "overwrites") {
		t.Fatal("details visible before expansion")
	}
	dialog.ToggleDetails()
	expanded := dialog.Render(60)
	if !strings.Contains(expanded, "overwrites") || !strings.Contains(expanded, "> [ Details ]") {
		t.Fatalf("expanded dialog missing details or focus:\n%s", expanded)
	}
	for _, line := range strings.Split(expanded, "\n") {
		if len([]rune(line)) > 60 {
			t.Fatalf("line exceeds 60 columns: %q", line)
		}
	}
	dialog.ToggleDetails()
	if dialog.ShowDetails {
		t.Fatal("details did not collapse")
	}
}
