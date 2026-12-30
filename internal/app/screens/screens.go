// Package screens contains pure, testable screen models for each section
// of the wpa-tui application. Screens never execute commands or access the
// system directly; all data arrives via the backend contract.
package screens

import (
	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

// Msg is a message emitted by a screen to the root model.
type Msg interface {
	isScreenMsg()
}

// NavigateMsg requests a section change.
type NavigateMsg struct{ Section int }

func (NavigateMsg) isScreenMsg() {}

// ConnectMsg requests starting a connection to a network.
type ConnectMsg struct {
	SSID      string
	Security  string
	Hidden    bool
	ProfileID string
}

func (ConnectMsg) isScreenMsg() {}

// DisconnectMsg requests disconnecting the active connection.
type DisconnectMsg struct{}

func (DisconnectMsg) isScreenMsg() {}

// ForgetMsg requests forgetting a saved profile.
type ForgetMsg struct{ ProfileID string }

func (ForgetMsg) isScreenMsg() {}

// EditProfileMsg requests opening the profile editor.
type EditProfileMsg struct{ ProfileID string }

func (EditProfileMsg) isScreenMsg() {}

// SetAutoconnectMsg requests persisting a profile's autoconnect value.
type SetAutoconnectMsg struct {
	ProfileID   string
	Autoconnect bool
}

func (SetAutoconnectMsg) isScreenMsg() {}

// ReorderProfilesMsg requests persisting the complete saved-profile order.
type ReorderProfilesMsg struct {
	ProfileIDs []string
}

func (ReorderProfilesMsg) isScreenMsg() {}

// SaveProfileMsg requests persisting a complete edited profile. Diff is the
// redacted preview shown to the user before this message is emitted.
type SaveProfileMsg struct {
	Profile backend.Profile
	Diff    string
}

func (SaveProfileMsg) isScreenMsg() {}

// ToggleRadioMsg requests toggling the radio state.
type ToggleRadioMsg struct{ Enable bool }

func (ToggleRadioMsg) isScreenMsg() {}

// SetLinkMsg requests bringing an interface up or down.
type SetLinkMsg struct {
	Interface string
	Up        bool
}

func (SetLinkMsg) isScreenMsg() {}

// SetHostnameMsg requests changing the system hostname.
type SetHostnameMsg struct{ Hostname string }

func (SetHostnameMsg) isScreenMsg() {}

// SelectInterfaceMsg requests changing the active interface.
type SelectInterfaceMsg struct{ Name string }

func (SelectInterfaceMsg) isScreenMsg() {}

// RescanMsg requests a network rescan.
type RescanMsg struct{}

func (RescanMsg) isScreenMsg() {}

// RunDiagnosticsMsg requests running diagnostics.
type RunDiagnosticsMsg struct{ Quick bool }

func (RunDiagnosticsMsg) isScreenMsg() {}

// ApplyRemedyMsg requests applying a remediation.
type ApplyRemedyMsg struct {
	CheckID string
	Index   int
}

func (ApplyRemedyMsg) isScreenMsg() {}

// ExportReportMsg requests exporting a diagnostics report.
type ExportReportMsg struct{}

func (ExportReportMsg) isScreenMsg() {}

// AssistantMsg requests the "Why can't I connect?" assistant.
type AssistantMsg struct{ SSID string }

func (AssistantMsg) isScreenMsg() {}

// SaveSettingsMsg requests persisting settings changes.
type SaveSettingsMsg struct{ Values map[string]string }

func (SaveSettingsMsg) isScreenMsg() {}

// RestoreDefaultsMsg requests restoring default settings.
type RestoreDefaultsMsg struct{}

func (RestoreDefaultsMsg) isScreenMsg() {}

// QuitMsg requests application quit.
type QuitMsg struct{}

func (QuitMsg) isScreenMsg() {}

// ToastMsg requests showing a toast notification.
type ToastMsg struct {
	Severity ui.ToastSeverity
	Message  string
	Action   string
}

func (ToastMsg) isScreenMsg() {}

// ConfirmMsg requests a confirmation dialog.
type ConfirmMsg struct {
	Title     string
	Body      string
	Confirm   string
	Value     string
	Danger    bool
	OnConfirm tea.Cmd
}

func (ConfirmMsg) isScreenMsg() {}

// Screen is the interface implemented by all section screens.
type Screen interface {
	// Update handles a Bubble Tea message and returns updated model + optional command.
	Update(msg tea.Msg) (Screen, tea.Cmd)
	// View renders the screen content within the given dimensions.
	View(s ui.Styles, width, height int) string
	// HelpEntries returns contextual keybinding help for this screen.
	HelpEntries() []ui.HelpEntry
	// Title returns the screen title.
	Title() string
}

// BaseScreen provides shared screen state.
type BaseScreen struct {
	Width  int
	Height int
}

// SetSize updates the screen dimensions.
func (b *BaseScreen) SetSize(w, h int) {
	b.Width = w
	b.Height = h
}
