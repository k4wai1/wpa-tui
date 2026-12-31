package screens

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

// DiagnosticsState represents the loading state of the Diagnostics screen.
type DiagnosticsState int

const (
	DiagLoading DiagnosticsState = iota
	DiagReady
	DiagError
)

// DiagnosticsModel is the pure, testable model for the Diagnostics screen (spec 006).
type DiagnosticsModel struct {
	BaseScreen

	State    DiagnosticsState
	Checks   []backend.HealthCheck
	Cursor   int
	Offset   int
	Error    *backend.Error
	Running  bool
	ReadOnly bool

	// Detail view
	ShowDetail  bool
	DetailIndex int

	Spinner ui.Spinner
}

// NewDiagnosticsModel creates a new Diagnostics screen model.
func NewDiagnosticsModel() *DiagnosticsModel {
	return &DiagnosticsModel{
		State:   DiagLoading,
		Spinner: ui.NewSpinner(),
	}
}

// Title returns the screen title.
func (m *DiagnosticsModel) Title() string { return "Diagnostics" }

// HelpEntries returns contextual help for the Diagnostics screen.
func (m *DiagnosticsModel) HelpEntries() []ui.HelpEntry {
	if m.ShowDetail {
		return []ui.HelpEntry{
			{Key: "Enter", Desc: "Apply remedy"},
			{Key: "Esc", Desc: "Back"},
		}
	}
	return []ui.HelpEntry{
		{Key: "r", Desc: "Run checks"},
		{Key: "Enter", Desc: "Detail / remedy"},
		{Key: "x", Desc: "Export report"},
		{Key: "w", Desc: "Connection assistant"},
	}
}

// SetChecks updates the model with diagnostic results.
func (m *DiagnosticsModel) SetChecks(checks []backend.HealthCheck) {
	m.Checks = checks
	m.Running = false
	m.Error = nil
	m.State = DiagReady
	if m.Cursor >= len(checks) && len(checks) > 0 {
		m.Cursor = len(checks) - 1
	}
}

// SetError sets the screen to an error state.
func (m *DiagnosticsModel) SetError(err *backend.Error) {
	m.Error = err
	m.Running = false
	if len(m.Checks) == 0 {
		m.State = DiagError
	}
}

// SetRunning marks diagnostics as in progress.
func (m *DiagnosticsModel) SetRunning(running bool) {
	m.Running = running
	if running {
		m.State = DiagLoading
	}
}

// Update handles keyboard input for the Diagnostics screen.
func (m *DiagnosticsModel) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)

	case tea.KeyMsg:
		if m.ShowDetail {
			switch msg.String() {
			case "esc", "q":
				m.ShowDetail = false
				return m, nil
			case "enter":
				if check, ok := m.selectedCheck(); ok && check.Remediation != "" {
					return m, func() tea.Msg {
						return ConfirmMsg{
							Title:   "Apply remedy?",
							Body:    check.Remediation,
							Confirm: "Apply",
							Value:   "apply-remedy",
							Danger:  check.RequiresConfirmation,
						}
					}
				}
			}
			return m, nil
		}

		switch msg.String() {
		case "up", "k":
			if m.Cursor > 0 {
				m.Cursor--
			}
		case "down", "j":
			if m.Cursor < len(m.Checks)-1 {
				m.Cursor++
			}
		case "enter":
			if _, ok := m.selectedCheck(); ok {
				m.DetailIndex = m.Cursor
				m.ShowDetail = true
			}
		case "r":
			if !m.Running {
				return m, func() tea.Msg { return RunDiagnosticsMsg{Quick: false} }
			}
		case "x":
			return m, func() tea.Msg { return ExportReportMsg{} }
		case "w":
			return m, func() tea.Msg { return AssistantMsg{} }
		}
	}
	return m, nil
}

func (m *DiagnosticsModel) selectedCheck() (backend.HealthCheck, bool) {
	if m.Cursor < 0 || m.Cursor >= len(m.Checks) {
		return backend.HealthCheck{}, false
	}
	return m.Checks[m.Cursor], true
}

// View renders the Diagnostics screen.
func (m *DiagnosticsModel) View(s ui.Styles, width, height int) string {
	m.SetSize(width, height)
	t := s.Theme

	if width < ui.MinWidth || height < ui.MinHeight {
		return s.Warning.Render(ui.MinSizeWarning(ui.Size{Width: width, Height: height}))
	}

	var b strings.Builder

	if m.ReadOnly {
		b.WriteString(ui.ReadOnlyBanner(s, width) + "\n")
	}

	if m.ShowDetail {
		b.WriteString(m.renderDetail(s, width, height))
		return b.String()
	}
	b.WriteString(ui.Heading(s, m.Title()) + "\n")

	switch m.State {
	case DiagLoading:
		b.WriteString(s.Muted.Render(m.Spinner.Frame(t.ASCII)+" Running diagnostics…") + "\n")

	case DiagError:
		b.WriteString(s.Error.Render("[x] Diagnostics failed") + "\n\n")
		if m.Error != nil {
			b.WriteString(s.Body.Render(m.Error.Presentation(false)) + "\n")
		}
		b.WriteString("\n" + s.Muted.Render("Press r to retry") + "\n")

	case DiagReady:
		if m.Running {
			b.WriteString(s.Info.Render(m.Spinner.Frame(t.ASCII)+" Running checks…") + "\n\n")
		}

		// Summary
		pass, warn, fail, skip := 0, 0, 0, 0
		for _, c := range m.Checks {
			switch c.Status {
			case "pass":
				pass++
			case "warn":
				warn++
			case "fail":
				fail++
			case "skip":
				skip++
			}
		}
		b.WriteString(s.Muted.Render("Summary: ") +
			s.Success.Render(fmt.Sprintf("%d pass", pass)) + s.Muted.Render(" · ") +
			s.Warning.Render(fmt.Sprintf("%d warn", warn)) + s.Muted.Render(" · ") +
			s.Error.Render(fmt.Sprintf("%d fail", fail)) + s.Muted.Render(" · ") +
			s.Muted.Render(fmt.Sprintf("%d skip", skip)) + "\n\n")

		// Group by layer
		layers := make(map[string][]backend.HealthCheck)
		var layerOrder []string
		for _, c := range m.Checks {
			if _, exists := layers[c.Layer]; !exists {
				layerOrder = append(layerOrder, c.Layer)
			}
			layers[c.Layer] = append(layers[c.Layer], c)
		}

		visibleHeight := height - 6
		lineCount := 0

		for _, layer := range layerOrder {
			if lineCount >= visibleHeight {
				break
			}
			b.WriteString(s.Subtitle.Render(layer) + "\n")
			lineCount++

			for _, c := range layers[layer] {
				if lineCount >= visibleHeight {
					break
				}
				idx := m.indexOfCheck(c)
				b.WriteString(m.renderCheckRow(s, c, idx == m.Cursor, width) + "\n")
				lineCount++
			}
		}
	}

	return b.String()
}

func (m *DiagnosticsModel) indexOfCheck(target backend.HealthCheck) int {
	for i, c := range m.Checks {
		if c.ID == target.ID {
			return i
		}
	}
	return -1
}

func (m *DiagnosticsModel) renderCheckRow(s ui.Styles, c backend.HealthCheck, selected bool, width int) string {
	t := s.Theme
	icon := t.StatusIcon(c.Status)

	style := s.Body
	switch c.Status {
	case "pass":
		style = s.Success
	case "warn":
		style = s.Warning
	case "fail":
		style = s.Error
	case "skip":
		style = s.Muted
	}

	plain := fmt.Sprintf("%s %-30s %s", icon, ui.Truncate(c.Title, 30, t.ASCII), ui.Truncate(c.Detail, width-40, t.ASCII))

	if selected {
		return ui.Row(s, true, plain, width, t.ASCII)
	}
	return style.Render(ui.Truncate("  "+plain, width, t.ASCII))
}

func (m *DiagnosticsModel) renderDetail(s ui.Styles, width, height int) string {
	c, ok := m.selectedCheck()
	if !ok {
		return s.Muted.Render("No check selected")
	}
	t := s.Theme
	var b strings.Builder

	icon := t.StatusIcon(c.Status)
	b.WriteString(ui.Heading(s, fmt.Sprintf("%s %s", icon, c.Title)) + "\n")
	b.WriteString(s.Muted.Render("Layer: "+c.Layer+" · ID: "+c.ID) + "\n\n")

	b.WriteString(s.FieldLabel.Render("Status:") + " " + c.Status + "\n")
	b.WriteString(s.FieldLabel.Render("Detail:") + "\n")
	for _, line := range ui.Wrap(c.Detail, width-4) {
		b.WriteString("  " + line + "\n")
	}

	if c.ErrorCode != "" {
		b.WriteString("\n" + s.FieldLabel.Render("Error Code:") + " " + c.ErrorCode + "\n")
	}

	if c.Remediation != "" {
		b.WriteString("\n" + s.FieldLabel.Render("Remediation:") + "\n")
		for _, line := range ui.Wrap(c.Remediation, width-4) {
			b.WriteString("  " + line + "\n")
		}
		if c.RequiresConfirmation {
			b.WriteString(s.Warning.Render("  [!] This action requires confirmation") + "\n")
		}
	}

	b.WriteString("\n" + s.Muted.Render("Enter apply remedy · Esc back") + "\n")
	return b.String()
}
