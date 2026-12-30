package app

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/recovery"
)

// RecoveryFinishedMsg reports the result of applying an accepted recovery
// offer. Errors are already normalized by the recovery service.
type RecoveryFinishedMsg struct {
	Result recovery.Result
	Err    error
}

// OfferRecovery queues the startup recovery confirmation modal. Nothing is
// restored until the user explicitly chooses Restore.
func (m *Model) OfferRecovery(offer recovery.Offer) {
	copyOffer := offer
	copyOffer.Files = append([]string(nil), offer.Files...)
	m.RecoveryOffer = &copyOffer
	m.PendingRecovery = true
	m.openRecoveryModal(false)
}

// SetPendingRecovery marks whether an unresolved pending operation exists
// (for example when the manifest or snapshot is invalid). While true, new
// connection attempts are blocked.
func (m *Model) SetPendingRecovery(pending bool) {
	m.PendingRecovery = pending
	if !pending {
		m.RecoveryOffer = nil
	}
}

func (m *Model) openRecoveryModal(showDetails bool) {
	if m.RecoveryOffer == nil {
		return
	}
	offer := *m.RecoveryOffer
	detailsLabel := "Details"
	if showDetails {
		detailsLabel = "Hide details"
	}
	m.Modal = Modal{
		Kind:          ModalConfirm,
		Title:         "Restore interrupted operation?",
		Body:          recoverySummary(offer),
		Details:       recoveryDetails(offer),
		ShowDetails:   showDetails,
		Options:       []string{"Decline", "Restore", detailsLabel},
		OptionActions: []string{"recovery-decline", "recovery-restore", "recovery-details"},
		Selected:      0, // Decline is the safe default.
		Dangerous:     offer.Severity != "safe",
		Action:        "recovery",
		Value:         "recovery",
	}
}

func recoverySummary(offer recovery.Offer) string {
	operation := offer.Op.Operation
	if operation == "" {
		operation = "pending operation"
	}
	lines := []string{
		"An interrupted operation is waiting for your decision.",
		"Operation: " + operation,
		"Started: " + offer.Op.CreatedAt.UTC().Format("2006-01-02 15:04:05 UTC"),
		"Severity: " + offer.Severity,
	}
	if offer.Kind == recovery.OfferRestoreSnapshot {
		files := "none"
		if len(offer.Files) > 0 {
			files = strings.Join(offer.Files, ", ")
		}
		lines = append(lines, "Files: "+files)
	}
	lines = append(lines, "Action: "+offer.Description)
	return strings.Join(lines, "\n")
}

func recoveryDetails(offer recovery.Offer) string {
	if offer.Kind == recovery.OfferRestoreSnapshot {
		return "Restoring overwrites the affected configuration files with the pre-operation snapshot and reloads services through the backend.\nDeclining keeps pending-op.json and the snapshot; the offer appears again on the next start and new connections stay blocked until it is resolved."
	}
	return "This operation has no snapshot. Restoring applies only the catalog remedy classified as safe (regenerate managed configuration blocks from saved profiles); no disruptive or destructive action runs without confirmation.\nDeclining keeps pending-op.json; the offer appears again on the next start and new connections stay blocked until it is resolved."
}

func (m Model) declineRecovery() (tea.Model, tea.Cmd) {
	offer := recovery.Offer{}
	if m.RecoveryOffer != nil {
		offer = *m.RecoveryOffer
	}
	if m.DeclineRecovery != nil && m.RecoveryOffer != nil {
		m.DeclineRecovery(offer)
	}
	m.Modal = Modal{}
	m.recoveryHelp = false
	return m, m.Notify(ToastInfo, "Restore declined. The pending operation is kept and will be offered again on the next start.")
}

func (m Model) applyRecovery(offer recovery.Offer) tea.Cmd {
	apply := m.ApplyRecovery
	timeout := m.commandTimeout()
	if timeout <= 0 {
		timeout = recovery.DefaultTimeout
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if apply == nil {
			return RecoveryFinishedMsg{Err: fmt.Errorf("recovery is unavailable")}
		}
		result, err := apply(ctx, offer)
		return RecoveryFinishedMsg{Result: result, Err: err}
	}
}
