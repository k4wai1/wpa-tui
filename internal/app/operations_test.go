package app

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestCoordinatorSerializesAndCancels(t *testing.T) {
	var coordinator Coordinator
	ctx, first, err := coordinator.Start(context.Background(), "connect", StateConnecting)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = coordinator.Start(context.Background(), "scan", StateScanning); !errors.Is(err, ErrOperationActive) {
		t.Fatalf("expected active error, got %v", err)
	}
	if !coordinator.Update(first.ID, "Authenticate", "waiting", "Associating", 0.5) {
		t.Fatal("update rejected")
	}
	if !coordinator.Cancel(first.ID) {
		t.Fatal("cancel rejected")
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("context not canceled")
	}
	if !coordinator.Finish(first.ID) {
		t.Fatal("finish rejected")
	}
	if _, ok := coordinator.Current(); ok {
		t.Fatal("operation still active")
	}
}

func TestSectionNavigationAndHelp(t *testing.T) {
	if NextSection(SectionSettings, 1) != SectionNetworks {
		t.Fatal("tab did not wrap")
	}
	if NextSection(SectionNetworks, -1) != SectionSettings {
		t.Fatal("shift-tab did not wrap")
	}
	for i := 0; i < SectionCount(); i++ {
		if len(HelpFor(Section(i), false, false)) == 0 {
			t.Fatalf("missing help for section %d", i)
		}
	}
}

func TestConfirmationDefaultsToCancel(t *testing.T) {
	model := NewModel(nil)
	model.Modal = Modal{Kind: ModalConfirm, Options: []string{"Cancel", "Delete"}, Selected: 0}
	updated, _ := model.updateKey(keyMsg("enter"))
	got := updated.(Model)
	if got.Modal.Kind != ModalNone {
		t.Fatal("enter should dismiss cancel")
	}
	model.Modal = Modal{Kind: ModalConfirm, Options: []string{"Cancel", "Delete"}, Selected: 0}
	updated, _ = model.updateKey(keyMsg("tab"))
	updated, _ = updated.(Model).updateKey(keyMsg("enter"))
	if updated.(Model).Modal.Kind != ModalNone {
		t.Fatal("confirmation not handled")
	}
}

func TestFitSize(t *testing.T) {
	text := fitSize("abcdef\nsecond\nthird", 4, 2)
	if text != "abc…\nsec…" {
		t.Fatalf("unexpected fit: %q", text)
	}
}

func keyMsg(key string) tea.KeyMsg {
	switch key {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	}
}
