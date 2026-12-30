package fake

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestFakeAliasesZeroClockAndRunnerOnArgv(t *testing.T) {
	if NewBackend().Name() != "fake" {
		t.Fatal("NewBackend alias returned wrong name")
	}
	b := New()
	b.NameValue = ""
	b.Now = nil
	if b.Name() != "fake" {
		t.Fatal("empty name did not use fake default")
	}
	result, err := b.Scan(context.Background(), "wlan0")
	if err != nil || !result.Timestamp.Equal(time.Unix(1700000000, 0).UTC()) {
		t.Fatalf("nil Now fallback = %+v, %v", result, err)
	}
	runner := NewRunner()
	runner.OnArgv([]string{"tool", "exact"}, Response{Stdout: "matched"})
	commandResult, err := runner.Run(context.Background(), []string{"tool", "exact"}, nil, 0)
	if err != nil || commandResult.Stdout != "matched" || CommandKey([]string{"tool", "exact"}) != "tool exact" {
		t.Fatalf("OnArgv result = %+v, %v", commandResult, err)
	}
}

func TestFakeRadioLinkPrepareAndServiceEdges(t *testing.T) {
	ctx := context.Background()
	b := New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: false}}
	if err := b.SetLink(ctx, "wlan0", true); err != nil || !b.InterfacesValue[0].LinkUp {
		t.Fatalf("SetLink up = %+v, %v", b.InterfacesValue, err)
	}
	if err := b.SetLink(ctx, "missing", true); backend.ErrorCode(err) != "WPA-TUI-E003" {
		t.Fatalf("SetLink missing = %v", err)
	}
	b.RadioValue = backend.RadioHardBlocked
	if err := b.SetRadio(ctx, true); backend.ErrorCode(err) != "WPA-TUI-E002" {
		t.Fatalf("hard-blocked SetRadio = %v", err)
	}
	if err := b.SetRadio(ctx, false); err != nil || b.RadioValue != backend.RadioHardBlocked {
		t.Fatalf("hard-blocked off = %v, radio=%s", err, b.RadioValue)
	}
	if err := b.Prepare(ctx, "wlan0"); backend.ErrorCode(err) != "WPA-TUI-E002" {
		t.Fatalf("hard-blocked Prepare = %v", err)
	}
	b.RadioValue = backend.RadioSoftBlocked
	b.States["wlan0"] = backend.ConnectionState{}
	if err := b.Prepare(ctx, "wlan0"); err != nil || b.RadioValue != backend.RadioOn || b.States["wlan0"].Status != backend.ConnectionConnecting {
		t.Fatalf("soft-blocked Prepare = radio %s state %+v err %v", b.RadioValue, b.States["wlan0"], err)
	}
	if state, err := b.ServiceStatus(ctx, "missing"); err != nil || state != backend.ServiceUnknown {
		t.Fatalf("unknown ServiceStatus = %s, %v", state, err)
	}
	if err := b.ServiceControl(ctx, "dhcpcd", backend.ServiceAction("reload")); err == nil {
		t.Fatal("invalid service action was accepted")
	}
}

func TestFakeStaticAddressResolveAndVerifyHooks(t *testing.T) {
	ctx := context.Background()
	b := New()
	profile := &backend.Profile{IPv4: backend.IPv4Config{Mode: backend.IPv4Manual, Address: "198.51.100.10", Gateway: "198.51.100.1", DNS: []string{"198.51.100.53"}}}
	request := backend.ConnectRequest{Interface: "wlan0", Profile: profile}
	if err := b.ConfigureAddress(ctx, request); err != nil {
		t.Fatal(err)
	}
	state, _ := b.Status(ctx, "wlan0")
	if state.IPv4 != "198.51.100.10" || state.Gateway != "198.51.100.1" || !reflect.DeepEqual(state.DNS, []string{"198.51.100.53"}) {
		t.Fatalf("static state = %+v", state)
	}
	if err := b.Resolve(ctx, "wlan0"); err != nil {
		t.Fatal(err)
	}
	b.VerificationValue = backend.Verification{}
	verification, err := b.Verify(ctx, backend.VerifyOptions{Interface: "wlan0", VerifyInternet: false})
	if err != nil || verification.Status != state.Status || !verification.ChecksSkipped || verification.DNSOK || verification.HTTPOK {
		t.Fatalf("derived verification = %+v, %v", verification, err)
	}
	sentinel := errors.New("verify hook")
	b.VerifyFunc = func(_ context.Context, options backend.VerifyOptions) (backend.Verification, error) {
		if options.Interface != "wlan0" || options.DNSHost != "example.test" {
			t.Errorf("VerifyFunc options = %+v", options)
		}
		return backend.Verification{}, sentinel
	}
	if _, err := b.Verify(ctx, backend.VerifyOptions{Interface: "wlan0", DNSHost: "example.test"}); !errors.Is(err, sentinel) {
		t.Fatalf("VerifyFunc error = %v", err)
	}

	b.States["nogateway"] = backend.ConnectionState{}
	if err := b.Resolve(ctx, "nogateway"); backend.ErrorCode(err) != "WPA-TUI-E010" {
		t.Fatalf("no gateway = %v", err)
	}
	b.States["nodns"] = backend.ConnectionState{Gateway: "192.0.2.1"}
	if err := b.Resolve(ctx, "nodns"); backend.ErrorCode(err) != "WPA-TUI-E011" {
		t.Fatalf("no DNS = %v", err)
	}
}

func TestFakeProfileUpdateAndInvalidReorderAreAtomic(t *testing.T) {
	ctx := context.Background()
	b := New()
	original := backend.Profile{ID: "stable", SSID: "Example", Security: backend.SecurityOpen, Priority: 1}
	if err := b.SaveProfile(ctx, original); err != nil {
		t.Fatal(err)
	}
	updated := original
	updated.Priority = 50
	updated.IPv4.DNS = []string{"192.0.2.1"}
	if err := b.SaveProfile(ctx, updated); err != nil {
		t.Fatal(err)
	}
	profiles, _ := b.ListProfiles(ctx)
	if len(profiles) != 1 || profiles[0].ID != "stable" || profiles[0].Priority != 50 {
		t.Fatalf("updated profiles = %+v", profiles)
	}
	before := cloneProfiles(b.ProfilesValue)
	for _, ids := range [][]string{{"missing"}, {"stable", "stable"}, nil} {
		if err := b.ReorderProfiles(ctx, ids); backend.ErrorCode(err) != "WPA-TUI-E006" {
			t.Errorf("ReorderProfiles(%v) error = %v", ids, err)
		}
		if !reflect.DeepEqual(before, b.ProfilesValue) {
			t.Fatalf("invalid reorder mutated profiles: %+v", b.ProfilesValue)
		}
	}
	if profile, err := b.GetProfile(ctx, "stable"); err != nil || profile.SSID != "Example" {
		t.Fatalf("GetProfile by ID = %+v, %v", profile, err)
	}
	if hostname, err := b.Hostname(ctx); err != nil || hostname != "fake-host" {
		t.Fatalf("Hostname = %q, %v", hostname, err)
	}
}

func TestFakeSnapshotFallbacksAndInjectedLogError(t *testing.T) {
	ctx := context.Background()
	b := New()
	snapshot, err := b.Snapshot(ctx)
	if err != nil || snapshot.State.Status != backend.ConnectionDisconnected {
		t.Fatalf("empty Snapshot = %+v, %v", snapshot, err)
	}
	shared := backend.Snapshot{ID: "shared", State: backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "Shared", DNS: []string{"192.0.2.1"}}}
	if err := b.RestoreSnapshot(ctx, shared); err != nil {
		t.Fatal(err)
	}
	if state := b.States["wlan0"]; state.Status != backend.ConnectionConnected || state.SSID != "Shared" {
		t.Fatalf("shared restore state = %+v", state)
	}

	b = New()
	b.States["z"] = backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "Z"}
	b.States["a"] = backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "A"}
	snapshot, err = b.Snapshot(ctx)
	if err != nil || snapshot.State.SSID != "A" {
		t.Fatalf("deterministic first state = %+v, %v", snapshot.State, err)
	}
	sentinel := errors.New("logs failed")
	b.Fail("Logs", sentinel)
	if _, err := b.Logs(ctx); !errors.Is(err, sentinel) {
		t.Fatalf("Logs error = %v", err)
	}
}
