package screens

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

// SettingType identifies the control type for a setting.
type SettingType int

const (
	SettingToggle SettingType = iota
	SettingSelect
	SettingText
	SettingNumber
)

// SettingOption is one choice in a select setting.
type SettingOption struct {
	Value string
	Label string
}

// Setting describes a single configurable preference.
type Setting struct {
	Key          string
	Label        string
	Description  string
	Type         SettingType
	Value        string
	DefaultValue string
	Options      []SettingOption
	Min, Max     int  // for number type
	RequiresNet  bool // involves network requests
}

// SettingsModel is the pure, testable model for the Settings screen (spec 007).
type SettingsModel struct {
	BaseScreen

	Settings  []Setting
	Cursor    int
	Offset    int
	Editing   bool
	EditInput ui.TextInput
	ReadOnly  bool
	Dirty     bool
}

// NewSettingsModel creates a new Settings screen model with defaults.
func NewSettingsModel() *SettingsModel {
	settings := []Setting{
		{
			Key: "theme", Label: "Theme", Description: "Color theme (auto detects terminal background)",
			Type: SettingSelect, Value: "auto", DefaultValue: "auto",
			Options: []SettingOption{{"auto", "Auto"}, {"dark", "Dark"}, {"light", "Light"}},
		},
		{
			Key: "color", Label: "Color", Description: "Color output mode",
			Type: SettingSelect, Value: "auto", DefaultValue: "auto",
			Options: []SettingOption{{"auto", "Auto"}, {"always", "Always"}, {"never", "Never"}},
		},
		{
			Key: "ascii", Label: "ASCII Mode", Description: "Use ASCII instead of Unicode glyphs",
			Type: SettingSelect, Value: "auto", DefaultValue: "auto",
			Options: []SettingOption{{"auto", "Auto"}, {"always", "Always"}, {"never", "Never"}},
		},
		{
			Key: "scan_interval", Label: "Scan Interval", Description: "Auto-refresh interval in seconds (5-60)",
			Type: SettingNumber, Value: "10", DefaultValue: "10", Min: 5, Max: 60,
		},
		{
			Key: "auto_repair", Label: "Auto-Repair", Description: "Automatic remediation policy",
			Type: SettingSelect, Value: "ask", DefaultValue: "ask",
			Options: []SettingOption{{"ask", "Ask"}, {"safe-auto", "Safe Auto"}, {"off", "Off"}},
		},
		{
			Key: "confirm_destructive", Label: "Confirm Destructive", Description: "Always confirm destructive actions",
			Type: SettingToggle, Value: "true", DefaultValue: "true",
		},
		{
			Key: "show_preview", Label: "Show Config Preview", Description: "Show diff before applying config changes",
			Type: SettingToggle, Value: "true", DefaultValue: "true",
		},
		{
			Key: "verify_internet", Label: "Verify Internet", Description: "Check internet connectivity after connecting",
			Type: SettingToggle, Value: "true", DefaultValue: "true", RequiresNet: true,
		},
		{
			Key: "verify_dns_host", Label: "DNS Verify Host", Description: "Hostname to resolve for DNS verification",
			Type: SettingText, Value: "example.com", DefaultValue: "example.com", RequiresNet: true,
		},
		{
			Key: "verify_http_url", Label: "HTTP Verify URL", Description: "URL for HTTP connectivity check",
			Type: SettingText, Value: "http://connectivitycheck.gstatic.com/generate_204", DefaultValue: "http://connectivitycheck.gstatic.com/generate_204", RequiresNet: true,
		},
		{
			Key: "log_level", Label: "Log Level", Description: "Minimum log level to record",
			Type: SettingSelect, Value: "info", DefaultValue: "info",
			Options: []SettingOption{{"debug", "Debug"}, {"info", "Info"}, {"warn", "Warn"}, {"error", "Error"}},
		},
		{
			Key: "log_file", Label: "Log File", Description: "Optional log file path (empty = disabled)",
			Type: SettingText, Value: "", DefaultValue: "",
		},
	}

	ei := ui.NewTextInput("", "", 40)
	return &SettingsModel{
		Settings:  settings,
		EditInput: ei,
	}
}

// Title returns the screen title.
func (m *SettingsModel) Title() string { return "Settings" }

// HelpEntries returns contextual help for the Settings screen.
func (m *SettingsModel) HelpEntries() []ui.HelpEntry {
	if m.Editing {
		return []ui.HelpEntry{
			{Key: "Enter", Desc: "Save value"},
			{Key: "Esc", Desc: "Cancel"},
		}
	}
	return []ui.HelpEntry{
		{Key: "Enter/Space", Desc: "Change value"},
		{Key: "←/→", Desc: "Adjust value"},
		{Key: "R", Desc: "Restore defaults"},
		{Key: "r", Desc: "Reload"},
	}
}

// SetValues updates settings from external config.
func (m *SettingsModel) SetValues(values map[string]string) {
	for i := range m.Settings {
		if v, ok := values[m.Settings[i].Key]; ok {
			m.Settings[i].Value = v
		}
	}
	m.Dirty = false
}

// Values returns the current settings as a map.
func (m *SettingsModel) Values() map[string]string {
	values := make(map[string]string)
	for _, s := range m.Settings {
		values[s.Key] = s.Value
	}
	return values
}

// Update handles keyboard input for the Settings screen.
func (m *SettingsModel) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)

	case tea.KeyMsg:
		if m.Editing {
			return m.updateEditInput(msg)
		}

		switch msg.String() {
		case "up", "k":
			if m.Cursor > 0 {
				m.Cursor--
			}
		case "down", "j":
			if m.Cursor < len(m.Settings)-1 {
				m.Cursor++
			}
		case "enter", " ":
			m.activateSetting()
		case "left", "h":
			m.adjustSetting(-1)
		case "right", "l":
			m.adjustSetting(1)
		case "R":
			return m, func() tea.Msg {
				return ConfirmMsg{
					Title:   "Restore defaults?",
					Body:    "This resets all settings to their default values.",
					Confirm: "Restore defaults",
					Value:   "restore-defaults",
					Danger:  false,
				}
			}
		case "r":
			m.Dirty = false
			return m, func() tea.Msg { return RescanMsg{} }
		}
	}
	return m, nil
}

func (m *SettingsModel) activateSetting() {
	if m.Cursor < 0 || m.Cursor >= len(m.Settings) {
		return
	}
	s := &m.Settings[m.Cursor]

	switch s.Type {
	case SettingToggle:
		if s.Value == "true" {
			s.Value = "false"
		} else {
			s.Value = "true"
		}
		m.Dirty = true
	case SettingSelect:
		m.adjustSetting(1)
	case SettingText, SettingNumber:
		m.Editing = true
		m.EditInput = ui.NewTextInput(s.Label, s.Description, 50)
		m.EditInput.SetValue(s.Value)
		m.EditInput.Focused = true
	}
}

func (m *SettingsModel) adjustSetting(delta int) {
	if m.Cursor < 0 || m.Cursor >= len(m.Settings) {
		return
	}
	s := &m.Settings[m.Cursor]

	switch s.Type {
	case SettingToggle:
		if s.Value == "true" {
			s.Value = "false"
		} else {
			s.Value = "true"
		}
		m.Dirty = true
	case SettingSelect:
		for i, opt := range s.Options {
			if opt.Value == s.Value {
				next := (i + delta + len(s.Options)) % len(s.Options)
				s.Value = s.Options[next].Value
				m.Dirty = true
				return
			}
		}
	case SettingNumber:
		var val int
		fmt.Sscanf(s.Value, "%d", &val)
		val += delta
		if val < s.Min {
			val = s.Min
		}
		if val > s.Max {
			val = s.Max
		}
		s.Value = fmt.Sprintf("%d", val)
		m.Dirty = true
	}
}

func (m *SettingsModel) updateEditInput(msg tea.KeyMsg) (Screen, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.Editing = false
		m.EditInput.Focused = false
		return m, nil
	case "enter":
		if m.Cursor >= 0 && m.Cursor < len(m.Settings) {
			s := &m.Settings[m.Cursor]
			newVal := m.EditInput.Value
			// Validate number
			if s.Type == SettingNumber {
				var val int
				if _, err := fmt.Sscanf(newVal, "%d", &val); err != nil || val < s.Min || val > s.Max {
					return m, func() tea.Msg {
						return ToastMsg{Severity: ui.ToastError, Message: fmt.Sprintf("%s must be %d-%d", s.Label, s.Min, s.Max)}
					}
				}
			}
			s.Value = newVal
			m.Dirty = true
		}
		m.Editing = false
		m.EditInput.Focused = false
		return m, m.saveCmd()
	case "backspace":
		m.EditInput.Backspace()
	default:
		if len(msg.Runes) > 0 {
			m.EditInput.Insert(string(msg.Runes))
		}
	}
	return m, nil
}

func (m *SettingsModel) saveCmd() tea.Cmd {
	if !m.Dirty {
		return nil
	}
	values := m.Values()
	return func() tea.Msg {
		return SaveSettingsMsg{Values: values}
	}
}

// RestoreDefaults resets all settings to their defaults.
func (m *SettingsModel) RestoreDefaults() {
	for i := range m.Settings {
		m.Settings[i].Value = m.Settings[i].DefaultValue
	}
	m.Dirty = true
}

// View renders the Settings screen.
func (m *SettingsModel) View(s ui.Styles, width, height int) string {
	m.SetSize(width, height)

	if width < ui.MinWidth || height < ui.MinHeight {
		return s.Warning.Render(ui.MinSizeWarning(ui.Size{Width: width, Height: height}))
	}

	var b strings.Builder

	if m.ReadOnly {
		b.WriteString(ui.ReadOnlyBanner(s, width) + "\n")
	}

	if m.Dirty {
		b.WriteString(s.Warning.Render("[!] Unsaved changes") + "\n")
	}

	// Privacy notice for network settings
	b.WriteString(s.Muted.Render("Settings marked [net] contact external services. Disable to avoid network requests.") + "\n\n")

	visibleHeight := height - 5
	if visibleHeight < 3 {
		visibleHeight = 3
	}

	if m.Cursor < m.Offset {
		m.Offset = m.Cursor
	}
	if m.Cursor >= m.Offset+visibleHeight {
		m.Offset = m.Cursor - visibleHeight + 1
	}
	end := m.Offset + visibleHeight
	if end > len(m.Settings) {
		end = len(m.Settings)
	}

	for i := m.Offset; i < end; i++ {
		setting := m.Settings[i]
		b.WriteString(m.renderSetting(s, setting, i == m.Cursor, width) + "\n")
	}

	// Edit input overlay
	if m.Editing && m.Cursor >= 0 && m.Cursor < len(m.Settings) {
		b.WriteString("\n")
		b.WriteString(m.EditInput.Render(s, width) + "\n")
	}

	if m.Dirty {
		b.WriteString("\n" + s.Muted.Render("Changes are saved automatically") + "\n")
	}

	return b.String()
}

func (m *SettingsModel) renderSetting(s ui.Styles, setting Setting, selected bool, width int) string {
	t := s.Theme

	marker := "  "
	if selected {
		marker = "> "
	}

	// Value display
	var valueStr string
	switch setting.Type {
	case SettingToggle:
		if setting.Value == "true" {
			valueStr = "[x] on"
		} else {
			valueStr = "[ ] off"
		}
	case SettingSelect:
		for _, opt := range setting.Options {
			if opt.Value == setting.Value {
				valueStr = opt.Label
				break
			}
		}
		if valueStr == "" {
			valueStr = setting.Value
		}
	default:
		valueStr = setting.Value
		if valueStr == "" {
			valueStr = "(empty)"
		}
	}

	netMarker := ""
	if setting.RequiresNet {
		netMarker = " [net]"
	}

	label := fmt.Sprintf("%s%-24s %s%s", marker, ui.Truncate(setting.Label, 24, t.ASCII), valueStr, netMarker)

	var line string
	if selected {
		line = s.Selected.Render(ui.Truncate(label, width, t.ASCII))
	} else {
		line = s.ListItem.Render(ui.Truncate(label, width, t.ASCII))
	}

	// Description on next line (indented)
	desc := "    " + s.Muted.Render(ui.Truncate(setting.Description, width-4, t.ASCII))
	return line + "\n" + desc
}
