package screens

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

func goldenPath(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join("testdata", name+".golden")
}

func updateGolden() bool {
	return os.Getenv("UPDATE_GOLDEN") == "1"
}

func checkGolden(t *testing.T, name, output string) {
	t.Helper()
	path := goldenPath(t, name)

	if updateGolden() {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(output), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}

	expected, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading golden file %s: %v (run with UPDATE_GOLDEN=1 to create)", path, err)
	}
	if string(expected) != output {
		t.Errorf("golden mismatch for %s\n--- expected ---\n%s\n--- actual ---\n%s", name, expected, output)
	}
}

func testStyles() ui.Styles {
	theme := ui.ResolveTheme(ui.ThemeOptions{
		Theme:  ui.ThemeDark,
		Color:  ui.ColorAlways,
		ASCII:  ui.ASCIINever,
		DarkBG: true,
	})
	return ui.NewStyles(theme)
}

func testStylesASCII() ui.Styles {
	theme := ui.ResolveTheme(ui.ThemeOptions{
		Theme: ui.ThemeDark,
		Color: ui.ColorNever,
		ASCII: ui.ASCIIAlways,
	})
	return ui.NewStyles(theme)
}

// --- Networks screen tests ---

func sampleNetworks() []backend.Network {
	return []backend.Network{
		{
			SSID: "TestNetwork", RawSSID: "TestNetwork", Security: "WPA2",
			SignalDBM: -55, SignalKnown: true, Band: "2.4 GHz", Channel: 6,
			Saved: true, Connected: true, InRange: true,
			BSSs: []backend.BSS{
				{BSSID: "00:11:22:33:44:55", Frequency: 2437, Band: "2.4 GHz", Channel: 6, SignalDBM: -55, Security: "WPA2", SSID: "TestNetwork"},
			},
		},
		{
			SSID: "Office-5G", RawSSID: "Office-5G", Security: "WPA3",
			SignalDBM: -67, SignalKnown: true, Band: "5 GHz", Channel: 36,
			Saved: false, Connected: false, InRange: true,
		},
		{
			SSID: "Guest", RawSSID: "Guest", Security: "Open",
			SignalDBM: -75, SignalKnown: true, Band: "2.4 GHz", Channel: 1,
			Saved: true, Connected: false, InRange: true,
		},
		{
			SSID: "Cafe", RawSSID: "Cafe", Security: "WPA2/WPA3",
			SignalDBM: -82, SignalKnown: true, Band: "5 GHz", Channel: 149,
			Saved: false, Connected: false, InRange: true,
		},
	}
}

func TestNetworksViewReady(t *testing.T) {
	m := NewNetworksModel()
	m.SetScanResult(backend.ScanResult{
		Networks:  sampleNetworks(),
		Timestamp: time.Date(2026, 12, 30, 11, 42, 0, 0, time.UTC),
		Interface: "wlp2s0",
	}, map[string]bool{"TestNetwork": true, "Guest": true}, "TestNetwork")

	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "networks_ready_80x24", output)
}

func TestNetworksViewReadySmall(t *testing.T) {
	m := NewNetworksModel()
	m.SetScanResult(backend.ScanResult{
		Networks:  sampleNetworks(),
		Timestamp: time.Date(2026, 12, 30, 11, 42, 0, 0, time.UTC),
		Interface: "wlp2s0",
	}, map[string]bool{"TestNetwork": true, "Guest": true}, "TestNetwork")

	output := m.View(testStylesASCII(), 60, 18)
	checkGolden(t, "networks_ready_60x18_ascii", output)
}

func TestNetworksViewLoading(t *testing.T) {
	m := NewNetworksModel()
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "networks_loading_80x24", output)
}

func TestNetworksViewEmpty(t *testing.T) {
	m := NewNetworksModel()
	m.SetScanResult(backend.ScanResult{
		Networks:  []backend.Network{},
		Timestamp: time.Date(2026, 12, 30, 11, 42, 0, 0, time.UTC),
		Interface: "wlp2s0",
	}, map[string]bool{}, "")
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "networks_empty_80x24", output)
}

func TestNetworksViewError(t *testing.T) {
	m := NewNetworksModel()
	m.SetError(backend.NewError("E016", "Required tool missing", "The iw tool is not installed.", "Install iw and try again.", ""))
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "networks_error_80x24", output)
}

func TestNetworksViewNoInterface(t *testing.T) {
	m := NewNetworksModel()
	m.SetNoInterface()
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "networks_no_interface_80x24", output)
}

func TestNetworksViewRadioBlocked(t *testing.T) {
	m := NewNetworksModel()
	m.SetRadio(backend.RadioSoftBlocked)
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "networks_radio_soft_blocked_80x24", output)
}

func TestNetworksViewRadioHardBlocked(t *testing.T) {
	m := NewNetworksModel()
	m.SetRadio(backend.RadioHardBlocked)
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "networks_radio_hard_blocked_80x24", output)
}

func TestNetworksViewDetail(t *testing.T) {
	m := NewNetworksModel()
	m.SetScanResult(backend.ScanResult{
		Networks:  sampleNetworks(),
		Timestamp: time.Date(2026, 12, 30, 11, 42, 0, 0, time.UTC),
		Interface: "wlp2s0",
	}, map[string]bool{"TestNetwork": true}, "TestNetwork")
	m.ShowDetail = true
	m.Cursor = 0
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "networks_detail_80x24", output)
}

func TestNetworksViewFiltered(t *testing.T) {
	m := NewNetworksModel()
	m.SetScanResult(backend.ScanResult{
		Networks:  sampleNetworks(),
		Timestamp: time.Date(2026, 12, 30, 11, 42, 0, 0, time.UTC),
		Interface: "wlp2s0",
	}, map[string]bool{}, "")
	m.Filter = "office"
	m.applySortAndFilter()
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "networks_filtered_80x24", output)
}

func TestNetworksViewTooSmall(t *testing.T) {
	m := NewNetworksModel()
	output := m.View(testStyles(), 40, 10)
	checkGolden(t, "networks_too_small", output)
}

func TestNetworksUpdateNavigation(t *testing.T) {
	m := NewNetworksModel()
	m.SetScanResult(backend.ScanResult{
		Networks:  sampleNetworks(),
		Timestamp: time.Now(),
		Interface: "wlp2s0",
	}, map[string]bool{}, "")

	// Move down
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	nm := updated.(*NetworksModel)
	if nm.Cursor != 1 {
		t.Errorf("expected cursor 1 after j, got %d", nm.Cursor)
	}

	// Move up
	updated, _ = nm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	nm = updated.(*NetworksModel)
	if nm.Cursor != 0 {
		t.Errorf("expected cursor 0 after k, got %d", nm.Cursor)
	}
}

func TestNetworksUpdateSort(t *testing.T) {
	m := NewNetworksModel()
	m.SetScanResult(backend.ScanResult{
		Networks:  sampleNetworks(),
		Timestamp: time.Now(),
		Interface: "wlp2s0",
	}, map[string]bool{}, "")

	initialSort := m.SortMode
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	nm := updated.(*NetworksModel)
	if nm.SortMode == initialSort {
		t.Error("sort mode should change after pressing s")
	}
}

// --- Saved screen tests ---

func sampleProfiles() []backend.Profile {
	return []backend.Profile{
		{
			ID: "prof-1", SSID: "TestNetwork", Security: backend.SecurityWPA2,
			Managed: true, Autoconnect: true, Priority: 10,
			LastConnected: time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC),
		},
		{
			ID: "prof-2", SSID: "Office-5G", Security: backend.SecurityWPA3,
			Managed: true, Autoconnect: false, Priority: 5,
		},
		{
			ID: "prof-3", SSID: "Guest", Security: backend.SecurityOpen,
			Managed: false, Autoconnect: true, Priority: 0,
		},
	}
}

func TestSavedViewReady(t *testing.T) {
	m := NewSavedModel()
	m.SetProfiles(sampleProfiles())
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "saved_ready_80x24", output)
}

func TestSavedViewEmpty(t *testing.T) {
	m := NewSavedModel()
	m.SetProfiles([]backend.Profile{})
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "saved_empty_80x24", output)
}

func TestSavedViewError(t *testing.T) {
	m := NewSavedModel()
	m.SetError(backend.NewError("E006", "Invalid configuration", "Could not parse wpa_supplicant.conf.", "Check the file syntax.", ""))
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "saved_error_80x24", output)
}

func TestSavedViewLoading(t *testing.T) {
	m := NewSavedModel()
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "saved_loading_80x24", output)
}

func TestSavedViewActionMenu(t *testing.T) {
	m := NewSavedModel()
	m.SetProfiles(sampleProfiles())
	m.ShowActions = true
	m.ActionIndex = 0
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "saved_action_menu_80x24", output)
}

func TestSavedEditorView(t *testing.T) {
	m := NewSavedModel()
	m.SetProfiles(sampleProfiles())
	m.Editing = true
	m.Editor = NewProfileEditorModel(sampleProfiles()[0])
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "saved_editor_80x24", output)
}

func TestSavedEditorDiff(t *testing.T) {
	editor := NewProfileEditorModel(sampleProfiles()[0])
	editor.Form.SetValue("priority", "20")
	editor.ShowDiff = true
	editor.Diff = editor.generateDiff()
	output := editor.View(testStyles(), 80, 24)
	checkGolden(t, "saved_editor_diff_80x24", output)
}

// --- Interface screen tests ---

func sampleInterfaces() []backend.InterfaceDetail {
	return []backend.InterfaceDetail{
		{
			InterfaceInfo: backend.InterfaceInfo{
				Name: "wlp2s0", MAC: "aa:bb:cc:dd:ee:ff", Driver: "iwlwifi",
				LinkUp: true, IPv4: []string{"192.168.1.42/24"},
				SSID: "TestNetwork", SignalDBM: -55, SignalKnown: true,
			},
			Radio: backend.RadioOn,
		},
		{
			InterfaceInfo: backend.InterfaceInfo{
				Name: "wlp3s0", MAC: "11:22:33:44:55:66", Driver: "ath9k",
				LinkUp: false,
			},
			Radio: backend.RadioOn,
		},
	}
}

func TestInterfaceViewReady(t *testing.T) {
	m := NewInterfaceModel()
	m.SetData(sampleInterfaces(), backend.RadioOn, "myhost", "wlp2s0")
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "interface_ready_80x24", output)
}

func TestInterfaceViewRadioOff(t *testing.T) {
	m := NewInterfaceModel()
	m.SetData(sampleInterfaces(), backend.RadioOff, "myhost", "wlp2s0")
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "interface_radio_off_80x24", output)
}

func TestInterfaceViewRadioBlocked(t *testing.T) {
	m := NewInterfaceModel()
	m.SetData(sampleInterfaces(), backend.RadioSoftBlocked, "myhost", "wlp2s0")
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "interface_radio_blocked_80x24", output)
}

func TestInterfaceViewHostnameEditor(t *testing.T) {
	m := NewInterfaceModel()
	m.SetData(sampleInterfaces(), backend.RadioOn, "myhost", "wlp2s0")
	m.EditingHostname = true
	m.HostnameInput.SetValue("newhost")
	m.HostnameInput.Focused = true
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "interface_hostname_editor_80x24", output)
}

func TestValidateHostname(t *testing.T) {
	tests := []struct {
		name     string
		hostname string
		wantErr  bool
	}{
		{"valid simple", "myhost", false},
		{"valid FQDN", "myhost.example.com", false},
		{"valid with hyphen", "my-host", false},
		{"empty", "", true},
		{"too long", string(make([]byte, 254)), true},
		{"label too long", "a" + string(make([]byte, 63)), true},
		{"starts with hyphen", "-myhost", true},
		{"ends with hyphen", "myhost-", true},
		{"invalid char", "my_host", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateHostname(tt.hostname)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateHostname(%q) error = %v, wantErr %v", tt.hostname, err, tt.wantErr)
			}
		})
	}
}

// --- Diagnostics screen tests ---

func sampleChecks() []backend.HealthCheck {
	return []backend.HealthCheck{
		{ID: "privileges", Title: "Root privileges", Layer: "System", Status: "pass", Detail: "Running as root"},
		{ID: "backend", Title: "Backend available", Layer: "System", Status: "pass", Detail: "native backend active"},
		{ID: "radio", Title: "Radio state", Layer: "Radio", Status: "pass", Detail: "Wi-Fi is on"},
		{ID: "interface", Title: "Wireless interface", Layer: "Interface", Status: "pass", Detail: "wlp2s0 present"},
		{ID: "link", Title: "Link state", Layer: "Interface", Status: "warn", Detail: "Interface is down", Remediation: "Bring the interface up", RequiresConfirmation: false},
		{ID: "supplicant", Title: "wpa_supplicant service", Layer: "Service", Status: "fail", Detail: "Service is not running", Remediation: "Start wpa_supplicant service", ErrorCode: "WPA-TUI-E005", RequiresConfirmation: false},
		{ID: "dhcpcd", Title: "dhcpcd service", Layer: "Service", Status: "skip", Detail: "Not checked (no active connection)"},
		{ID: "dns", Title: "DNS resolution", Layer: "Network", Status: "fail", Detail: "Cannot resolve example.com", Remediation: "Check DNS configuration", ErrorCode: "WPA-TUI-E011", RequiresConfirmation: false},
	}
}

func TestDiagnosticsViewReady(t *testing.T) {
	m := NewDiagnosticsModel()
	m.SetChecks(sampleChecks())
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "diagnostics_ready_80x24", output)
}

func TestDiagnosticsViewLoading(t *testing.T) {
	m := NewDiagnosticsModel()
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "diagnostics_loading_80x24", output)
}

func TestDiagnosticsViewDetail(t *testing.T) {
	m := NewDiagnosticsModel()
	m.SetChecks(sampleChecks())
	m.ShowDetail = true
	m.Cursor = 5 // supplicant fail
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "diagnostics_detail_80x24", output)
}

func TestDiagnosticsViewError(t *testing.T) {
	m := NewDiagnosticsModel()
	m.SetError(backend.NewError("E017", "Operation timeout", "Diagnostics timed out.", "Try again.", ""))
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "diagnostics_error_80x24", output)
}

// --- Logs screen tests ---

func sampleLogs() []backend.LogEntry {
	base := time.Date(2026, 12, 30, 11, 42, 0, 0, time.UTC)
	return []backend.LogEntry{
		{Time: base, Level: "debug", Message: "Starting scan on wlp2s0"},
		{Time: base.Add(time.Second), Level: "info", Message: "Found 4 networks"},
		{Time: base.Add(2 * time.Second), Level: "info", Message: "Connecting to TestNetwork"},
		{Time: base.Add(3 * time.Second), Level: "warn", Message: "Signal is weak (-82 dBm)"},
		{Time: base.Add(4 * time.Second), Level: "error", Message: "DHCP timeout after 3 attempts"},
		{Time: base.Add(5 * time.Second), Level: "info", Message: "Retry succeeded"},
	}
}

func TestLogsViewReady(t *testing.T) {
	m := NewLogsModel()
	m.SetEntries(sampleLogs())
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "logs_ready_80x24", output)
}

func TestLogsViewEmpty(t *testing.T) {
	m := NewLogsModel()
	m.SetEntries([]backend.LogEntry{})
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "logs_empty_80x24", output)
}

func TestLogsViewFiltered(t *testing.T) {
	m := NewLogsModel()
	m.SetEntries(sampleLogs())
	m.MinLevel = LogLevelWarn
	m.applyFilter()
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "logs_filtered_warn_80x24", output)
}

func TestLogsViewFollowing(t *testing.T) {
	m := NewLogsModel()
	m.SetEntries(sampleLogs())
	m.Following = true
	m.Cursor = len(m.Filtered) - 1
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "logs_following_80x24", output)
}

// --- Settings screen tests ---

func TestSettingsViewReady(t *testing.T) {
	m := NewSettingsModel()
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "settings_ready_80x24", output)
}

func TestSettingsViewDirty(t *testing.T) {
	m := NewSettingsModel()
	m.Dirty = true
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "settings_dirty_80x24", output)
}

func TestSettingsViewEditing(t *testing.T) {
	m := NewSettingsModel()
	m.Cursor = 3 // scan_interval
	m.activateSetting()
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "settings_editing_80x24", output)
}

func TestSettingsUpdateToggle(t *testing.T) {
	m := NewSettingsModel()
	// Find confirm_destructive (index 5)
	m.Cursor = 5
	initial := m.Settings[5].Value
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	sm := updated.(*SettingsModel)
	if sm.Settings[5].Value == initial {
		t.Error("toggle should change value")
	}
}

func TestSettingsRestoreDefaults(t *testing.T) {
	m := NewSettingsModel()
	m.Settings[0].Value = "light"
	m.RestoreDefaults()
	if m.Settings[0].Value != "auto" {
		t.Errorf("expected default 'auto', got %q", m.Settings[0].Value)
	}
}

// --- Assistant screen tests ---

func TestAssistantViewLoading(t *testing.T) {
	m := NewAssistantModel("TestNetwork")
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "assistant_loading_80x24", output)
}

func TestAssistantViewReady(t *testing.T) {
	m := NewAssistantModel("TestNetwork")
	m.SetResults([]AssistantSuggestion{
		{Priority: 1, Cause: "Radio is soft-blocked", Explanation: "rfkill has disabled the Wi-Fi adapter.", Action: "Unblock the radio and try again", ErrorCode: "WPA-TUI-E001"},
		{Priority: 2, Cause: "wpa_supplicant is not running", Explanation: "The authentication service is stopped.", Action: "Start the wpa_supplicant service", ErrorCode: "WPA-TUI-E005"},
		{Priority: 3, Cause: "Incorrect password", Explanation: "The network rejected the provided credentials.", Action: "Re-enter the password", ErrorCode: "WPA-TUI-E007"},
	}, nil)
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "assistant_ready_80x24", output)
}

func TestAssistantViewNoIssues(t *testing.T) {
	m := NewAssistantModel("TestNetwork")
	m.SetResults([]AssistantSuggestion{}, nil)
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "assistant_no_issues_80x24", output)
}

// --- Connect wizard tests ---

func TestConnectViewCredentialsOpen(t *testing.T) {
	network := backend.Network{SSID: "OpenNet", Security: "Open", RawSSID: "OpenNet"}
	m := NewConnectModel(network, nil, false)
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "connect_credentials_open_80x24", output)
}

func TestConnectViewCredentialsWPA2(t *testing.T) {
	network := backend.Network{SSID: "TestNetwork", Security: "WPA2", RawSSID: "TestNetwork"}
	m := NewConnectModel(network, nil, false)
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "connect_credentials_wpa2_80x24", output)
}

func TestConnectViewCredentialsEnterprise(t *testing.T) {
	network := backend.Network{SSID: "CorpNet", Security: "Enterprise", RawSSID: "CorpNet"}
	m := NewConnectModel(network, nil, false)
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "connect_credentials_enterprise_80x24", output)
}

func TestConnectViewCredentialsError(t *testing.T) {
	network := backend.Network{SSID: "TestNetwork", Security: "WPA2", RawSSID: "TestNetwork"}
	m := NewConnectModel(network, nil, false)
	m.CredError = "Invalid Wi-Fi password: WPA passwords must contain 8-63 characters."
	m.CredForm.SetError("password", "Password must be 8-63 characters")
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "connect_credentials_error_80x24", output)
}

func TestConnectViewProgress(t *testing.T) {
	network := backend.Network{SSID: "TestNetwork", Security: "WPA2", RawSSID: "TestNetwork"}
	m := NewConnectModel(network, nil, false)
	m.Step = ConnectStepProgress
	m.Stages = []backend.StageState{
		{Name: "Preflight", Status: backend.StageOK, Message: "root · wlp2s0 · radio on"},
		{Name: "Prepare", Status: backend.StageOK, Message: "interface up"},
		{Name: "Authenticate", Status: backend.StageRunning, Message: "associating…"},
		{Name: "Address", Status: backend.StagePending, Message: ""},
		{Name: "Resolve/Routes", Status: backend.StagePending, Message: ""},
		{Name: "Verify", Status: backend.StagePending, Message: ""},
	}
	m.CurrentStage = 2
	m.Elapsed = 3500 * time.Millisecond
	m.Cancellable = true
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "connect_progress_80x24", output)
}

func TestConnectViewResultSuccess(t *testing.T) {
	network := backend.Network{SSID: "TestNetwork", Security: "WPA2", RawSSID: "TestNetwork"}
	m := NewConnectModel(network, nil, false)
	m.Step = ConnectStepResult
	m.Result = &backend.ConnectResult{
		Success: true,
		Status:  backend.ConnectionConnected,
		Stages: []backend.StageState{
			{Name: "Preflight", Status: backend.StageOK, Message: "ok"},
			{Name: "Prepare", Status: backend.StageOK, Message: "ok"},
			{Name: "Authenticate", Status: backend.StageOK, Message: "associated"},
			{Name: "Address", Status: backend.StageOK, Message: "192.168.1.42/24"},
			{Name: "Resolve/Routes", Status: backend.StageOK, Message: "gateway and DNS ready"},
			{Name: "Verify", Status: backend.StageOK, Message: "internet reachable"},
		},
		Verification: backend.Verification{
			Status:    backend.ConnectionConnected,
			GatewayOK: true,
			DNSOK:     true,
			HTTPOK:    true,
			Message:   "Internet access verified.",
		},
	}
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "connect_result_success_80x24", output)
}

func TestConnectViewResultNoInternet(t *testing.T) {
	network := backend.Network{SSID: "TestNetwork", Security: "WPA2", RawSSID: "TestNetwork"}
	m := NewConnectModel(network, nil, false)
	m.Step = ConnectStepResult
	m.Result = &backend.ConnectResult{
		Success: true,
		Status:  backend.ConnectionNoInternet,
		Verification: backend.Verification{
			Status:    backend.ConnectionNoInternet,
			GatewayOK: true,
			DNSOK:     true,
			HTTPOK:    false,
			Message:   "Connected to the router but no internet access.",
		},
	}
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "connect_result_no_internet_80x24", output)
}

func TestConnectViewResultCaptivePortal(t *testing.T) {
	network := backend.Network{SSID: "CafeWiFi", Security: "Open", RawSSID: "CafeWiFi"}
	m := NewConnectModel(network, nil, false)
	m.Step = ConnectStepResult
	m.Result = &backend.ConnectResult{
		Success: true,
		Status:  backend.ConnectionCaptivePortal,
		Verification: backend.Verification{
			Status:    backend.ConnectionCaptivePortal,
			GatewayOK: true,
			DNSOK:     true,
			HTTPOK:    false,
			PortalURL: "http://portal.cafe.example/login",
			Message:   "This network requires authentication via a web portal.",
		},
	}
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "connect_result_captive_portal_80x24", output)
}

func TestConnectViewError(t *testing.T) {
	network := backend.Network{SSID: "TestNetwork", Security: "WPA2", RawSSID: "TestNetwork"}
	m := NewConnectModel(network, nil, false)
	m.Step = ConnectStepError
	m.ResultError = backend.NewError("E007", "Authentication failed", "The password for \"TestNetwork\" was rejected.", "Check the password and try again.", "")
	m.Attempt = 1
	m.MaxAttempts = 3
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "connect_error_auth_80x24", output)
}

func TestConnectViewErrorMaxAttempts(t *testing.T) {
	network := backend.Network{SSID: "TestNetwork", Security: "WPA2", RawSSID: "TestNetwork"}
	m := NewConnectModel(network, nil, false)
	m.Step = ConnectStepError
	m.ResultError = backend.NewError("E007", "Authentication failed", "The password was rejected.", "Check the password.", "")
	m.Attempt = 3
	m.MaxAttempts = 3
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "connect_error_max_attempts_80x24", output)
}

func TestConnectViewReadOnly(t *testing.T) {
	network := backend.Network{SSID: "TestNetwork", Security: "WPA2", RawSSID: "TestNetwork"}
	m := NewConnectModel(network, nil, false)
	m.ReadOnly = true
	output := m.View(testStyles(), 80, 24)
	checkGolden(t, "connect_readonly_80x24", output)
}

func TestConnectValidateCredentials(t *testing.T) {
	// Valid WPA2 password
	network := backend.Network{SSID: "TestNetwork", Security: "WPA2", RawSSID: "TestNetwork"}
	m := NewConnectModel(network, nil, false)
	m.CredForm.SetValue("password", "validpassword123")
	if !m.validateCredentials() {
		t.Error("valid WPA2 password should pass validation")
	}

	// Invalid WPA2 password (too short)
	m2 := NewConnectModel(network, nil, false)
	m2.CredForm.SetValue("password", "short")
	if m2.validateCredentials() {
		t.Error("short WPA2 password should fail validation")
	}

	// Open network needs no password
	openNet := backend.Network{SSID: "OpenNet", Security: "Open", RawSSID: "OpenNet"}
	m3 := NewConnectModel(openNet, nil, false)
	if !m3.validateCredentials() {
		t.Error("open network should pass validation without password")
	}
}

// --- Size tests ---

func TestAllScreensTooSmall(t *testing.T) {
	styles := testStyles()

	screens := []Screen{
		NewNetworksModel(),
		NewSavedModel(),
		NewInterfaceModel(),
		NewDiagnosticsModel(),
		NewLogsModel(),
		NewSettingsModel(),
		NewAssistantModel("test"),
	}

	for i, screen := range screens {
		output := screen.View(styles, 40, 10)
		if output == "" {
			t.Errorf("screen %d returned empty output for too-small size", i)
		}
		// Should contain the minimum size warning
		if !contains(output, "too small") && !contains(output, "Terminal") {
			t.Errorf("screen %d should show size warning for 40x10", i)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
