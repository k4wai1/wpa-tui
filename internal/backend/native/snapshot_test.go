package native

import (
	"context"
	"strings"
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestRestoreSnapshotReappliesConfiguration(t *testing.T) {
	runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
		argv := call.Argv
		switch {
		case equalNativeArgv(argv, []string{"wpa_cli", "-p", "/run/wpa_supplicant", "reconfigure"}):
			return nativeResult("OK"), nil
		case equalNativeArgv(argv, []string{"iw", "dev"}):
			return nativeResult("Interface wlan0\n"), nil
		case equalNativeArgv(argv, []string{"iw", "dev", "wlan0", "link"}):
			return nativeResult("Connected to 02:00:00:00:00:01\n\tSSID: Home\n"), nil
		case equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}):
			return nativeResult(`[{"ifname":"wlan0","addr_info":[{"family":"inet","local":"192.0.2.10","prefixlen":24}]}]`), nil
		case equalNativeArgv(argv, []string{"dhcpcd", "-n", "wlan0"}):
			return nativeResult("OK"), nil
		default:
			return nativeResult("OK"), nil
		}
	}}
	backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
	writeNativeFixture(t, paths.WPA, "wpa-before\n", 0o600)
	writeNativeFixture(t, paths.DHCPCD, "dhcp-before\n", 0o600)
	backendUnderTest.services = &reloadTrackingServices{}
	snapshot, err := backendUnderTest.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	writeNativeFixture(t, paths.WPA, "wpa-after\n", 0o600)
	if err := backendUnderTest.RestoreSnapshot(context.Background(), snapshot); err != nil {
		t.Fatal(err)
	}
	foundReconfigure := false
	for _, call := range runner.Calls() {
		if len(call.Argv) > 3 && call.Argv[0] == "wpa_cli" && strings.Contains(strings.Join(call.Argv, " "), "reconfigure") {
			foundReconfigure = true
		}
	}
	if !foundReconfigure {
		t.Fatalf("restore did not reload wpa_supplicant: %+v", runner.Calls())
	}
	if got := readNativeFile(t, paths.WPA); got != "wpa-before\n" {
		t.Fatalf("restored WPA = %q", got)
	}
}

func TestRestoreSnapshotUsesInterfaceForWPAReconfigure(t *testing.T) {
	runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
		if len(call.Argv) > 1 && call.Argv[0] == "wpa_cli" {
			if strings.Contains(strings.Join(call.Argv, " "), "-i wlan0") {
				return nativeResult("OK"), nil
			}
			return nativeErrorResult("No such file or directory", 1), nil
		}
		return nativeResult(""), nil
	}}
	backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
	if err := writeNativeSocket(backendUnderTest.options.ControlDir, "wlan0"); err != nil {
		t.Fatal(err)
	}
	backendUnderTest.reapplyRestoredConfiguration(context.Background(), "")
	found := false
	for _, call := range runner.Calls() {
		if strings.Contains(strings.Join(call.Argv, " "), "reconfigure") && strings.Contains(strings.Join(call.Argv, " "), "-i wlan0") {
			found = true
		}
	}
	if !found {
		t.Fatalf("reconfigure did not use the control interface name: %+v", runner.Calls())
	}
}

type reloadTrackingServices struct {
	nativeTestServices
}

func (s *reloadTrackingServices) Control(_ context.Context, service string, action backend.ServiceAction) error {
	if service == "wpa_supplicant" && action == backend.ServiceRestart {
		return nil
	}
	return nil
}

func writeNativeSocket(dir, name string) error {
	return writeUnixSocket(dir, name)
}

func TestRestoreSnapshotSelectsPreviousSSID(t *testing.T) {
	runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
		argv := call.Argv
		joined := strings.Join(argv, " ")
		switch {
		case joined == "iw dev":
			return nativeResult("Interface wlan0\n"), nil
		case joined == "ip -json address show":
			return nativeResult(`[]`), nil
		case strings.HasSuffix(joined, " status"):
			return nativeResult("wpa_state=COMPLETED\nssid=Diaz\n"), nil
		case strings.HasSuffix(joined, " list_networks"):
			return nativeResult("network id / ssid / bssid / flags\n0\tDiaz\tany\t\n1\tShorekeeper\tany\t\n"), nil
		case joined == "iw dev wlan0 link":
			return nativeResult("Connected to 02:00:00:00:00:01\n\tSSID: Diaz\n"), nil
		case strings.HasSuffix(joined, " select_network") || strings.Contains(joined, "select_network"):
			return nativeResult("OK"), nil
		default:
			return nativeResult("OK"), nil
		}
	}}
	backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
	if err := writeNativeSocket(backendUnderTest.options.ControlDir, "wlan0"); err != nil {
		t.Fatal(err)
	}
	writeNativeFixture(t, paths.WPA, "wpa-before\n", 0o600)
	writeNativeFixture(t, paths.DHCPCD, "dhcp-before\n", 0o600)
	snapshot, err := backendUnderTest.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.State.SSID != "Diaz" {
		t.Fatalf("snapshot state SSID = %q", snapshot.State.SSID)
	}
	writeNativeFixture(t, paths.WPA, "wpa-after\n", 0o600)
	if err := backendUnderTest.RestoreSnapshot(context.Background(), snapshot); err != nil {
		t.Fatal(err)
	}
	selected := false
	for _, call := range runner.Calls() {
		if strings.Contains(strings.Join(call.Argv, " "), "select_network 0") {
			selected = true
		}
	}
	if !selected {
		t.Fatalf("restore did not reselect previous SSID: %+v", runner.Calls())
	}
}
