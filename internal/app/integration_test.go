package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/app/screens"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/backend/fake"
	"github.com/k4wai1/wpa-tui/internal/config"
	"github.com/k4wai1/wpa-tui/internal/logging"
)

func TestRootLoadsStatusScanProfilesDiagnosticsAndLogs(t *testing.T) {
	b := fake.New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
	b.ScanValue = backend.ScanResult{Networks: []backend.Network{{SSID: "Example", RawSSID: "Example", Security: "Open", InRange: true}}}
	b.ProfilesValue = []backend.Profile{{ID: "one", SSID: "Saved", Security: backend.SecurityOpen, Managed: true}}
	b.HealthChecks = []backend.HealthCheck{{ID: "check", Title: "Check", Layer: "system", Status: "pass"}}
	b.LogEntries = []backend.LogEntry{{Level: "info", Message: "ready"}}
	model := NewModel(b)
	model.Section = SectionSaved // Keep this loading test independent of auto-scan timers.

	updated, cmd := model.Update(model.RefreshStatus()())
	model = updated.(Model)
	if model.Interface != "wlan0" {
		t.Fatalf("interface = %q", model.Interface)
	}
	if cmd == nil {
		t.Fatal("initial status did not start a scan")
	}
	updated, _ = model.Update(commandMessage(t, cmd))
	model = updated.(Model)
	networks := model.Screens[SectionNetworks].(*screens.NetworksModel)
	if networks.State != screens.NetworksReady || len(networks.Networks) != 2 {
		t.Fatalf("network state = %v, networks = %d (want scanned plus saved out-of-range)", networks.State, len(networks.Networks))
	}

	updated, _ = model.Update(model.LoadProfiles()())
	model = updated.(Model)
	if len(model.Profiles) != 1 || model.Screens[SectionSaved].(*screens.SavedModel).State != screens.SavedReady {
		t.Fatal("profiles were not loaded into the root and Saved screen")
	}
	updated, _ = model.Update(model.LoadLogs()())
	model = updated.(Model)
	if len(model.Screens[SectionLogs].(*screens.LogsModel).Entries) != 1 {
		t.Fatal("logs were not loaded into the Logs screen")
	}
	diagnosticCmd, err := model.RunDiagnostics(false)
	if err != nil {
		t.Fatal(err)
	}
	updated, _ = model.Update(diagnosticCmd())
	model = updated.(Model)
	if len(model.Diagnostics) != 1 || model.Screens[SectionDiagnostics].(*screens.DiagnosticsModel).State != screens.DiagReady {
		t.Fatal("diagnostics were not loaded into the root and Diagnostics screen")
	}
}

func TestReadOnlyBlocksMutationBeforeConfirmation(t *testing.T) {
	b := fake.New()
	b.ReadOnlyValue = true
	model := NewModel(b)
	updated, _ := model.Update(screens.ToggleRadioMsg{Enable: true})
	model = updated.(Model)
	if model.Modal.Kind != ModalNone {
		t.Fatal("read-only mutation opened a confirmation")
	}
	for _, call := range b.RecordedCalls() {
		if call.Method == "SetRadio" {
			t.Fatal("read-only mode called SetRadio")
		}
	}
	if len(model.Toasts) == 0 {
		t.Fatal("read-only mutation did not explain the block")
	}
}

func TestRadioConfirmationDefaultsToCancelAndRunsOnlyWhenConfirmed(t *testing.T) {
	b := fake.New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0"}}
	model := NewModel(b)
	model.Interface = "wlan0"
	model.Radio = backend.RadioOn

	updated, _ := model.Update(screens.ToggleRadioMsg{Enable: false})
	model = updated.(Model)
	if model.Modal.Selected != 0 {
		t.Fatal("confirmation did not default to Cancel")
	}
	updated, _ = model.Update(keyMsg("enter"))
	model = updated.(Model)
	if _, active := model.Coordinator.Current(); active {
		t.Fatal("Cancel started an operation")
	}

	updated, _ = model.Update(screens.ToggleRadioMsg{Enable: false})
	model = updated.(Model)
	updated, _ = model.Update(keyMsg("tab"))
	updated, cmd := updated.(Model).Update(keyMsg("enter"))
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("confirmed radio action returned no command")
	}
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	radio, err := b.RadioState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if radio == backend.RadioOn {
		t.Fatal("confirmed radio action did not reach the backend")
	}
}

func TestSettingsSaveUsesConfigStoreAndAppliesValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := config.Defaults()
	model := NewModel(nil)
	model.Configure(cfg, logging.New(logging.LevelInfo), path)
	values := configValues(cfg)
	values["theme"] = "dark"
	msg := model.saveSettings(values)().(SettingsSavedMsg)
	if msg.Err != nil {
		t.Fatal(msg.Err)
	}
	updated, _ := model.Update(msg)
	model = updated.(Model)
	if model.Config.Theme != "dark" {
		t.Fatalf("theme = %q", model.Config.Theme)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "dark") {
		t.Fatalf("saved config does not contain new theme: %s", data)
	}
	if model.Screens[SectionSettings].(*screens.SettingsModel).Dirty {
		t.Fatal("settings screen remained dirty after a successful save")
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Fatalf("atomic save left unexpected files: %v", entries)
	}

	before := append([]byte(nil), data...)
	values["scan_interval"] = "4"
	invalid := model.saveSettings(values)().(SettingsSavedMsg)
	if invalid.Err == nil {
		t.Fatal("invalid settings save succeeded")
	}
	updated, _ = model.Update(invalid)
	model = updated.(Model)
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("failed settings save changed the injected config file")
	}
	if model.Config.Theme != "dark" || model.Config.ScanIntervalSeconds != cfg.ScanIntervalSeconds {
		t.Fatal("failed settings save changed the active config")
	}
	entries, err = os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("failed settings save left temporary files: %v", entries)
	}
}

func TestSavedAutoconnectActionPersistsProfile(t *testing.T) {
	b := fake.New()
	b.ProfilesValue = []backend.Profile{{ID: "one", SSID: "Example", Security: backend.SecurityOpen, Managed: true}}
	model := NewModel(b)
	model.Section = SectionSaved
	model.Profiles = append([]backend.Profile(nil), b.ProfilesValue...)
	model.Screens[SectionSaved].(*screens.SavedModel).SetProfiles(model.Profiles)

	updated, cmd := model.Update(keyMsg("a"))
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("autoconnect action returned no typed message command")
	}
	updated, cmd = model.Update(cmd())
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("typed autoconnect message returned no backend command")
	}
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	profiles, err := b.ListProfiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 1 || !profiles[0].Autoconnect {
		t.Fatal("autoconnect action was not persisted")
	}
}

func TestHiddenConnectOverlayRunsPipelineAndProgress(t *testing.T) {
	b := fake.New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
	model := NewModel(b)
	model.Interface = "wlan0"
	model.Radio = backend.RadioOn
	model.Config.AutoRepair = "off"
	model.Config.VerifyInternet = false

	updated, _ := model.Update(screens.ConnectMsg{Hidden: true})
	model = updated.(Model)
	overlay, ok := model.Overlay.(*screens.ConnectModel)
	if !ok {
		t.Fatalf("overlay has type %T", model.Overlay)
	}
	overlay.CredForm.SetValue("ssid", "Hidden")
	overlay.CredForm.SetValue("security", "Open")
	overlay.CredForm.SetValue("save_profile", "no")
	updated, cmd := model.Update(keyMsg("enter"))
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("connect form returned no typed request")
	}
	request, ok := cmd().(screens.ConnectRequestMsg)
	if !ok {
		t.Fatal("connect form did not emit ConnectRequestMsg")
	}
	updated, cmd = model.Update(request)
	model = updated.(Model)
	commands := batchCommands(t, cmd)
	if len(commands) != 2 {
		t.Fatalf("connect returned %d commands, want run and progress listener", len(commands))
	}
	finished := commands[0]().(OperationFinishedMsg)
	progress := commands[1]().(ConnectEventMsg)
	updated, _ = model.Update(progress)
	model = updated.(Model)
	if len(overlay.Stages) == 0 {
		t.Fatal("pipeline progress did not reach the connect overlay")
	}
	updated, _ = model.Update(finished)
	model = updated.(Model)
	if finished.Err != nil {
		t.Fatal(finished.Err)
	}
	if overlay.Step != screens.ConnectStepResult {
		t.Fatalf("connect step = %v", overlay.Step)
	}
	state, err := b.Status(context.Background(), "wlan0")
	if err != nil {
		t.Fatal(err)
	}
	if state.SSID != "Hidden" || state.Status != backend.ConnectionConnected {
		t.Fatalf("connection state = %+v", state)
	}
}

func TestReportExportUsesInjectedExporter(t *testing.T) {
	model := NewModel(nil)
	model.Diagnostics = []backend.HealthCheck{{ID: "check", Status: "pass"}}
	called := false
	model.ExportReport = func(_ context.Context, request ReportExportRequest) (string, error) {
		called = true
		if len(request.Checks) != 1 {
			t.Fatalf("exporter received %d checks", len(request.Checks))
		}
		return "memory", nil
	}
	updated, cmd := model.Update(screens.ExportReportMsg{})
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("export returned no command")
	}
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	if !called {
		t.Fatal("injected exporter was not called")
	}
}

func commandMessage(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("nil command")
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, nested := range batch {
			if nested != nil {
				return commandMessage(t, nested)
			}
		}
		t.Fatal("empty batch")
	}
	return msg
}

func batchCommands(t *testing.T, cmd tea.Cmd) []tea.Cmd {
	t.Helper()
	if cmd == nil {
		t.Fatal("nil command")
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("command returned %T, want tea.BatchMsg", msg)
	}
	return []tea.Cmd(batch)
}

func TestHiddenConnectOverlayDoesNotBorrowScanPlaceholder(t *testing.T) {
	b := fake.New()
	model := NewModel(b)
	screen, ok := model.Screens[SectionNetworks].(*screens.NetworksModel)
	if !ok {
		t.Fatal("missing networks screen")
	}
	screen.Networks = []backend.Network{{SSID: "(hidden)", RawSSID: "", Security: "Open"}}
	updated, _ := model.Update(screens.ConnectMsg{Hidden: true})
	model = updated.(Model)
	overlay, ok := model.Overlay.(*screens.ConnectModel)
	if !ok {
		t.Fatalf("overlay has type %T", model.Overlay)
	}
	if got := overlay.CredForm.Value("ssid"); got != "" {
		t.Fatalf("hidden form SSID was prefilled with %q", got)
	}
	if overlay.CredForm.Value("security") != string(backend.SecurityWPA2) {
		t.Fatalf("hidden form security = %q, want WPA2", overlay.CredForm.Value("security"))
	}
}
