package app

import (
	"context"
	"fmt"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/app/screens"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/connect"
)

func (m Model) commandTimeout() time.Duration {
	if m.Config.Timeouts.Command > 0 {
		return m.Config.Timeouts.Command
	}
	return 10 * time.Second
}

func (m Model) RefreshStatus() tea.Cmd {
	b := m.Backend
	if b == nil {
		return func() tea.Msg {
			return StatusFinishedMsg{Err: backend.NewError("E003", "Backend unavailable", "No backend is available.", "Install the required tools and restart.", "")}
		}
	}
	iface := m.Interface
	timeout := m.commandTimeout()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		msg := StatusFinishedMsg{}
		msg.Interfaces, msg.Err = b.Interfaces(ctx)
		if iface == "" && len(msg.Interfaces) > 0 {
			iface = msg.Interfaces[0].Name
		}
		if iface != "" {
			connection, err := b.Status(ctx, iface)
			msg.Connection = connection
			if msg.Err == nil {
				msg.Err = err
			}
		}
		radio, err := b.RadioState(ctx)
		msg.Radio = radio
		if msg.Err == nil {
			msg.Err = err
		}
		hostname, err := b.Hostname(ctx)
		msg.Hostname = hostname
		if msg.Err == nil {
			msg.Err = err
		}
		return msg
	}
}

func (m Model) LoadProfiles() tea.Cmd {
	b := m.Backend
	if b == nil {
		return func() tea.Msg { return ProfilesFinishedMsg{Err: fmt.Errorf("backend unavailable")} }
	}
	timeout := m.commandTimeout()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		profiles, err := b.ListProfiles(ctx)
		return ProfilesFinishedMsg{Profiles: profiles, Err: err}
	}
}

func (m Model) LoadLogs() tea.Cmd {
	b := m.Backend
	if b == nil {
		return func() tea.Msg { return LogsFinishedMsg{Err: fmt.Errorf("backend unavailable")} }
	}
	timeout := m.commandTimeout()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		entries, err := b.Logs(ctx)
		return LogsFinishedMsg{Entries: entries, Err: err}
	}
}

func (m *Model) StartScan() (tea.Cmd, error) {
	if m.Backend == nil {
		return nil, fmt.Errorf("backend unavailable")
	}
	if !m.Backend.Capabilities().Scan {
		return nil, fmt.Errorf("this backend does not support scanning")
	}
	if m.Interface == "" {
		if screen, ok := m.Screens[SectionNetworks].(*screens.NetworksModel); ok {
			screen.SetNoInterface()
		}
		return nil, fmt.Errorf("no wireless interface is available")
	}
	if m.Radio == backend.RadioHardBlocked {
		return nil, fmt.Errorf("Wi-Fi is hard-blocked; enable it physically and try again")
	}
	ctx, op, err := m.Coordinator.Start(context.Background(), "scan", StateScanning)
	if err != nil {
		return nil, err
	}
	m.scanStarted = true
	m.State = StateScanning
	if screen, ok := m.Screens[SectionNetworks].(*screens.NetworksModel); ok {
		screen.SetScanning(true)
		screen.SetRadio(m.Radio)
		screen.SetInterfaces(screen.Interfaces, m.Interface)
	}
	b, iface := m.Backend, m.Interface
	timeout := m.commandTimeout()
	cmd := func() tea.Msg {
		callCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		result, err := b.Scan(callCtx, iface)
		return ScanFinishedMsg{ID: op.ID, Result: result, Err: err}
	}
	return cmd, nil
}

func (m *Model) startMutation(kind string, operation func(context.Context) error) (tea.Cmd, error) {
	if err := m.mutationAllowed(); err != nil {
		return nil, err
	}
	ctx, op, err := m.Coordinator.Start(context.Background(), kind, StateOperating)
	if err != nil {
		return nil, err
	}
	m.State = StateOperating
	m.Modal = Modal{Kind: ModalProgress, Title: kind, Body: "Working…", OperationID: op.ID}
	m.Coordinator.Update(op.ID, kind, "running", "Working…", 0)
	timeout := m.commandTimeout()
	return func() tea.Msg {
		callCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		err := operation(callCtx)
		return OperationFinishedMsg{ID: op.ID, Kind: kind, Err: err}
	}, nil
}

func (m *Model) RunDiagnostics(quick bool) (tea.Cmd, error) {
	if m.Backend == nil {
		return nil, fmt.Errorf("backend unavailable")
	}
	kind := "diagnostics"
	if quick {
		kind = "assistant"
	}
	ctx, op, err := m.Coordinator.Start(context.Background(), kind, StateOperating)
	if err != nil {
		return nil, err
	}
	m.State = StateOperating
	if quick {
		m.Modal = Modal{}
	} else {
		if screen, ok := m.Screens[SectionDiagnostics].(*screens.DiagnosticsModel); ok {
			screen.SetRunning(true)
		}
		m.Modal = Modal{Kind: ModalProgress, Title: "Diagnostics", Body: "Running checks…", OperationID: op.ID}
	}
	b := m.Backend
	timeout := m.commandTimeout()
	return func() tea.Msg {
		callCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		checks, err := b.Diagnose(callCtx, !quick)
		return DiagnosticsFinishedMsg{ID: op.ID, Checks: checks, Err: err, Quick: quick, Assistant: quick}
	}, nil
}

func (m *Model) StartAssistant(ssid string) (tea.Cmd, error) {
	overlay := screens.NewAssistantModel(ssid)
	overlay.ReadOnly = m.ReadOnly
	m.Overlay = overlay
	cmd, err := m.RunDiagnostics(true)
	if err != nil {
		overlay.SetError(backend.Normalize(err))
		return nil, err
	}
	if current, ok := m.Coordinator.Current(); ok {
		m.Coordinator.Update(current.ID, "Quick checks", "running", "Running quick checks…", 0)
	}
	return cmd, nil
}

func (m *Model) startConnect(request backend.ConnectRequest) (tea.Cmd, error) {
	if err := m.mutationAllowed(); err != nil {
		return nil, err
	}
	if m.Backend == nil {
		return nil, fmt.Errorf("backend unavailable")
	}
	if m.PendingRecovery {
		return nil, backend.NewError("WPA-TUI-E006", "Pending operation unresolved", "A previous operation is waiting for recovery.", "Restore or decline the pending operation before connecting again; restart wpa-tui to see the offer again.", "")
	}
	if request.Interface == "" {
		request.Interface = m.Interface
	}
	if request.Interface == "" {
		return nil, fmt.Errorf("select a wireless interface before connecting")
	}
	request.AutoRepair = m.Config.AutoRepair
	request.VerifyInternet = m.Config.VerifyInternet
	request.DNSHost = m.Config.VerifyDNSHost
	request.HTTPURL = m.Config.VerifyHTTPURL

	ctx, op, err := m.Coordinator.Start(context.Background(), "connect", StateConnecting)
	if err != nil {
		return nil, err
	}
	m.State = StateConnecting
	m.Modal = Modal{}
	events := make(chan tea.Msg, 128)
	responses := make(chan bool, 1)
	m.connectEvents, m.connectResponses, m.connectContext = events, responses, ctx

	if m.Logger != nil {
		secrets := []string{request.Credentials.Secret.Reveal(), request.Credentials.PrivateKeySecret.Reveal()}
		if request.Profile != nil {
			secrets = append(secrets, request.Profile.Secret.Reveal(), request.Profile.PrivateKeySecret.Reveal())
		}
		m.Logger.RegisterSecrets(secrets...)
	}

	timeouts := map[connect.Stage]time.Duration{
		connect.StagePreflight:    m.Config.Timeouts.Preflight,
		connect.StagePrepare:      m.Config.Timeouts.Prepare,
		connect.StageAuthenticate: m.Config.Timeouts.Authenticate,
		connect.StageAddress:      m.Config.Timeouts.Address,
		connect.StageResolve:      m.Config.Timeouts.Resolve,
		connect.StageVerify:       m.Config.Timeouts.Verify,
		connect.StageDone:         m.Config.Timeouts.Command,
	}
	options := connect.Options{
		Timeouts:        timeouts,
		RollbackTimeout: m.commandTimeout(),
		OnEvent: func(event connect.ProgressEvent) {
			current := 0
			for i, stage := range event.Stages {
				if stage.Name == string(event.Stage) || stage.Name == event.State.Name {
					current = i
					break
				}
			}
			progress := float64(0)
			if len(event.Stages) > 0 {
				progress = float64(current) / float64(len(event.Stages))
			}
			msg := ConnectEventMsg{ID: op.ID, Event: connectProgressEvent{
				Stages: event.Stages, Current: current, Message: event.Message, Progress: progress,
			}}
			select {
			case events <- msg:
			case <-ctx.Done():
			}
		},
		Confirm: func(ctx context.Context, stage connect.Stage, code string, remedy connect.Remedy) (bool, error) {
			msg := ConnectConfirmMsg{ID: op.ID, Stage: string(stage), Code: code, Remedy: remedy.Description, Class: string(remedy.Class)}
			select {
			case events <- msg:
			case <-ctx.Done():
				return false, ctx.Err()
			}
			select {
			case allowed := <-responses:
				return allowed, nil
			case <-ctx.Done():
				return false, ctx.Err()
			}
		},
	}
	b := m.Backend
	run := func() tea.Msg {
		result := connect.New(b, options).Run(ctx, request)
		return OperationFinishedMsg{ID: op.ID, Kind: "connect", Err: result.Err, Result: result}
	}
	return tea.Batch(run, waitConnectEvent(ctx, events)), nil
}

func waitConnectEvent(ctx context.Context, events <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		select {
		case msg := <-events:
			return msg
		case <-ctx.Done():
			return nil
		}
	}
}

func (m Model) waitForConnectEvent() tea.Cmd {
	if m.connectEvents == nil || m.connectContext == nil {
		return nil
	}
	return waitConnectEvent(m.connectContext, m.connectEvents)
}

func (m *Model) startReportExport() (tea.Cmd, error) {
	if m.ExportReport == nil {
		return nil, fmt.Errorf("report export is not configured")
	}
	ctx, op, err := m.Coordinator.Start(context.Background(), "export", StateOperating)
	if err != nil {
		return nil, err
	}
	m.State = StateOperating
	m.Modal = Modal{Kind: ModalProgress, Title: "Export report", Body: "Preparing redacted report…", OperationID: op.ID}
	exporter := m.ExportReport
	request := ReportExportRequest{
		Backend: m.Backend, Checks: append([]backend.HealthCheck(nil), m.Diagnostics...),
		Logs: append([]backend.LogEntry(nil), m.allLogEntries()...), Config: m.Config, GeneratedAt: m.now(),
	}
	return func() tea.Msg {
		destination, err := exporter(ctx, request)
		return ReportExportedMsg{ID: op.ID, Destination: destination, Err: err}
	}, nil
}

func (m Model) allLogEntries() []backend.LogEntry {
	entries := append([]backend.LogEntry(nil), m.LogEntries...)
	if m.Logger != nil {
		for _, entry := range m.Logger.Entries() {
			entries = append(entries, backend.LogEntry{Time: entry.Time, Level: string(entry.Level), Message: entry.Message})
		}
	}
	return entries
}

func (m Model) idleState() GlobalState {
	if m.ReadOnly {
		return StateReadOnly
	}
	if m.Connection.Status != backend.ConnectionDisconnected && m.Connection.Status != "" {
		return StateConnected
	}
	return StateDisconnected
}

func (m Model) savedSSIDs() map[string]bool {
	saved := make(map[string]bool, len(m.Profiles))
	for _, profile := range m.Profiles {
		saved[profile.SSID] = true
	}
	return saved
}
