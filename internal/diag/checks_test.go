package diag

import (
	"context"
	"errors"
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func runCheck(t *testing.T, c Check, b backend.Backend) Result {
	t.Helper()
	return c.Run(context.Background(), b)
}

func TestRadioCheck(t *testing.T) {
	cases := []struct {
		state    backend.RadioState
		wantStat string
		wantCode string
	}{
		{backend.RadioOn, StatusPass, ""},
		{backend.RadioSoftBlocked, StatusFail, Code("E001")},
		{backend.RadioHardBlocked, StatusFail, Code("E002")},
		{backend.RadioOff, StatusWarn, ""},
	}
	for _, tc := range cases {
		b := &fakeBackend{radio: tc.state}
		res := runCheck(t, RadioCheck(), b)
		if res.Status != tc.wantStat || res.ErrorCode != tc.wantCode {
			t.Errorf("radio=%s: got (%s,%s), want (%s,%s)", tc.state, res.Status, res.ErrorCode, tc.wantStat, tc.wantCode)
		}
	}
	// Backend error -> skip.
	b := &fakeBackend{radioErr: errors.New("permission denied")}
	if res := runCheck(t, RadioCheck(), b); res.Status != StatusSkip {
		t.Errorf("radio error should skip, got %s", res.Status)
	}
}

func TestInterfaceCheck(t *testing.T) {
	b := &fakeBackend{ifaces: nil}
	if res := runCheck(t, InterfaceCheck(), b); res.Status != StatusFail || res.ErrorCode != Code("E003") {
		t.Errorf("no interfaces should fail E003, got %+v", res)
	}
	b = &fakeBackend{ifaces: []backend.InterfaceInfo{{Name: "wlan0", Driver: "iwlwifi"}}}
	if res := runCheck(t, InterfaceCheck(), b); res.Status != StatusPass {
		t.Errorf("one interface should pass, got %+v", res)
	}
}

func TestDriverCheck(t *testing.T) {
	b := &fakeBackend{ifaces: []backend.InterfaceInfo{{Name: "wlan0", Driver: ""}}}
	if res := runCheck(t, DriverCheck(), b); res.Status != StatusFail || res.ErrorCode != Code("E004") {
		t.Errorf("missing driver should fail E004, got %+v", res)
	}
	b = &fakeBackend{ifaces: []backend.InterfaceInfo{{Name: "wlan0", Driver: "iwlwifi"}}}
	if res := runCheck(t, DriverCheck(), b); res.Status != StatusPass {
		t.Errorf("bound driver should pass, got %+v", res)
	}
	b = &fakeBackend{ifaces: nil}
	if res := runCheck(t, DriverCheck(), b); res.Status != StatusSkip {
		t.Errorf("no interfaces should skip driver check, got %+v", res)
	}
}

func TestSupplicantCheck(t *testing.T) {
	cases := []struct {
		state    backend.ServiceState
		wantStat string
		wantCode string
	}{
		{backend.ServiceActive, StatusPass, ""},
		{backend.ServiceInactive, StatusFail, Code("E005")},
		{backend.ServiceFailed, StatusFail, Code("E005")},
	}
	for _, tc := range cases {
		b := &fakeBackend{services: map[string]backend.ServiceState{"wpa_supplicant": tc.state}}
		res := runCheck(t, SupplicantCheck(), b)
		if res.Status != tc.wantStat || res.ErrorCode != tc.wantCode {
			t.Errorf("supplicant=%s: got (%s,%s), want (%s,%s)", tc.state, res.Status, res.ErrorCode, tc.wantStat, tc.wantCode)
		}
	}
}

func TestDHCPCheck(t *testing.T) {
	b := &fakeBackend{services: map[string]backend.ServiceState{"dhcpcd": backend.ServiceActive}}
	if res := runCheck(t, DHCPCheck(), b); res.Status != StatusPass {
		t.Errorf("active dhcpcd should pass, got %+v", res)
	}
	b = &fakeBackend{services: map[string]backend.ServiceState{"dhcpcd": backend.ServiceInactive}}
	if res := runCheck(t, DHCPCheck(), b); res.Status != StatusWarn {
		t.Errorf("inactive dhcpcd should warn (static IP valid), got %+v", res)
	}
}

func TestConflictsCheck(t *testing.T) {
	b := &fakeBackend{
		ifaces:    []backend.InterfaceInfo{{Name: "wlan0"}},
		preflight: backend.PreflightResult{Conflicts: []string{"NetworkManager"}},
	}
	if res := runCheck(t, ConflictsCheck(), b); res.Status != StatusWarn || res.ErrorCode != Code("E014") {
		t.Errorf("conflict should warn E014, got %+v", res)
	}
	b.preflight = backend.PreflightResult{}
	if res := runCheck(t, ConflictsCheck(), b); res.Status != StatusPass {
		t.Errorf("no conflict should pass, got %+v", res)
	}
}

func TestToolsCheck(t *testing.T) {
	b := &fakeBackend{detect: backend.Detection{Missing: []string{"iw"}, InitSystem: "runit"}}
	if res := runCheck(t, ToolsCheck(), b); res.Status != StatusFail || res.ErrorCode != Code("E016") {
		t.Errorf("missing tool should fail E016, got %+v", res)
	}
	b.detect = backend.Detection{InitSystem: "runit"}
	if res := runCheck(t, ToolsCheck(), b); res.Status != StatusPass {
		t.Errorf("no missing tools should pass, got %+v", res)
	}
}

func TestPrivilegesCheck(t *testing.T) {
	b := &fakeBackend{readOnly: true}
	if res := runCheck(t, PrivilegesCheck(), b); res.Status != StatusWarn || res.ErrorCode != Code("E015") {
		t.Errorf("read-only should warn E015, got %+v", res)
	}
	b.readOnly = false
	if res := runCheck(t, PrivilegesCheck(), b); res.Status != StatusPass {
		t.Errorf("root should pass, got %+v", res)
	}
}

func TestConfigCheck(t *testing.T) {
	b := &fakeBackend{profiles: []backend.Profile{{SSID: "a", Security: backend.SecurityWPA2}}}
	if res := runCheck(t, ConfigCheck(), b); res.Status != StatusPass {
		t.Errorf("valid profile should pass, got %+v", res)
	}
	b.profiles = []backend.Profile{{SSID: "a", Security: backend.Security("WPA-ENTERPRISE-UNKNOWN")}}
	if res := runCheck(t, ConfigCheck(), b); res.Status != StatusFail || res.ErrorCode != Code("E018") {
		t.Errorf("unknown security should fail E018, got %+v", res)
	}
}

func TestNetworkCheck(t *testing.T) {
	cases := []struct {
		status   backend.ConnectionStatus
		wantStat string
		wantCode string
	}{
		{backend.ConnectionConnected, StatusPass, ""},
		{backend.ConnectionNoGateway, StatusFail, Code("E010")},
		{backend.ConnectionNoDNS, StatusWarn, Code("E011")},
		{backend.ConnectionNoInternet, StatusWarn, Code("E012")},
		{backend.ConnectionCaptivePortal, StatusWarn, Code("E013")},
		{backend.ConnectionDisconnected, StatusPass, ""},
	}
	for _, tc := range cases {
		b := &fakeBackend{
			ifaces: []backend.InterfaceInfo{{Name: "wlan0"}},
			status: backend.ConnectionState{Status: tc.status, SSID: "ExampleCafe", IPv4: "192.168.1.42"},
		}
		res := runCheck(t, NetworkCheck(), b)
		if res.Status != tc.wantStat || res.ErrorCode != tc.wantCode {
			t.Errorf("status=%s: got (%s,%s), want (%s,%s)", tc.status, res.Status, res.ErrorCode, tc.wantStat, tc.wantCode)
		}
	}
}

// TestChecksAreReadOnly verifies no check invokes a mutating backend method.
// The fake records ApplyRemedy calls; checks must never trigger them.
func TestChecksAreReadOnly(t *testing.T) {
	b := &fakeBackend{
		ifaces:   []backend.InterfaceInfo{{Name: "wlan0", Driver: "iwlwifi"}},
		radio:    backend.RadioSoftBlocked,
		services: map[string]backend.ServiceState{"wpa_supplicant": backend.ServiceInactive, "dhcpcd": backend.ServiceActive},
		status:   backend.ConnectionState{Status: backend.ConnectionNoInternet},
	}
	eng := NewEngine(b)
	_ = eng.Full(context.Background())
	if n := b.remedyCallCount(); n != 0 {
		t.Errorf("checks must not apply remedies; got %d ApplyRemedy calls", n)
	}
}
