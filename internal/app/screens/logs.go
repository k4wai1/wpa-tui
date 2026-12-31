package screens

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

// LogLevel filter for the logs screen.
type LogLevel int

const (
	LogLevelDebug LogLevel = iota
	LogLevelInfo
	LogLevelWarn
	LogLevelError
)

func (l LogLevel) String() string {
	switch l {
	case LogLevelDebug:
		return "debug"
	case LogLevelInfo:
		return "info"
	case LogLevelWarn:
		return "warn"
	case LogLevelError:
		return "error"
	default:
		return "info"
	}
}

func (l LogLevel) Next() LogLevel {
	return (l + 1) % 4
}

// LogsModel is the pure, testable model for the Logs screen (spec 001 FR-013, 006 FR-010).
type LogsModel struct {
	BaseScreen

	Entries     []backend.LogEntry
	Filtered    []backend.LogEntry
	Cursor      int
	Offset      int
	MinLevel    LogLevel
	Following   bool
	Filter      string
	Filtering   bool
	FilterInput ui.TextInput
	ReadOnly    bool
}

// NewLogsModel creates a new Logs screen model.
func NewLogsModel() *LogsModel {
	fi := ui.NewTextInput("Filter", "Type to filter logs…", 40)
	return &LogsModel{
		MinLevel:    LogLevelInfo,
		FilterInput: fi,
	}
}

// Title returns the screen title.
func (m *LogsModel) Title() string { return "Logs" }

// HelpEntries returns contextual help for the Logs screen.
func (m *LogsModel) HelpEntries() []ui.HelpEntry {
	if m.Filtering {
		return []ui.HelpEntry{
			{Key: "Enter", Desc: "Apply filter"},
			{Key: "Esc", Desc: "Cancel"},
		}
	}
	return []ui.HelpEntry{
		{Key: "f", Desc: "Follow: " + boolStr(m.Following)},
		{Key: "l", Desc: "Level: " + m.MinLevel.String()},
		{Key: "c", Desc: "Clear view"},
		{Key: "/", Desc: "Filter"},
		{Key: "r", Desc: "Refresh"},
	}
}

// SetEntries updates the model with log entries.
func (m *LogsModel) SetEntries(entries []backend.LogEntry) {
	m.Entries = entries
	m.applyFilter()
	// Auto-scroll to bottom if following
	if m.Following && len(m.Filtered) > 0 {
		m.Cursor = len(m.Filtered) - 1
	}
}

func (m *LogsModel) applyFilter() {
	m.Filtered = m.Filtered[:0]
	for _, e := range m.Entries {
		// Level filter
		if !m.levelPasses(e.Level) {
			continue
		}
		// Text filter
		if m.Filter != "" && !strings.Contains(strings.ToLower(e.Message), strings.ToLower(m.Filter)) {
			continue
		}
		m.Filtered = append(m.Filtered, e)
	}
	if m.Cursor >= len(m.Filtered) && len(m.Filtered) > 0 {
		m.Cursor = len(m.Filtered) - 1
	}
}

func (m *LogsModel) levelPasses(level string) bool {
	order := map[string]int{"debug": 0, "info": 1, "warn": 2, "error": 3}
	entryLevel, ok := order[strings.ToLower(level)]
	if !ok {
		entryLevel = 1 // default to info
	}
	return entryLevel >= int(m.MinLevel)
}

// Update handles keyboard input for the Logs screen.
func (m *LogsModel) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)

	case tea.KeyMsg:
		if m.Filtering {
			switch msg.String() {
			case "esc":
				m.Filtering = false
				m.FilterInput.Focused = false
				return m, nil
			case "enter":
				m.Filtering = false
				m.FilterInput.Focused = false
				m.Filter = m.FilterInput.Value
				m.applyFilter()
				return m, nil
			case "backspace":
				m.FilterInput.Backspace()
			default:
				if len(msg.Runes) > 0 {
					m.FilterInput.Insert(string(msg.Runes))
				}
			}
			return m, nil
		}

		switch msg.String() {
		case "up", "k":
			if m.Cursor > 0 {
				m.Cursor--
				m.Following = false
			}
		case "down", "j":
			if m.Cursor < len(m.Filtered)-1 {
				m.Cursor++
			}
			if m.Cursor == len(m.Filtered)-1 {
				m.Following = true
			}
		case "f":
			m.Following = !m.Following
			if m.Following && len(m.Filtered) > 0 {
				m.Cursor = len(m.Filtered) - 1
			}
		case "l":
			m.MinLevel = m.MinLevel.Next()
			m.applyFilter()
		case "c":
			m.Entries = nil
			m.Filtered = nil
			m.Cursor = 0
			return m, func() tea.Msg {
				return ToastMsg{Severity: ui.ToastInfo, Message: "Log view cleared"}
			}
		case "/":
			m.Filtering = true
			m.FilterInput.Focused = true
			return m, nil
		case "r":
			return m, func() tea.Msg { return RescanMsg{} }
		}
	}
	return m, nil
}

// View renders the Logs screen.
func (m *LogsModel) View(s ui.Styles, width, height int) string {
	m.SetSize(width, height)

	if width < ui.MinWidth || height < ui.MinHeight {
		return s.Warning.Render(ui.MinSizeWarning(ui.Size{Width: width, Height: height}))
	}

	var b strings.Builder

	if m.ReadOnly {
		b.WriteString(ui.ReadOnlyBanner(s, width) + "\n")
	}
	b.WriteString(ui.Heading(s, m.Title()) + "\n")

	// Status line
	status := fmt.Sprintf("Level: %s", m.MinLevel.String())
	if m.Following {
		status += " · following"
	}
	if m.Filter != "" {
		status += fmt.Sprintf(" · filter: %q", m.Filter)
	}
	b.WriteString(s.Muted.Render(status) + "\n")

	if m.Filtering {
		b.WriteString(m.FilterInput.Render(s, width) + "\n")
	}
	b.WriteString("\n")

	if len(m.Filtered) == 0 {
		b.WriteString(s.Muted.Render("No events yet") + "\n")
		return b.String()
	}

	visibleHeight := height - 5
	if visibleHeight < 3 {
		visibleHeight = 3
	}

	// Adjust offset
	if m.Cursor < m.Offset {
		m.Offset = m.Cursor
	}
	if m.Cursor >= m.Offset+visibleHeight {
		m.Offset = m.Cursor - visibleHeight + 1
	}
	end := m.Offset + visibleHeight
	if end > len(m.Filtered) {
		end = len(m.Filtered)
	}

	for i := m.Offset; i < end; i++ {
		entry := m.Filtered[i]
		b.WriteString(m.renderLogEntry(s, entry, i == m.Cursor, width) + "\n")
	}

	if len(m.Filtered) > visibleHeight {
		b.WriteString(s.Muted.Render(fmt.Sprintf("  [%d-%d of %d]", m.Offset+1, end, len(m.Filtered))) + "\n")
	}

	return b.String()
}

func (m *LogsModel) renderLogEntry(s ui.Styles, entry backend.LogEntry, selected bool, width int) string {
	t := s.Theme

	levelStyle := s.Body
	switch strings.ToLower(entry.Level) {
	case "debug":
		levelStyle = s.Muted
	case "info":
		levelStyle = s.Info
	case "warn":
		levelStyle = s.Warning
	case "error":
		levelStyle = s.Error
	}

	timeStr := entry.Time.Format("15:04:05")
	levelStr := fmt.Sprintf("%-5s", strings.ToUpper(entry.Level))
	line := fmt.Sprintf("%s %s %s", timeStr, levelStr, entry.Message)

	if selected {
		return ui.Row(s, true, line, width, t.ASCII)
	}
	return levelStyle.Render(ui.Truncate("  "+line, width, t.ASCII))
}
