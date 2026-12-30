package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/app/screens"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/diag"
	"github.com/k4wai1/wpa-tui/internal/logging"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

func (m Model) updateMessage(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width, m.Height = msg.Width, msg.Height
		for section, screen := range m.Screens {
			updated, _ := screen.Update(msg)
			m.Screens[section] = updated
		}
		if m.Overlay != nil {
			updated, _ := m.Overlay.Update(msg)
			m.Overlay = updated
		}
		return m, nil
	case tea.KeyMsg:
		return m.updateKey(msg)
	case AutoScanMsg:
		return m.updateAutoScan(msg)
	case screens.Msg:
		return m.updateScreenMessage(msg)
	case StatusFinishedMsg:
		return m.updateStatus(msg)
	case ProfilesFinishedMsg:
		if msg.Err != nil {
			if screen, ok := m.Screens[SectionSaved].(*screens.SavedModel); ok {
				screen.SetError(backend.Normalize(msg.Err))
			}
			return m, m.Notify(ToastError, backend.Normalize(msg.Err).Presentation(m.Debug))
		}
		m.Profiles = append([]backend.Profile(nil), msg.Profiles...)
		if screen, ok := m.Screens[SectionSaved].(*screens.SavedModel); ok {
			screen.SetProfiles(m.Profiles)
		}
		return m, nil
	case LogsFinishedMsg:
		if msg.Err != nil {
			return m, m.Notify(ToastError, backend.Normalize(msg.Err).Presentation(m.Debug))
		}
		m.LogEntries = append([]backend.LogEntry(nil), msg.Entries...)
		if screen, ok := m.Screens[SectionLogs].(*screens.LogsModel); ok {
			screen.SetEntries(m.allLogEntries())
		}
		return m, nil
	case ScanFinishedMsg:
		return m.updateScan(msg)
	case DiagnosticsFinishedMsg:
		return m.updateDiagnostics(msg)
	case ConnectEventMsg:
		if current, ok := m.Coordinator.Current(); !ok || current.ID != msg.ID {
			return m, nil
		}
		if overlay, ok := m.Overlay.(*screens.ConnectModel); ok {
			elapsed := time.Duration(0)
			if !overlay.StartTime.IsZero() {
				elapsed = m.now().Sub(overlay.StartTime)
			}
			overlay.SetProgress(msg.Event.Stages, msg.Event.Current, elapsed)
		}
		m.Coordinator.Update(msg.ID, fmt.Sprintf("stage %d", msg.Event.Current+1), "running", msg.Event.Message, msg.Event.Progress)
		return m, m.waitForConnectEvent()
	case ConnectConfirmMsg:
		if current, ok := m.Coordinator.Current(); !ok || current.ID != msg.ID {
			return m, nil
		}
		m.confirmData = confirmationData{operationID: msg.ID}
		m.Modal = Modal{
			Kind: ModalConfirm, Title: "Allow " + msg.Class + " remedy?",
			Body:    fmt.Sprintf("%s\nStage: %s · %s", msg.Remedy, msg.Stage, msg.Code),
			Options: []string{"Cancel", "Apply remedy"}, Selected: 0,
			Dangerous: msg.Class != "safe", Action: "pipeline-remedy", OperationID: msg.ID,
		}
		return m, m.waitForConnectEvent()
	case OperationProgressMsg:
		if m.Coordinator.Update(msg.ID, msg.Stage, msg.Substate, msg.Message, msg.Progress) {
			if op, ok := m.Coordinator.Current(); ok && m.Modal.OperationID == msg.ID {
				m.Modal.Body = op.Message
			}
		}
		return m, nil
	case OperationFinishedMsg:
		return m.updateOperationFinished(msg)
	case SettingsSavedMsg:
		return m.updateSettingsSaved(msg)
	case ReportExportedMsg:
		op, active := m.Coordinator.Current()
		if !active || op.ID != msg.ID || !m.Coordinator.Finish(msg.ID) {
			return m, nil
		}
		m.Modal = Modal{}
		m.State = m.idleState()
		if msg.Err != nil {
			return m, m.Notify(ToastError, backend.Normalize(msg.Err).Presentation(m.Debug))
		}
		return m, m.Notify(ToastSuccess, "Diagnostics report exported: "+msg.Destination)
	case ProfileConnectLoadedMsg:
		if msg.Err != nil {
			return m, m.Notify(ToastError, backend.Normalize(msg.Err).Presentation(m.Debug))
		}
		profile := msg.Profile
		m.openConnectOverlay(msg.Request, &profile)
		return m, nil
	case ClearToastMsg:
		m.Toasts = removeToast(m.Toasts, msg.ID)
		return m, nil
	case ToastMsg:
		m.Toasts = append(m.Toasts, msg.Toast)
		return m, nil
	case RecoveryFinishedMsg:
		if msg.Err != nil {
			return m, m.Notify(ToastError, backend.Normalize(msg.Err).Presentation(m.Debug))
		}
		m.PendingRecovery = false
		m.RecoveryOffer = nil
		return m, m.Notify(ToastSuccess, msg.Result.Message)
	}
	return m.updateActiveScreen(msg)
}

func (m Model) updateStatus(msg StatusFinishedMsg) (tea.Model, tea.Cmd) {
	m.ContentLoading = false
	m.ContentErr = msg.Err
	if msg.Connection.Status != "" {
		m.Connection = msg.Connection
	}
	if msg.Radio != "" {
		m.Radio = msg.Radio
	}
	if len(msg.Interfaces) > 0 {
		if m.Interface == "" {
			m.Interface = msg.Interfaces[0].Name
		}
	} else {
		m.Interface = ""
	}
	if screen, ok := m.Screens[SectionNetworks].(*screens.NetworksModel); ok {
		screen.SetInterfaces(msg.Interfaces, m.Interface)
		screen.SetRadio(m.Radio)
		if len(msg.Interfaces) == 0 {
			screen.SetNoInterface()
		}
	}
	if screen, ok := m.Screens[SectionInterface].(*screens.InterfaceModel); ok {
		details := make([]backend.InterfaceDetail, len(msg.Interfaces))
		for i, iface := range msg.Interfaces {
			details[i] = backend.InterfaceDetail{InterfaceInfo: iface, Radio: m.Radio}
		}
		screen.SetData(details, m.Radio, msg.Hostname, m.Interface)
	}
	if op, active := m.Coordinator.Current(); active {
		m.State = op.State
	} else {
		m.State = m.idleState()
	}
	var cmds []tea.Cmd
	if msg.Err != nil {
		cmds = append(cmds, m.Notify(ToastError, backend.Normalize(msg.Err).Presentation(m.Debug)))
	}
	if !m.scanStarted && m.Interface != "" {
		if _, active := m.Coordinator.Current(); !active {
			scan, err := m.StartScan()
			if err == nil {
				cmds = append(cmds, scan)
			}
		}
	}
	return m, tea.Batch(cmds...)
}

func (m Model) updateScan(msg ScanFinishedMsg) (tea.Model, tea.Cmd) {
	if !m.Coordinator.Finish(msg.ID) {
		return m, nil
	}
	m.State = m.idleState()
	screen, _ := m.Screens[SectionNetworks].(*screens.NetworksModel)
	if screen != nil {
		screen.SetScanning(false)
	}
	if msg.Err != nil {
		m.ContentErr = msg.Err
		if screen != nil {
			screen.SetError(backend.Normalize(msg.Err))
		}
		if errors.Is(msg.Err, context.Canceled) {
			return m, m.Notify(ToastInfo, "Scan canceled")
		}
		return m, m.Notify(ToastError, backend.Normalize(msg.Err).Presentation(m.Debug))
	}
	m.ContentErr = nil
	m.Content = FormatNetworks(msg.Result.Networks, m.Filter, m.Cursor)
	if screen != nil {
		screen.SetScanResult(msg.Result, m.savedSSIDs(), m.Connection.SSID)
		screen.SetInterfaces(screen.Interfaces, m.Interface)
		screen.SetRadio(m.Radio)
	}
	return m, m.Notify(ToastSuccess, fmt.Sprintf("Scan complete: %d networks", len(msg.Result.Networks)))
}

func (m Model) updateDiagnostics(msg DiagnosticsFinishedMsg) (tea.Model, tea.Cmd) {
	op, active := m.Coordinator.Current()
	if !active || op.ID != msg.ID {
		return m, nil
	}
	m.Coordinator.Finish(msg.ID)
	m.Modal = Modal{}
	m.State = m.idleState()
	if msg.Assistant {
		if overlay, ok := m.Overlay.(*screens.AssistantModel); ok {
			if msg.Err != nil {
				overlay.SetError(backend.Normalize(msg.Err))
			} else {
				explanations := (diag.Assistant{}).Explain(msg.Checks)
				suggestions := make([]screens.AssistantSuggestion, len(explanations))
				for i, suggestion := range explanations {
					suggestions[i] = screens.AssistantSuggestion{
						Priority: suggestion.Rank, Cause: suggestion.Title, Explanation: suggestion.Cause,
						Action: suggestion.Action, ErrorCode: suggestion.Code,
					}
				}
				overlay.SetResults(suggestions, msg.Checks)
			}
		}
	} else {
		m.Diagnostics = append([]backend.HealthCheck(nil), msg.Checks...)
		if screen, ok := m.Screens[SectionDiagnostics].(*screens.DiagnosticsModel); ok {
			if msg.Err != nil {
				screen.SetError(backend.Normalize(msg.Err))
			} else {
				screen.SetChecks(msg.Checks)
			}
		}
	}
	if msg.Err != nil {
		return m, m.Notify(ToastError, backend.Normalize(msg.Err).Presentation(m.Debug))
	}
	if !msg.Assistant {
		return m, m.Notify(ToastSuccess, fmt.Sprintf("Diagnostics complete: %d checks", len(msg.Checks)))
	}
	return m, nil
}

func (m Model) updateOperationFinished(msg OperationFinishedMsg) (tea.Model, tea.Cmd) {
	op, active := m.Coordinator.Current()
	if !active || op.ID != msg.ID {
		return m, nil
	}
	kind := msg.Kind
	if kind == "" {
		kind = op.Kind
	}
	m.Coordinator.Finish(msg.ID)
	m.Modal = Modal{}
	m.lastErr = msg.Err

	if kind == "connect" {
		result := msg.Result
		if result.Err == nil {
			result.Err = msg.Err
		}
		if overlay, ok := m.Overlay.(*screens.ConnectModel); ok {
			displayResult := result
			// Verification warnings still leave a usable connection and belong
			// on the result page rather than the hard-error page.
			if displayResult.Status != "" && displayResult.Status != backend.ConnectionDisconnected {
				displayResult.Success = true
			}
			overlay.SetResult(&displayResult)
		}
		m.Connection.Status = result.Status
		m.State = m.idleState()
		m.connectEvents, m.connectResponses, m.connectContext = nil, nil, nil
		var cmds []tea.Cmd
		switch {
		case errors.Is(msg.Err, context.Canceled):
			m.State = m.idleState()
			cmds = append(cmds, m.Notify(ToastInfo, "Connection canceled; previous state restored"))
		case result.Status != "" && result.Status != backend.ConnectionDisconnected && msg.Err != nil:
			cmds = append(cmds, m.Notify(ToastWarning, backend.Normalize(msg.Err).Presentation(m.Debug)))
		case msg.Err != nil:
			m.State = StateError
			cmds = append(cmds, m.Notify(ToastError, backend.Normalize(msg.Err).Presentation(m.Debug)))
		default:
			m.State = StateConnected
			cmds = append(cmds, m.Notify(ToastSuccess, "Connection completed"))
		}
		cmds = append(cmds, m.RefreshStatus(), m.LoadProfiles(), m.LoadLogs())
		return m, tea.Batch(cmds...)
	}

	m.State = m.idleState()
	if msg.Err != nil {
		if errors.Is(msg.Err, context.Canceled) {
			return m, m.Notify(ToastInfo, "Operation canceled")
		}
		m.State = StateError
		var cmds []tea.Cmd
		if strings.Contains(kind, "profile") || kind == "forget" || kind == "reorder" {
			cmds = append(cmds, m.LoadProfiles())
		}
		cmds = append(cmds, m.RefreshStatus(), m.Notify(ToastError, backend.Normalize(msg.Err).Presentation(m.Debug)))
		return m, tea.Batch(cmds...)
	}
	var cmds []tea.Cmd
	if strings.Contains(kind, "profile") || kind == "forget" || kind == "reorder" {
		if screen, ok := m.Screens[SectionSaved].(*screens.SavedModel); ok {
			screen.Editing = false
			screen.Editor = nil
		}
		cmds = append(cmds, m.LoadProfiles())
	}
	if kind == "remedy" {
		cmds = append(cmds, m.RefreshStatus())
		if diagnosticCmd, err := m.RunDiagnostics(false); err == nil {
			cmds = append(cmds, diagnosticCmd)
		}
	}
	cmds = append(cmds, m.RefreshStatus(), m.LoadLogs(), m.Notify(ToastSuccess, operationSuccessMessage(kind)))
	return m, tea.Batch(cmds...)
}

func operationSuccessMessage(kind string) string {
	switch kind {
	case "radio":
		return "Wi-Fi radio updated"
	case "link":
		return "Interface link updated"
	case "hostname":
		return "Hostname updated"
	case "disconnect":
		return "Disconnected"
	case "forget":
		return "Saved network removed"
	case "save-profile":
		return "Profile saved"
	case "reorder":
		return "Profile priority updated"
	case "remedy":
		return "Remedy applied"
	default:
		return "Operation completed"
	}
}

func (m Model) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if m.Modal.Kind != ModalNone {
		return m.updateModalKey(msg)
	}

	if m.Overlay != nil {
		if key == "?" && !m.typingActive() {
			return m.showHelp()
		}
		updated, cmd := m.Overlay.Update(msg)
		m.Overlay = updated
		return m, cmd
	}

	if key == "ctrl+c" {
		if op, ok := m.Coordinator.Current(); ok {
			m.confirmData = confirmationData{operationID: op.ID}
			m.Modal = Modal{Kind: ModalConfirm, Title: "Cancel operation?", Body: "The operation will be canceled and any changes rolled back.", Options: []string{"Cancel", "Cancel operation"}, Selected: 0, Action: "cancel-operation", OperationID: op.ID}
			return m, nil
		}
		return m, tea.Quit
	}
	if key == "?" && !m.typingActive() {
		return m.showHelp()
	}
	if key == "q" && !m.typingActive() && !m.screenConsumesQuit() {
		if op, ok := m.Coordinator.Current(); ok {
			m.confirmData = confirmationData{operationID: op.ID}
			m.Modal = Modal{Kind: ModalConfirm, Title: "Quit during operation?", Body: "The operation will be canceled and changes rolled back.", Options: []string{"Cancel", "Quit"}, Selected: 0, Action: "quit", OperationID: op.ID}
			return m, nil
		}
		return m, tea.Quit
	}
	if !m.typingActive() && len(key) == 1 && key[0] >= '1' && key[0] <= '6' {
		m.Section = Section(int(key[0] - '1'))
		m.Cursor = 0
		return m, m.loadSection()
	}
	if !m.typingActive() {
		switch key {
		case "tab", "right":
			if m.Section != SectionSettings || key == "tab" {
				m.Section = NextSection(m.Section, 1)
				return m, m.loadSection()
			}
		case "shift+tab", "left":
			if m.Section != SectionSettings || key == "shift+tab" {
				m.Section = NextSection(m.Section, -1)
				return m, m.loadSection()
			}
		}
	}

	if m.ReadOnly && m.blockReadOnlyKey(key) {
		return m, m.Notify(ToastInfo, "Read-only mode: run with sudo to make changes")
	}
	var before map[string]string
	settings, isSettings := m.Screens[m.Section].(*screens.SettingsModel)
	if isSettings {
		before = settings.Values()
	}
	updated, cmd := m.updateActiveScreen(msg)
	model := updated.(Model)
	if isSettings {
		after := settings.Values()
		if !equalValues(before, after) && cmd == nil {
			cmd = model.saveSettings(after)
		}
	}
	return model, cmd
}

func (m Model) updateActiveScreen(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.Overlay != nil {
		updated, cmd := m.Overlay.Update(msg)
		m.Overlay = updated
		return m, cmd
	}
	screen := m.Screens[m.Section]
	if screen == nil {
		return m, nil
	}
	updated, cmd := screen.Update(msg)
	m.Screens[m.Section] = updated
	return m, cmd
}

func (m Model) updateModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		if m.Modal.Kind == ModalHelp && m.recoveryHelp {
			m.recoveryHelp = false
			m.openRecoveryModal(false)
			return m, nil
		}
		if m.Modal.Action == "recovery" {
			return m.declineRecovery()
		}
		if m.Modal.Kind == ModalProgress {
			m.Coordinator.Cancel(m.Modal.OperationID)
			m.answerPipelineRemedy(false)
			return m, m.Notify(ToastInfo, "Canceling operation…")
		}
		m.answerPipelineRemedy(false)
		m.Modal = Modal{}
		m.confirmData = confirmationData{}
		return m, nil
	case "ctrl+c":
		if m.Modal.Kind == ModalProgress {
			m.Coordinator.Cancel(m.Modal.OperationID)
			m.answerPipelineRemedy(false)
			return m, nil
		}
		m.answerPipelineRemedy(false)
		return m, tea.Quit
	case "tab", "right", "l", "down", "j":
		if len(m.Modal.Options) > 0 {
			m.Modal.Selected = (m.Modal.Selected + 1) % len(m.Modal.Options)
		}
		return m, nil
	case "shift+tab", "left", "h", "up", "k":
		if len(m.Modal.Options) > 0 {
			m.Modal.Selected = (m.Modal.Selected - 1 + len(m.Modal.Options)) % len(m.Modal.Options)
		}
		return m, nil
	case "enter":
		if m.Modal.Kind == ModalHelp && m.recoveryHelp {
			m.recoveryHelp = false
			m.openRecoveryModal(false)
			return m, nil
		}
		if m.Modal.Kind != ModalConfirm {
			if m.Modal.Kind != ModalProgress {
				m.Modal = Modal{}
			}
			return m, nil
		}
		if m.focusedModalAction() == "cancel" {
			m.answerPipelineRemedy(false)
			m.Modal = Modal{}
			m.confirmData = confirmationData{}
			return m, nil
		}
		return m.confirmModal()
	case "?":
		if m.Modal.Kind != ModalHelp {
			if m.Modal.Action == "recovery" {
				m.recoveryHelp = true
			}
			m.Modal = Modal{Kind: ModalHelp, Title: "Help", Body: FormatHelp(HelpFor(m.Section, true, false))}
		}
		return m, nil
	}
	return m, nil
}

func (m Model) confirmModal() (tea.Model, tea.Cmd) {
	modal := m.Modal
	action := m.focusedModalAction()
	data := m.confirmData
	m.Modal = Modal{}
	m.confirmData = confirmationData{}
	if action == "pipeline-remedy" {
		if m.connectResponses != nil {
			select {
			case m.connectResponses <- true:
			default:
			}
		}
		return m, m.waitForConnectEvent()
	}
	if modal.ConfirmCmd != nil {
		return m, modal.ConfirmCmd
	}

	var cmd tea.Cmd
	var err error
	switch action {
	case "recovery-restore":
		if err := m.mutationAllowed(); err != nil {
			return m, m.Notify(ToastError, err.Error())
		}
		if m.RecoveryOffer == nil || m.ApplyRecovery == nil {
			return m, m.Notify(ToastError, "Recovery is unavailable.")
		}
		return m, m.applyRecovery(*m.RecoveryOffer)
	case "recovery-decline":
		return m.declineRecovery()
	case "recovery-details":
		m.openRecoveryModal(!modal.ShowDetails)
		m.Modal.Selected = 2 // Keep focus on the Details toggle.
		return m, nil
	case "quit":
		m.Coordinator.Cancel(modal.OperationID)
		m.answerPipelineRemedy(false)
		return m, tea.Quit
	case "cancel-operation", "cancel-connect":
		m.Coordinator.Cancel(modal.OperationID)
		m.answerPipelineRemedy(false)
		if overlay, ok := m.Overlay.(*screens.ConnectModel); ok {
			overlay.CancelRequested = true
		}
		return m, m.Notify(ToastInfo, "Canceling operation…")
	case "toggle-radio":
		enable := m.Radio != backend.RadioOn
		cmd, err = m.startMutation("radio", func(ctx context.Context) error { return m.Backend.SetRadio(ctx, enable) })
	case "link-up", "link-down":
		iface := data.interfaceName
		up := modal.Action == "link-up"
		cmd, err = m.startMutation("link", func(ctx context.Context) error { return m.Backend.SetLink(ctx, iface, up) })
	case "set-hostname":
		hostname := data.hostname
		cmd, err = m.startMutation("hostname", func(ctx context.Context) error { return m.Backend.SetHostname(ctx, hostname) })
	case "disconnect":
		iface := m.Interface
		cmd, err = m.startMutation("disconnect", func(ctx context.Context) error { return m.Backend.Disconnect(ctx, iface) })
	case "forget":
		profileID := data.profileID
		cmd, err = m.startMutation("forget", func(ctx context.Context) error { return m.Backend.DeleteProfile(ctx, profileID) })
	case "save-profile":
		if data.profile == nil {
			err = fmt.Errorf("no profile changes to save")
			break
		}
		profile := *data.profile
		cmd, err = m.startMutation("save-profile", func(ctx context.Context) error { return m.Backend.SaveProfile(ctx, profile) })
	case "apply-remedy":
		code, index := data.remedyCode, data.remedyIndex
		cmd, err = m.startMutation("remedy", func(ctx context.Context) error { return m.Backend.ApplyRemedy(ctx, code, index) })
	case "restore-defaults":
		if screen, ok := m.Screens[SectionSettings].(*screens.SettingsModel); ok {
			screen.RestoreDefaults()
			cmd = m.saveSettings(screen.Values())
		}
	default:
		return m, m.Notify(ToastInfo, "Confirmed")
	}
	if err != nil {
		return m, m.Notify(ToastWarning, err.Error())
	}
	return m, cmd
}

func (m Model) answerPipelineRemedy(answer bool) {
	if m.Modal.Action != "pipeline-remedy" && m.confirmData.operationID == 0 {
		return
	}
	if m.connectResponses != nil {
		select {
		case m.connectResponses <- answer:
		default:
		}
	}
}

func (m Model) showHelp() (tea.Model, tea.Cmd) {
	entries := HelpFor(m.Section, false, m.isOperating())
	screen := m.Screens[m.Section]
	if m.Overlay != nil {
		screen = m.Overlay
	}
	if screen != nil {
		entries = entries[:0]
		for _, entry := range screen.HelpEntries() {
			entries = append(entries, KeyHelp{Key: entry.Key, Description: entry.Desc})
		}
		entries = append(entries, KeyHelp{Key: "?", Description: "help"}, KeyHelp{Key: "q", Description: "quit"})
	}
	m.Modal = Modal{Kind: ModalHelp, Title: "Help — " + m.Section.String(), Body: FormatHelp(entries)}
	return m, nil
}

func (m Model) updateScreenMessage(msg screens.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case screens.NavigateMsg:
		m.Overlay = nil
		if msg.Section >= 0 && msg.Section < SectionCount() {
			m.Section = Section(msg.Section)
		}
		if screen, ok := m.Screens[SectionSaved].(*screens.SavedModel); ok {
			screen.Editing = false
			screen.Editor = nil
			screen.ShowActions = false
		}
		return m, m.loadSection()
	case screens.ConnectMsg:
		if err := m.mutationAllowed(); err != nil {
			return m, m.Notify(ToastInfo, err.Error())
		}
		for i := range m.Profiles {
			profile := &m.Profiles[i]
			idMatches := msg.ProfileID != "" && (profile.ID == msg.ProfileID || profile.SSID == msg.ProfileID)
			ssidMatches := msg.ProfileID == "" && profile.SSID == msg.SSID
			if idMatches || ssidMatches {
				selected := *profile
				m.openConnectOverlay(msg, &selected)
				return m, nil
			}
		}
		if msg.ProfileID != "" {
			b := m.Backend
			return m, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), m.commandTimeout())
				defer cancel()
				profile, err := b.GetProfile(ctx, msg.ProfileID)
				return ProfileConnectLoadedMsg{Request: msg, Profile: profile, Err: err}
			}
		}
		m.openConnectOverlay(msg, nil)
		return m, nil
	case screens.ConnectRequestMsg:
		overlay, ok := m.Overlay.(*screens.ConnectModel)
		if !ok {
			return m, m.Notify(ToastWarning, "Open the connection form before connecting")
		}
		return m.submitConnectRequest(overlay, msg.Request)
	case screens.DisconnectMsg:
		return m.openActionConfirm("disconnect", "Disconnect?", "Disconnect from the active network?", "Disconnect", false, confirmationData{})
	case screens.ForgetMsg:
		return m.openActionConfirm("forget", "Forget saved network?", "This removes the saved profile and its credentials.", "Forget network", true, confirmationData{profileID: msg.ProfileID})
	case screens.EditProfileMsg:
		if err := m.mutationAllowed(); err != nil {
			return m, m.Notify(ToastInfo, err.Error())
		}
		for i := range m.Profiles {
			if m.Profiles[i].ID == msg.ProfileID || m.Profiles[i].SSID == msg.ProfileID {
				profile := m.Profiles[i]
				if screen, ok := m.Screens[SectionSaved].(*screens.SavedModel); ok {
					screen.Editing = true
					screen.Editor = screens.NewProfileEditorModel(profile)
				}
				return m, nil
			}
		}
		return m, m.Notify(ToastWarning, "Saved profile not found; press r to refresh")
	case screens.SetAutoconnectMsg:
		if err := m.mutationAllowed(); err != nil {
			return m, m.Notify(ToastInfo, "Read-only mode: run with sudo to make changes")
		}
		profile, ok := m.findProfile(msg.ProfileID)
		if !ok {
			return m, m.Notify(ToastWarning, "Saved profile not found; press r to refresh")
		}
		profile.Autoconnect = msg.Autoconnect
		cmd, err := m.startMutation("save-profile", func(ctx context.Context) error {
			return m.Backend.SaveProfile(ctx, profile)
		})
		if err != nil {
			return m, m.Notify(ToastWarning, err.Error())
		}
		return m, cmd
	case screens.ReorderProfilesMsg:
		if err := m.mutationAllowed(); err != nil {
			return m, m.Notify(ToastInfo, "Read-only mode: run with sudo to make changes")
		}
		ids := append([]string(nil), msg.ProfileIDs...)
		cmd, err := m.startMutation("reorder", func(ctx context.Context) error {
			return m.Backend.ReorderProfiles(ctx, ids)
		})
		if err != nil {
			return m, m.Notify(ToastWarning, err.Error())
		}
		return m, cmd
	case screens.SaveProfileMsg:
		if err := m.mutationAllowed(); err != nil {
			return m, m.Notify(ToastInfo, "Read-only mode: run with sudo to make changes")
		}
		profile := msg.Profile
		m.setProfileSaveConfirmation(&profile, msg.Diff)
		return m, nil
	case screens.ToggleRadioMsg:
		action := "Turn Wi-Fi off"
		if msg.Enable {
			action = "Turn Wi-Fi on"
		}
		return m.openActionConfirm("toggle-radio", action+"?", "This changes the radio state for all Wi-Fi interfaces.", action, !msg.Enable, confirmationData{})
	case screens.SetLinkMsg:
		action, title := "link-down", "Bring interface down?"
		confirm := "Bring down"
		if msg.Up {
			action, title, confirm = "link-up", "Bring interface up?", "Bring up"
		}
		return m.openActionConfirm(action, title, fmt.Sprintf("Change link state for %s?", msg.Interface), confirm, !msg.Up, confirmationData{interfaceName: msg.Interface})
	case screens.SetHostnameMsg:
		return m.openActionConfirm("set-hostname", "Change hostname?", fmt.Sprintf("Set system hostname to %q?", msg.Hostname), "Change hostname", false, confirmationData{hostname: msg.Hostname})
	case screens.SelectInterfaceMsg:
		m.Interface = msg.Name
		m.Config.Interface = msg.Name
		m.scanStarted = false
		if screen, ok := m.Screens[SectionNetworks].(*screens.NetworksModel); ok {
			screen.SetInterfaces(screen.Interfaces, m.Interface)
		}
		scan, scanErr := m.StartScan()
		if scanErr != nil {
			return m, tea.Batch(m.RefreshStatus(), m.Notify(ToastWarning, scanErr.Error()))
		}
		return m, tea.Batch(m.RefreshStatus(), scan)
	case screens.RescanMsg:
		return m.refreshSection()
	case screens.RunDiagnosticsMsg:
		cmd, err := m.RunDiagnostics(msg.Quick)
		if err != nil {
			return m, m.Notify(ToastWarning, err.Error())
		}
		return m, cmd
	case screens.ApplyRemedyMsg:
		data := confirmationData{checkID: msg.CheckID, remedyCode: msg.CheckID, remedyIndex: msg.Index}
		if screen, ok := m.Screens[SectionDiagnostics].(*screens.DiagnosticsModel); ok {
			for _, check := range screen.Checks {
				if check.ID == msg.CheckID {
					data.remedyCode = check.ErrorCode
					break
				}
			}
		}
		return m.openActionConfirm("apply-remedy", "Apply remedy?", "Apply the selected diagnostic remedy?", "Apply", true, data)
	case screens.ExportReportMsg:
		cmd, err := m.startReportExport()
		if err != nil {
			return m, m.Notify(ToastWarning, err.Error())
		}
		return m, cmd
	case screens.AssistantMsg:
		cmd, err := m.StartAssistant(msg.SSID)
		if err != nil {
			return m, m.Notify(ToastWarning, err.Error())
		}
		return m, cmd
	case screens.SaveSettingsMsg:
		return m, m.saveSettings(msg.Values)
	case screens.RestoreDefaultsMsg:
		return m.openActionConfirm("restore-defaults", "Restore defaults?", "This resets all settings to their default values.", "Restore defaults", false, confirmationData{})
	case screens.QuitMsg:
		return m, tea.Quit
	case screens.ToastMsg:
		severity := ToastInfo
		switch msg.Severity {
		case ui.ToastSuccess:
			severity = ToastSuccess
		case ui.ToastWarning:
			severity = ToastWarning
		case ui.ToastError:
			severity = ToastError
		}
		return m, m.Notify(severity, msg.Message)
	case screens.ConfirmMsg:
		data := m.captureConfirmation(msg.Value)
		return m.openActionConfirm(msg.Value, msg.Title, msg.Body, msg.Confirm, msg.Danger, data, msg.OnConfirm)
	}
	return m, nil
}

func (m Model) captureConfirmation(action string) confirmationData {
	data := confirmationData{}
	switch action {
	case "toggle-radio", "link-up", "link-down", "set-hostname":
		if screen, ok := m.Screens[SectionInterface].(*screens.InterfaceModel); ok {
			if screen.ActiveIdx >= 0 && screen.ActiveIdx < len(screen.Interfaces) {
				data.interfaceName = screen.Interfaces[screen.ActiveIdx].Name
			}
			data.hostname = screen.HostnameInput.Value
		}
	case "forget":
		if screen, ok := m.Screens[SectionSaved].(*screens.SavedModel); ok {
			if screen.Cursor >= 0 && screen.Cursor < len(screen.Profiles) {
				profile := screen.Profiles[screen.Cursor]
				data.profileID = profile.ID
				if data.profileID == "" {
					data.profileID = profile.SSID
				}
			}
		}
	case "apply-remedy":
		if screen, ok := m.Screens[SectionDiagnostics].(*screens.DiagnosticsModel); ok {
			if screen.Cursor >= 0 && screen.Cursor < len(screen.Checks) {
				check := screen.Checks[screen.Cursor]
				data.checkID, data.remedyCode, data.remedyIndex = check.ID, check.ErrorCode, 0
			}
		}
	case "cancel-connect":
		if op, ok := m.Coordinator.Current(); ok {
			data.operationID = op.ID
		}
	}
	return data
}

func (m Model) openActionConfirm(action, title, body, confirm string, danger bool, data confirmationData, cmds ...tea.Cmd) (tea.Model, tea.Cmd) {
	if action != "restore-defaults" && action != "cancel-connect" && action != "cancel-operation" {
		if err := m.mutationAllowed(); err != nil {
			return m, m.Notify(ToastInfo, "Read-only mode: run with sudo to make changes")
		}
	}
	if data.operationID == 0 && (action == "cancel-connect" || action == "cancel-operation") {
		if op, ok := m.Coordinator.Current(); ok {
			data.operationID = op.ID
		}
	}
	m.confirmData = data
	m.Modal = Modal{Kind: ModalConfirm, Title: title, Body: body, Options: []string{"Cancel", confirm}, Selected: 0, Dangerous: danger, Action: action, Value: action, OperationID: data.operationID}
	if len(cmds) > 0 {
		m.Modal.ConfirmCmd = cmds[0]
	}
	return m, nil
}

func (m Model) refreshSection() (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var err error
	switch m.Section {
	case SectionNetworks:
		cmd, err = m.StartScan()
	case SectionSaved:
		cmd = m.LoadProfiles()
	case SectionInterface:
		cmd = m.RefreshStatus()
	case SectionDiagnostics:
		cmd, err = m.RunDiagnostics(false)
	case SectionLogs:
		cmd = m.LoadLogs()
	case SectionSettings:
		m.applyConfig()
		return m, m.Notify(ToastInfo, "Settings reloaded")
	}
	if err != nil {
		return m, m.Notify(ToastWarning, err.Error())
	}
	return m, cmd
}

func (m Model) loadSection() tea.Cmd {
	switch m.Section {
	case SectionNetworks:
		if !m.scanStarted {
			cmd, err := m.StartScan()
			if err == nil {
				return cmd
			}
		}
	case SectionSaved:
		return m.LoadProfiles()
	case SectionInterface:
		return m.RefreshStatus()
	case SectionDiagnostics:
		if len(m.Diagnostics) == 0 {
			cmd, err := m.RunDiagnostics(false)
			if err == nil {
				return cmd
			}
		}
	case SectionLogs:
		return m.LoadLogs()
	case SectionSettings:
		m.applyConfig()
	}
	return nil
}

func (m Model) typingActive() bool {
	if m.Overlay != nil {
		overlay, ok := m.Overlay.(*screens.ConnectModel)
		return ok && (overlay.Step == screens.ConnectStepCredentials || overlay.Step == screens.ConnectStepAdvanced)
	}
	switch screen := m.Screens[m.Section].(type) {
	case *screens.NetworksModel:
		return screen.Filtering
	case *screens.SavedModel:
		return screen.Editing
	case *screens.InterfaceModel:
		return screen.EditingHostname
	case *screens.LogsModel:
		return screen.Filtering
	case *screens.SettingsModel:
		return screen.Editing
	}
	return false
}

func (m Model) screenConsumesQuit() bool {
	switch screen := m.Screens[m.Section].(type) {
	case *screens.NetworksModel:
		return screen.ShowDetail
	case *screens.SavedModel:
		return screen.ShowActions
	case *screens.DiagnosticsModel:
		return screen.ShowDetail
	}
	return false
}

func (m Model) blockReadOnlyKey(key string) bool {
	switch screen := m.Screens[m.Section].(type) {
	case *screens.NetworksModel:
		return key == "h" || key == "d" || key == "enter" && screen.ShowDetail
	case *screens.SavedModel:
		switch key {
		case "enter", "e", "d", "a", "K", "J", "ctrl+s":
			return true
		}
	case *screens.InterfaceModel:
		switch key {
		case "w", "u", "d", "e":
			return true
		}
	case *screens.DiagnosticsModel:
		return key == "enter" && screen.ShowDetail
	}
	return false
}

func (m Model) isOperating() bool {
	_, ok := m.Coordinator.Current()
	return ok
}

func equalValues(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

func logLevel(value string) logging.Level {
	switch value {
	case "debug":
		return logging.LevelDebug
	case "warn":
		return logging.LevelWarn
	case "error":
		return logging.LevelError
	default:
		return logging.LevelInfo
	}
}
