package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/app/screens"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/backend/fake"
	"github.com/k4wai1/wpa-tui/internal/config"
	"github.com/k4wai1/wpa-tui/internal/logging"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

func TestUpdateMessageBranches(t *testing.T) {
	b := fake.New()
	model := NewModel(b)
	overlay := screens.NewConnectModel(backend.Network{SSID: "Example", Security: "Open"}, nil, false)
	model.Overlay = overlay
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	model = updated.(Model)
	if model.Width != 100 || model.Height != 30 || overlay.Width != 100 {
		t.Fatalf("window size not propagated: %+v overlay=%+v", model, overlay)
	}
	model.Overlay = nil

	updated, _ = model.Update(ProfilesFinishedMsg{Err: errors.New("profile load failed")})
	model = updated.(Model)
	if len(model.Toasts) == 0 || model.Screens[SectionSaved].(*screens.SavedModel).State != screens.SavedError {
		t.Fatal("profile error not surfaced")
	}
	updated, _ = model.Update(ProfilesFinishedMsg{Profiles: []backend.Profile{{ID: "one", SSID: "Saved"}}})
	model = updated.(Model)
	if len(model.Profiles) != 1 {
		t.Fatal("profiles not stored")
	}
	updated, _ = model.Update(LogsFinishedMsg{Err: errors.New("logs failed")})
	model = updated.(Model)
	updated, _ = model.Update(LogsFinishedMsg{Entries: []backend.LogEntry{{Level: "info", Message: "ready"}}})
	model = updated.(Model)
	if len(model.LogEntries) != 1 {
		t.Fatal("logs not stored")
	}
	updated, _ = model.Update(ToastMsg{Toast: Toast{ID: 7, Severity: ToastInfo, Message: "hello"}})
	model = updated.(Model)
	updated, _ = model.Update(ClearToastMsg{ID: 7})
	model = updated.(Model)
	for _, toast := range model.Toasts {
		if toast.ID == 7 {
			t.Fatal("toast not cleared")
		}
	}
	updated, _ = model.Update(ProfileConnectLoadedMsg{Err: errors.New("not found")})
	model = updated.(Model)
	updated, _ = model.Update(ProfileConnectLoadedMsg{Request: screens.ConnectMsg{SSID: "Saved"}, Profile: backend.Profile{SSID: "Saved", Security: backend.SecurityOpen}})
	model = updated.(Model)
	if _, ok := model.Overlay.(*screens.ConnectModel); !ok {
		t.Fatal("profile connect did not open overlay")
	}
	model.Overlay = nil

	// Stale operation messages are ignored.
	updated, _ = model.Update(ConnectEventMsg{ID: 999})
	model = updated.(Model)
	updated, _ = model.Update(ConnectConfirmMsg{ID: 999})
	model = updated.(Model)
	updated, _ = model.Update(OperationProgressMsg{ID: 999})
	model = updated.(Model)
	updated, _ = model.Update(ReportExportedMsg{ID: 999})
	model = updated.(Model)

	// Active operation branches.
	_, op, err := model.Coordinator.Start(context.Background(), "connect", StateConnecting)
	if err != nil {
		t.Fatal(err)
	}
	overlay = screens.NewConnectModel(backend.Network{SSID: "Example", Security: "Open"}, nil, false)
	overlay.StartTime = model.now().Add(-time.Second)
	model.Overlay = overlay
	updated, _ = model.Update(ConnectEventMsg{ID: op.ID, Event: connectProgressEvent{Stages: []backend.StageState{{Name: "Preflight"}}, Current: 0, Message: "running", Progress: 0.1}})
	model = updated.(Model)
	updated, _ = model.Update(OperationProgressMsg{ID: op.ID, Stage: "Authenticate", Substate: "running", Message: "Associating", Progress: 0.5})
	model = updated.(Model)
	responses := make(chan bool, 1)
	model.connectResponses = responses
	updated, _ = model.Update(ConnectConfirmMsg{ID: op.ID, Stage: "Prepare", Code: "E001", Remedy: "Unblock", Class: "safe"})
	model = updated.(Model)
	if model.Modal.Action != "pipeline-remedy" {
		t.Fatalf("connect confirm modal action = %q", model.Modal.Action)
	}
	updated, _ = model.Update(keyMsg("tab"))
	updated, _ = updated.(Model).Update(keyMsg("enter"))
	model = updated.(Model)
	select {
	case answer := <-responses:
		if !answer {
			t.Fatal("confirmed remedy answer false")
		}
	default:
		t.Fatal("confirmed remedy did not answer pipeline")
	}
	updated, _ = model.Update(ReportExportedMsg{ID: op.ID, Destination: "out.txt"})
	model = updated.(Model)
	if model.Modal.Kind != ModalNone {
		t.Fatal("report export did not close modal")
	}

	_, op, err = model.Coordinator.Start(context.Background(), "export", StateOperating)
	if err != nil {
		t.Fatal(err)
	}
	updated, _ = model.Update(ReportExportedMsg{ID: op.ID, Err: errors.New("export failed")})
	model = updated.(Model)
	if len(model.Toasts) == 0 {
		t.Fatal("export error not toasted")
	}
}

func TestUpdateStatusScanAndDiagnosticsBranches(t *testing.T) {
	b := fake.New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
	model := NewModel(b)
	updated, cmd := model.Update(StatusFinishedMsg{
		Interfaces: []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}},
		Radio:      backend.RadioOn,
		Hostname:   "host",
		Err:        errors.New("status warning"),
	})
	model = updated.(Model)
	if model.Interface != "wlan0" || cmd == nil || len(model.Toasts) == 0 {
		t.Fatalf("status update = %+v", model)
	}
	updated, _ = model.Update(StatusFinishedMsg{})
	model = updated.(Model)
	if model.Interface != "" {
		t.Fatal("empty interfaces did not clear active interface")
	}

	// Scan completion branches.
	if _, err := model.StartScan(); err == nil {
		t.Fatal("scan without interface should fail")
	}
	model.Interface = "wlan0"
	if op, ok := model.Coordinator.Current(); ok {
		model.Coordinator.Finish(op.ID)
	}
	_, op, err := model.Coordinator.Start(context.Background(), "scan", StateScanning)
	if err != nil {
		t.Fatal(err)
	}
	updated, _ = model.Update(ScanFinishedMsg{ID: 999})
	model = updated.(Model)
	updated, _ = model.Update(ScanFinishedMsg{ID: op.ID, Err: context.Canceled})
	model = updated.(Model)
	_, op, _ = model.Coordinator.Start(context.Background(), "scan", StateScanning)
	updated, _ = model.Update(ScanFinishedMsg{ID: op.ID, Err: errors.New("scan failed")})
	model = updated.(Model)
	_, op, _ = model.Coordinator.Start(context.Background(), "scan", StateScanning)
	updated, _ = model.Update(ScanFinishedMsg{ID: op.ID, Result: backend.ScanResult{Networks: []backend.Network{{SSID: "A", RawSSID: "A"}}}})
	model = updated.(Model)
	if !strings.Contains(model.Content, "A") {
		t.Fatalf("scan content = %q", model.Content)
	}

	// Diagnostics assistant and regular branches.
	updated, _ = model.Update(DiagnosticsFinishedMsg{ID: 999})
	model = updated.(Model)
	assistant := screens.NewAssistantModel("Example")
	model.Overlay = assistant
	_, op, _ = model.Coordinator.Start(context.Background(), "assistant", StateOperating)
	updated, _ = model.Update(DiagnosticsFinishedMsg{ID: op.ID, Assistant: true, Err: errors.New("quick failed")})
	model = updated.(Model)
	if assistant.State != screens.AssistantError {
		t.Fatal("assistant error not applied")
	}
	_, op, _ = model.Coordinator.Start(context.Background(), "assistant", StateOperating)
	checks := []backend.HealthCheck{{ID: "wifi", Title: "Wi-Fi", Layer: "radio", Status: "fail", ErrorCode: "E001", Detail: "blocked"}}
	updated, _ = model.Update(DiagnosticsFinishedMsg{ID: op.ID, Assistant: true, Checks: checks})
	model = updated.(Model)
	if assistant.State != screens.AssistantReady {
		t.Fatal("assistant results not applied")
	}
	model.Overlay = nil
	_, op, _ = model.Coordinator.Start(context.Background(), "diagnostics", StateOperating)
	updated, _ = model.Update(DiagnosticsFinishedMsg{ID: op.ID, Err: errors.New("diag failed")})
	model = updated.(Model)
	if model.Screens[SectionDiagnostics].(*screens.DiagnosticsModel).State != screens.DiagError {
		t.Fatal("diagnostics error not applied")
	}
	_, op, _ = model.Coordinator.Start(context.Background(), "diagnostics", StateOperating)
	updated, _ = model.Update(DiagnosticsFinishedMsg{ID: op.ID, Checks: checks})
	model = updated.(Model)
	if len(model.Diagnostics) != 1 {
		t.Fatal("diagnostics checks not stored")
	}
}

func TestUpdateOperationFinishedBranches(t *testing.T) {
	b := fake.New()
	model := NewModel(b)
	updated, _ := model.Update(OperationFinishedMsg{ID: 999})
	model = updated.(Model)

	// Connect outcomes.
	for _, test := range []struct {
		name   string
		err    error
		result backend.ConnectResult
	}{
		{"success", nil, backend.ConnectResult{Success: true, Status: backend.ConnectionConnected}},
		{"canceled", context.Canceled, backend.ConnectResult{Status: backend.ConnectionDisconnected}},
		{"warning", errors.New("no internet"), backend.ConnectResult{Status: backend.ConnectionConnected}},
		{"failure", errors.New("auth failed"), backend.ConnectResult{Status: backend.ConnectionDisconnected}},
	} {
		t.Run("connect "+test.name, func(t *testing.T) {
			overlay := screens.NewConnectModel(backend.Network{SSID: "Example", Security: "Open"}, nil, false)
			model.Overlay = overlay
			_, op, err := model.Coordinator.Start(context.Background(), "connect", StateConnecting)
			if err != nil {
				t.Fatal(err)
			}
			updated, cmd := model.Update(OperationFinishedMsg{ID: op.ID, Kind: "connect", Err: test.err, Result: test.result})
			model = updated.(Model)
			if cmd == nil || overlay.Step == screens.ConnectStepCredentials {
				t.Fatal("connect result did not update overlay")
			}
		})
	}
	model.Overlay = nil

	// Generic operation outcomes.
	for _, test := range []struct {
		kind string
		err  error
	}{
		{"", nil},
		{"profile-save", errors.New("failed")},
		{"forget", context.Canceled},
		{"remedy", nil},
		{"radio", nil},
		{"reorder", errors.New("failed")},
	} {
		_, op, err := model.Coordinator.Start(context.Background(), "op", StateOperating)
		if err != nil {
			t.Fatal(err)
		}
		updated, _ = model.Update(OperationFinishedMsg{ID: op.ID, Kind: test.kind, Err: test.err})
		model = updated.(Model)
		if active, ok := model.Coordinator.Current(); ok {
			model.Coordinator.Finish(active.ID)
		}
	}
	for _, kind := range []string{"radio", "link", "hostname", "disconnect", "forget", "save-profile", "reorder", "remedy", "unknown"} {
		if operationSuccessMessage(kind) == "" {
			t.Errorf("empty success message for %q", kind)
		}
	}
}

func TestUpdateKeyOverlayModalAndSettingsBranches(t *testing.T) {
	b := fake.New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
	model := NewModel(b)
	model.Interface = "wlan0"
	model.Radio = backend.RadioOn
	model.ConfigPath = filepath.Join(t.TempDir(), "config.toml")

	// Overlay help and regular key handling.
	overlayHelp := screens.NewConnectModel(backend.Network{SSID: "Example", Security: "Open"}, nil, false)
	overlayHelp.Step = screens.ConnectStepResult
	model.Overlay = overlayHelp
	updated, _ := model.Update(keyMsg("?"))
	model = updated.(Model)
	if model.Modal.Kind != ModalHelp {
		t.Fatal("overlay help did not open")
	}
	updated, _ = model.Update(keyMsg("esc"))
	model = updated.(Model)
	updated, _ = model.Update(keyMsg("tab"))
	model = updated.(Model)
	model.Overlay = nil

	// Quit and ctrl+c with and without operation.
	_, cmd := model.Update(keyMsg("q"))
	if cmd == nil {
		t.Fatal("quit returned nil command")
	}
	_, cmd = model.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c returned nil command")
	}
	_, op, _ := model.Coordinator.Start(context.Background(), "connect", StateConnecting)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	model = updated.(Model)
	if model.Modal.Action != "cancel-operation" {
		t.Fatalf("ctrl+c modal = %+v", model.Modal)
	}
	updated, _ = model.Update(keyMsg("esc"))
	model = updated.(Model)
	updated, _ = model.Update(keyMsg("q"))
	model = updated.(Model)
	if model.Modal.Action != "quit" {
		t.Fatalf("q modal = %+v", model.Modal)
	}
	updated, cmd = model.Update(keyMsg("tab"))
	updated, cmd = updated.(Model).Update(keyMsg("enter"))
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("quit confirmation returned nil command")
	}
	model.Coordinator.Finish(op.ID)

	// Section keys and tab navigation.
	for _, key := range []string{"1", "2", "3", "4", "5", "6"} {
		updated, _ = model.Update(keyMsg(key))
		model = updated.(Model)
	}
	model.Section = SectionNetworks
	updated, _ = model.Update(keyMsg("tab"))
	model = updated.(Model)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	model = updated.(Model)
	model.Section = SectionSettings
	updated, _ = model.Update(keyMsg("left"))
	model = updated.(Model)
	updated, _ = model.Update(keyMsg("right"))
	model = updated.(Model)

	// Read-only key blocking across screens.
	model.ReadOnly = true
	blocked := map[Section][]string{
		SectionNetworks:    {"h", "d", "enter"},
		SectionSaved:       {"enter", "e", "d", "a", "K", "J"},
		SectionInterface:   {"w", "u", "d", "e"},
		SectionDiagnostics: {"enter"},
	}
	model.Screens[SectionNetworks].(*screens.NetworksModel).ShowDetail = true
	model.Screens[SectionDiagnostics].(*screens.DiagnosticsModel).ShowDetail = true
	for _, section := range []Section{SectionNetworks, SectionSaved, SectionInterface, SectionDiagnostics} {
		model.Section = section
		for _, key := range blocked[section] {
			before := len(model.Toasts)
			updated, _ = model.Update(keyMsg(key))
			model = updated.(Model)
			if len(model.Toasts) <= before {
				t.Fatalf("read-only key %q on section %d was not blocked", key, section)
			}
		}
	}
	model.ReadOnly = false
	model.Screens[SectionNetworks].(*screens.NetworksModel).ShowDetail = true
	model.Screens[SectionSaved].(*screens.SavedModel).ShowActions = true
	model.Screens[SectionDiagnostics].(*screens.DiagnosticsModel).ShowDetail = true
	model.screenConsumesQuit()
	model.Screens[SectionInterface].(*screens.InterfaceModel).EditingHostname = true
	model.Screens[SectionLogs].(*screens.LogsModel).Filtering = true
	model.Screens[SectionSettings].(*screens.SettingsModel).Editing = true
	model.Screens[SectionSaved].(*screens.SavedModel).Editing = true
	model.Screens[SectionNetworks].(*screens.NetworksModel).Filtering = true
	model.typingActive()

	// Settings change triggers persistence.
	model.Screens[SectionSaved].(*screens.SavedModel).Editing = false
	model.Screens[SectionNetworks].(*screens.NetworksModel).Filtering = false
	model.Screens[SectionInterface].(*screens.InterfaceModel).EditingHostname = false
	model.Screens[SectionLogs].(*screens.LogsModel).Filtering = false
	model.Screens[SectionSettings].(*screens.SettingsModel).Editing = false
	model.Section = SectionSettings
	updated, cmd = model.Update(keyMsg("enter"))
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("settings change did not schedule save")
	}
	updated, _ = model.Update(commandMessage(t, cmd))
	model = updated.(Model)

	// Modal navigation and actions.
	model.Modal = Modal{Kind: ModalConfirm, Options: []string{"Cancel", "Apply"}, Selected: 0}
	updated, _ = model.Update(keyMsg("tab"))
	updated, _ = updated.(Model).Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	updated, _ = updated.(Model).Update(keyMsg("enter"))
	model = updated.(Model)
	model.Modal = Modal{Kind: ModalMessage, Title: "Info"}
	updated, _ = model.Update(keyMsg("enter"))
	model = updated.(Model)
	if model.Modal.Kind != ModalNone {
		t.Fatal("info modal did not dismiss on enter")
	}
	model.Modal = Modal{Kind: ModalHelp}
	updated, _ = model.Update(keyMsg("?"))
	model = updated.(Model)
	if model.Modal.Kind != ModalHelp {
		t.Fatal("help modal changed kind")
	}
	updated, _ = model.Update(keyMsg("esc"))
	model = updated.(Model)

	// Progress modal cancellation via esc and ctrl+c.
	_, op, _ = model.Coordinator.Start(context.Background(), "op", StateOperating)
	model.Modal = Modal{Kind: ModalProgress, OperationID: op.ID}
	updated, _ = model.Update(keyMsg("esc"))
	model = updated.(Model)
	if len(model.Toasts) == 0 {
		t.Fatal("progress esc did not toast")
	}
	_, op, _ = model.Coordinator.Start(context.Background(), "op", StateOperating)
	model.Modal = Modal{Kind: ModalProgress, OperationID: op.ID}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	model = updated.(Model)
	model.Modal = Modal{Kind: ModalConfirm}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	model = updated.(Model)
}

func TestConfirmModalActionsAndScreenMessages(t *testing.T) {
	b := fake.New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
	b.ProfilesValue = []backend.Profile{{ID: "one", SSID: "Saved", Security: backend.SecurityOpen, Managed: true}}
	model := NewModel(b)
	model.Interface = "wlan0"
	model.Radio = backend.RadioOn
	model.ConfigPath = filepath.Join(t.TempDir(), "config.toml")

	confirm := func(action string, data confirmationData) Model {
		model.Modal = Modal{Kind: ModalConfirm, Options: []string{"Cancel", "Confirm"}, Selected: 1, Action: action}
		model.confirmData = data
		updated, cmd := model.confirmModal()
		model = updated.(Model)
		if action != "quit" && action != "pipeline-remedy" && action != "restore-defaults" && action != "unknown" && cmd == nil {
			t.Fatalf("action %q returned nil command", action)
		}
		model.Modal = Modal{}
		return model
	}
	for _, action := range []string{"toggle-radio", "link-up", "link-down", "set-hostname", "disconnect", "forget", "apply-remedy", "cancel-operation", "cancel-connect", "restore-defaults", "unknown"} {
		model = confirm(action, confirmationData{interfaceName: "wlan0", hostname: "newhost", profileID: "one", remedyCode: "E001"})
	}
	model = confirm("save-profile", confirmationData{})
	if len(model.Toasts) == 0 {
		t.Fatal("nil profile save did not toast")
	}
	model = confirm("save-profile", confirmationData{profile: &backend.Profile{SSID: "Saved", Security: backend.SecurityOpen}})
	model.connectResponses = make(chan bool, 1)
	model = confirm("pipeline-remedy", confirmationData{})
	model.Modal = Modal{Kind: ModalConfirm, Options: []string{"Cancel", "Confirm"}, Selected: 1, Action: "custom", ConfirmCmd: func() tea.Msg { return nil }}
	updated, cmd := model.confirmModal()
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("custom confirm command lost")
	}
	model.Modal = Modal{Kind: ModalProgress, OperationID: 1}
	model.answerPipelineRemedy(true)

	// Screen messages.
	screenMessages := []screens.Msg{
		screens.NavigateMsg{Section: 2},
		screens.NavigateMsg{Section: 99},
		screens.ConnectMsg{SSID: "Saved", ProfileID: "one"},
		screens.ConnectMsg{SSID: "Saved"},
		screens.ConnectMsg{SSID: "Missing", ProfileID: "missing"},
		screens.ConnectRequestMsg{Request: backend.ConnectRequest{Network: backend.Network{SSID: "X", Security: "Open"}}},
		screens.DisconnectMsg{},
		screens.ForgetMsg{ProfileID: "one"},
		screens.EditProfileMsg{ProfileID: "one"},
		screens.EditProfileMsg{ProfileID: "missing"},
		screens.SetAutoconnectMsg{ProfileID: "one", Autoconnect: true},
		screens.SetAutoconnectMsg{ProfileID: "missing", Autoconnect: true},
		screens.ReorderProfilesMsg{ProfileIDs: []string{"one"}},
		screens.SaveProfileMsg{Profile: backend.Profile{SSID: "Saved", Security: backend.SecurityOpen}, Diff: "+line"},
		screens.ToggleRadioMsg{Enable: true},
		screens.ToggleRadioMsg{Enable: false},
		screens.SetLinkMsg{Interface: "wlan0", Up: true},
		screens.SetLinkMsg{Interface: "wlan0", Up: false},
		screens.SetHostnameMsg{Hostname: "host"},
		screens.SelectInterfaceMsg{Name: "wlan0"},
		screens.RescanMsg{},
		screens.RunDiagnosticsMsg{Quick: true},
		screens.ApplyRemedyMsg{CheckID: "wifi", Index: 0},
		screens.ExportReportMsg{},
		screens.AssistantMsg{SSID: "Saved"},
		screens.SaveSettingsMsg{Values: configValues(model.Config)},
		screens.RestoreDefaultsMsg{},
		screens.QuitMsg{},
		screens.ToastMsg{Severity: ui.ToastSuccess, Message: "ok"},
		screens.ToastMsg{Severity: ui.ToastWarning, Message: "warn"},
		screens.ToastMsg{Severity: ui.ToastError, Message: "err"},
		screens.ConfirmMsg{Title: "T", Body: "B", Confirm: "OK", Value: "toggle-radio"},
		screens.ConfirmMsg{Title: "T", Body: "B", Confirm: "OK", Value: "forget"},
		screens.ConfirmMsg{Title: "T", Body: "B", Confirm: "OK", Value: "apply-remedy"},
		screens.ConfirmMsg{Title: "T", Body: "B", Confirm: "OK", Value: "cancel-connect"},
		screens.ConfirmMsg{Title: "T", Body: "B", Confirm: "OK", Value: "other", OnConfirm: func() tea.Msg { return nil }},
	}
	model.Profiles = append([]backend.Profile(nil), b.ProfilesValue...)
	saved := model.Screens[SectionSaved].(*screens.SavedModel)
	saved.SetProfiles(b.ProfilesValue)
	saved.Cursor = 0
	iface := model.Screens[SectionInterface].(*screens.InterfaceModel)
	iface.Interfaces = []backend.InterfaceDetail{{InterfaceInfo: backend.InterfaceInfo{Name: "wlan0"}}}
	iface.ActiveIdx = 0
	iface.HostnameInput.SetValue("newhost")
	diagScreen := model.Screens[SectionDiagnostics].(*screens.DiagnosticsModel)
	diagScreen.Checks = []backend.HealthCheck{{ID: "wifi", ErrorCode: "E001"}}
	diagScreen.Cursor = 0
	model.Diagnostics = diagScreen.Checks
	model.ExportReport = func(context.Context, ReportExportRequest) (string, error) { return "report.txt", nil }
	for _, msg := range screenMessages {
		updated, _ := model.Update(msg)
		model = updated.(Model)
		model.Modal = Modal{}
		model.Overlay = nil
		model.Coordinator = &Coordinator{}
	}
	// Read-only screen message branches.
	model.ReadOnly = true
	for _, msg := range []screens.Msg{
		screens.ConnectMsg{SSID: "Saved"},
		screens.EditProfileMsg{ProfileID: "one"},
		screens.SetAutoconnectMsg{ProfileID: "one"},
		screens.ReorderProfilesMsg{ProfileIDs: []string{"one"}},
		screens.SaveProfileMsg{Profile: backend.Profile{SSID: "Saved"}},
	} {
		updated, _ := model.Update(msg)
		model = updated.(Model)
	}

	// Confirmations without a matching screen entry.
	model.ReadOnly = false
	model.Screens[SectionInterface].(*screens.InterfaceModel).Interfaces = nil
	model.Screens[SectionSaved].(*screens.SavedModel).Profiles = nil
	model.Screens[SectionDiagnostics].(*screens.DiagnosticsModel).Checks = nil
	model.captureConfirmation("toggle-radio")
	model.captureConfirmation("forget")
	model.captureConfirmation("apply-remedy")
	model.captureConfirmation("cancel-connect")

	// Rescan every section and settings reload.
	for sectionIndex := 0; sectionIndex < SectionCount(); sectionIndex++ {
		model.Section = Section(sectionIndex)
		updated, _ := model.Update(screens.RescanMsg{})
		model = updated.(Model)
		model.Coordinator = &Coordinator{}
	}

	// Error branches for diagnostics, assistant and export.
	model.Backend = nil
	updated, _ = model.Update(screens.RunDiagnosticsMsg{})
	model = updated.(Model)
	updated, _ = model.Update(screens.AssistantMsg{})
	model = updated.(Model)
	updated, _ = model.Update(screens.ExportReportMsg{})
	model = updated.(Model)

	// View branches.
	model = NewModel(fake.New())
	model.Width, model.Height = 40, 10
	if !strings.Contains(model.View(), "Terminal too small") {
		t.Fatal("small terminal warning missing")
	}
	model.Width, model.Height = 80, 24
	model.Toasts = []Toast{{Severity: ToastInfo, Message: "toast"}}
	if !strings.Contains(model.View(), "toast") {
		t.Fatal("toast missing from view")
	}
	model.Screens[SectionNetworks] = nil
	model.Section = SectionNetworks
	if !strings.Contains(model.View(), "Screen unavailable") {
		t.Fatal("unavailable screen fallback missing")
	}
	model.Screens[SectionNetworks] = screens.NewNetworksModel()
	model.Modal = Modal{Kind: ModalProgress, Title: "Working", Body: "Body", OperationID: 1}
	model.Modal.Options = nil
	_, op, _ := model.Coordinator.Start(context.Background(), "op", StateOperating)
	model.Modal.OperationID = op.ID
	model.Coordinator.Update(op.ID, "Stage", "sub", "Working", 0.5)
	if !strings.Contains(model.View(), "Working") {
		t.Fatal("progress modal not rendered")
	}
	model.Modal = Modal{Kind: ModalNone}
	model.Overlay = screens.NewConnectModel(backend.Network{SSID: "Example", Security: "Open"}, nil, false)
	if !strings.Contains(model.View(), "Connect") {
		t.Fatal("overlay view missing")
	}
}

func TestProfilesHelpersAndConnectSubmissionBranches(t *testing.T) {
	for input, want := range map[string]backend.Security{
		"": backend.SecurityOpen, "open": backend.SecurityOpen, "Enterprise": backend.SecurityEnterprise,
		"802.1X": backend.SecurityEnterprise, "WEP": backend.SecurityWEP, "WPA2/WPA3": backend.SecurityMixed,
		"mixed": backend.SecurityMixed, "WPA3": backend.SecurityWPA3, "RSN": backend.SecurityWPA2,
		"WPA": backend.SecurityWPA, "custom": backend.Security("custom"),
	} {
		if got := normalizeSecurity(input); got != want {
			t.Errorf("normalizeSecurity(%q) = %q, want %q", input, got, want)
		}
	}

	b := fake.New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
	model := NewModel(b)
	model.Interface = "wlan0"
	model.Radio = backend.RadioOn
	model.Profiles = []backend.Profile{{ID: "one", SSID: "Saved", Security: backend.SecurityOpen}}
	saved := model.Screens[SectionSaved].(*screens.SavedModel)
	saved.SetProfiles(model.Profiles)
	if profile, ok := model.findProfile("Saved"); !ok || profile.ID != "one" {
		t.Fatal("findProfile did not find model profile")
	}
	if profile, ok := model.findProfile("one"); !ok || profile.SSID != "Saved" {
		t.Fatal("findProfile did not find by id")
	}
	saved.Profiles = []backend.Profile{{ID: "two", SSID: "Screen"}}
	if profile, ok := model.findProfile("Screen"); !ok || profile.ID != "two" {
		t.Fatal("findProfile did not search screen first")
	}
	if _, ok := model.findProfile("missing"); ok {
		t.Fatal("findProfile found missing profile")
	}
	model.setProfileSaveConfirmation(&backend.Profile{SSID: "Saved"}, "diff")
	if model.Modal.Action != "save-profile" || !strings.Contains(model.Modal.Body, "diff") {
		t.Fatalf("save confirmation = %+v", model.Modal)
	}

	// openConnectOverlay picks matching network and profile details.
	networks := model.Screens[SectionNetworks].(*screens.NetworksModel)
	networks.Networks = []backend.Network{{SSID: "Saved", RawSSID: "Saved", Security: "WPA2"}}
	model.openConnectOverlay(screens.ConnectMsg{SSID: "Saved"}, &backend.Profile{SSID: "Saved", Security: backend.SecurityWPA2})
	overlay := model.Overlay.(*screens.ConnectModel)
	if overlay.Profile == nil || overlay.Network.Security != "WPA2" {
		t.Fatalf("overlay = %+v", overlay)
	}
	overlay.CredForm.SetValue("password", "valid-password")
	updated, cmd := model.submitConnectOverlay(overlay)
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("submitConnectOverlay returned no command")
	}

	// Invalid SSID and invalid credentials branches.
	overlay = screens.NewConnectModel(backend.Network{}, nil, true)
	overlay.CredForm.SetValue("ssid", "")
	updated, _ = model.submitConnectRequest(overlay, backend.ConnectRequest{Network: backend.Network{RawSSID: ""}})
	model = updated.(Model)
	if overlay.Step != screens.ConnectStepCredentials {
		t.Fatal("empty SSID did not stay on credentials")
	}
	overlay = screens.NewConnectModel(backend.Network{SSID: "Saved", Security: "WPA2"}, nil, false)
	overlay.CredForm.SetValue("password", "short")
	updated, _ = model.submitConnectRequest(overlay, backend.ConnectRequest{Network: overlay.Network, Credentials: backend.Credentials{Security: backend.SecurityWPA2, Secret: backend.NewSecret("short")}})
	model = updated.(Model)
	if overlay.CredError == "" {
		t.Fatal("invalid credentials did not set error")
	}

	// Read-only and backend/interface validation failures.
	model.ReadOnly = true
	updated, _ = model.submitConnectRequest(overlay, backend.ConnectRequest{Network: overlay.Network})
	model = updated.(Model)
	model.ReadOnly = false
	model.Backend = nil
	updated, _ = model.submitConnectRequest(overlay, backend.ConnectRequest{Network: overlay.Network})
	model = updated.(Model)
	model.Backend = b
	model.Interface = ""
	updated, _ = model.submitConnectRequest(overlay, backend.ConnectRequest{Network: overlay.Network})
	model = updated.(Model)
	model.Interface = ""
	_, err := model.startConnect(backend.ConnectRequest{Network: backend.Network{SSID: "Saved", Security: "Open"}, Credentials: backend.Credentials{Security: backend.SecurityOpen}})
	if err == nil {
		t.Fatal("startConnect without interface succeeded")
	}
	model.Interface = "wlan0"

	// Complete request fallbacks for hidden networks, profile and credential fields.
	hidden := screens.NewConnectModel(backend.Network{}, nil, true)
	hidden.CredForm.SetValue("ssid", "Hidden")
	hidden.CredForm.SetValue("security", "WPA2")
	hidden.CredForm.SetValue("password", "valid-password")
	hidden.CredForm.SetValue("identity", "id")
	hidden.CredForm.SetValue("anonymous_id", "anon")
	hidden.CredForm.SetValue("eap_method", "PEAP")
	hidden.CredForm.SetValue("ca_cert", "/ca")
	hidden.CredForm.SetValue("client_cert", "/client")
	hidden.CredForm.SetValue("private_key", "/key")
	hidden.CredForm.SetValue("private_key_password", "keypass")
	profile := &backend.Profile{SSID: "Saved", Security: backend.SecurityWPA2, Identity: "pid", AnonymousID: "panon", EAPMethod: "TTLS", CACert: "/pca", ClientCert: "/pclient", PrivateKey: "/pkey", Secret: backend.NewSecret("profilepass"), PrivateKeySecret: backend.NewSecret("pkeypass")}
	request := model.completeConnectRequest(hidden, backend.ConnectRequest{Network: backend.Network{}})
	if request.Network.RawSSID != "Hidden" || request.Credentials.Secret.Reveal() != "valid-password" {
		t.Fatalf("completed hidden request = %+v", request)
	}
	emptyOverlay := screens.NewConnectModel(backend.Network{SSID: "Saved", Security: "WPA2"}, profile, false)
	request = model.completeConnectRequest(emptyOverlay, backend.ConnectRequest{Profile: profile})
	if request.Credentials.Secret.Reveal() != "profilepass" || request.Credentials.EAPMethod != "TTLS" {
		t.Fatalf("profile credential fallback = %+v", request.Credentials)
	}

	// Start connect with valid request and an already active operation.
	validOverlay := screens.NewConnectModel(backend.Network{SSID: "Saved", Security: "Open"}, nil, false)
	validOverlay.CredForm.SetValue("save_profile", "no")
	updated, cmd = model.submitConnectRequest(validOverlay, backend.ConnectRequest{Network: backend.Network{SSID: "Saved", Security: "Open"}, Credentials: backend.Credentials{Security: backend.SecurityOpen}})
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("valid connect did not start")
	}
	_, err = model.startConnect(backend.ConnectRequest{Network: backend.Network{SSID: "Saved", Security: "Open"}, Credentials: backend.Credentials{Security: backend.SecurityOpen}})
	if err == nil {
		t.Fatal("second concurrent connect succeeded")
	}
	if _, ok := model.Coordinator.Current(); ok {
		// Clean up before subsequent tests.
		if op, ok := model.Coordinator.Current(); ok {
			model.Coordinator.Finish(op.ID)
		}
	}
}

func TestCommandsModelKeysOperationsSettingsAndRefreshBranches(t *testing.T) {
	model := NewModel(nil)
	model.Config.Timeouts.Command = 0
	if model.commandTimeout() != 10*time.Second {
		t.Fatalf("default timeout = %s", model.commandTimeout())
	}
	model.Config.Timeouts.Command = 3 * time.Second
	if model.commandTimeout() != 3*time.Second {
		t.Fatalf("configured timeout = %s", model.commandTimeout())
	}
	if _, err := model.StartScan(); err == nil {
		t.Fatal("nil backend scan succeeded")
	}
	_ = model.RefreshStatus()()
	_ = model.LoadProfiles()()
	_ = model.LoadLogs()()
	if _, err := model.RunDiagnostics(false); err == nil {
		t.Fatal("nil backend diagnostics succeeded")
	}
	if _, err := model.StartAssistant("Example"); err == nil {
		t.Fatal("nil backend assistant succeeded")
	}
	if _, err := model.startReportExport(); err == nil {
		t.Fatal("unconfigured export succeeded")
	}

	b := fake.New()
	b.CapabilitiesValue.Scan = false
	model = NewModel(b)
	if _, err := model.StartScan(); err == nil {
		t.Fatal("scan without capability succeeded")
	}
	b.CapabilitiesValue.Scan = true
	model.Interface = "wlan0"
	model.Radio = backend.RadioHardBlocked
	if _, err := model.StartScan(); err == nil {
		t.Fatal("scan with hard-blocked radio succeeded")
	}
	model.Radio = backend.RadioOn
	if _, err := model.StartScan(); err != nil {
		t.Fatal(err)
	}
	model.Coordinator = &Coordinator{}
	if _, err := model.StartScan(); err != nil {
		t.Fatal(err)
	}
	if _, err := model.StartScan(); err == nil {
		t.Fatal("second scan while active succeeded")
	}

	// Mutations blocked in read-only and when coordinator busy.
	model.ReadOnly = true
	if _, err := model.startMutation("op", func(context.Context) error { return nil }); err == nil {
		t.Fatal("read-only mutation succeeded")
	}
	model.ReadOnly = false
	model.Coordinator = &Coordinator{}
	_, op, _ := model.Coordinator.Start(context.Background(), "active", StateOperating)
	if _, err := model.startMutation("op", func(context.Context) error { return nil }); err == nil {
		t.Fatal("concurrent mutation succeeded")
	}
	model.Coordinator.Finish(op.ID)

	// Init, Notify, removeToast, FormatNetworks, keys.
	if NewModel(nil).Init() != nil {
		t.Fatal("nil backend Init returned command")
	}
	model = NewModel(b)
	model.Section = SectionNetworks
	if model.Init() == nil {
		t.Fatal("backend Init returned nil")
	}
	model.Logger = logging.New(logging.LevelInfo)
	if cmd := model.Notify(ToastError, "sticky"); cmd != nil {
		t.Fatal("sticky toast returned timer")
	}
	if cmd := model.Notify(ToastWarning, "temporary"); cmd == nil {
		t.Fatal("non-sticky toast returned no timer")
	}
	model.Toasts = append(model.Toasts, Toast{ID: 99})
	model.Toasts = removeToast(model.Toasts, 99)
	if Section(-1).String() != "Unknown" || Section(99).String() != "Unknown" {
		t.Fatal("invalid section string")
	}
	if len(GlobalHelp()) == 0 || len(HelpFor(SectionNetworks, true, false)) == 0 || len(HelpFor(SectionNetworks, false, true)) == 0 {
		t.Fatal("help entries missing")
	}
	if !IsQuitKey(keyMsg("q")) || !IsQuitKey(tea.KeyMsg{Type: tea.KeyCtrlC}) || IsQuitKey(keyMsg("x")) {
		t.Fatal("IsQuitKey classification wrong")
	}
	if !strings.Contains(FormatNetworks([]backend.Network{{SSID: "A", RawSSID: "A", Saved: true, Connected: true}}, "", 0), "connected") {
		t.Fatal("FormatNetworks missing flags")
	}
	if FormatNetworks(nil, "", 0) == "" {
		t.Fatal("FormatNetworks empty output")
	}

	// Operation helpers.
	opValue := Operation{}
	if opValue.Elapsed(time.Now()) != 0 || opValue.String() == "" {
		t.Fatal("operation helpers wrong")
	}
	opValue.StartedAt = time.Now().Add(-time.Second)
	if opValue.Elapsed(time.Now()) <= 0 {
		t.Fatal("operation elapsed zero")
	}
	var coordinator Coordinator
	if !coordinator.Update(1, "a", "b", "c", 0) {
		// Current nil returns false; just exercise path.
	}
	ctx, opValue2, _ := coordinator.Start(context.Background(), "op", StateOperating)
	if coordinator.Update(opValue2.ID+1, "a", "b", "c", 0) {
		t.Fatal("update mismatched id succeeded")
	}
	coordinator.Finish(opValue2.ID)
	if coordinator.Finish(opValue2.ID) {
		t.Fatal("double finish succeeded")
	}
	if coordinator.Cancel(opValue2.ID) {
		t.Fatal("cancel finished operation succeeded")
	}
	_ = ctx

	// Settings parsing errors and stale save.
	base := config.Defaults()
	for _, test := range []struct {
		key, value string
	}{
		{"scan_interval", "bad"}, {"confirm_destructive", "bad"}, {"show_preview", "bad"}, {"verify_internet", "bad"},
	} {
		values := configValues(base)
		values[test.key] = test.value
		if _, err := configFromValues(base, values); err == nil {
			t.Errorf("invalid %s=%q accepted", test.key, test.value)
		}
	}
	model = NewModel(nil)
	model.Configure(base, logging.New(logging.LevelInfo), "")
	msg := model.saveSettings(configValues(base))().(SettingsSavedMsg)
	if msg.Err == nil {
		t.Fatal("save without config path succeeded")
	}
	updated, _ := model.Update(SettingsSavedMsg{Version: 0, Err: errors.New("stale")})
	model = updated.(Model)
	if len(model.Toasts) != 0 {
		t.Fatal("stale settings save was processed")
	}
	model.settingsVersion = 5
	updated, _ = model.Update(SettingsSavedMsg{Version: 5, Err: errors.New("failed")})
	model = updated.(Model)
	if len(model.Toasts) == 0 {
		t.Fatal("settings error not toasted")
	}
	model.Config.LogFile = filepath.Join(t.TempDir(), "missing", "dir", "log.txt")
	updated, _ = model.Update(SettingsSavedMsg{Version: 5, Config: model.Config})
	model = updated.(Model)

	// Refresh helper branches.
	model = NewModel(b)
	model.Section = SectionNetworks
	model.Interface = "wlan0"
	model.Radio = backend.RadioOn
	model.Overlay = screens.NewConnectModel(backend.Network{SSID: "X", Security: "Open"}, nil, false)
	if model.autoScanEligible() {
		t.Fatal("overlay did not block auto scan")
	}
	model.Overlay = nil
	model.Section = SectionSaved
	if model.autoScanEligible() {
		t.Fatal("other section did not block auto scan")
	}
	model.Section = SectionNetworks
	model.Radio = backend.RadioSoftBlocked
	if model.autoScanEligible() {
		t.Fatal("blocked radio did not block auto scan")
	}
	model.Radio = backend.RadioOn
	if !model.autoScanEligible() {
		t.Fatal("eligible auto scan false")
	}
	model.tick = nil
	_ = model.scheduleTick(time.Second, func(time.Time) tea.Msg { return nil })

	// Filesystem isolation check for tests.
	if _, err := os.Stat(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("unexpected file exists")
	}
}
