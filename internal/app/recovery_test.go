package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/backend/fake"
	"github.com/k4wai1/wpa-tui/internal/recovery"
)

func sampleOffer() recovery.Offer {
	return recovery.Offer{
		Kind:        recovery.OfferRestoreSnapshot,
		Severity:    "disruptive",
		Files:       []string{"/etc/dhcpcd.conf", "/etc/wpa_supplicant/wpa_supplicant.conf"},
		Description: "Restore configuration files from the pre-operation snapshot and reload the affected services.",
		Op: recovery.PendingOp{
			ID: "op-1", Operation: "connect", Status: recovery.StatusInProgress,
			CreatedAt: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC), SnapshotID: "op-1", Restorable: true, Pending: true,
		},
	}
}

func TestRecoveryOfferModalContentAndDefaultDecline(t *testing.T) {
	model := NewModel(fake.New())
	model.Width, model.Height = 80, 24
	model.OfferRecovery(sampleOffer())
	if !model.PendingRecovery {
		t.Fatal("offer did not mark the pending operation")
	}
	if model.Modal.Kind != ModalConfirm || model.Modal.Action != "recovery" {
		t.Fatalf("modal = %+v", model.Modal)
	}
	if model.Modal.Selected != 0 || model.Modal.Options[0] != "Decline" {
		t.Fatalf("default option is not Decline: %+v", model.Modal)
	}
	for _, want := range []string{"Operation: connect", "Started: 2026-12-30 12:00:00 UTC", "Severity: disruptive", "/etc/wpa_supplicant/wpa_supplicant.conf", "Action: Restore configuration files"} {
		if !strings.Contains(model.Modal.Body, want) {
			t.Fatalf("body missing %q:\n%s", want, model.Modal.Body)
		}
	}
	view := model.View()
	for _, want := range []string{"Restore interrupted operation?", "> [ Decline ]", "[ Restore ]", "[ Details ]", "tab/←/→", "esc decline"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}
}

func TestRecoveryOfferDetailsToggleAndHelp(t *testing.T) {
	model := NewModel(fake.New())
	model.Width, model.Height = 60, 18
	model.OfferRecovery(sampleOffer())

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = updated.(Model)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = updated.(Model)
	if model.Modal.Selected != 2 {
		t.Fatalf("selected = %d, want 2 (Details)", model.Modal.Selected)
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if !model.Modal.ShowDetails || model.Modal.Options[2] != "Hide details" {
		t.Fatalf("details not expanded: %+v", model.Modal)
	}
	if !strings.Contains(model.View(), "Declining keeps pending-op.json") {
		t.Fatalf("details text not rendered:\n%s", model.View())
	}
	for _, line := range strings.Split(model.View(), "\n") {
		if len([]rune(line)) > 60 {
			t.Fatalf("line exceeds 60 columns at 60x18: %q", line)
		}
	}

	// Contextual help returns to the offer when closed.
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	model = updated.(Model)
	if model.Modal.Kind != ModalHelp || !model.recoveryHelp {
		t.Fatalf("help modal = %+v, recoveryHelp=%v", model.Modal, model.recoveryHelp)
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	model = updated.(Model)
	if model.Modal.Action != "recovery" || model.Modal.Kind != ModalConfirm {
		t.Fatalf("closing help did not return to the offer: %+v", model.Modal)
	}
	if !model.PendingRecovery {
		t.Fatal("help/esc resolved the pending operation")
	}
}

func TestRecoveryDeclineKeepsPending(t *testing.T) {
	model := NewModel(fake.New())
	model.Width, model.Height = 80, 24
	declined := 0
	model.DeclineRecovery = func(offer recovery.Offer) {
		declined++
		if offer.Op.ID != "op-1" {
			t.Fatalf("declined offer id = %q", offer.Op.ID)
		}
	}
	applied := 0
	model.ApplyRecovery = func(context.Context, recovery.Offer) (recovery.Result, error) {
		applied++
		return recovery.Result{}, nil
	}
	model.OfferRecovery(sampleOffer())
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if declined != 1 || applied != 0 {
		t.Fatalf("declined=%d applied=%d", declined, applied)
	}
	if model.Modal.Kind != ModalNone || !model.PendingRecovery || model.RecoveryOffer == nil {
		t.Fatalf("decline state = modal=%+v pending=%v offer=%+v", model.Modal, model.PendingRecovery, model.RecoveryOffer)
	}
	if len(model.Toasts) == 0 || !strings.Contains(model.Toasts[len(model.Toasts)-1].Message, "Restore declined") {
		t.Fatalf("toasts = %+v", model.Toasts)
	}

	// Esc also declines without applying.
	model.OfferRecovery(sampleOffer())
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	model = updated.(Model)
	if declined != 2 || applied != 0 || !model.PendingRecovery {
		t.Fatalf("esc decline: declined=%d applied=%d pending=%v", declined, applied, model.PendingRecovery)
	}
}

func TestRecoveryRestoreRunsOnlyAfterConfirmation(t *testing.T) {
	model := NewModel(fake.New())
	model.Width, model.Height = 80, 24
	var appliedOffer recovery.Offer
	model.ApplyRecovery = func(_ context.Context, offer recovery.Offer) (recovery.Result, error) {
		appliedOffer = offer
		return recovery.Result{Outcome: recovery.OutcomeRestored, OpID: offer.Op.ID, Message: "Configuration restored from the pending snapshot."}, nil
	}
	model.OfferRecovery(sampleOffer())
	// Move to Restore (option 1) and confirm.
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = updated.(Model)
	if model.Modal.Selected != 1 {
		t.Fatalf("selected = %d", model.Modal.Selected)
	}
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("confirming Restore did not start a command")
	}
	if appliedOffer.Op.ID != "" {
		t.Fatalf("apply invoked before the command ran: %+v", appliedOffer)
	}
	msg := cmd()
	if appliedOffer.Op.ID != "op-1" {
		t.Fatalf("apply not invoked with the offer: %+v", appliedOffer)
	}
	updated, _ = model.Update(msg)
	model = updated.(Model)
	if model.PendingRecovery || model.RecoveryOffer != nil {
		t.Fatalf("successful restore did not clear pending state: %+v", model)
	}
	if len(model.Toasts) == 0 || !strings.Contains(model.Toasts[len(model.Toasts)-1].Message, "Configuration restored") {
		t.Fatalf("toasts = %+v", model.Toasts)
	}
}

func TestRecoveryRestoreErrorKeepsPending(t *testing.T) {
	model := NewModel(fake.New())
	model.Width, model.Height = 80, 24
	model.ApplyRecovery = func(context.Context, recovery.Offer) (recovery.Result, error) {
		return recovery.Result{}, backend.NewError("WPA-TUI-E019", "Pending operation snapshot invalid", "Corrupt snapshot.", "Review pending-op.json.", "")
	}
	model.OfferRecovery(sampleOffer())
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = updated.(Model)
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	if !model.PendingRecovery || model.RecoveryOffer == nil {
		t.Fatalf("failed restore cleared pending state: %+v", model)
	}
	last := model.Toasts[len(model.Toasts)-1]
	if last.Severity != ToastError || !strings.Contains(last.Message, "WPA-TUI-E019") {
		t.Fatalf("toast = %+v", last)
	}
}

func TestRecoveryReadOnlyDoesNotApply(t *testing.T) {
	b := fake.New()
	b.ReadOnlyValue = true
	model := NewModel(b)
	model.Width, model.Height = 80, 24
	applied := 0
	model.ApplyRecovery = func(context.Context, recovery.Offer) (recovery.Result, error) {
		applied++
		return recovery.Result{}, errors.New("should not run")
	}
	model.OfferRecovery(sampleOffer())
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = updated.(Model)
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if cmd != nil || applied != 0 {
		t.Fatal("read-only mode started a recovery mutation")
	}
	if !model.PendingRecovery {
		t.Fatal("read-only rejection cleared pending state")
	}
}

func TestPendingRecoveryBlocksNewConnection(t *testing.T) {
	b := fake.New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
	model := NewModel(b)
	model.Interface = "wlan0"
	model.SetPendingRecovery(true)
	_, err := model.startConnect(backend.ConnectRequest{
		Network:     backend.Network{SSID: "Example", Security: "Open"},
		Credentials: backend.Credentials{Security: backend.SecurityOpen},
	})
	if err == nil || backend.ErrorCode(err) != "WPA-TUI-E006" || !strings.Contains(backend.Normalize(err).Title, "Pending operation unresolved") {
		t.Fatalf("startConnect error = %v", err)
	}
	if op, ok := model.Coordinator.Current(); ok {
		t.Fatalf("connection operation started while recovery pending: %+v", op)
	}

	// After resolving the pending operation, connecting is allowed again.
	model.SetPendingRecovery(false)
	cmd, err := model.startConnect(backend.ConnectRequest{
		Network:     backend.Network{SSID: "Example", Security: "Open"},
		Credentials: backend.Credentials{Security: backend.SecurityOpen},
	})
	if err != nil || cmd == nil {
		t.Fatalf("startConnect after resolution: cmd=%v err=%v", cmd, err)
	}
}
