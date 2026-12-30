package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/app/screens"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/config"
	"github.com/k4wai1/wpa-tui/internal/logging"
	"github.com/k4wai1/wpa-tui/internal/recovery"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

type ModalKind int

const (
	ModalNone ModalKind = iota
	ModalHelp
	ModalConfirm
	ModalProgress
	ModalMessage
)

type Modal struct {
	Kind          ModalKind
	Title         string
	Body          string
	Details       string
	ShowDetails   bool
	Options       []string
	OptionActions []string
	Selected      int
	Dangerous     bool
	OperationID   uint64
	Action        string
	Value         string
	ConfirmCmd    tea.Cmd
}

type ToastSeverity string

const (
	ToastInfo    ToastSeverity = "info"
	ToastSuccess ToastSeverity = "success"
	ToastWarning ToastSeverity = "warning"
	ToastError   ToastSeverity = "error"
)

type Toast struct {
	ID       uint64
	Severity ToastSeverity
	Message  string
	Sticky   bool
}

// ReportExportRequest contains only redacted, display-safe diagnostic data.
// The exporter owns destination selection and atomic file handling.
type ReportExportRequest struct {
	Backend     backend.Backend
	Checks      []backend.HealthCheck
	Logs        []backend.LogEntry
	Config      config.Config
	GeneratedAt time.Time
}

// ReportExportFunc exports a report and returns a display-safe destination
// description. A nil exporter disables export without attempting file access.
type ReportExportFunc func(context.Context, ReportExportRequest) (string, error)

type confirmationData struct {
	interfaceName string
	hostname      string
	profileID     string
	profile       *backend.Profile
	checkID       string
	remedyCode    string
	remedyIndex   int
	operationID   uint64
}

type Model struct {
	Backend     backend.Backend
	Config      config.Config
	ConfigPath  string
	Logger      *logging.Logger
	Styles      ui.Styles
	Screens     map[Section]screens.Screen
	Overlay     screens.Screen
	Section     Section
	State       GlobalState
	ReadOnly    bool
	Debug       bool
	Width       int
	Height      int
	Interface   string
	Connection  backend.ConnectionState
	Radio       backend.RadioState
	BackendName string
	Modal       Modal
	Toasts      []Toast
	Coordinator *Coordinator

	Profiles    []backend.Profile
	LogEntries  []backend.LogEntry
	Diagnostics []backend.HealthCheck

	// ExportReport is injectable so the root never chooses paths or writes
	// reports directly. The implementation must redact and write atomically.
	ExportReport ReportExportFunc

	// RecoveryOffer is the pending-operation proposal shown at startup.
	// PendingRecovery stays true while the offer is unresolved (offered,
	// declined, or invalid) and blocks new connection attempts.
	RecoveryOffer   *recovery.Offer
	PendingRecovery bool
	ApplyRecovery   func(context.Context, recovery.Offer) (recovery.Result, error)
	DeclineRecovery func(recovery.Offer)
	recoveryHelp    bool

	// Content and the filter/cursor fields are retained for compatibility with
	// the original root model. Real section screens own their rendering state.
	Content        string
	ContentLoading bool
	ContentErr     error
	Filter         string
	Filtering      bool
	Cursor         int

	now                func() time.Time
	tick               func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	nextToast          uint64
	lastErr            error
	scanStarted        bool
	autoScanGeneration uint64
	autoScanInterval   time.Duration
	settingsVersion    uint64
	connectEvents      chan tea.Msg
	connectResponses   chan bool
	connectContext     context.Context
	confirmData        confirmationData
	startupToastID     uint64
}

func NewModel(b backend.Backend) Model {
	readOnly := true
	name := "unavailable"
	if b != nil {
		readOnly = b.ReadOnly()
		name = b.Name()
	}
	state := StateIdle
	if readOnly {
		state = StateReadOnly
	}
	cfg := config.Defaults()
	theme := ui.ResolveTheme(ui.ThemeOptions{Theme: ui.ThemeAuto, Color: ui.ColorAuto, ASCII: ui.ASCIIAuto, ReadOnly: readOnly})
	model := Model{
		Backend: b, Config: cfg, BackendName: name, ReadOnly: readOnly, State: state,
		Radio: backend.RadioOff, Connection: backend.ConnectionState{Status: backend.ConnectionDisconnected},
		Width: 80, Height: 24, Coordinator: &Coordinator{}, now: time.Now, tick: tea.Tick,
		Styles: ui.NewStyles(theme), Screens: make(map[Section]screens.Screen),
	}
	model.Screens[SectionNetworks] = screens.NewNetworksModel()
	model.Screens[SectionSaved] = screens.NewSavedModel()
	model.Screens[SectionInterface] = screens.NewInterfaceModel()
	model.Screens[SectionDiagnostics] = screens.NewDiagnosticsModel()
	model.Screens[SectionLogs] = screens.NewLogsModel()
	model.Screens[SectionSettings] = screens.NewSettingsModel()
	model.applyConfig()
	return model
}

// Configure applies user preferences without restarting the application.
func (m *Model) Configure(cfg config.Config, logger *logging.Logger, path string) {
	m.Config, m.Logger, m.ConfigPath = cfg, logger, path
	m.Debug = cfg.Debug
	if cfg.Interface != "" {
		m.Interface = cfg.Interface
	}
	if logger != nil {
		logger.SetLevel(logging.Level(cfg.LogLevel))
	}
	m.applyConfig()
}

func (m *Model) applyConfig() {
	theme := ui.ResolveTheme(ui.ThemeOptions{
		Theme: ui.ThemeName(m.Config.Theme), Color: ui.ColorMode(m.Config.Color),
		ASCII: ui.ASCIIMode(m.Config.ASCII), ReadOnly: m.ReadOnly,
	})
	m.Styles = ui.NewStyles(theme)
	if screen, ok := m.Screens[SectionSettings].(*screens.SettingsModel); ok {
		screen.SetValues(configValues(m.Config))
		// Read-only mode restricts system mutations, not user preferences.
		screen.ReadOnly = false
	}
	if screen, ok := m.Screens[SectionNetworks].(*screens.NetworksModel); ok {
		screen.ReadOnly = m.ReadOnly
		screen.SetRadio(m.Radio)
		screen.SetInterfaces(screen.Interfaces, m.Interface)
	}
	if screen, ok := m.Screens[SectionSaved].(*screens.SavedModel); ok {
		screen.ReadOnly = m.ReadOnly
	}
	if screen, ok := m.Screens[SectionInterface].(*screens.InterfaceModel); ok {
		screen.ReadOnly = m.ReadOnly
		screen.Capabilities = backend.Capabilities{}
		if m.Backend != nil {
			screen.Capabilities = m.Backend.Capabilities()
		}
	}
	if screen, ok := m.Screens[SectionDiagnostics].(*screens.DiagnosticsModel); ok {
		screen.ReadOnly = m.ReadOnly
	}
	if screen, ok := m.Screens[SectionLogs].(*screens.LogsModel); ok {
		screen.ReadOnly = m.ReadOnly
	}
	switch overlay := m.Overlay.(type) {
	case *screens.ConnectModel:
		overlay.ReadOnly = m.ReadOnly
	case *screens.AssistantModel:
		overlay.ReadOnly = m.ReadOnly
	}
}

func configValues(cfg config.Config) map[string]string {
	return map[string]string{
		"theme": cfg.Theme, "color": cfg.Color, "ascii": cfg.ASCII,
		"scan_interval": fmt.Sprint(cfg.ScanIntervalSeconds), "auto_repair": cfg.AutoRepair,
		"confirm_destructive": fmt.Sprint(cfg.ConfirmDestructive), "show_preview": fmt.Sprint(cfg.ShowConfigPreview),
		"verify_internet": fmt.Sprint(cfg.VerifyInternet), "verify_dns_host": cfg.VerifyDNSHost,
		"verify_http_url": cfg.VerifyHTTPURL, "log_level": cfg.LogLevel, "log_file": cfg.LogFile,
	}
}

type OperationStartedMsg struct{ Operation Operation }
type OperationProgressMsg struct {
	ID                       uint64
	Stage, Substate, Message string
	Progress                 float64
}
type OperationFinishedMsg struct {
	ID     uint64
	Kind   string
	Err    error
	Result backend.ConnectResult
}
type ScanFinishedMsg struct {
	ID     uint64
	Result backend.ScanResult
	Err    error
}
type StatusFinishedMsg struct {
	Connection backend.ConnectionState
	Radio      backend.RadioState
	Interfaces []backend.InterfaceInfo
	Hostname   string
	Err        error
}
type ProfilesFinishedMsg struct {
	Profiles []backend.Profile
	Err      error
}
type LogsFinishedMsg struct {
	Entries []backend.LogEntry
	Err     error
}
type DiagnosticsFinishedMsg struct {
	ID        uint64
	Checks    []backend.HealthCheck
	Err       error
	Quick     bool
	Assistant bool
	SSID      string
}
type SettingsSavedMsg struct {
	Version uint64
	Config  config.Config
	Err     error
}
type ReportExportedMsg struct {
	ID          uint64
	Destination string
	Err         error
}
type ProfileConnectLoadedMsg struct {
	Request screens.ConnectMsg
	Profile backend.Profile
	Err     error
}
type ConnectEventMsg struct {
	ID    uint64
	Event connectProgressEvent
}

// connectProgressEvent is the root-owned, logging-safe subset of pipeline
// progress needed by the overlay. The command adapter fills it from connect.
type connectProgressEvent struct {
	Stages   []backend.StageState
	Current  int
	Message  string
	Progress float64
}

type ConnectConfirmMsg struct {
	ID     uint64
	Stage  string
	Code   string
	Remedy string
	Class  string
}

type ToastMsg struct{ Toast Toast }
type ClearToastMsg struct{ ID uint64 }

func (m Model) Init() tea.Cmd {
	if m.Backend == nil {
		return nil
	}
	cmds := []tea.Cmd{m.RefreshStatus(), m.LoadProfiles(), m.LoadLogs()}
	if m.startupToastID != 0 {
		id := m.startupToastID
		cmds = append(cmds, tea.Tick(6*time.Second, func(time.Time) tea.Msg { return ClearToastMsg{ID: id} }))
	}
	if m.autoScanEligible() {
		generation, interval := m.autoScanGeneration, m.scanRefreshInterval()
		cmds = append(cmds, m.scheduleTick(interval, func(time.Time) tea.Msg {
			return AutoScanMsg{Generation: generation}
		}))
	}
	return tea.Batch(cmds...)
}

// QueueStartupNotice shows a startup message (for example the result of
// pending-operation recovery) without blocking the UI. Error notices stay
// visible until dismissed; informational notices clear automatically.
func (m *Model) QueueStartupNotice(severity ToastSeverity, message string) {
	if message == "" {
		return
	}
	m.nextToast++
	toast := Toast{ID: m.nextToast, Severity: severity, Message: message, Sticky: severity == ToastError}
	m.Toasts = append(m.Toasts, toast)
	if !toast.Sticky {
		m.startupToastID = toast.ID
	}
}

func (m *Model) Notify(severity ToastSeverity, message string) tea.Cmd {
	m.nextToast++
	toast := Toast{ID: m.nextToast, Severity: severity, Message: message, Sticky: severity == ToastError}
	m.Toasts = append(m.Toasts, toast)
	if m.Logger != nil {
		level := logging.LevelInfo
		switch severity {
		case ToastSuccess:
			level = logging.LevelInfo
		case ToastWarning:
			level = logging.LevelWarn
		case ToastError:
			level = logging.LevelError
		}
		m.Logger.Log(level, "%s", message)
	}
	if toast.Sticky {
		return nil
	}
	id := toast.ID
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg { return ClearToastMsg{ID: id} })
}

func (m Model) readOnlyError() error {
	return backend.NewError("E015", "Read-only mode", "System changes require root privileges.", "Run wpa-tui with sudo to make changes.", "")
}

func (m Model) mutationAllowed() error {
	if m.ReadOnly || m.Backend == nil {
		return m.readOnlyError()
	}
	if m.Backend.ReadOnly() {
		return m.readOnlyError()
	}
	return nil
}

func removeToast(toasts []Toast, id uint64) []Toast {
	out := toasts[:0]
	for _, toast := range toasts {
		if toast.ID != id {
			out = append(out, toast)
		}
	}
	return out
}

func FormatHelp(help []KeyHelp) string {
	parts := make([]string, 0, len(help))
	for _, item := range help {
		parts = append(parts, item.Key+" "+item.Description)
	}
	return strings.Join(parts, "  ·  ")
}

func FormatNetworks(networks []backend.Network, filter string, cursor int) string {
	filtered := backend.FilterNetworks(networks, filter)
	if len(filtered) == 0 {
		return "No networks found\nPress r to rescan"
	}
	var out strings.Builder
	for i, network := range filtered {
		marker := " "
		if i == cursor {
			marker = ">"
		}
		fmt.Fprintf(&out, "%s %s  %s  %s  %s", marker, network.SSID, backend.SignalBars(network.SignalDBM, network.SignalKnown, false), network.Security, network.Band)
		if network.Saved {
			out.WriteString("  saved")
		}
		if network.Connected {
			out.WriteString("  connected")
		}
		if !network.InRange {
			out.WriteString("  out of range")
		}
		out.WriteByte('\n')
	}
	return out.String()
}
