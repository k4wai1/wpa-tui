package app

import (
	"errors"
	"testing"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/app/screens"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/backend/fake"
)

type recordedTick struct {
	interval time.Duration
	callback func(time.Time) tea.Msg
}

func newAutoScanModel(seconds int) (Model, *fake.Backend, *[]recordedTick) {
	b := fake.New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
	model := NewModel(b)
	model.Interface = "wlan0"
	model.Radio = backend.RadioOn
	model.Section = SectionNetworks
	model.Config.ScanIntervalSeconds = seconds
	model.scanStarted = true
	ticks := &[]recordedTick{}
	model.tick = func(interval time.Duration, callback func(time.Time) tea.Msg) tea.Cmd {
		*ticks = append(*ticks, recordedTick{interval: interval, callback: callback})
		return func() tea.Msg { return callback(time.Time{}) }
	}
	return model, b, ticks
}

func scheduleInitialAutoScan(t *testing.T, model Model) Model {
	t.Helper()
	updated, _ := model.Update(StatusFinishedMsg{
		Connection: backend.ConnectionState{Status: backend.ConnectionDisconnected},
		Radio:      backend.RadioOn,
		Interfaces: []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}},
	})
	return updated.(Model)
}

func TestAutoScanIntervalDefaultAndBounds(t *testing.T) {
	for _, test := range []struct {
		seconds int
		want    time.Duration
	}{{0, 10 * time.Second}, {1, 5 * time.Second}, {5, 5 * time.Second}, {10, 10 * time.Second}, {60, 60 * time.Second}, {61, 60 * time.Second}} {
		model, _, ticks := newAutoScanModel(test.seconds)
		model = scheduleInitialAutoScan(t, model)
		if len(*ticks) != 1 {
			t.Fatalf("seconds=%d: got %d timers, want 1", test.seconds, len(*ticks))
		}
		if got := (*ticks)[0].interval; got != test.want {
			t.Errorf("seconds=%d: interval=%s, want %s", test.seconds, got, test.want)
		}
	}
}

func TestAutoScanTickStartsScanAndSchedulesSuccessor(t *testing.T) {
	model, b, ticks := newAutoScanModel(5)
	model = scheduleInitialAutoScan(t, model)
	first := (*ticks)[0].callback(time.Time{}).(AutoScanMsg)
	updated, cmd := model.Update(first)
	model = updated.(Model)
	if op, active := model.Coordinator.Current(); !active || op.Kind != "scan" {
		t.Fatal("automatic tick did not start a scan")
	}
	if model.autoScanGeneration != first.Generation+1 || len(*ticks) != 2 {
		t.Fatal("automatic tick did not schedule exactly one successor")
	}
	var scanMsg *ScanFinishedMsg
	for _, command := range batchCommands(t, cmd) {
		switch msg := command().(type) {
		case ScanFinishedMsg:
			copy := msg
			scanMsg = &copy
		case AutoScanMsg:
			// The fake timer returns immediately; it is not delivered twice.
		}
	}
	if scanMsg == nil {
		t.Fatal("scan command did not return ScanFinishedMsg")
	}
	updated, _ = model.Update(*scanMsg)
	model = updated.(Model)
	calls := 0
	for _, call := range b.RecordedCalls() {
		if call.Method == "Scan" {
			calls++
		}
	}
	if calls != 1 {
		t.Fatalf("Scan calls = %d, want 1", calls)
	}
}

func TestAutoScanPausesForModalAndResumesWithFreshGeneration(t *testing.T) {
	model, b, ticks := newAutoScanModel(10)
	model = scheduleInitialAutoScan(t, model)
	stale := (*ticks)[0].callback(time.Time{}).(AutoScanMsg)

	updated, _ := model.Update(screens.ConfirmMsg{Title: "Turn Wi-Fi off?", Confirm: "Turn off", Value: "toggle-radio"})
	model = updated.(Model)
	pausedGeneration := model.autoScanGeneration
	if model.autoScanEligible() {
		t.Fatal("modal left automatic scan eligible")
	}
	if len(*ticks) != 1 {
		t.Fatal("opening a modal scheduled another timer")
	}
	updated, _ = model.Update(stale)
	model = updated.(Model)
	if model.autoScanGeneration != pausedGeneration {
		t.Fatal("stale tick changed state while paused")
	}
	assertScanCalls(t, b, 0)

	updated, _ = model.Update(keyMsg("esc"))
	model = updated.(Model)
	if !model.autoScanEligible() {
		t.Fatal("closing modal did not resume automatic scan")
	}
	if len(*ticks) != 2 || model.autoScanGeneration <= pausedGeneration {
		t.Fatal("resume did not schedule a fresh generation")
	}
	if (*ticks)[1].interval != 10*time.Second {
		t.Fatalf("resume interval = %s", (*ticks)[1].interval)
	}
	updated, _ = model.Update(stale)
	model = updated.(Model)
	assertScanCalls(t, b, 0)
}

func TestAutoScanPausesForConnectOverlayAndOtherSections(t *testing.T) {
	t.Run("connect overlay", func(t *testing.T) {
		model, _, ticks := newAutoScanModel(10)
		model = scheduleInitialAutoScan(t, model)
		updated, _ := model.Update(screens.ConnectMsg{SSID: "Example", Security: "Open"})
		model = updated.(Model)
		if model.autoScanEligible() || len(*ticks) != 1 {
			t.Fatal("connect overlay did not pause automatic scan")
		}
		updated, _ = model.Update(screens.NavigateMsg{Section: int(SectionNetworks)})
		model = updated.(Model)
		if !model.autoScanEligible() || len(*ticks) != 2 {
			t.Fatal("closing connect overlay did not resume automatic scan")
		}
	})
	t.Run("section focus", func(t *testing.T) {
		model, _, ticks := newAutoScanModel(10)
		model = scheduleInitialAutoScan(t, model)
		updated, _ := model.Update(keyMsg("tab"))
		model = updated.(Model)
		if model.Section != SectionSaved || model.autoScanEligible() || len(*ticks) != 1 {
			t.Fatal("leaving Networks did not pause automatic scan")
		}
		updated, _ = model.Update(keyMsg("shift+tab"))
		model = updated.(Model)
		if model.Section != SectionNetworks || !model.autoScanEligible() || len(*ticks) != 2 {
			t.Fatal("returning to Networks did not resume automatic scan")
		}
	})
	t.Run("radio", func(t *testing.T) {
		model, _, ticks := newAutoScanModel(10)
		model = scheduleInitialAutoScan(t, model)
		updated, _ := model.Update(StatusFinishedMsg{Radio: backend.RadioOff, Interfaces: []backend.InterfaceInfo{{Name: "wlan0"}}})
		model = updated.(Model)
		if model.autoScanEligible() || len(*ticks) != 1 {
			t.Fatal("radio off did not pause automatic scan")
		}
		updated, _ = model.Update(StatusFinishedMsg{Radio: backend.RadioOn, Interfaces: []backend.InterfaceInfo{{Name: "wlan0"}}})
		model = updated.(Model)
		if !model.autoScanEligible() || len(*ticks) != 2 {
			t.Fatal("radio on did not resume automatic scan")
		}
	})
}

func TestManualScanErrorPreservesLastValidList(t *testing.T) {
	model, b, _ := newAutoScanModel(10)
	screen := model.Screens[SectionNetworks].(*screens.NetworksModel)
	lastScan := time.Unix(1700000000, 0)
	result := backend.ScanResult{
		Interface: "wlan0", Timestamp: lastScan,
		Networks: []backend.Network{{SSID: "Valid", RawSSID: "Valid", Security: "Open", InRange: true, SignalKnown: true, SignalDBM: -40}},
	}
	screen.SetScanResult(result, nil, "")
	b.Fail("Scan", errors.New("scan failed"))
	cmd, err := model.StartScan()
	if err != nil {
		t.Fatal(err)
	}
	updated, _ := model.Update(cmd())
	model = updated.(Model)
	if len(screen.Networks) != 1 || screen.Networks[0].SSID != "Valid" || len(screen.Filtered) != 1 {
		t.Fatal("failed manual rescan discarded the last valid list")
	}
	if screen.State != screens.NetworksReady || screen.ScanError == nil || screen.Scanning {
		t.Fatalf("unexpected screen state after error: state=%v error=%v scanning=%t", screen.State, screen.ScanError, screen.Scanning)
	}
	if !screen.LastScan.Equal(lastScan) {
		t.Fatalf("last successful scan changed to %s", screen.LastScan)
	}
}

func TestReadOnlyMessagesNeverInvokeMutatingBackendMethods(t *testing.T) {
	messages := []screens.Msg{
		screens.ToggleRadioMsg{Enable: true},
		screens.SetLinkMsg{Interface: "wlan0", Up: true},
		screens.SetHostnameMsg{Hostname: "new-host"},
		screens.DisconnectMsg{},
		screens.ForgetMsg{ProfileID: "one"},
		screens.ApplyRemedyMsg{CheckID: "E001", Index: 0},
		screens.SetAutoconnectMsg{ProfileID: "one", Autoconnect: true},
		screens.ReorderProfilesMsg{ProfileIDs: []string{"one"}},
		screens.SaveProfileMsg{Profile: backend.Profile{ID: "one", SSID: "Example", Security: backend.SecurityOpen}},
		screens.ConnectMsg{SSID: "Example", Security: "Open"},
	}
	mutating := map[string]bool{
		"SetRadio": true, "SetLink": true, "SetHostname": true, "Disconnect": true,
		"DeleteProfile": true, "SaveProfile": true, "ReorderProfiles": true,
		"ApplyRemedy": true, "Prepare": true, "Authenticate": true,
		"ConfigureAddress": true, "Resolve": true, "RestoreSnapshot": true,
		"ServiceControl": true,
	}
	for _, message := range messages {
		b := fake.New()
		b.ReadOnlyValue = true
		model := NewModel(b)
		updated, _ := model.Update(message)
		_ = updated.(Model)
		for _, call := range b.RecordedCalls() {
			if mutating[call.Method] {
				t.Fatalf("%T invoked %s in read-only mode", message, call.Method)
			}
		}
	}
}

func assertScanCalls(t *testing.T, b *fake.Backend, want int) {
	t.Helper()
	calls := 0
	for _, call := range b.RecordedCalls() {
		if call.Method == "Scan" {
			calls++
		}
	}
	if calls != want {
		t.Fatalf("Scan calls = %d, want %d", calls, want)
	}
}
