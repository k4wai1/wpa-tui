package screens

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

// NetworksSortMode is the sort criterion for the networks list.
type NetworksSortMode int

const (
	SortDefault NetworksSortMode = iota
	SortSignal
	SortName
	SortSecurity
)

func (m NetworksSortMode) Next() NetworksSortMode { return (m + 1) % 4 }

func (m NetworksSortMode) String() string {
	switch m {
	case SortSignal:
		return "signal"
	case SortName:
		return "name"
	case SortSecurity:
		return "security"
	default:
		return "default"
	}
}

// NetworksState represents the loading state of the networks screen.
type NetworksState int

const (
	NetworksLoading NetworksState = iota
	NetworksReady
	NetworksEmpty
	NetworksError
	NetworksNoInterface
	NetworksRadioBlocked
)

// NetworksModel is the pure, testable model for the Networks screen (spec 002).
type NetworksModel struct {
	BaseScreen

	State       NetworksState
	Networks    []backend.Network
	Filtered    []backend.Network
	Cursor      int
	Offset      int
	SortMode    NetworksSortMode
	Filter      string
	Filtering   bool
	FilterInput ui.TextInput

	Radio       backend.RadioState
	Interface   string
	Interfaces  []backend.InterfaceInfo
	LastScan    time.Time
	ScanError   *backend.Error
	Scanning    bool
	ReadOnly    bool
	ShowDetail  bool
	DetailIndex int

	Spinner ui.Spinner
}

// NewNetworksModel creates a new Networks screen model.
func NewNetworksModel() *NetworksModel {
	fi := ui.NewTextInput("Filter", "Type to filter networks…", 40)
	return &NetworksModel{
		State:       NetworksLoading,
		SortMode:    SortDefault,
		Radio:       backend.RadioOn,
		FilterInput: fi,
		Spinner:     ui.NewSpinner(),
	}
}

// Title returns the screen title.
func (m *NetworksModel) Title() string { return "Networks" }

// HelpEntries returns contextual help for the Networks screen.
func (m *NetworksModel) HelpEntries() []ui.HelpEntry {
	entries := []ui.HelpEntry{
		{Key: "Enter", Desc: "Connect / actions"},
		{Key: "s", Desc: "Sort: " + m.SortMode.String()},
		{Key: "r", Desc: "Rescan"},
		{Key: "/", Desc: "Filter"},
		{Key: "h", Desc: "Hidden network"},
		{Key: "i", Desc: "Interface"},
	}
	if m.Filter != "" {
		entries = append(entries, ui.HelpEntry{Key: "Esc", Desc: "Clear filter"})
	}
	if m.ShowDetail {
		entries = []ui.HelpEntry{
			{Key: "Esc", Desc: "Back to list"},
			{Key: "Enter", Desc: "Connect"},
		}
	}
	return entries
}

// SetScanResult updates the model with fresh scan data.
func (m *NetworksModel) SetScanResult(result backend.ScanResult, savedSSIDs map[string]bool, connectedSSID string) {
	m.Networks = result.Networks
	m.LastScan = result.Timestamp
	m.Interface = result.Interface
	m.Scanning = false
	m.ScanError = nil

	// Mark saved and connected networks.
	for i := range m.Networks {
		m.Networks[i].Saved = savedSSIDs[m.Networks[i].RawSSID]
		m.Networks[i].Connected = m.Networks[i].RawSSID == connectedSSID
	}

	// Add saved-but-out-of-range networks.
	for ssid := range savedSSIDs {
		found := false
		for _, n := range m.Networks {
			if n.RawSSID == ssid {
				found = true
				break
			}
		}
		if !found {
			m.Networks = append(m.Networks, backend.Network{
				SSID:        backend.SanitizeSSID(ssid),
				RawSSID:     ssid,
				Saved:       true,
				InRange:     false,
				SignalKnown: false,
			})
		}
	}

	m.applySortAndFilter()
	if len(m.Filtered) == 0 {
		m.State = NetworksEmpty
	} else {
		m.State = NetworksReady
	}
}

// SetError sets the screen to an error state.
func (m *NetworksModel) SetError(err *backend.Error) {
	m.ScanError = err
	m.Scanning = false
	if len(m.Networks) == 0 {
		m.State = NetworksError
	}
}

// SetRadio updates the radio state.
func (m *NetworksModel) SetRadio(radio backend.RadioState) {
	m.Radio = radio
	if radio == backend.RadioSoftBlocked || radio == backend.RadioHardBlocked {
		if len(m.Networks) == 0 {
			m.State = NetworksRadioBlocked
		}
	}
}

// SetNoInterface marks the screen as having no wireless interface.
func (m *NetworksModel) SetNoInterface() {
	m.State = NetworksNoInterface
	m.Networks = nil
	m.Filtered = nil
}

// SetInterfaces updates the available interfaces list.
func (m *NetworksModel) SetInterfaces(ifaces []backend.InterfaceInfo, active string) {
	m.Interfaces = ifaces
	m.Interface = active
}

// SetScanning marks a scan as in progress.
func (m *NetworksModel) SetScanning(scanning bool) {
	m.Scanning = scanning
}

func (m *NetworksModel) applySortAndFilter() {
	// Sort
	networks := append([]backend.Network(nil), m.Networks...)
	backend.SortNetworks(networks, backend.SortMode(m.SortMode))

	// Filter
	m.Filtered = backend.FilterNetworks(networks, m.Filter)

	// Clamp cursor
	if m.Cursor >= len(m.Filtered) && len(m.Filtered) > 0 {
		m.Cursor = len(m.Filtered) - 1
	}
	if m.Cursor < 0 {
		m.Cursor = 0
	}
}

// Update handles keyboard input for the Networks screen.
func (m *NetworksModel) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)

	case tea.KeyMsg:
		// Filter input mode
		if m.Filtering {
			return m.updateFilterInput(msg)
		}

		// Detail view
		if m.ShowDetail {
			switch msg.String() {
			case "esc", "q":
				m.ShowDetail = false
				return m, nil
			case "enter":
				if n, ok := m.selectedNetwork(); ok {
					return m, func() tea.Msg {
						return ConnectMsg{SSID: n.RawSSID, Security: n.Security}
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
			if m.Cursor < len(m.Filtered)-1 {
				m.Cursor++
			}
		case "enter":
			if n, ok := m.selectedNetwork(); ok {
				m.DetailIndex = m.Cursor
				m.ShowDetail = true
				_ = n
			}
		case "s":
			m.SortMode = m.SortMode.Next()
			m.applySortAndFilter()
		case "r":
			if !m.Scanning {
				return m, func() tea.Msg { return RescanMsg{} }
			}
		case "/":
			m.Filtering = true
			m.FilterInput.Focused = true
			return m, nil
		case "h":
			return m, func() tea.Msg {
				return ConnectMsg{Hidden: true}
			}
		case "i":
			if len(m.Interfaces) > 1 {
				// Cycle to next interface
				for i, iface := range m.Interfaces {
					if iface.Name == m.Interface {
						next := m.Interfaces[(i+1)%len(m.Interfaces)]
						return m, func() tea.Msg {
							return SelectInterfaceMsg{Name: next.Name}
						}
					}
				}
			}
		case "d":
			for _, n := range m.Filtered {
				if n.Connected {
					return m, func() tea.Msg {
						return ConfirmMsg{
							Title:   "Disconnect",
							Body:    fmt.Sprintf("Disconnect from %q?", n.SSID),
							Confirm: "Disconnect",
							Value:   "disconnect",
							Danger:  false,
						}
					}
				}
			}
		case "w":
			if n, ok := m.selectedNetwork(); ok {
				return m, func() tea.Msg {
					return AssistantMsg{SSID: n.RawSSID}
				}
			}
		}
	}
	return m, nil
}

func (m *NetworksModel) updateFilterInput(msg tea.KeyMsg) (Screen, tea.Cmd) {
	switch msg.String() {
	case "esc":
		if m.Filter != "" {
			m.Filter = ""
			m.FilterInput.SetValue("")
			m.applySortAndFilter()
			return m, nil
		}
		m.Filtering = false
		m.FilterInput.Focused = false
		return m, nil
	case "enter":
		m.Filtering = false
		m.FilterInput.Focused = false
		return m, nil
	case "backspace":
		m.FilterInput.Backspace()
		m.Filter = m.FilterInput.Value
		m.applySortAndFilter()
	case "ctrl+u":
		m.FilterInput.SetValue("")
		m.Filter = ""
		m.applySortAndFilter()
	default:
		if len(msg.Runes) > 0 {
			m.FilterInput.Insert(string(msg.Runes))
			m.Filter = m.FilterInput.Value
			m.applySortAndFilter()
		}
	}
	return m, nil
}

func (m *NetworksModel) selectedNetwork() (backend.Network, bool) {
	if m.Cursor < 0 || m.Cursor >= len(m.Filtered) {
		return backend.Network{}, false
	}
	return m.Filtered[m.Cursor], true
}

// View renders the Networks screen.
func (m *NetworksModel) View(s ui.Styles, width, height int) string {
	m.SetSize(width, height)
	t := s.Theme

	if width < ui.MinWidth || height < ui.MinHeight {
		return s.Warning.Render(ui.MinSizeWarning(ui.Size{Width: width, Height: height}))
	}

	var b strings.Builder

	// Radio status banner
	if m.Radio == backend.RadioSoftBlocked {
		b.WriteString(s.Warning.Render("[!] Wi-Fi is soft-blocked. Press Enter to unblock (requires confirmation).") + "\n\n")
	} else if m.Radio == backend.RadioHardBlocked {
		b.WriteString(s.Error.Render("[x] Wi-Fi is hard-blocked. Enable it physically or in BIOS/UEFI.") + "\n\n")
	} else if m.Radio == backend.RadioOff {
		b.WriteString(s.Warning.Render("[!] Wi-Fi is off. Press Enter to turn it on.") + "\n\n")
	}

	// Read-only banner
	if m.ReadOnly {
		b.WriteString(ui.ReadOnlyBanner(s, width) + "\n")
	}

	switch m.State {
	case NetworksLoading:
		b.WriteString(s.Muted.Render(m.Spinner.Frame(t.ASCII)+" Scanning for networks…") + "\n")

	case NetworksNoInterface:
		b.WriteString(s.Title.Render("No wireless interface detected") + "\n\n")
		b.WriteString(s.Body.Render("No Wi-Fi adapter was found on this system.") + "\n")
		b.WriteString(s.Muted.Render("Check that the driver is loaded. Open Diagnostics for details.") + "\n")

	case NetworksError:
		b.WriteString(s.Error.Render("[x] Scan failed") + "\n\n")
		if m.ScanError != nil {
			b.WriteString(s.Body.Render(m.ScanError.Presentation(false)) + "\n")
		}
		b.WriteString("\n" + s.Muted.Render("Press r to retry · Open Diagnostics for details") + "\n")

	case NetworksEmpty:
		b.WriteString(s.Title.Render("No networks found") + "\n\n")
		b.WriteString(s.Muted.Render("Press r to rescan") + "\n")

	case NetworksRadioBlocked:
		if m.Radio == backend.RadioHardBlocked {
			b.WriteString(s.Error.Render("Wi-Fi is hard-blocked by a physical switch or BIOS setting.") + "\n")
			b.WriteString(s.Muted.Render("Enable Wi-Fi physically to continue.") + "\n")
		} else {
			b.WriteString(s.Warning.Render("Wi-Fi is soft-blocked (rfkill).") + "\n")
			b.WriteString(s.Muted.Render("Press Enter to unblock and rescan.") + "\n")
		}

	case NetworksReady:
		if m.ShowDetail {
			b.WriteString(m.renderDetail(s, width, height))
			return b.String()
		}

		// Scanning indicator
		if m.Scanning {
			b.WriteString(s.Info.Render(m.Spinner.Frame(t.ASCII)+" Scanning…") + " ")
		}
		// Last scan info
		if !m.LastScan.IsZero() {
			b.WriteString(s.Muted.Render(fmt.Sprintf("Last scan: %s · %d networks · sort: %s",
				m.LastScan.Format("15:04:05"), len(m.Filtered), m.SortMode.String())) + "\n")
		}
		// Filter indicator
		if m.Filter != "" {
			b.WriteString(s.Info.Render(fmt.Sprintf("Filter: %q (%d matches)", m.Filter, len(m.Filtered))) + "\n")
		}
		if m.Filtering {
			b.WriteString(m.FilterInput.Render(s, width) + "\n")
		}
		b.WriteString("\n")

		// Column headers
		header := fmt.Sprintf("%-24s %-6s %-12s %-10s %s",
			"Network", "Signal", "Security", "Band", "State")
		b.WriteString(s.ListHeader.Render(ui.Truncate(header, width, t.ASCII)) + "\n")

		// Rows
		usedLines := strings.Count(b.String(), "\n") + 1
		visibleHeight := height - usedLines - 3
		if visibleHeight < 3 {
			visibleHeight = 3
		}
		end := m.Offset + visibleHeight
		if end > len(m.Filtered) {
			end = len(m.Filtered)
		}
		// Adjust offset to keep cursor visible
		if m.Cursor < m.Offset {
			m.Offset = m.Cursor
		}
		if m.Cursor >= m.Offset+visibleHeight {
			m.Offset = m.Cursor - visibleHeight + 1
		}
		end = m.Offset + visibleHeight
		if end > len(m.Filtered) {
			end = len(m.Filtered)
		}

		for i := m.Offset; i < end; i++ {
			n := m.Filtered[i]
			b.WriteString(m.renderNetworkRow(s, n, i == m.Cursor, width) + "\n")
		}

		// Scroll indicator
		if len(m.Filtered) > visibleHeight {
			b.WriteString(s.Muted.Render(fmt.Sprintf("  [%d-%d of %d]", m.Offset+1, end, len(m.Filtered))) + "\n")
		}
	}

	return b.String()
}

func (m *NetworksModel) renderNetworkRow(s ui.Styles, n backend.Network, selected bool, width int) string {
	t := s.Theme

	ssid := n.SSID
	if ssid == "" {
		ssid = "(hidden)"
	}
	ssid = ui.Truncate(ssid, 24, t.ASCII)

	signal := "?"
	if n.SignalKnown {
		pct := backend.SignalPercent(n.SignalDBM, true)
		signal = t.SignalBars(pct, true)
	}

	security := n.Security
	if security == "" {
		security = "Open"
	}

	band := n.Band
	if band == "" {
		band = "—"
	}

	var stateParts []string
	if n.Connected {
		stateParts = append(stateParts, "connected")
	}
	if n.Saved {
		stateParts = append(stateParts, "saved")
	}
	if !n.InRange && n.Saved {
		stateParts = append(stateParts, "out of range")
	}
	state := strings.Join(stateParts, " · ")

	line := fmt.Sprintf("%-24s %-6s %-12s %-10s %s",
		ssid, signal, ui.Truncate(security, 12, t.ASCII), ui.Truncate(band, 10, t.ASCII), state)

	if selected {
		return s.Selected.Render("> " + ui.Truncate(line, width-2, t.ASCII))
	}
	return s.ListItem.Render("  " + ui.Truncate(line, width-2, t.ASCII))
}

func (m *NetworksModel) renderDetail(s ui.Styles, width, height int) string {
	n, ok := m.selectedNetwork()
	if !ok {
		return s.Muted.Render("No network selected")
	}
	t := s.Theme
	var b strings.Builder

	b.WriteString(s.Title.Render(n.SSID) + "\n\n")

	// Summary
	b.WriteString(s.FieldLabel.Render("Security:") + " " + n.Security + "\n")
	if n.SignalKnown {
		pct := backend.SignalPercent(n.SignalDBM, true)
		b.WriteString(s.FieldLabel.Render("Signal:") + " " +
			fmt.Sprintf("%d dBm (%d%%) %s", n.SignalDBM, pct, t.SignalBars(pct, true)) + "\n")
	}
	b.WriteString(s.FieldLabel.Render("Band:") + " " + n.Band + "\n")
	if n.Channel > 0 {
		b.WriteString(s.FieldLabel.Render("Channel:") + " " + fmt.Sprintf("%d", n.Channel) + "\n")
	}
	if n.Saved {
		b.WriteString(s.FieldLabel.Render("Status:") + " saved\n")
	}
	if n.Connected {
		b.WriteString(s.FieldLabel.Render("Status:") + " connected\n")
	}

	// BSSID list
	if len(n.BSSs) > 0 {
		b.WriteString("\n" + s.Subtitle.Render("Access points (BSSID):") + "\n")
		for _, bss := range n.BSSs {
			line := fmt.Sprintf("  %s  %s  ch %-3d  %d dBm  %s",
				bss.BSSID, bss.Band, bss.Channel, bss.SignalDBM, bss.Security)
			b.WriteString(s.Body.Render(ui.Truncate(line, width-2, t.ASCII)) + "\n")
		}
	}

	b.WriteString("\n" + s.Muted.Render("Enter connect · Esc back") + "\n")
	return b.String()
}
