package screens

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

// InterfaceModel is the pure, testable model for the Interface screen (spec 004).
type InterfaceModel struct {
	BaseScreen

	Interfaces   []backend.InterfaceDetail
	ActiveIdx    int
	Radio        backend.RadioState
	Hostname     string
	ReadOnly     bool
	Capabilities backend.Capabilities

	// Hostname editor
	EditingHostname bool
	HostnameInput   ui.TextInput
	HostnameError   string

	// Confirmation state
	ConfirmAction string
}

// NewInterfaceModel creates a new Interface screen model.
func NewInterfaceModel() *InterfaceModel {
	hi := ui.NewTextInput("Hostname", "Enter new hostname", 40)
	return &InterfaceModel{
		HostnameInput: hi,
	}
}

// Title returns the screen title.
func (m *InterfaceModel) Title() string { return "Interface" }

// HelpEntries returns contextual help for the Interface screen.
func (m *InterfaceModel) HelpEntries() []ui.HelpEntry {
	if m.EditingHostname {
		return []ui.HelpEntry{
			{Key: "Enter", Desc: "Apply hostname"},
			{Key: "Esc", Desc: "Cancel"},
		}
	}
	entries := []ui.HelpEntry{
		{Key: "w", Desc: "Toggle Wi-Fi"},
		{Key: "u", Desc: "Link up"},
		{Key: "d", Desc: "Link down"},
		{Key: "e", Desc: "Edit hostname"},
		{Key: "i", Desc: "Select interface"},
		{Key: "r", Desc: "Refresh"},
	}
	return entries
}

// SetData updates the model with interface data.
func (m *InterfaceModel) SetData(ifaces []backend.InterfaceDetail, radio backend.RadioState, hostname string, active string) {
	m.Interfaces = ifaces
	m.Radio = radio
	m.Hostname = hostname
	for i, iface := range ifaces {
		if iface.Name == active {
			m.ActiveIdx = i
			break
		}
	}
}

// Update handles keyboard input for the Interface screen.
func (m *InterfaceModel) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)

	case tea.KeyMsg:
		if m.EditingHostname {
			return m.updateHostnameInput(msg)
		}

		switch msg.String() {
		case "up", "k":
			if m.ActiveIdx > 0 {
				m.ActiveIdx--
			}
		case "down", "j":
			if m.ActiveIdx < len(m.Interfaces)-1 {
				m.ActiveIdx++
			}
		case "w":
			enable := m.Radio != backend.RadioOn
			action := "Turn Wi-Fi off"
			if enable {
				action = "Turn Wi-Fi on"
			}
			return m, func() tea.Msg {
				return ConfirmMsg{
					Title:   action + "?",
					Body:    "This changes the radio state for all Wi-Fi interfaces.",
					Confirm: action,
					Value:   "toggle-radio",
					Danger:  !enable,
				}
			}
		case "u":
			if iface, ok := m.activeInterface(); ok {
				return m, func() tea.Msg {
					return ConfirmMsg{
						Title:   fmt.Sprintf("Bring %s up?", iface.Name),
						Body:    "This enables the network interface.",
						Confirm: "Bring up",
						Value:   "link-up",
						Danger:  false,
					}
				}
			}
		case "d":
			if iface, ok := m.activeInterface(); ok {
				danger := iface.SSID != ""
				body := "This disables the network interface."
				if danger {
					body = "This disconnects the active connection and disables the interface."
				}
				return m, func() tea.Msg {
					return ConfirmMsg{
						Title:   fmt.Sprintf("Bring %s down?", iface.Name),
						Body:    body,
						Confirm: "Bring down",
						Value:   "link-down",
						Danger:  danger,
					}
				}
			}
		case "e":
			m.EditingHostname = true
			m.HostnameInput.SetValue(m.Hostname)
			m.HostnameInput.Focused = true
			m.HostnameError = ""
		case "i":
			if len(m.Interfaces) > 1 {
				next := (m.ActiveIdx + 1) % len(m.Interfaces)
				name := m.Interfaces[next].Name
				return m, func() tea.Msg {
					return SelectInterfaceMsg{Name: name}
				}
			}
		case "r":
			return m, func() tea.Msg { return RescanMsg{} }
		}
	}
	return m, nil
}

func (m *InterfaceModel) updateHostnameInput(msg tea.KeyMsg) (Screen, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.EditingHostname = false
		m.HostnameInput.Focused = false
		return m, nil
	case "enter":
		hn := m.HostnameInput.Value
		if err := validateHostname(hn); err != nil {
			m.HostnameError = err.Error()
			return m, nil
		}
		m.EditingHostname = false
		m.HostnameInput.Focused = false
		return m, func() tea.Msg {
			return ConfirmMsg{
				Title:   "Change hostname?",
				Body:    fmt.Sprintf("Set system hostname to %q?", hn),
				Confirm: "Change hostname",
				Value:   "set-hostname",
				Danger:  false,
			}
		}
	case "backspace":
		m.HostnameInput.Backspace()
	default:
		if len(msg.Runes) > 0 {
			m.HostnameInput.Insert(string(msg.Runes))
		}
	}
	return m, nil
}

func (m *InterfaceModel) activeInterface() (backend.InterfaceDetail, bool) {
	if m.ActiveIdx < 0 || m.ActiveIdx >= len(m.Interfaces) {
		return backend.InterfaceDetail{}, false
	}
	return m.Interfaces[m.ActiveIdx], true
}

// View renders the Interface screen.
func (m *InterfaceModel) View(s ui.Styles, width, height int) string {
	m.SetSize(width, height)
	t := s.Theme

	if width < ui.MinWidth || height < ui.MinHeight {
		return s.Warning.Render(ui.MinSizeWarning(ui.Size{Width: width, Height: height}))
	}

	var b strings.Builder

	if m.ReadOnly {
		b.WriteString(ui.ReadOnlyBanner(s, width) + "\n")
	}

	// Hostname editor
	if m.EditingHostname {
		b.WriteString(s.Title.Render("Edit Hostname") + "\n\n")
		b.WriteString(m.HostnameInput.Render(s, width) + "\n")
		if m.HostnameError != "" {
			b.WriteString(s.FieldError.Render(m.HostnameError) + "\n")
		}
		b.WriteString("\n" + s.Muted.Render("Enter apply · Esc cancel") + "\n")
		return b.String()
	}

	// Radio state
	b.WriteString(s.FieldLabel.Render("Wi-Fi Radio:") + " ")
	radioLabel := t.RadioLabel(string(m.Radio))
	switch m.Radio {
	case backend.RadioOn:
		b.WriteString(s.Success.Render("[ok] " + radioLabel))
	case backend.RadioOff:
		b.WriteString(s.Warning.Render("[!] " + radioLabel))
	case backend.RadioSoftBlocked:
		b.WriteString(s.Warning.Render("[!] " + radioLabel + " (rfkill)"))
	case backend.RadioHardBlocked:
		b.WriteString(s.Error.Render("[x] " + radioLabel + " (physical switch)"))
	}
	b.WriteString("\n\n")

	// Hostname
	b.WriteString(s.FieldLabel.Render("Hostname:") + " " + m.Hostname + "\n\n")

	// Interfaces
	b.WriteString(s.Subtitle.Render("Wireless Interfaces") + "\n")
	if len(m.Interfaces) == 0 {
		b.WriteString(s.Muted.Render("  No wireless interfaces detected") + "\n")
	} else {
		for i, iface := range m.Interfaces {
			b.WriteString(m.renderInterface(s, iface, i == m.ActiveIdx, width) + "\n")
		}
	}

	b.WriteString("\n" + s.Muted.Render("w toggle Wi-Fi · u/d link up/down · e hostname · i interface") + "\n")
	return b.String()
}

func (m *InterfaceModel) renderInterface(s ui.Styles, iface backend.InterfaceDetail, selected bool, width int) string {
	t := s.Theme
	var b strings.Builder

	marker := "  "
	if selected {
		marker = "> "
	}

	linkState := "down"
	linkStyle := s.Error
	if iface.LinkUp {
		linkState = "up"
		linkStyle = s.Success
	}

	line := fmt.Sprintf("%s%s (%s)", marker, iface.Name, iface.MAC)
	if selected {
		b.WriteString(s.Selected.Render(ui.Truncate(line, width, t.ASCII)) + "\n")
	} else {
		b.WriteString(s.ListItem.Render(ui.Truncate(line, width, t.ASCII)) + "\n")
	}

	// Details (indented)
	indent := "    "
	if selected {
		indent = "      "
	}

	b.WriteString(indent + s.Muted.Render("Driver: ") + iface.Driver + "\n")
	b.WriteString(indent + s.Muted.Render("Link: ") + linkStyle.Render(linkState) + "\n")

	if len(iface.IPv4) > 0 {
		b.WriteString(indent + s.Muted.Render("IPv4: ") + strings.Join(iface.IPv4, ", ") + "\n")
	}
	if len(iface.IPv6) > 0 {
		b.WriteString(indent + s.Muted.Render("IPv6: ") + strings.Join(iface.IPv6, ", ") + "\n")
	}
	if iface.SSID != "" {
		signal := ""
		if iface.SignalKnown {
			pct := backend.SignalPercent(iface.SignalDBM, true)
			signal = fmt.Sprintf(" (%d dBm, %s)", iface.SignalDBM, t.SignalBars(pct, true))
		}
		b.WriteString(indent + s.Muted.Render("Connected: ") + s.Success.Render(iface.SSID+signal) + "\n")
	}

	return b.String()
}

// validateHostname checks RFC 1123 hostname rules.
func validateHostname(hostname string) error {
	if hostname == "" {
		return fmt.Errorf("hostname cannot be empty")
	}
	if len(hostname) > 253 {
		return fmt.Errorf("hostname must be at most 253 characters")
	}
	labels := strings.Split(hostname, ".")
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return fmt.Errorf("each label must be 1-63 characters")
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("labels cannot start or end with a hyphen")
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' {
				return fmt.Errorf("invalid character %q in hostname", r)
			}
		}
	}
	return nil
}
