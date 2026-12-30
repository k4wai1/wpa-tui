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

	Banner lipgloss.Style
	Border lipgloss.Style
}

// NewStyles builds the shared style set for a theme.
func NewStyles(t Theme) Styles {
	p := t.Palette
	return Styles{
		Theme: t,

		Header: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Foreground).
			BorderBottom(true).
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(p.Border),
		HeaderTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Accent),
		HeaderStatus: lipgloss.NewStyle().
			Foreground(p.Foreground),
		HeaderMuted: lipgloss.NewStyle().
			Foreground(p.Muted),

		TabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.SelectedFg).
			Background(p.SelectedBg).
			Padding(0, 1),
		TabInactive: lipgloss.NewStyle().
			Foreground(p.Muted).
			Padding(0, 1),

		HelpKey: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Accent),
		HelpDesc: lipgloss.NewStyle().
			Foreground(p.Muted),

		Title: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Foreground),
		Subtitle: lipgloss.NewStyle().
			Foreground(p.Muted),
		Body: lipgloss.NewStyle().
			Foreground(p.Foreground),
		Muted: lipgloss.NewStyle().
			Foreground(p.Muted),

		Success: lipgloss.NewStyle().Foreground(p.Success),
		Warning: lipgloss.NewStyle().Foreground(p.Warning),
		Error:   lipgloss.NewStyle().Foreground(p.Error),
		Info:    lipgloss.NewStyle().Foreground(p.Info),

		Selected: lipgloss.NewStyle().
			Foreground(p.SelectedFg).
			Background(p.SelectedBg),
		Cursor: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Accent),
		ListItem: lipgloss.NewStyle().
			Foreground(p.Foreground),
		ListHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Muted),

		ModalBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(p.Border).
			Padding(1, 2),
		ModalTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Foreground),
		ModalButton: lipgloss.NewStyle().
			Foreground(p.Muted).
			Padding(0, 2),
		ModalButtonActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.SelectedFg).
			Background(p.SelectedBg).
			Padding(0, 2),

		ProgressBar: lipgloss.NewStyle().
			Foreground(p.Muted),
		ProgressFill: lipgloss.NewStyle().
			Foreground(p.Accent),

		Input: lipgloss.NewStyle().
			Foreground(p.Foreground),
		InputFocused: lipgloss.NewStyle().
			Foreground(p.Foreground).
			Bold(true),
		InputError: lipgloss.NewStyle().
			Foreground(p.Error),
		FieldLabel: lipgloss.NewStyle().
			Bold(true).
			Foreground(p.Foreground),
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
	}
}
