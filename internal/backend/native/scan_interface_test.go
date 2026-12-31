package native

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func nativeFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestNativeScanGroupsAnnotatesSortsAndUsesFixture(t *testing.T) {
	runner := &nativeTestRunner{}
	backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
	writeNativeFixture(t, paths.WPA, "# wpa-tui:saved\nnetwork={\n    ssid=\"Example Net\"\n    key_mgmt=NONE\n    priority=20\n}\n", 0o600)
	runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
		argv := call.Argv
		switch {
		case equalNativeArgv(argv, []string{"rfkill", "list"}):
			return nativeResult(nativeFixture(t, "rfkill-list.txt")), nil
		case equalNativeArgv(argv, []string{"iw", "dev", "wlan0", "scan"}):
			return nativeResult(nativeFixture(t, "iw-scan.txt")), nil
		case equalNativeArgv(argv, []string{"wpa_cli", "-p", paths.Control, "-i", "wlan0", "status"}):
			return nativeResult("wpa_state=COMPLETED\nssid=Example Net\nsignal=-42\n"), nil
		case equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}):
			return nativeResult(nativeFixture(t, "ip-address.json")), nil
		case equalNativeArgv(argv, []string{"ip", "-json", "route", "show", "default"}):
			return nativeResult(`[{"dst":"default","gateway":"192.0.2.1"}]`), nil
		default:
			return nativeErrorResult("unexpected argv "+strings.Join(argv, " "), 90), nil
		}
	}
	result, err := backendUnderTest.Scan(context.Background(), "wlan0")
	if err != nil {
		t.Fatal(err)
	}
	if result.Interface != "wlan0" || result.Timestamp.IsZero() || result.Truncated || len(result.Networks) != 3 {
		t.Fatalf("scan result = %+v", result)
	}
	first := result.Networks[0]
	if first.RawSSID != "Example Net" || !first.Connected || !first.Saved || !first.InRange || first.SignalDBM != -42 || len(first.BSSs) != 2 {
		t.Fatalf("first network = %+v", first)
	}
	if first.BSSs[0].SignalDBM < first.BSSs[1].SignalDBM {
		t.Fatal("BSSs are not sorted by strongest signal")
	}
	if first.Band != "2.4 GHz" || first.Channel != 1 || first.Security != string(backend.SecurityMixed) {
		t.Fatalf("best BSS metadata = %+v", first)
	}
	foundUnicode := false
	for _, network := range result.Networks {
		if network.RawSSID == "Café" && network.SSID == "Café" && network.Security == string(backend.SecurityOpen) {
			foundUnicode = true
		}
		if strings.ContainsAny(network.SSID, "\x00\x1b") {
			t.Errorf("unsanitized SSID %q", network.SSID)
		}
	}
	if !foundUnicode {
		t.Fatal("UTF-8 SSID was not preserved")
	}
}

func TestNativeScanWPAFallbackAndFailures(t *testing.T) {
	t.Run("wpa_cli fallback", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
			argv := call.Argv
			switch {
			case equalNativeArgv(argv, []string{"rfkill", "list"}):
				return nativeResult(nativeFixture(t, "rfkill-list.txt")), nil
			case equalNativeArgv(argv, []string{"iw", "dev", "wlan0", "scan"}):
				return nativeErrorResult("iw unavailable", 1), nil
			case equalNativeArgv(argv, []string{"wpa_cli", "-p", paths.Control, "-i", "wlan0", "scan"}):
				return nativeResult("OK\n"), nil
			case equalNativeArgv(argv, []string{"wpa_cli", "-p", paths.Control, "-i", "wlan0", "scan_results"}):
				return nativeResult(nativeFixture(t, "wpa-cli-scan-results.txt")), nil
			case equalNativeArgv(argv, []string{"wpa_cli", "-p", paths.Control, "-i", "wlan0", "status"}):
				return nativeResult("wpa_state=DISCONNECTED\n"), nil
			case equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}):
				return nativeResult(`[]`), nil
			case equalNativeArgv(argv, []string{"ip", "-json", "route", "show", "default"}):
				return nativeResult(`[]`), nil
			default:
				return nativeErrorResult("unexpected", 91), nil
			}
		}
		result, err := backendUnderTest.Scan(context.Background(), "wlan0")
		if err != nil || len(result.Networks) != 2 {
			t.Fatalf("fallback result=%+v err=%v", result, err)
		}
		requireNativeCall(t, runner.Calls(), "wpa_cli", "-p", paths.Control, "-i", "wlan0", "scan")
		requireNativeCall(t, runner.Calls(), "wpa_cli", "-p", paths.Control, "-i", "wlan0", "scan_results")
	})

	for _, test := range []struct {
		name  string
		radio string
		code  string
		iface string
	}{
		{name: "soft blocked", radio: "0: phy0: Wireless LAN\nSoft blocked: yes\nHard blocked: no\n", code: "WPA-TUI-E001", iface: "wlan0"},
		{name: "hard blocked", radio: "0: phy0: Wireless LAN\nSoft blocked: no\nHard blocked: yes\n", code: "WPA-TUI-E002", iface: "wlan0"},
		{name: "off", radio: "", code: "WPA-TUI-E003", iface: "wlan0"},
		{name: "missing interface", radio: "", code: "WPA-TUI-E003", iface: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
				return nativeResult(test.radio), nil
			}}
			backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
			_, err := backendUnderTest.Scan(context.Background(), test.iface)
			requireErrorCode(t, err, test.code)
		})
	}
}

func TestNativeScanMarksTruncationAboveLimit(t *testing.T) {
	var scan strings.Builder
	for i := 0; i < backend.MaxNetworks+1; i++ {
		fmt.Fprintf(&scan, "BSS 02:00:00:00:%02x:%02x(on wlan0)\n\tfreq: 2412\n\tsignal: -50.00 dBm\n\tSSID: Net-%03d\n", i/256, i%256, i)
	}
	runner := &nativeTestRunner{}
	backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
	runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
		argv := call.Argv
		switch {
		case equalNativeArgv(argv, []string{"rfkill", "list"}):
			return nativeResult(nativeFixture(t, "rfkill-list.txt")), nil
		case equalNativeArgv(argv, []string{"iw", "dev", "wlan0", "scan"}):
			return nativeResult(scan.String()), nil
		case equalNativeArgv(argv, []string{"wpa_cli", "-p", paths.Control, "-i", "wlan0", "status"}):
			return nativeResult("wpa_state=DISCONNECTED\n"), nil
		case equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}):
			return nativeResult(`[]`), nil
		case equalNativeArgv(argv, []string{"ip", "-json", "route", "show", "default"}):
			return nativeResult(`[]`), nil
		default:
			return nativeResult(""), nil
		}
	}
	result, err := backendUnderTest.Scan(context.Background(), "wlan0")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Networks) != backend.MaxNetworks || !result.Truncated {
		t.Fatalf("networks=%d truncated=%v, want %d and true", len(result.Networks), result.Truncated, backend.MaxNetworks)
	}
}

func TestNativeRadioStateSetIdempotenceAndReadOnly(t *testing.T) {
	t.Run("state and mutations", func(t *testing.T) {
		radio := "0: phy0: Wireless LAN\nSoft blocked: yes\nHard blocked: no\n"
		runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
			if equalNativeArgv(call.Argv, []string{"rfkill", "unblock", "wifi"}) {
				radio = "0: phy0: Wireless LAN\nSoft blocked: no\nHard blocked: no\n"
			}
			if equalNativeArgv(call.Argv, []string{"rfkill", "block", "wifi"}) {
				radio = "0: phy0: Wireless LAN\nSoft blocked: yes\nHard blocked: no\n"
			}
			return nativeResult(radio), nil
		}}
		backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
		if state, err := backendUnderTest.RadioState(context.Background()); err != nil || state != backend.RadioSoftBlocked {
			t.Fatalf("RadioState = %s, %v", state, err)
		}
		if err := backendUnderTest.SetRadio(context.Background(), true); err != nil {
			t.Fatal(err)
		}
		calls := len(runner.Calls())
		if err := backendUnderTest.SetRadio(context.Background(), true); err != nil {
			t.Fatal(err)
		}
		if len(runner.Calls()) != calls+1 { // state poll only
			t.Fatal("idempotent unblock executed rfkill unblock")
		}
		if err := backendUnderTest.SetRadio(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		requireNativeCall(t, runner.Calls(), "rfkill", "unblock", "wifi")
		requireNativeCall(t, runner.Calls(), "rfkill", "block", "wifi")
	})

	t.Run("hard block and read only", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(nativeRunnerCall) (backend.CommandResult, error) {
			return nativeResult("0: phy0: Wireless LAN\nSoft blocked: yes\nHard blocked: yes\n"), nil
		}}
		backendUnderTest, _, locker, _ := newNativeTestBackend(t, runner)
		requireErrorCode(t, backendUnderTest.SetRadio(context.Background(), true), "WPA-TUI-E002")
		if err := backendUnderTest.SetRadio(context.Background(), false); err != nil {
			t.Fatalf("hard-blocked off should be idempotent: %v", err)
		}
		backendUnderTest.readOnly = true
		runner.ResetCalls()
		requireErrorCode(t, backendUnderTest.SetRadio(context.Background(), false), "WPA-TUI-E015")
		if len(runner.Calls()) != 0 || locker.calls != 2 {
			t.Fatalf("read-only mutation reached runner/locker: calls=%d locks=%d", len(runner.Calls()), locker.calls)
		}
	})
}

func TestNativeInterfacesAndSetLink(t *testing.T) {
	runner := &nativeTestRunner{}
	backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
	driverTarget := filepath.Join(paths.Root, "drivers", "iwlwifi")
	if err := os.MkdirAll(driverTarget, 0o700); err != nil {
		t.Fatal(err)
	}
	deviceDir := filepath.Join(paths.SysClassNet, "wlan0", "device")
	if err := os.MkdirAll(deviceDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(driverTarget, filepath.Join(deviceDir, "driver")); err != nil {
		t.Fatal(err)
	}
	linkUp := false
	runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
		argv := call.Argv
		switch {
		case equalNativeArgv(argv, []string{"iw", "dev"}):
			return nativeResult("phy#0\n\tInterface wlan0\n"), nil
		case equalNativeArgv(argv, []string{"ip", "-json", "address", "show"}):
			return nativeResult(nativeFixture(t, "ip-address.json")), nil
		case equalNativeArgv(argv, []string{"ip", "-json", "link", "show", "dev", "wlan0"}):
			if linkUp {
				return nativeResult(`[{"ifname":"wlan0","state":"UP","flags":["UP"]}]`), nil
			}
			return nativeResult(`[{"ifname":"wlan0","state":"DOWN","flags":[]}]`), nil
		case equalNativeArgv(argv, []string{"ip", "link", "set", "wlan0", "up"}):
			linkUp = true
			return nativeResult(""), nil
		default:
			return nativeErrorResult("unexpected", 92), nil
		}
	}
	interfaces, err := backendUnderTest.Interfaces(context.Background())
	if err != nil || len(interfaces) != 1 {
		t.Fatalf("Interfaces = %+v, %v", interfaces, err)
	}
	info := interfaces[0]
	if info.Name != "wlan0" || info.Driver != "iwlwifi" || !info.LinkUp || info.MAC != "02:00:00:00:00:20" || len(info.IPv4) != 1 || len(info.IPv6) != 1 {
		t.Fatalf("interface = %+v", info)
	}
	if err := backendUnderTest.SetLink(context.Background(), "wlan0", true); err != nil {
		t.Fatal(err)
	}
	calls := len(runner.Calls())
	if err := backendUnderTest.SetLink(context.Background(), "wlan0", true); err != nil {
		t.Fatal(err)
	}
	if len(runner.Calls()) != calls+1 {
		t.Fatal("idempotent SetLink executed ip link set")
	}
	before := len(runner.Calls())
	if err := backendUnderTest.SetLink(context.Background(), "../bad", true); err == nil {
		t.Fatal("invalid interface was accepted")
	}
	if len(runner.Calls()) != before {
		t.Fatal("invalid SetLink executed a command")
	}
}

func TestNativeStatusWPAAndIWLinkFallback(t *testing.T) {
	for _, test := range []struct {
		name       string
		wpa        backend.CommandResult
		iw         string
		wantStatus backend.ConnectionStatus
		wantSSID   string
	}{
		{name: "wpa completed", wpa: nativeResult("wpa_state=COMPLETED\nssid=Example\nsignal=-61\n"), wantStatus: backend.ConnectionConnected, wantSSID: "Example"},
		{name: "iw fallback", wpa: nativeErrorResult("unavailable", 1), iw: "Connected to 02:00:00:00:00:01\n\tSSID: Fallback\n\tsignal: -72.00 dBm\n", wantStatus: backend.ConnectionConnected, wantSSID: "Fallback"},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &nativeTestRunner{}
			backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
			runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
				argv := call.Argv
				switch {
				case len(argv) == 6 && argv[0] == "wpa_cli" && argv[5] == "status":
					return test.wpa, nil
				case equalNativeArgv(argv, []string{"iw", "dev", "wlan0", "link"}):
					return nativeResult(test.iw), nil
				case equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}):
					return nativeResult(nativeFixture(t, "ip-address.json")), nil
				case equalNativeArgv(argv, []string{"ip", "-json", "route", "show", "default"}):
					return nativeResult(`[{"dst":"default","gateway":"192.0.2.1"}]`), nil
				default:
					return nativeErrorResult("unexpected "+strings.Join(argv, " "), 93), nil
				}
			}
			state, err := backendUnderTest.Status(context.Background(), "wlan0")
			if err != nil {
				t.Fatal(err)
			}
			if state.Status != test.wantStatus || state.SSID != test.wantSSID || state.IPv4 != "192.0.2.10" || state.Gateway != "192.0.2.1" || len(state.DNS) != 1 || !state.SignalKnown {
				t.Fatalf("state = %+v", state)
			}
		})
	}
}

func TestNativeReadOnlyMutationDoesNotExecuteCommands(t *testing.T) {
	runner := &nativeTestRunner{}
	backendUnderTest, _, locker, _ := newNativeTestBackend(t, runner)
	backendUnderTest.readOnly = true
	operations := []func() error{
		func() error { return backendUnderTest.SetLink(context.Background(), "wlan0", true) },
		func() error { return backendUnderTest.SetHostname(context.Background(), "new-host") },
		func() error { return backendUnderTest.Disconnect(context.Background(), "wlan0") },
		func() error {
			return backendUnderTest.SaveProfile(context.Background(), backend.Profile{SSID: "Example", Security: backend.SecurityOpen})
		},
	}
	for index, operation := range operations {
		err := operation()
		requireErrorCode(t, err, "WPA-TUI-E015")
		if !errors.Is(err, backend.ErrPermissionDenied) {
			t.Errorf("operation %d does not wrap permission denied: %v", index, err)
		}
	}
	if len(runner.Calls()) != 0 || locker.calls != 0 {
		t.Fatalf("read-only operations caused calls=%d locks=%d", len(runner.Calls()), locker.calls)
	}
}

func TestNativeStatusGatewayMatchesInterfaceNotOtherLinks(t *testing.T) {
	runner := &nativeTestRunner{}
	backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
	routes := `[{"dst":"default","gateway":"10.0.0.1","dev":"usb0","metric":100},{"dst":"default","gateway":"192.168.1.1","dev":"wlan0","metric":600}]`
	runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
		argv := call.Argv
		switch {
		case equalNativeArgv(argv, []string{"wpa_cli", "-p", "/run/wpa_supplicant", "-i", "wlan0", "status"}):
			return nativeResult("wpa_state=COMPLETED\nssid=Home\n"), nil
		case len(argv) == 6 && argv[0] == "wpa_cli" && argv[5] == "status":
			return nativeResult("wpa_state=COMPLETED\nssid=Home\n"), nil
		case equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}):
			return nativeResult(`[{"ifname":"wlan0","addr_info":[{"family":"inet","local":"192.168.1.20","prefixlen":24}]}]`), nil
		case equalNativeArgv(argv, []string{"ip", "-json", "route", "show", "default"}):
			return nativeResult(routes), nil
		case len(argv) == 3 && argv[0] == "ip" && argv[1] == "-json":
			return nativeResult(routes), nil
		default:
			return nativeResult(nativeFixture(t, "resolv.conf.sample")), nil
		}
	}
	state, err := backendUnderTest.Status(context.Background(), "wlan0")
	if err != nil {
		t.Fatal(err)
	}
	if state.Gateway != "192.168.1.1" {
		t.Fatalf("gateway = %q, want the wlan0 route; state=%+v", state.Gateway, state)
	}
}
