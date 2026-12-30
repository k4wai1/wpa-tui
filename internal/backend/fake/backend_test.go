package fake

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestFakeScanRadioAndReadOnly(t *testing.T) {
	b := New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
	b.ProfilesValue = []backend.Profile{{ID: "saved", SSID: "Saved only", Security: backend.SecurityOpen, Managed: true}}
	b.Scans["wlan0"] = backend.ScanResult{Networks: []backend.Network{{SSID: "Visible", RawSSID: "Visible", Security: "WPA2", SignalDBM: -40, InRange: true}}}
	b.States["wlan0"] = backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "Visible"}
	result, err := b.Scan(context.Background(), "wlan0")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Networks) != 2 || !result.Networks[0].Connected || !result.Networks[1].Saved || result.Networks[1].InRange {
		t.Fatalf("scan = %+v", result.Networks)
	}
	if err := b.SetRadio(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if state, _ := b.RadioState(context.Background()); state != backend.RadioSoftBlocked {
		t.Fatalf("radio = %q", state)
	}
	b.ReadOnlyValue = true
	if err := b.SetRadio(context.Background(), true); backend.ErrorCode(err) != "WPA-TUI-E015" {
		t.Fatalf("read-only error = %v", err)
	}
}

func TestFakeProfilesAndPreviewRedaction(t *testing.T) {
	b := New()
	ctx := context.Background()
	secret := "correct horse battery staple"
	first := backend.Profile{SSID: "One", Security: backend.SecurityWPA2, Secret: backend.NewSecret(secret), Priority: 1}
	second := backend.Profile{SSID: "Two", Security: backend.SecurityOpen, Priority: 2}
	if err := b.SaveProfile(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := b.SaveProfile(ctx, second); err != nil {
		t.Fatal(err)
	}
	profiles, err := b.ListProfiles(ctx)
	if err != nil || len(profiles) != 2 || profiles[0].SSID != "Two" {
		t.Fatalf("profiles = %+v, %v", profiles, err)
	}
	if err := b.ReorderProfiles(ctx, []string{profiles[1].ID, profiles[0].ID}); err != nil {
		t.Fatal(err)
	}
	preview, err := b.PreviewProfile(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(preview.Files[0].After+preview.Files[0].Diff, secret) || !strings.Contains(preview.Files[0].After, backend.Redacted) {
		t.Fatalf("unsafe preview = %+v", preview)
	}
	if err := b.DeleteProfile(ctx, "One"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.GetProfile(ctx, "One"); backend.ErrorCode(err) != "WPA-TUI-E008" {
		t.Fatalf("deleted profile error = %v", err)
	}
}

func TestFakeConnectionSnapshotAndServices(t *testing.T) {
	b := New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
	ctx := context.Background()
	request := backend.ConnectRequest{
		Interface: "wlan0", Network: backend.Network{SSID: "Cafe", Security: "WPA2"},
		Credentials: backend.Credentials{Security: backend.SecurityWPA2, Secret: backend.NewSecret("password123")}, SaveProfile: true,
	}
	if err := b.Prepare(ctx, "wlan0"); err != nil {
		t.Fatal(err)
	}
	if err := b.Authenticate(ctx, request); err != nil {
		t.Fatal(err)
	}
	if err := b.ConfigureAddress(ctx, request); err != nil {
		t.Fatal(err)
	}
	if err := b.Resolve(ctx, "wlan0"); err != nil {
		t.Fatal(err)
	}
	verification, err := b.Verify(ctx, backend.VerifyOptions{Interface: "wlan0", VerifyInternet: true})
	if err != nil || verification.Status != backend.ConnectionConnected {
		t.Fatalf("verification = %+v, %v", verification, err)
	}
	snapshot, err := b.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if pending, ok, err := b.PendingSnapshot(ctx); err != nil || !ok || pending.ID != snapshot.ID {
		t.Fatalf("pending = %+v, %v, %v", pending, ok, err)
	}
	if err := b.Disconnect(ctx, "wlan0"); err != nil {
		t.Fatal(err)
	}
	if err := b.RestoreSnapshot(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	if state, _ := b.Status(ctx, "wlan0"); state.Status != backend.ConnectionConnected {
		t.Fatalf("restored state = %+v", state)
	}
	if profiles, _ := b.ListProfiles(ctx); len(profiles) != 1 {
		t.Fatalf("disconnect/restore lost profiles: %+v", profiles)
	}
	if err := b.ServiceControl(ctx, "dhcpcd", backend.ServiceStop); err != nil {
		t.Fatal(err)
	}
	if state, _ := b.ServiceStatus(ctx, "dhcpcd"); state != backend.ServiceInactive {
		t.Fatalf("service = %q", state)
	}
}

func TestFakeDiagnoseQuickAndRemedyIndex(t *testing.T) {
	b := New()
	ctx := context.Background()
	quick, err := b.Diagnose(ctx, true)
	if err != nil || len(quick) != 6 {
		t.Fatalf("quick checks = %d, %v", len(quick), err)
	}
	full, err := b.Diagnose(ctx, false)
	if err != nil || len(full) != 10 {
		t.Fatalf("full checks = %d, %v", len(full), err)
	}
	for _, check := range append(quick, full...) {
		if check.Layer == "" || check.Layer != strings.Title(check.Layer) {
			t.Errorf("non-title-case layer %q", check.Layer)
		}
	}
	if err := b.ApplyRemedy(ctx, "E005", 1); err != nil {
		t.Fatalf("zero-based restart remedy: %v", err)
	}
	if err := b.ApplyRemedy(ctx, "E005", 2); backend.ErrorCode(err) != "WPA-TUI-E006" {
		t.Fatalf("invalid remedy index = %v", err)
	}
	if err := b.ApplyRemedy(ctx, "E017", 0); backend.ErrorCode(err) != "WPA-TUI-E006" {
		t.Fatalf("unsupported remedy pretended success: %v", err)
	}
}

func TestFakeErrorsDelaysAndCancellation(t *testing.T) {
	b := New()
	sentinel := errors.New("injected")
	b.Fail("Scan", sentinel)
	if _, err := b.Scan(context.Background(), "wlan0"); !errors.Is(err, sentinel) {
		t.Fatalf("injected error = %v", err)
	}
	b.Fail("Scan", nil)
	b.SetDelay("Scan", 200*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := b.Scan(ctx, "wlan0"); !errors.Is(err, context.Canceled) {
		t.Fatalf("delay cancellation = %v", err)
	}
}
