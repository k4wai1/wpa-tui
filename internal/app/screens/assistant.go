package screens

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

// AssistantState represents the state of the connection assistant.
type AssistantState int

const (
	AssistantLoading AssistantState = iota
	AssistantReady
	AssistantError
)

// AssistantSuggestion is one prioritized cause/action pair.
type AssistantSuggestion struct {
	Priority    int
	Cause       string
	Explanation string
	Action      string
	ErrorCode   string
}

// AssistantModel is the "Why can't I connect?" assistant (spec 006 FR-011).
type AssistantModel struct {
	BaseScreen

	State       AssistantState
	TargetSSID  string
	Suggestions []AssistantSuggestion
	Checks      []backend.HealthCheck
	Cursor      int
	Error       *backend.Error
	ReadOnly    bool

	Spinner ui.Spinner
}

// NewAssistantModel creates a new Assistant model.
func NewAssistantModel(ssid string) *AssistantModel {
	return &AssistantModel{
		State:      AssistantLoading,
		TargetSSID: ssid,
		Spinner:    ui.NewSpinner(),
	}
}

// Title returns the screen title.
func (m *AssistantModel) Title() string { return "Connection Assistant" }

// HelpEntries returns contextual help for the Assistant screen.
func (m *AssistantModel) HelpEntries() []ui.HelpEntry {
	return []ui.HelpEntry{
		{Key: "Enter", Desc: "Apply suggestion"},
		{Key: "r", Desc: "Re-run checks"},
		{Key: "Esc", Desc: "Close"},
	}
}

// SetResults updates the model with assistant results.
func (m *AssistantModel) SetResults(suggestions []AssistantSuggestion, checks []backend.HealthCheck) {
	m.Suggestions = suggestions
	m.Checks = checks
	m.State = AssistantReady
	m.Error = nil
}

// SetError sets the assistant to an error state.
func (m *AssistantModel) SetError(err *backend.Error) {
	m.Error = err
	m.State = AssistantError
}

// Update handles keyboard input for the Assistant screen.
func (m *AssistantModel) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)

	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k":
			if m.Cursor > 0 {
				m.Cursor--
			}
		case "down", "j":
			if m.Cursor < len(m.Suggestions)-1 {
				m.Cursor++
			}
		case "enter":
			if m.Cursor >= 0 && m.Cursor < len(m.Suggestions) {
				sug := m.Suggestions[m.Cursor]
				if sug.Action != "" {
					return m, func() tea.Msg {
						return ToastMsg{Severity: ui.ToastInfo, Message: "Action: " + sug.Action}
					}
				}
			}
		case "r":
			m.State = AssistantLoading
			return m, func() tea.Msg {
				return AssistantMsg{SSID: m.TargetSSID}
			}
		case "esc", "q":
			return m, func() tea.Msg {
				return NavigateMsg{Section: 0} // Back to Networks
			}
		}
	}
	return m, nil
}

// View renders the Assistant screen.
func (m *AssistantModel) View(s ui.Styles, width, height int) string {
	m.SetSize(width, height)
	t := s.Theme

	if width < ui.MinWidth || height < ui.MinHeight {
		return s.Warning.Render(ui.MinSizeWarning(ui.Size{Width: width, Height: height}))
	}

	var b strings.Builder

	title := "Why can't I connect?"
	if m.TargetSSID != "" {
		title = fmt.Sprintf("Why can't I connect to %q?", m.TargetSSID)
	}
	b.WriteString(s.Title.Render(title) + "\n\n")

	if m.ReadOnly {
		b.WriteString(ui.ReadOnlyBanner(s, width) + "\n")
	}

	switch m.State {
	case AssistantLoading:
		b.WriteString(s.Muted.Render(m.Spinner.Frame(t.ASCII)+" Running quick checks…") + "\n")

	case AssistantError:
		b.WriteString(s.Error.Render("[x] Assistant failed") + "\n\n")
		if m.Error != nil {
			b.WriteString(s.Body.Render(m.Error.Presentation(false)) + "\n")
		}
		b.WriteString("\n" + s.Muted.Render("Press r to retry · Esc to close") + "\n")

	case AssistantReady:
		if len(m.Suggestions) == 0 {
			b.WriteString(s.Success.Render("[ok] No obvious problems found.") + "\n")
			b.WriteString(s.Muted.Render("Your configuration looks correct. Try connecting again.") + "\n")
			return b.String()
		}

		b.WriteString(s.Subtitle.Render("Most likely causes:") + "\n\n")

		visibleHeight := height - 6
		lineCount := 0

		for i, sug := range m.Suggestions {
			if lineCount >= visibleHeight {
				break
			}

			marker := "  "
			if i == m.Cursor {
				marker = "> "
			}

			priority := fmt.Sprintf("%d.", sug.Priority)
			header := fmt.Sprintf("%s%s %s", marker, priority, sug.Cause)
			if sug.ErrorCode != "" {
				header += " [" + sug.ErrorCode + "]"
			}

			if i == m.Cursor {
				b.WriteString(s.Selected.Render(ui.Truncate(header, width, t.ASCII)) + "\n")
			} else {
				b.WriteString(s.Body.Render(ui.Truncate(header, width, t.ASCII)) + "\n")
			}
			lineCount++

			// Explanation (wrapped)
			for _, line := range ui.Wrap(sug.Explanation, width-6) {
				if lineCount >= visibleHeight {
					break
				}
				b.WriteString("      " + s.Muted.Render(line) + "\n")
				lineCount++
			}

			// Action
			if sug.Action != "" && lineCount < visibleHeight {
				b.WriteString("      " + s.Info.Render("→ "+sug.Action) + "\n")
				lineCount++
			}
			b.WriteString("\n")
			lineCount++
		}
	}

	return b.String()
}
