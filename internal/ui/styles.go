package ui

import "github.com/charmbracelet/lipgloss"

// Styles holds shared Lip Gloss styles derived from a Theme.
type Styles struct {
	Theme Theme

	Header       lipgloss.Style
	HeaderTitle  lipgloss.Style
	HeaderStatus lipgloss.Style
	HeaderMuted  lipgloss.Style

	TabActive   lipgloss.Style
	TabInactive lipgloss.Style

	HelpKey  lipgloss.Style
	HelpDesc lipgloss.Style

	Title    lipgloss.Style
	Subtitle lipgloss.Style
	Body     lipgloss.Style
	Muted    lipgloss.Style

	Success lipgloss.Style
	Warning lipgloss.Style
	Error   lipgloss.Style
	Info    lipgloss.Style

	Selected   lipgloss.Style
	Cursor     lipgloss.Style
	Marker     lipgloss.Style
	ListItem   lipgloss.Style
	ListHeader lipgloss.Style

	ModalBox          lipgloss.Style
	ModalTitle        lipgloss.Style
	ModalButton       lipgloss.Style
	ModalButtonActive lipgloss.Style

	ProgressBar  lipgloss.Style
	ProgressFill lipgloss.Style

	Input        lipgloss.Style
	InputFocused lipgloss.Style
	InputError   lipgloss.Style
	FieldLabel   lipgloss.Style
	FieldError   lipgloss.Style

	ToastInfo    lipgloss.Style
	ToastSuccess lipgloss.Style
	ToastWarning lipgloss.Style
	ToastError   lipgloss.Style

	Banner  lipgloss.Style
	Border  lipgloss.Style
	Divider lipgloss.Style
}

// NewStyles builds the shared style set for a theme.
func NewStyles(t Theme) Styles {
	p := t.Palette
	return Styles{
		Theme: t,

		Header: lipgloss.NewStyle().
			BorderBottom(true).
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(p.Border).
			PaddingBottom(0),
		HeaderTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Accent),
		HeaderStatus: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Foreground),
		HeaderMuted: lipgloss.NewStyle().
			Foreground(p.Muted),

		TabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Accent),
		TabInactive: lipgloss.NewStyle().
			Foreground(p.Muted),

		HelpKey: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Accent),
		HelpDesc: lipgloss.NewStyle().
			Foreground(p.Muted),

		Title: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Accent),
		Subtitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Highlight),
		Body: lipgloss.NewStyle().
			Foreground(p.Foreground),
		Muted: lipgloss.NewStyle().
			Foreground(p.Muted),

		Success: lipgloss.NewStyle().Foreground(p.Success),
		Warning: lipgloss.NewStyle().Foreground(p.Warning),
		Error:   lipgloss.NewStyle().Bold(true).Foreground(p.Error),
		Info:    lipgloss.NewStyle().Foreground(p.Info),

		Selected: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Foreground),
		Cursor: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Accent),
		Marker: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Accent),
		ListItem: lipgloss.NewStyle().
			Foreground(p.Foreground),
		ListHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Highlight).
			Underline(true),

		ModalBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(p.Accent).
			Padding(1, 2),
		ModalTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Accent),
		ModalButton: lipgloss.NewStyle().
			Foreground(p.Muted).
			Padding(0, 1),
		ModalButtonActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.SelectedFg).
			Background(p.SelectedBg).
			Padding(0, 1),

		ProgressBar: lipgloss.NewStyle().
			Foreground(p.Border),
		ProgressFill: lipgloss.NewStyle().
			Foreground(p.Accent),

		Input: lipgloss.NewStyle().
			Foreground(p.Foreground),
		InputFocused: lipgloss.NewStyle().
			Foreground(p.Accent).
			Bold(true),
		InputError: lipgloss.NewStyle().
			Foreground(p.Error),
		FieldLabel: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Info),
		FieldError: lipgloss.NewStyle().
			Foreground(p.Error),

		ToastInfo: lipgloss.NewStyle().
			Foreground(p.Info),
		ToastSuccess: lipgloss.NewStyle().
			Foreground(p.Success),
		ToastWarning: lipgloss.NewStyle().
			Foreground(p.Warning),
		ToastError: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Error),

		Banner: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Warning),
		Border: lipgloss.NewStyle().
			Foreground(p.Border),
		Divider: lipgloss.NewStyle().
			Foreground(p.Border),
	}
}

// Heading renders a screen heading with the accent bar used across the TUI.
func Heading(s Styles, title string) string {
	marker := "▌ "
	if s.Theme.ASCII {
		marker = "> "
	}
	return s.Cursor.Render(marker) + s.Title.Render(title)
}

// Row renders a list row with the gophertube-style accent bar on selection.
// Selection never relies on color alone because the marker changes too.
func Row(s Styles, selected bool, text string, width int, ascii bool) string {
	if width <= 2 {
		return ""
	}
	marker := "  "
	if selected {
		marker = "▌ "
		if ascii {
			marker = "> "
		}
	}
	line := Truncate(text, width-2, ascii)
	if selected {
		return s.Cursor.Render(marker) + s.Selected.Render(line)
	}
	return "  " + s.ListItem.Render(line)
}

// DividerLine returns a muted horizontal rule of width cells.
func DividerLine(s Styles, width int) string {
	if width < 1 {
		return ""
	}
	char := "─"
	if s.Theme.ASCII {
		char = "-"
	}
	return s.Divider.Render(repeat(char, width))
}

func repeat(s string, n int) string {
	if n <= 0 {
		return ""
	}
	out := make([]byte, 0, len(s)*n)
	for i := 0; i < n; i++ {
		out = append(out, s...)
	}
	return string(out)
}
