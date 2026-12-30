package fake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/diag"
)

func TestFakeAuthenticateDeterministicSecurityScenarios(t *testing.T) {
	tests := []struct {
		name        string
		security    backend.Security
		credentials backend.Credentials
	}{
		{name: "open", security: backend.SecurityOpen, credentials: backend.Credentials{Security: backend.SecurityOpen}},
		{name: "WEP", security: backend.SecurityWEP, credentials: backend.Credentials{Security: backend.SecurityWEP, Secret: backend.NewSecret("abcde")}},
		{name: "WPA2", security: backend.SecurityWPA2, credentials: backend.Credentials{Security: backend.SecurityWPA2, Secret: backend.NewSecret("password123")}},
		{name: "WPA3", security: backend.SecurityWPA3, credentials: backend.Credentials{Security: backend.SecurityWPA3, Secret: backend.NewSecret("password123")}},
		{name: "mixed", security: backend.SecurityMixed, credentials: backend.Credentials{Security: backend.SecurityMixed, Secret: backend.NewSecret("password123")}},
		{name: "enterprise PEAP", security: backend.SecurityEnterprise, credentials: backend.Credentials{Security: backend.SecurityEnterprise, Secret: backend.NewSecret("enterprise-password"), Identity: "[EMAIL_6d409713]", EAPMethod: "PEAP"}},
		{name: "enterprise TLS", security: backend.SecurityEnterprise, credentials: backend.Credentials{Security: backend.SecurityEnterprise, Identity: "[EMAIL_a2793c1e]", EAPMethod: "TLS", ClientCert: "/fake/client.pem", PrivateKey: "/fake/private.pem"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			newScenario := func() *Backend {
				b := New()
				b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
				return b
			}
			b := newScenario()
			request := backend.ConnectRequest{
				Interface: "wlan0", Network: backend.Network{SSID: "Example Net", Security: string(test.security), SignalDBM: -47, SignalKnown: true},
				Credentials: test.credentials, SaveProfile: true,
			}
			if err := b.Authenticate(context.Background(), request); err != nil {
				t.Fatal(err)
			}
			state, err := b.Status(context.Background(), "wlan0")
			if err != nil || state.Status != backend.ConnectionConnected || state.SSID != "Example Net" || state.IPv4 != "192.0.2.10" || state.Gateway != "192.0.2.1" || state.SignalDBM != -47 || !state.SignalKnown {
				t.Fatalf("state = %+v, %v", state, err)
			}
			profiles, err := b.ListProfiles(context.Background())
			if err != nil || len(profiles) != 1 || profiles[0].ID != "profile-1" || profiles[0].Security != test.security || !profiles[0].Managed {
				t.Fatalf("profiles = %+v, %v", profiles, err)
			}

			// A fresh fake given the same scenario produces exactly the same
			// public state, identifiers, timestamps and call sequence.
			other := newScenario()
			if err := other.Authenticate(context.Background(), request); err != nil {
				t.Fatal(err)
			}
			otherState, _ := other.Status(context.Background(), "wlan0")
			otherProfiles, _ := other.ListProfiles(context.Background())
			if !reflect.DeepEqual(state, otherState) || !reflect.DeepEqual(profiles, otherProfiles) || !reflect.DeepEqual(b.RecordedCalls(), other.RecordedCalls()) {
				t.Fatal("identical scenarios were not deterministic")
			}
		})
	}
}

func TestFakeAuthenticateRejectsInvalidCredentialsWithoutMutation(t *testing.T) {
	tests := []struct {
		name        string
		credentials backend.Credentials
		wantCode    string
	}{
		{name: "short WPA", credentials: backend.Credentials{Security: backend.SecurityWPA2, Secret: backend.NewSecret("short")}, wantCode: "WPA-TUI-E007"},
		{name: "invalid WEP", credentials: backend.Credentials{Security: backend.SecurityWEP, Secret: backend.NewSecret("invalid")}, wantCode: "WPA-TUI-E006"},
		{name: "unsupported", credentials: backend.Credentials{Security: backend.Security("unknown")}, wantCode: "WPA-TUI-E018"},
		{name: "enterprise identity", credentials: backend.Credentials{Security: backend.SecurityEnterprise, EAPMethod: "PEAP", Secret: backend.NewSecret("password")}, wantCode: "WPA-TUI-E006"},
		{name: "enterprise password", credentials: backend.Credentials{Security: backend.SecurityEnterprise, Identity: "[EMAIL_38fccda0]", EAPMethod: "PEAP"}, wantCode: "WPA-TUI-E006"},
		{name: "enterprise certificates", credentials: backend.Credentials{Security: backend.SecurityEnterprise, Identity: "[EMAIL_38fccda0]", EAPMethod: "TLS"}, wantCode: "WPA-TUI-E006"},
		{name: "enterprise method", credentials: backend.Credentials{Security: backend.SecurityEnterprise, Identity: "[EMAIL_38fccda0]", EAPMethod: "FAST"}, wantCode: "WPA-TUI-E018"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b := New()
			before := backend.ConnectionState{Status: backend.ConnectionDisconnected}
			b.States["wlan0"] = before
			err := b.Authenticate(context.Background(), backend.ConnectRequest{Interface: "wlan0", Network: backend.Network{SSID: "Example"}, Credentials: test.credentials, SaveProfile: true})
			if backend.ErrorCode(err) != test.wantCode {
				t.Fatalf("error = %v, want %s", err, test.wantCode)
			}
			after, _ := b.Status(context.Background(), "wlan0")
			if !reflect.DeepEqual(before, after) || len(b.ProfilesValue) != 0 {
				t.Fatalf("failed authentication mutated state: before=%+v after=%+v profiles=%+v", before, after, b.ProfilesValue)
			}
		})
	}
}

func TestFakeInjectedFailureAtEveryConnectionStage(t *testing.T) {
	ctx := context.Background()
	sentinel := errors.New("synthetic stage failure")
	request := backend.ConnectRequest{Interface: "wlan0", Network: backend.Network{SSID: "Example", Security: "Open"}}
	tests := []struct {
		method string
		call   func(*Backend) error
	}{
		{method: "Preflight", call: func(b *Backend) error { _, err := b.Preflight(ctx, "wlan0"); return err }},
		{method: "Prepare", call: func(b *Backend) error { return b.Prepare(ctx, "wlan0") }},
		{method: "Authenticate", call: func(b *Backend) error { return b.Authenticate(ctx, request) }},
		{method: "ConfigureAddress", call: func(b *Backend) error { return b.ConfigureAddress(ctx, request) }},
		{method: "Resolve", call: func(b *Backend) error { return b.Resolve(ctx, "wlan0") }},
		{method: "Verify", call: func(b *Backend) error { _, err := b.Verify(ctx, backend.VerifyOptions{Interface: "wlan0"}); return err }},
		{method: "Disconnect", call: func(b *Backend) error { return b.Disconnect(ctx, "wlan0") }},
	}
	for _, test := range tests {
		t.Run(test.method, func(t *testing.T) {
			b := New()
			b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
			b.States["wlan0"] = backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "Before", IPv4: "192.0.2.2", Gateway: "192.0.2.1", DNS: []string{"192.0.2.1"}}
			before := b.States["wlan0"]
			b.Fail(test.method, sentinel)
			if err := test.call(b); !errors.Is(err, sentinel) {
				t.Fatalf("error = %v, want injected sentinel", err)
			}
			if after := b.States["wlan0"]; !reflect.DeepEqual(before, after) {
				t.Fatalf("failed stage mutated state: before=%+v after=%+v", before, after)
			}
		})
	}
}

func TestFakeMethodSpecificErrorsTakePrecedence(t *testing.T) {
	b := New()
	generic := errors.New("generic")
	specific := errors.New("specific")
	b.Fail("Scan", generic)
	b.Fail("Scan:wlan0", specific)
	if _, err := b.Scan(context.Background(), "wlan0"); !errors.Is(err, specific) {
		t.Fatalf("specific error = %v", err)
	}
	if _, err := b.Scan(context.Background(), "wlan1"); !errors.Is(err, generic) {
		t.Fatalf("generic error = %v", err)
	}
	b.Fail("Scan:wlan0", nil)
	if _, err := b.Scan(context.Background(), "wlan0"); !errors.Is(err, generic) {
		t.Fatalf("cleared specific error did not reveal generic: %v", err)
	}
}

func TestFakeConnectionStageCancellation(t *testing.T) {
	request := backend.ConnectRequest{Interface: "wlan0", Network: backend.Network{SSID: "New", Security: "Open"}}
	tests := []struct {
		method string
		call   func(context.Context, *Backend) error
	}{
		{method: "Preflight", call: func(ctx context.Context, b *Backend) error { _, err := b.Preflight(ctx, "wlan0"); return err }},
		{method: "Prepare", call: func(ctx context.Context, b *Backend) error { return b.Prepare(ctx, "wlan0") }},
		{method: "Authenticate", call: func(ctx context.Context, b *Backend) error { return b.Authenticate(ctx, request) }},
		{method: "ConfigureAddress", call: func(ctx context.Context, b *Backend) error { return b.ConfigureAddress(ctx, request) }},
		{method: "Resolve", call: func(ctx context.Context, b *Backend) error { return b.Resolve(ctx, "wlan0") }},
		{method: "Verify", call: func(ctx context.Context, b *Backend) error {
			_, err := b.Verify(ctx, backend.VerifyOptions{Interface: "wlan0"})
			return err
		}},
		{method: "Disconnect", call: func(ctx context.Context, b *Backend) error { return b.Disconnect(ctx, "wlan0") }},
		{method: "SaveProfile", call: func(ctx context.Context, b *Backend) error {
			return b.SaveProfile(ctx, backend.Profile{SSID: "New", Security: backend.SecurityOpen})
		}},
		{method: "SetRadio", call: func(ctx context.Context, b *Backend) error { return b.SetRadio(ctx, false) }},
		{method: "SetLink", call: func(ctx context.Context, b *Backend) error { return b.SetLink(ctx, "wlan0", false) }},
		{method: "ServiceControl", call: func(ctx context.Context, b *Backend) error {
			return b.ServiceControl(ctx, "dhcpcd", backend.ServiceStop)
		}},
		{method: "RestoreSnapshot", call: func(ctx context.Context, b *Backend) error {
			return b.RestoreSnapshot(ctx, backend.Snapshot{ID: "other", State: backend.ConnectionState{Status: backend.ConnectionDisconnected}})
		}},
		{method: "ApplyRemedy", call: func(ctx context.Context, b *Backend) error { return b.ApplyRemedy(ctx, "E001", 0) }},
		{method: "Scan", call: func(ctx context.Context, b *Backend) error { _, err := b.Scan(ctx, "wlan0"); return err }},
	}
	for _, test := range tests {
		t.Run(test.method, func(t *testing.T) {
			b := New()
			b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
			b.ProfilesValue = []backend.Profile{{ID: "saved", SSID: "Saved", Security: backend.SecurityOpen}}
			b.States["wlan0"] = backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "Saved", IPv4: "192.0.2.2", Gateway: "192.0.2.1", DNS: []string{"192.0.2.1"}}
			b.RadioValue = backend.RadioSoftBlocked
			beforeState := b.States["wlan0"]
			b.SetDelay(test.method, 200*time.Millisecond)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
			defer cancel()
			started := time.Now()
			if err := test.call(ctx, b); !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("error = %v, want deadline", err)
			}
			if time.Since(started) > 150*time.Millisecond {
				t.Fatalf("cancellation took %s", time.Since(started))
			}
			if after := b.States["wlan0"]; !reflect.DeepEqual(beforeState, after) || b.RadioValue != backend.RadioSoftBlocked || !b.InterfacesValue[0].LinkUp || len(b.ProfilesValue) != 1 || b.ServiceStates["dhcpcd"] != backend.ServiceActive {
				t.Fatalf("canceled method mutated backend: state=%+v radio=%s link=%v profiles=%d dhcpcd=%s", after, b.RadioValue, b.InterfacesValue[0].LinkUp, len(b.ProfilesValue), b.ServiceStates["dhcpcd"])
			}
		})
	}
}

func TestFakeBackendHonorsAlreadyCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b := New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}
	if _, err := b.Scan(ctx, "wlan0"); !errors.Is(err, context.Canceled) {
		t.Fatalf("read with canceled context = %v", err)
	}
	if err := b.SetLink(ctx, "wlan0", false); !errors.Is(err, context.Canceled) {
		t.Fatalf("mutation with canceled context = %v", err)
	}
	if !b.InterfacesValue[0].LinkUp {
		t.Fatal("canceled mutation changed link state")
	}
}

func TestFakeWaitReadyMappingTimeoutAndCancellation(t *testing.T) {
	b := New()
	b.Ready["wpa_supplicant"] = true
	if err := b.WaitReady(context.Background(), "wpa_supplicant", "wlan0", time.Millisecond); err != nil {
		t.Fatal(err)
	}
	b.Ready["wpa_supplicant/wlan0"] = false
	if err := b.WaitReady(context.Background(), "wpa_supplicant", "wlan0", 10*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("specific not-ready mapping = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(5*time.Millisecond, cancel)
	if err := b.WaitReady(ctx, "wpa_supplicant", "wlan0", time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("WaitReady cancellation = %v", err)
	}
}

func TestFakeSnapshotRestoresEveryInterfaceAndField(t *testing.T) {
	ctx := context.Background()
	b := New()
	b.InterfacesValue = []backend.InterfaceInfo{{Name: "wlan0"}, {Name: "wlan1"}}
	original := map[string]backend.ConnectionState{
		"wlan0": {Status: backend.ConnectionConnected, SSID: "One", IPv4: "192.0.2.10", Gateway: "192.0.2.1", DNS: []string{"192.0.2.1"}, SignalDBM: -40, SignalKnown: true},
		"wlan1": {Status: backend.ConnectionNoInternet, SSID: "Two", IPv4: "198.51.100.10", Gateway: "198.51.100.1", DNS: []string{"198.51.100.1"}, SignalDBM: -80, SignalKnown: true},
	}
	b.States = cloneConnectionStates(original)
	b.SnapshotValue.Files = map[string][]byte{"/fake/wpa": []byte("before")}
	snapshot, err := b.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b.States["wlan0"] = backend.ConnectionState{Status: backend.ConnectionDisconnected}
	b.States["wlan1"] = backend.ConnectionState{Status: backend.ConnectionCaptivePortal, SSID: "Changed"}
	if err := b.RestoreSnapshot(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(b.States, original) {
		t.Fatalf("restored states = %+v, want %+v", b.States, original)
	}
	if _, ok, err := b.PendingSnapshot(ctx); err != nil || ok {
		t.Fatalf("pending after restore = %v, %v", ok, err)
	}
	second, err := b.Snapshot(ctx)
	if err != nil || second.ID != "snapshot-2" || second.CreatedAt != snapshot.CreatedAt {
		t.Fatalf("second snapshot = %+v, first=%+v err=%v", second, snapshot, err)
	}
}

func TestFakeScanAnnotationOutOfRangeAndTruncation(t *testing.T) {
	b := New()
	b.States["wlan0"] = backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "Visible"}
	b.ProfilesValue = []backend.Profile{{SSID: "Visible", Security: backend.SecurityOpen}, {SSID: "Saved only", Security: backend.SecurityOpen}}
	b.Scans["wlan0"] = backend.ScanResult{Networks: []backend.Network{{SSID: "Visible", RawSSID: "Visible", InRange: true}, {SSID: "Other", RawSSID: "Other", InRange: true}}}
	result, err := b.Scan(context.Background(), "wlan0")
	if err != nil || len(result.Networks) != 3 {
		t.Fatalf("scan = %+v, %v", result, err)
	}
	if !result.Networks[0].Connected || !result.Networks[0].Saved || !result.Networks[2].Saved || result.Networks[2].InRange {
		t.Fatalf("annotations = %+v", result.Networks)
	}

	many := New()
	many.ScanValue.Networks = make([]backend.Network, backend.MaxNetworks+10)
	for i := range many.ScanValue.Networks {
		many.ScanValue.Networks[i] = backend.Network{SSID: fmt.Sprintf("Net-%03d", i), RawSSID: fmt.Sprintf("Net-%03d", i), InRange: true}
	}
	result, err = many.Scan(context.Background(), "wlan0")
	if err != nil || len(result.Networks) != backend.MaxNetworks || !result.Truncated {
		t.Fatalf("truncated scan len=%d truncated=%v err=%v", len(result.Networks), result.Truncated, err)
	}
}

func TestFakeRemedyCatalogIndicesAndStateSemantics(t *testing.T) {
	ctx := context.Background()
	for _, spec := range diag.All() {
		for index := range spec.Remedies {
			b := New()
			b.ProfilesValue = []backend.Profile{{ID: "profile", SSID: "Saved", Security: backend.SecurityOpen}}
			b.PendingValue = &backend.Snapshot{ID: "pending", Pending: true}
			b.States["wlan0"] = backend.ConnectionState{Status: backend.ConnectionConnected}
			err := b.ApplyRemedy(ctx, spec.Code, index)
			if err != nil && backend.ErrorCode(err) != "WPA-TUI-E006" {
				t.Errorf("%s remedy %d returned unexpected error: %v", spec.Code, index, err)
			}
		}
		if len(spec.Remedies) != 0 {
			b := New()
			if err := b.ApplyRemedy(ctx, spec.Code, len(spec.Remedies)); backend.ErrorCode(err) != "WPA-TUI-E006" {
				t.Errorf("%s out-of-range remedy error = %v", spec.Code, err)
			}
		}
	}
	if err := New().ApplyRemedy(ctx, "E999", 0); backend.ErrorCode(err) != "WPA-TUI-E006" {
		t.Fatalf("unknown remedy code = %v", err)
	}

	b := New()
	b.RadioValue = backend.RadioSoftBlocked
	b.ServiceStates["wpa_supplicant"] = backend.ServiceInactive
	b.ServiceStates["dhcpcd"] = backend.ServiceInactive
	b.States["wlan0"] = backend.ConnectionState{}
	for _, remedy := range []struct {
		code  string
		index int
	}{{"E001", 0}, {"E005", 0}, {"E005", 1}, {"E009", 0}, {"E009", 1}, {"E009", 2}, {"E010", 0}, {"E011", 0}, {"E012", 0}} {
		if err := b.ApplyRemedy(ctx, remedy.code, remedy.index); err != nil {
			t.Fatalf("%s/%d: %v", remedy.code, remedy.index, err)
		}
	}
	if b.RadioValue != backend.RadioOn || b.ServiceStates["wpa_supplicant"] != backend.ServiceActive || b.ServiceStates["dhcpcd"] != backend.ServiceActive || b.States["wlan0"].IPv4 == "" || b.States["wlan0"].Gateway == "" || len(b.States["wlan0"].DNS) == 0 || b.VerificationValue.Status != backend.ConnectionConnected {
		t.Fatalf("remedy state = radio %s supplicant %s dhcpcd %s state %+v verification %+v", b.RadioValue, b.ServiceStates["wpa_supplicant"], b.ServiceStates["dhcpcd"], b.States["wlan0"], b.VerificationValue)
	}
	if err := b.ApplyRemedy(ctx, "E011", 1); backend.ErrorCode(err) != "WPA-TUI-E006" {
		t.Fatalf("alternative DNS without context = %v", err)
	}
}

func TestFakeBackendDoesNotLeakSecretsInCallsPreviewsLogsOrErrors(t *testing.T) {
	ctx := context.Background()
	const wifiSecret = "SI_SECRET_WIFI_Z7Q4M9XK"
	const keySecret = "SI_SECRET_KEY_P6V3N8QT"
	b := New()
	request := backend.ConnectRequest{
		Interface: "wlan0", Network: backend.Network{SSID: "Enterprise", Security: "Enterprise"}, SaveProfile: true,
		Credentials: backend.Credentials{
			Security: backend.SecurityEnterprise, Secret: backend.NewSecret(wifiSecret), Identity: "[EMAIL_38fccda0]", EAPMethod: "PEAP",
			PrivateKeySecret: backend.NewSecret(keySecret),
		},
	}
	if err := b.Authenticate(ctx, request); err != nil {
		t.Fatal(err)
	}
	profiles, err := b.ListProfiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := b.PreviewProfile(ctx, profiles[0])
	if err != nil {
		t.Fatal(err)
	}
	logs, _ := b.Logs(ctx)
	calls := b.RecordedCalls()
	callsJSON, _ := json.Marshal(calls)
	profilesJSON, _ := json.Marshal(profiles)
	previewJSON, _ := json.Marshal(preview)
	logsJSON, _ := json.Marshal(logs)
	visible := strings.Join([]string{
		string(callsJSON), string(profilesJSON), string(previewJSON), string(logsJSON),
		fmt.Sprintf("%#v", calls), fmt.Sprintf("%#v", profiles), fmt.Sprintf("%+v", preview),
	}, "\n")
	for _, secret := range []string{wifiSecret, keySecret} {
		if strings.Contains(visible, secret) {
			t.Fatalf("secret %q leaked in observable fake output: %s", secret, visible)
		}
	}
	if !strings.Contains(string(profilesJSON), backend.Redacted) || !strings.Contains(string(previewJSON), backend.Redacted) {
		t.Fatal("expected explicit redaction markers")
	}

	badSecret := "SI_SECRET_INVALID_M5K2W9QR"
	err = New().Authenticate(ctx, backend.ConnectRequest{Interface: "wlan0", Network: backend.Network{SSID: "Bad"}, Credentials: backend.Credentials{Security: backend.SecurityWPA2, Secret: backend.NewSecret(badSecret + strings.Repeat("x", 70))}})
	if err == nil {
		t.Fatal("invalid credential unexpectedly accepted")
	}
	var appErr *backend.Error
	if errors.As(err, &appErr) {
		visible = appErr.Error() + appErr.Presentation(true) + fmt.Sprintf("%+v", appErr)
	} else {
		visible = err.Error()
	}
	if strings.Contains(visible, badSecret) {
		t.Fatalf("validation error leaked secret: %s", visible)
	}
}
