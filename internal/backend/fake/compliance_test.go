package fake

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

var _ backend.Backend = (*Backend)(nil)
var _ backend.Runner = (*Runner)(nil)

func TestFakeBackendDefaultsDetectionAndDeterministicClock(t *testing.T) {
	b := New()
	if b.Name() != "fake" || b.ReadOnly() || !b.Capabilities().Scan || !b.Capabilities().WPA3 || !b.Capabilities().Enterprise || !b.Capabilities().RadioControl || !b.Capabilities().ServiceControl {
		t.Fatalf("unexpected defaults: name=%q readOnly=%v capabilities=%+v", b.Name(), b.ReadOnly(), b.Capabilities())
	}
	b.DetectionValue.Missing = []string{"iw"}
	b.DetectionValue.Tools["iw"] = backend.ToolInfo{Path: "/fake/iw", Present: true}
	detection, err := b.Detect(context.Background())
	if err != nil || detection.Backend != "fake" || detection.InitSystem != "runit" || detection.ControlPath != "/fake/wpa_supplicant" || detection.ReadOnly {
		t.Fatalf("detection = %+v, %v", detection, err)
	}
	b.ReadOnlyValue = true
	detection, _ = b.Detect(context.Background())
	preflight, err := b.Preflight(context.Background(), "wlan0")
	if err != nil || !detection.ReadOnly || preflight.Root {
		t.Fatalf("read-only detection=%+v preflight=%+v err=%v", detection, preflight, err)
	}
	b.Scans["wlan0"] = backend.ScanResult{}
	first, _ := b.Scan(context.Background(), "wlan0")
	second, _ := b.Scan(context.Background(), "wlan0")
	wantTime := time.Unix(1700000000, 0).UTC()
	if !first.Timestamp.Equal(wantTime) || !second.Timestamp.Equal(wantTime) || !reflect.DeepEqual(first, second) {
		t.Fatalf("non-deterministic scans: %+v %+v", first, second)
	}
}

func TestFakeBackendReturnedValuesAreDefensiveCopies(t *testing.T) {
	ctx := context.Background()
	b := New()
	b.DetectionValue.Tools = map[string]backend.ToolInfo{"iw": {Path: "original"}}
	b.DetectionValue.Missing = []string{"original"}
	detection, _ := b.Detect(ctx)
	detection.Tools["iw"] = backend.ToolInfo{Path: "changed"}
	detection.Missing[0] = "changed"
	freshDetection, _ := b.Detect(ctx)
	if freshDetection.Tools["iw"].Path != "original" || freshDetection.Missing[0] != "original" {
		t.Fatal("Detect exposed maps or slices")
	}

	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", IPv4: []string{"192.0.2.2"}, IPv6: []string{"2001:db8::2"}}}
	interfaces, _ := b.Interfaces(ctx)
	interfaces[0].Name = "changed"
	interfaces[0].IPv4[0] = "changed"
	interfaces[0].IPv6[0] = "changed"
	freshInterfaces, _ := b.Interfaces(ctx)
	if freshInterfaces[0].Name != "wlan0" || freshInterfaces[0].IPv4[0] != "192.0.2.2" || freshInterfaces[0].IPv6[0] != "2001:db8::2" {
		t.Fatal("Interfaces exposed internal slices")
	}

	b.States["wlan0"] = backend.ConnectionState{Status: backend.ConnectionConnected, DNS: []string{"192.0.2.1"}}
	state, _ := b.Status(ctx, "wlan0")
	state.DNS[0] = "changed"
	freshState, _ := b.Status(ctx, "wlan0")
	if freshState.DNS[0] != "192.0.2.1" {
		t.Fatal("Status exposed DNS slice")
	}

	b.Scans["wlan0"] = backend.ScanResult{Networks: []backend.Network{{SSID: "Original", BSSs: []backend.BSS{{BSSID: "original"}}}}}
	scan, _ := b.Scan(ctx, "wlan0")
	scan.Networks[0].SSID = "changed"
	scan.Networks[0].BSSs[0].BSSID = "changed"
	freshScan, _ := b.Scan(ctx, "wlan0")
	if freshScan.Networks[0].SSID != "Original" || freshScan.Networks[0].BSSs[0].BSSID != "original" {
		t.Fatal("Scan exposed internal network slices")
	}

	b.ProfilesValue = []backend.Profile{{
		ID: "profile", SSID: "Original", Security: backend.SecurityOpen,
		IPv4: backend.IPv4Config{DNS: []string{"192.0.2.1"}, Domains: []string{"original.test"}, Routes: []backend.Route{{Destination: "original"}}},
		IPv6: backend.IPv6Config{DNS: []string{"2001:db8::1"}},
	}}
	profiles, _ := b.ListProfiles(ctx)
	profiles[0].SSID = "changed"
	profiles[0].IPv4.DNS[0] = "changed"
	profiles[0].IPv4.Domains[0] = "changed"
	profiles[0].IPv4.Routes[0].Destination = "changed"
	profiles[0].IPv6.DNS[0] = "changed"
	freshProfiles, _ := b.ListProfiles(ctx)
	profile := freshProfiles[0]
	if profile.SSID != "Original" || profile.IPv4.DNS[0] != "192.0.2.1" || profile.IPv4.Domains[0] != "original.test" || profile.IPv4.Routes[0].Destination != "original" || profile.IPv6.DNS[0] != "2001:db8::1" {
		t.Fatal("ListProfiles exposed nested slices")
	}

	b.SnapshotValue.Files = map[string][]byte{"/fake/config": []byte("original")}
	snapshot, _ := b.Snapshot(ctx)
	snapshot.Files["/fake/config"][0] = 'X'
	snapshot.State.DNS = append(snapshot.State.DNS, "changed")
	pending, ok, _ := b.PendingSnapshot(ctx)
	if !ok || string(pending.Files["/fake/config"]) != "original" {
		t.Fatal("Snapshot or PendingSnapshot exposed file bytes")
	}

	b.LogEntries = []backend.LogEntry{{Message: "original"}}
	logs, _ := b.Logs(ctx)
	logs[0].Message = "changed"
	freshLogs, _ := b.Logs(ctx)
	if freshLogs[0].Message != "original" {
		t.Fatal("Logs exposed internal slice")
	}
	b.HealthChecks = []backend.HealthCheck{{ID: "original"}}
	checks, _ := b.Diagnose(ctx, true)
	checks[0].ID = "changed"
	freshChecks, _ := b.Diagnose(ctx, true)
	if freshChecks[0].ID != "original" {
		t.Fatal("Diagnose exposed internal slice")
	}

	_, _ = b.Status(ctx, "wlan0")
	calls := b.RecordedCalls()
	calls[len(calls)-1].Args[0] = "changed"
	if b.RecordedCalls()[len(b.RecordedCalls())-1].Args[0] != "wlan0" {
		t.Fatal("RecordedCalls exposed argument slice")
	}
}

func TestFakeBackendReadOnlyRejectsEveryMutation(t *testing.T) {
	ctx := context.Background()
	newReadOnly := func() *Backend {
		b := New()
		b.ReadOnlyValue = true
		b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
		b.ProfilesValue = []backend.Profile{{ID: "profile", SSID: "Saved", Security: backend.SecurityOpen, Managed: true}}
		b.States["wlan0"] = backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "Saved", IPv4: "192.0.2.2", Gateway: "192.0.2.1", DNS: []string{"192.0.2.1"}}
		b.SnapshotValue = backend.Snapshot{ID: "snapshot", State: b.States["wlan0"]}
		return b
	}
	request := backend.ConnectRequest{Interface: "wlan0", Network: backend.Network{SSID: "Saved", Security: "Open"}}
	tests := []struct {
		name string
		call func(*Backend) error
	}{
		{name: "SetRadio", call: func(b *Backend) error { return b.SetRadio(ctx, false) }},
		{name: "SetLink", call: func(b *Backend) error { return b.SetLink(ctx, "wlan0", false) }},
		{name: "SaveProfile", call: func(b *Backend) error {
			return b.SaveProfile(ctx, backend.Profile{SSID: "New", Security: backend.SecurityOpen})
		}},
		{name: "DeleteProfile", call: func(b *Backend) error { return b.DeleteProfile(ctx, "profile") }},
		{name: "ReorderProfiles", call: func(b *Backend) error { return b.ReorderProfiles(ctx, []string{"profile"}) }},
		{name: "SetHostname", call: func(b *Backend) error { return b.SetHostname(ctx, "new-host") }},
		{name: "Prepare", call: func(b *Backend) error { return b.Prepare(ctx, "wlan0") }},
		{name: "Authenticate", call: func(b *Backend) error { return b.Authenticate(ctx, request) }},
		{name: "ConfigureAddress", call: func(b *Backend) error { return b.ConfigureAddress(ctx, request) }},
		{name: "Disconnect", call: func(b *Backend) error { return b.Disconnect(ctx, "wlan0") }},
		{name: "ServiceControl", call: func(b *Backend) error { return b.ServiceControl(ctx, "dhcpcd", backend.ServiceStop) }},
		{name: "RestoreSnapshot", call: func(b *Backend) error { return b.RestoreSnapshot(ctx, backend.Snapshot{ID: "snapshot"}) }},
		{name: "ApplyRemedy", call: func(b *Backend) error { return b.ApplyRemedy(ctx, "E001", 0) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b := newReadOnly()
			if err := test.call(b); backend.ErrorCode(err) != "WPA-TUI-E015" {
				t.Fatalf("error = %v, want read-only E015", err)
			}
		})
	}

	b := newReadOnly()
	if err := b.Resolve(ctx, "wlan0"); err != nil {
		t.Fatalf("read-only Resolve should remain available: %v", err)
	}
	if _, err := b.Verify(ctx, backend.VerifyOptions{Interface: "wlan0"}); err != nil {
		t.Fatalf("read-only Verify should remain available: %v", err)
	}
}

func TestFakeHostnameValidationMatchesNativeRules(t *testing.T) {
	for _, hostname := range []string{"host", "host.example.test", "a-b"} {
		b := New()
		if err := b.SetHostname(context.Background(), hostname); err != nil {
			t.Errorf("valid hostname %q rejected: %v", hostname, err)
		}
	}
	for _, hostname := range []string{"", "-bad", "bad-", "bad..host", "bad_host", "bad-.host", "bad.-host", "host_.example"} {
		t.Run(hostname, func(t *testing.T) {
			b := New()
			if err := b.SetHostname(context.Background(), hostname); backend.ErrorCode(err) != "WPA-TUI-E006" {
				t.Fatalf("invalid hostname %q error = %v", hostname, err)
			}
		})
	}
}

func TestFakeProfileValidationRejectsInvalidNetworkFields(t *testing.T) {
	tests := []backend.Profile{
		{SSID: "Valid", Security: backend.SecurityOpen, Priority: 101},
		{SSID: "Valid", Security: backend.SecurityOpen, Priority: -1},
		{SSID: "Valid", Security: backend.SecurityOpen, MTU: 100},
		{SSID: "Valid", Security: backend.SecurityOpen, MAC: "bad"},
		{SSID: "Valid", Security: backend.SecurityOpen, BSSID: "bad"},
		{SSID: "Valid", Security: backend.SecurityOpen, IPv4: backend.IPv4Config{Mode: backend.IPv4Manual, Address: "bad", Prefix: 24}},
		{SSID: "Valid", Security: backend.SecurityOpen, IPv6: backend.IPv6Config{Mode: backend.IPv6Manual, Address: "bad", Prefix: 64}},
	}
	for index, profile := range tests {
		b := New()
		if err := b.SaveProfile(context.Background(), profile); backend.ErrorCode(err) != "WPA-TUI-E006" {
			t.Errorf("invalid profile %d error = %v", index, err)
		}
		if len(b.ProfilesValue) != 0 {
			t.Errorf("invalid profile %d was stored", index)
		}
	}
}
