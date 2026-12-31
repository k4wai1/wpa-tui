package ui

import "strings"

// ConfirmOption is one action button in a confirmation dialog.
type ConfirmOption struct {
	Label  string
	Action string
	Danger bool
}

// ConfirmDialog is the shared keyboard-first confirmation component used by
// destructive/disruptive confirmations and the startup recovery offer. The
// safe option is always first and focused by default; the destructive or
// primary action is never preselected.
type ConfirmDialog struct {
	Title       string
	Summary     string
	Details     string
	ShowDetails bool
	Options     []ConfirmOption
	Focus       int
	Width       int
}

// NewConfirmDialog builds a two-option confirmation with Cancel preselected.
func NewConfirmDialog(title, summary, confirmLabel, confirmAction string, danger bool) ConfirmDialog {
	return ConfirmDialog{
		Title:   title,
		Summary: summary,
		Options: []ConfirmOption{
			{Label: "Cancel", Action: "cancel"},
			{Label: confirmLabel, Action: confirmAction, Danger: danger},
		},
		Focus: 0,
	}
}

// MoveFocus moves the button focus cyclically.
func (d *ConfirmDialog) MoveFocus(delta int) {
	if len(d.Options) == 0 {
		return
	}
	d.Focus = (d.Focus + delta + len(d.Options)) % len(d.Options)
}

// Focused returns the focused option.
func (d ConfirmDialog) Focused() (ConfirmOption, bool) {
	if d.Focus < 0 || d.Focus >= len(d.Options) {
		return ConfirmOption{}, false
	}
	return d.Options[d.Focus], true
}

// ToggleDetails shows or hides the optional details section.
func (d *ConfirmDialog) ToggleDetails() {
	if d.Details != "" {
		d.ShowDetails = !d.ShowDetails
	}
}

// Body returns the visible body (summary plus details when expanded).
func (d ConfirmDialog) Body() string {
	if !d.ShowDetails || d.Details == "" {
		return d.Summary
	}
	if d.Summary == "" {
		return d.Details
	}
	return d.Summary + "\n\n" + d.Details
}

// Render draws the confirmation in the compact terminal style shared by the
// root model. width bounds body wrapping; zero uses a conservative default.
func (d ConfirmDialog) Render(width int) string {
	plain := NewStyles(ResolveTheme(ThemeOptions{Theme: ThemeDark, Color: ColorNever}))
	return d.RenderWithStyles(plain, width)
}

// RenderWithStyles draws the confirmation using the active styles palette.
func (d ConfirmDialog) RenderWithStyles(s Styles, width int) string {
	if width <= 0 {
		width = 78
	}
	bodyWidth := width - 6
	if bodyWidth < 20 {
		bodyWidth = 20
	}
	var out strings.Builder
	out.WriteString(s.Divider.Render("┌ ") + s.ModalTitle.Render(d.Title) + s.Divider.Render(" ─") + "\n")
	for _, line := range Wrap(d.Body(), bodyWidth) {
		out.WriteString(s.Body.Render(line))
		out.WriteByte('\n')
	}
	for i, option := range d.Options {
		label := "[ " + option.Label + " ]"
		if i == d.Focus {
			style := s.Cursor
			if option.Danger {
				style = s.Error
			}
			out.WriteString(style.Render("> "+label) + "  ")
		} else {
			out.WriteString(s.Muted.Render("  "+label) + "  ")
		}
	}
	if len(d.Options) > 0 {
		out.WriteByte('\n')
	}
	out.WriteString(s.Divider.Render("└─"))
	return out.String()
}
