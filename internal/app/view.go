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
	header := m.renderHeader()
	headerLines := strings.Split(header, "\n")
	// Keep one blank row above the pinned help bar. Modals get priority for
	// vertical space and drop the footer when there is not enough room.
	reservedFooter := 2
	if m.Modal.Kind != ModalNone {
		reservedFooter = 0
	}
	bodyHeight := m.Height - len(headerLines) - 1 - reservedFooter
	if bodyHeight < 3 {
		bodyHeight = 3
	}
	var body string
	if m.Modal.Kind != ModalNone {
		body = m.renderModal()
	} else {
		body = m.renderContent(bodyHeight)
	}
	lines := append([]string{}, headerLines...)
	lines = append(lines, m.renderTabs())
	lines = append(lines, strings.Split(body, "\n")...)
	for _, toast := range m.Toasts {
		lines = append(lines, m.renderToast(toast))
	}

	footer := m.renderHelpBar()
	if m.Modal.Kind != ModalNone && len(lines)+2 > m.Height {
		if len(lines) > m.Height {
			lines = lines[:m.Height]
		}
		return fitSize(strings.Join(lines, "\n"), m.Width, m.Height)
	}
	budget := m.Height - 2
	if budget < 1 {
		budget = 1
	}
	if len(lines) > budget {
		lines = lines[:budget]
	}
	for len(lines) < budget {
		lines = append(lines, "")
	}
	lines = append(lines, "", footer)
	return fitSize(strings.Join(lines, "\n"), m.Width, m.Height)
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
	line1 := m.Styles.HeaderTitle.Render("wpa-tui") +
		m.Styles.HeaderMuted.Render(fmt.Sprintf(" · %s · %s · Wi-Fi: %s", m.BackendName, displayInterface(m.Interface), m.Radio))
	stateStyle := m.Styles.HeaderMuted
	switch m.State {
	case StateConnected:
		stateStyle = m.Styles.Success
	case StateConnecting, StateScanning:
		stateStyle = m.Styles.Info
	case StateError:
		stateStyle = m.Styles.Error
	case StateReadOnly:
		stateStyle = m.Styles.Warning
	}
	chip := stateStyle.Render("[" + strings.ToUpper(string(m.State)) + "]")
	line2 := chip + " " + m.Styles.HeaderStatus.Render(connection) +
		m.Styles.HeaderMuted.Render(" · "+ip+signal)
	headerStyle := m.Styles.Header
	if m.Height < 24 {
		// Small terminals trade the decorative rule for content rows.
		headerStyle = headerStyle.BorderBottom(false)
	}
	return headerStyle.Width(m.Width).Render(line1 + "\n" + line2)
}

func displayInterface(iface string) string {
	if iface == "" {
		return "No wireless interface"
	}
	return iface
}

func (m Model) renderTabs() string {
	tabs := make([]ui.Tab, 0, SectionCount())
	for i := 0; i < SectionCount(); i++ {
		tabs = append(tabs, ui.Tab{Key: fmt.Sprintf("%d", i+1), Label: Section(i).String()})
	}
	return ui.Tabs(m.Styles, tabs, int(m.Section), m.Width)
}

func (m Model) renderHelpBar() string {
	help := m.viewHelp()
	entries := make([]ui.HelpEntry, 0, len(help))
	for _, item := range help {
		entries = append(entries, ui.HelpEntry{Key: item.Key, Desc: item.Description})
	}
	return ui.HelpBar(m.Styles, entries, m.Width)
}

func (m Model) renderToast(toast Toast) string {
	style := m.Styles.ToastInfo
	switch toast.Severity {
	case ToastSuccess:
		style = m.Styles.ToastSuccess
	case ToastWarning:
		style = m.Styles.ToastWarning
	case ToastError:
		style = m.Styles.ToastError
	}
	return style.Render(fmt.Sprintf("[%s] %s", toast.Severity, toast.Message))
}

func (m Model) renderContent(bodyHeight int) string {
	if screen, ok := m.Screens[SectionNetworks].(*screens.NetworksModel); ok {
		screen.SetRadio(m.Radio)
		screen.SetInterfaces(screen.Interfaces, m.Interface)
	}
	height := bodyHeight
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
		}.RenderWithStyles(m.Styles, m.Width)
	}
	var out strings.Builder
	out.WriteString(m.Styles.Divider.Render("┌ ") + m.Styles.ModalTitle.Render(m.Modal.Title) + m.Styles.Divider.Render(" ─") + "\n")
	out.WriteString(m.Styles.Body.Render(m.Modal.Body))
	if m.Modal.Kind == ModalProgress {
		if op, ok := m.Coordinator.Current(); ok && op.ID == m.Modal.OperationID {
			fmt.Fprintf(&out, "\n%s", m.Styles.Muted.Render(fmt.Sprintf("%s · %.0f%% · %s", op.Stage, op.Progress*100, op.Elapsed(m.now()))))
		}
	}
	out.WriteByte('\n')
	for i, option := range m.Modal.Options {
		label := "[ " + option + " ]"
		if i == m.Modal.Selected {
			out.WriteString(m.Styles.Cursor.Render("> "+label) + "  ")
		} else {
			out.WriteString(m.Styles.Muted.Render("  "+label) + "  ")
		}
	}
	if len(m.Modal.Options) > 0 {
		out.WriteByte('\n')
	}
	out.WriteString(m.Styles.Divider.Render("└─"))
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
		lines[i] = ui.TruncateANSI(line, width, false)
	}
	return strings.Join(lines, "\n")
}
