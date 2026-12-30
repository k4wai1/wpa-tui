package app

import (
	"fmt"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/app/screens"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

func (m Model) View() string {
	if m.Width < 60 || m.Height < 18 {
		return fmt.Sprintf("Terminal too small (minimum 60x18)\nCurrent size: %dx%d\nResize the terminal to continue.", m.Width, m.Height)
	}
	var out strings.Builder
	out.WriteString(m.renderHeader())
	out.WriteByte('\n')
	out.WriteString(m.renderTabs())
	out.WriteByte('\n')
	if m.Modal.Kind != ModalNone {
		out.WriteString(m.renderModal())
	} else {
		out.WriteString(m.renderContent())
	}
	out.WriteByte('\n')
	for _, toast := range m.Toasts {
		fmt.Fprintf(&out, "[%s] %s\n", toast.Severity, toast.Message)
	}
	out.WriteString(FormatHelp(m.viewHelp()))
	return fitSize(out.String(), m.Width, m.Height)
}

func (m Model) renderHeader() string {
	connection := "Not connected"
	if m.Connection.SSID != "" {
		connection = m.Connection.SSID
	}
	ip := m.Connection.IPv4
	if ip == "" {
		ip = "—"
	}
	signal := ""
	if m.Connection.SignalKnown {
		signal = fmt.Sprintf(" · %d dBm", m.Connection.SignalDBM)
	}
	return fmt.Sprintf("wpa-tui · %s · %s · Wi-Fi: %s\n[%s] %s · %s%s", m.BackendName, displayInterface(m.Interface), m.Radio, strings.ToUpper(string(m.State)), connection, ip, signal)
}

func displayInterface(iface string) string {
	if iface == "" {
		return "No wireless interface"
	}
	return iface
}

func (m Model) renderTabs() string {
	var out strings.Builder
	for i := 0; i < SectionCount(); i++ {
		section := Section(i)
		if section == m.Section {
			fmt.Fprintf(&out, "[%d %s]", i+1, section.String())
		} else {
			fmt.Fprintf(&out, " %d %s ", i+1, section.String())
		}
		if i+1 < SectionCount() {
			out.WriteString("  ")
		}
	}
	return out.String()
}

func (m Model) renderContent() string {
	if screen, ok := m.Screens[SectionNetworks].(*screens.NetworksModel); ok {
		screen.SetRadio(m.Radio)
		screen.SetInterfaces(screen.Interfaces, m.Interface)
	}
	height := m.Height - 5
	if height < ui.MinHeight {
		// The root already rendered the small-terminal warning. Do not let a
		// second, inner warning replace the actual screen at 60x18.
		height = ui.MinHeight
	}
	if m.Overlay != nil {
		return m.Overlay.View(m.Styles, m.Width, height)
	}
	if screen := m.Screens[m.Section]; screen != nil {
		return screen.View(m.Styles, m.Width, height)
	}
	return "Screen unavailable\nPress 1-6 to select a section"
}

func (m Model) viewHelp() []KeyHelp {
	if m.Modal.Kind != ModalNone {
		if m.Modal.Action == "recovery" || m.recoveryHelp {
			return []KeyHelp{
				{Key: "tab/←/→", Description: "choose"},
				{Key: "enter", Description: "activate"},
				{Key: "esc", Description: "decline"},
				{Key: "?", Description: "help"},
			}
		}
		return HelpFor(m.Section, true, false)
	}
	if m.isOperating() {
		return HelpFor(m.Section, false, true)
	}
	screen := m.Screens[m.Section]
	if m.Overlay != nil {
		screen = m.Overlay
	}
	entries := []KeyHelp{{Key: "tab", Description: "next section"}, {Key: "1-6", Description: "sections"}}
	if screen != nil {
		for _, entry := range screen.HelpEntries() {
			entries = append(entries, KeyHelp{Key: entry.Key, Description: entry.Desc})
		}
	}
	return append(entries, KeyHelp{Key: "?", Description: "help"}, KeyHelp{Key: "q", Description: "quit"})
}

func linkState(state backend.ConnectionState) string {
	if state.Status == backend.ConnectionConnected {
		return "up"
	}
	return "down"
}

func (m Model) renderModal() string {
	if m.Modal.Kind == ModalConfirm {
		return ui.ConfirmDialog{
			Title:       m.Modal.Title,
			Summary:     m.Modal.Body,
			Details:     m.Modal.Details,
			ShowDetails: m.Modal.ShowDetails,
			Options:     m.modalConfirmOptions(),
			Focus:       m.Modal.Selected,
			Width:       m.Width,
		}.Render(m.Width)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "┌ %s ─\n", m.Modal.Title)
	out.WriteString(m.Modal.Body)
	if m.Modal.Kind == ModalProgress {
		if op, ok := m.Coordinator.Current(); ok && op.ID == m.Modal.OperationID {
			fmt.Fprintf(&out, "\n%s · %.0f%% · %s", op.Stage, op.Progress*100, op.Elapsed(m.now()))
		}
	}
	out.WriteByte('\n')
	for i, option := range m.Modal.Options {
		if i == m.Modal.Selected {
			fmt.Fprintf(&out, "> [ %s ]  ", option)
		} else {
			fmt.Fprintf(&out, "  [ %s ]  ", option)
		}
	}
	if len(m.Modal.Options) > 0 {
		out.WriteByte('\n')
	}
	out.WriteString("└─")
	return out.String()
}

// modalConfirmOptions maps the root modal options onto the shared
// ui.ConfirmDialog component. Legacy modals without OptionActions keep the
// historical contract: the first option cancels and the rest confirm Action.
func (m Model) modalConfirmOptions() []ui.ConfirmOption {
	options := make([]ui.ConfirmOption, 0, len(m.Modal.Options))
	for i, label := range m.Modal.Options {
		action := m.Modal.Action
		if i < len(m.Modal.OptionActions) && m.Modal.OptionActions[i] != "" {
			action = m.Modal.OptionActions[i]
		} else if i == 0 {
			action = "cancel"
		}
		options = append(options, ui.ConfirmOption{Label: label, Action: action, Danger: i > 0 && m.Modal.Dangerous})
	}
	return options
}

func (m Model) focusedModalAction() string {
	if m.Modal.Selected < 0 || m.Modal.Selected >= len(m.Modal.Options) {
		return "cancel"
	}
	if m.Modal.Selected < len(m.Modal.OptionActions) && m.Modal.OptionActions[m.Modal.Selected] != "" {
		return m.Modal.OptionActions[m.Modal.Selected]
	}
	if m.Modal.Selected == 0 {
		return "cancel"
	}
	return m.Modal.Action
}

func fitSize(text string, width, height int) string {
	if width <= 0 || height <= 0 {
		return text
	}
	lines := strings.Split(text, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for i, line := range lines {
		runes := []rune(line)
		if len(runes) > width {
			lines[i] = string(runes[:max(0, width-1)]) + "…"
		}
	}
	return strings.Join(lines, "\n")
}
