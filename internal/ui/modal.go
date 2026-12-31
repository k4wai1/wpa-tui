package ui

import (
	"strings"
)

// ModalKind identifies the type of modal dialog.
type ModalKind int

const (
	ModalConfirm ModalKind = iota
	ModalInfo
	ModalInput
	ModalProgress
	ModalDiff
)

// ModalButton describes a button in a confirmation dialog.
type ModalButton struct {
	Label   string
	Value   string // returned when activated
	Danger  bool   // destructive action styling
	Default bool   // preselected
}

// Modal is a focus-trapping dialog.
type Modal struct {
	Kind    ModalKind
	Title   string
	Body    string
	Buttons []ModalButton
	Focus   int // index into Buttons
	Width   int
}

// NewConfirmModal builds a confirmation dialog with Cancel preselected.
// The destructive/primary action is never the default (constitution IV).
func NewConfirmModal(title, body, confirmLabel, confirmValue string, danger bool) Modal {
	return Modal{
		Kind:  ModalConfirm,
		Title: title,
		Body:  body,
		Buttons: []ModalButton{
			{Label: "Cancel", Value: "cancel", Default: true},
			{Label: confirmLabel, Value: confirmValue, Danger: danger},
		},
		Focus: 0, // Cancel preselected
	}
}

// NewInfoModal builds a simple informational dialog with a single Close button.
func NewInfoModal(title, body string) Modal {
	return Modal{
		Kind:  ModalInfo,
		Title: title,
		Body:  body,
		Buttons: []ModalButton{
			{Label: "Close", Value: "close", Default: true},
		},
		Focus: 0,
	}
}

// MoveFocus moves the button focus left/right (or up/down).
func (m *Modal) MoveFocus(delta int) {
	if len(m.Buttons) == 0 {
		return
	}
	m.Focus = (m.Focus + delta + len(m.Buttons)) % len(m.Buttons)
}

// FocusedButton returns the currently focused button.
func (m *Modal) FocusedButton() (ModalButton, bool) {
	if m.Focus < 0 || m.Focus >= len(m.Buttons) {
		return ModalButton{}, false
	}
	return m.Buttons[m.Focus], true
}

// Render draws the modal centered within the given dimensions.
func (m Modal) Render(s Styles, screenW, screenH int) string {
	w := m.Width
	if w <= 0 || w > screenW-4 {
		w = screenW - 4
	}
	if w < 30 {
		w = 30
	}
	if w > screenW {
		w = screenW
	}

	var b strings.Builder
	b.WriteString(s.ModalTitle.Render(m.Title) + "\n")
	b.WriteString(s.Divider.Render(strings.Repeat("─", lipglossWidth(m.Title))) + "\n\n")

	for _, line := range Wrap(m.Body, w-6) {
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")

	var buttons []string
	for i, btn := range m.Buttons {
		label := "[ " + btn.Label + " ]"
		if btn.Danger {
			label = "( " + btn.Label + " )"
		}
		if i == m.Focus {
			buttons = append(buttons, s.ModalButtonActive.Render(label))
		} else {
			buttons = append(buttons, s.ModalButton.Render(label))
		}
	}
	b.WriteString(strings.Join(buttons, "    "))

	content := s.ModalBox.Width(w).Render(b.String())
	return PlaceCentered(content, screenW, screenH)
}

func lipglossWidth(s string) int {
	w := 0
	for _, r := range s {
		if r > 127 {
			w += 2
		} else {
			w++
		}
	}
	return w
}

// PlaceCentered places content in the center of a screenW x screenH area.
func PlaceCentered(content string, screenW, screenH int) string {
	lines := strings.Split(content, "\n")
	contentH := len(lines)
	contentW := 0
	for _, l := range lines {
		if w := lipglossWidth(l); w > contentW {
			contentW = w
		}
	}
	padLeft := (screenW - contentW) / 2
	if padLeft < 0 {
		padLeft = 0
	}
	padTop := (screenH - contentH) / 2
	if padTop < 0 {
		padTop = 0
	}
	var out strings.Builder
	for i := 0; i < padTop; i++ {
		out.WriteString("\n")
	}
	for _, l := range lines {
		out.WriteString(strings.Repeat(" ", padLeft))
		out.WriteString(l)
		out.WriteString("\n")
	}
	return out.String()
}
