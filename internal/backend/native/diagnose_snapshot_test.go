package native

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestNativeSnapshotPendingRestoreAndValidationRollback(t *testing.T) {
	t.Run("round trip", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
			if equalNativeArgv(call.Argv, []string{"iw", "dev"}) {
				return nativeResult(""), nil
			}
			return nativeResult("OK"), nil
		}}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		writeNativeFixture(t, paths.WPA, "wpa-before\n", 0o600)
		writeNativeFixture(t, paths.DHCPCD, "dhcp-before\n", 0o600)
		writeNativeFixture(t, paths.Resolv, "nameserver 192.0.2.1\n", 0o600)
		snapshot, err := backendUnderTest.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.ID == "" || snapshot.CreatedAt.IsZero() || !snapshot.Pending || len(snapshot.Files) != 3 {
			t.Fatalf("snapshot = %+v", snapshot)
		}
		pending, ok, err := backendUnderTest.PendingSnapshot(context.Background())
		if err != nil || !ok || pending.ID != snapshot.ID || string(pending.Files[paths.WPA]) != "wpa-before\n" {
			t.Fatalf("pending = %+v, %v, %v", pending, ok, err)
		}
		writeNativeFixture(t, paths.WPA, "wpa-after\n", 0o600)
		writeNativeFixture(t, paths.DHCPCD, "dhcp-after\n", 0o600)
		writeNativeFixture(t, paths.Resolv, "nameserver 198.51.100.1\n", 0o600)
		writeNativeFixture(t, paths.Hostname, "created-after-snapshot\n", 0o600)
		if err := backendUnderTest.RestoreSnapshot(context.Background(), snapshot); err != nil {
			t.Fatal(err)
		}
		if got := readNativeFile(t, paths.WPA); got != "wpa-before\n" {
			t.Fatalf("restored WPA = %q", got)
		}
		if got := readNativeFile(t, paths.DHCPCD); got != "dhcp-before\n" {
			t.Fatalf("restored DHCP = %q", got)
		}
		if got := readNativeFile(t, paths.Resolv); got != "nameserver 192.0.2.1\n" {
			t.Fatalf("restored resolv = %q", got)
		}
		if _, err := os.Stat(paths.Hostname); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("file absent from snapshot was not removed: %v", err)
		}
		if _, ok, err := backendUnderTest.PendingSnapshot(context.Background()); err != nil || ok {
			t.Fatalf("pending after restore = %v, %v", ok, err)
		}
	})

	t.Run("validation failure rolls back every file", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
			argv := call.Argv
			switch {
			case equalNativeArgv(argv, []string{"iw", "dev"}):
				return nativeResult(""), nil
			case len(argv) > 0 && argv[0] == "dhcpcd" && len(argv) > 1 && argv[1] == "-t":
				return nativeErrorResult("invalid DHCP configuration", 1), nil
			default:
				return nativeResult("OK"), nil
			}
		}}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		writeNativeFixture(t, paths.WPA, "wpa-snapshot\n", 0o600)
		writeNativeFixture(t, paths.DHCPCD, "dhcp-snapshot\n", 0o600)
		snapshot, err := backendUnderTest.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		writeNativeFixture(t, paths.WPA, "wpa-current\n", 0o600)
		writeNativeFixture(t, paths.DHCPCD, "dhcp-current\n", 0o600)
		if err := backendUnderTest.RestoreSnapshot(context.Background(), snapshot); err == nil {
			t.Fatal("RestoreSnapshot unexpectedly succeeded")
		}
		if got := readNativeFile(t, paths.WPA); got != "wpa-current\n" {
			t.Fatalf("WPA rollback = %q", got)
		}
		if got := readNativeFile(t, paths.DHCPCD); got != "dhcp-current\n" {
			t.Fatalf("DHCP rollback = %q", got)
		}
		if _, ok, err := backendUnderTest.PendingSnapshot(context.Background()); err != nil || !ok {
			t.Fatalf("failed restore cleared pending snapshot: %v, %v", ok, err)
		}
	})
}

func TestNativeDiagnoseAndRemedyIndexSemantics(t *testing.T) {
	ctx := context.Background()
	t.Run("diagnose quick and full", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
		quick, err := backendUnderTest.Diagnose(ctx, true)
		if err != nil || len(quick) == 0 {
			t.Fatalf("quick = %+v, %v", quick, err)
		}
		full, err := backendUnderTest.Diagnose(ctx, false)
		if err != nil || len(full) == 0 {
			t.Fatalf("full = %+v, %v", full, err)
		}
		for _, check := range append(quick, full...) {
			if check.ID == "" || check.Title == "" || check.Layer == "" || check.Status == "" {
				t.Errorf("incomplete health check: %+v", check)
			}
		}
	})

	t.Run("unknown code and invalid indices do not mutate", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, services, locker, _ := newNativeTestBackend(t, runner)
		for _, test := range []struct {
			code  string
			index int
		}{{"E999", 0}, {"E005", -1}, {"E005", 99}} {
			requireErrorCode(t, backendUnderTest.ApplyRemedy(ctx, test.code, test.index), "WPA-TUI-E006")
		}
		if len(runner.Calls()) != 0 || len(services.controls) != 0 || locker.calls != 0 {
			t.Fatalf("invalid remedy caused mutation: calls=%d controls=%v locks=%d", len(runner.Calls()), services.controls, locker.calls)
		}
	})

	t.Run("radio remedy", func(t *testing.T) {
		blocked := true
		runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
			if equalNativeArgv(call.Argv, []string{"rfkill", "unblock", "wifi"}) {
				blocked = false
			}
			if blocked {
				return nativeResult("0: phy0: Wireless LAN\nSoft blocked: yes\nHard blocked: no\n"), nil
			}
			return nativeResult("0: phy0: Wireless LAN\nSoft blocked: no\nHard blocked: no\n"), nil
		}}
		backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
		if err := backendUnderTest.ApplyRemedy(ctx, "E001", 0); err != nil || blocked {
			t.Fatalf("radio remedy err=%v blocked=%v", err, blocked)
		}
	})

	for _, test := range []struct {
		name    string
		code    string
		index   int
		service string
		action  backend.ServiceAction
	}{
		{name: "supplicant start", code: "E005", index: 0, service: "wpa_supplicant", action: backend.ServiceStart},
		{name: "supplicant restart", code: "E005", index: 1, service: "wpa_supplicant", action: backend.ServiceRestart},
		{name: "DHCP restart", code: "E009", index: 1, service: "dhcpcd", action: backend.ServiceRestart},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
				argv := call.Argv
				switch {
				case equalNativeArgv(argv, []string{"iw", "dev"}):
					return nativeResult("Interface wlan0\n"), nil
				case equalNativeArgv(argv, []string{"ip", "-json", "address", "show"}):
					return nativeResult(nativeFixture(t, "ip-address.json")), nil
				default:
					return nativeResult("OK"), nil
				}
			}}
			backendUnderTest, services, _, _ := newNativeTestBackend(t, runner)
			services.states[test.service] = backend.ServiceInactive
			if err := backendUnderTest.ApplyRemedy(ctx, test.code, test.index); err != nil {
				t.Fatal(err)
			}
			wantControl := test.service + ":" + string(test.action)
			if len(services.controls) != 1 || services.controls[0] != wantControl {
				t.Fatalf("controls = %v, want %q", services.controls, wantControl)
			}
			if len(services.waits) != 1 || services.waits[0] != test.service+"/wlan0" {
				t.Fatalf("waits = %v", services.waits)
			}
		})
	}

	t.Run("restore latest configuration remedy", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		now := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
		backendUnderTest.config.Now = func() time.Time { return now }
		if err := backendUnderTest.config.Write(ctx, paths.WPA, []byte("version-1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
		if err := backendUnderTest.config.Write(ctx, paths.WPA, []byte("version-2\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
		if err := backendUnderTest.config.Write(ctx, paths.WPA, []byte("version-3\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := backendUnderTest.ApplyRemedy(ctx, "E006", 0); err != nil {
			t.Fatal(err)
		}
		if got := readNativeFile(t, paths.WPA); got != "version-2\n" {
			t.Fatalf("restored latest backup = %q", got)
		}
	})

	t.Run("verification remedy success and failure", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
			if equalNativeArgv(call.Argv, []string{"iw", "dev"}) {
				return nativeResult("Interface wlan0\n"), nil
			}
			if equalNativeArgv(call.Argv, []string{"ip", "-json", "address", "show"}) {
				return nativeResult(nativeFixture(t, "ip-address.json")), nil
			}
			return nativeResult("OK"), nil
		}}
		backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
		if err := backendUnderTest.ApplyRemedy(ctx, "E012", 0); err != nil {
			t.Fatal(err)
		}
		backendUnderTest.options.Verify = func(context.Context, backend.VerifyOptions) (backend.Verification, error) {
			return backend.Verification{Status: backend.ConnectionNoInternet, Message: "offline"}, nil
		}
		requireErrorCode(t, backendUnderTest.ApplyRemedy(ctx, "E012", 0), "WPA-TUI-E012")
	})

	t.Run("context dependent remedies fail explicitly", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
		for _, code := range []string{"E004", "E007", "E008", "E014", "E017"} {
			if err := backendUnderTest.ApplyRemedy(ctx, code, 0); backend.ErrorCode(err) == "" {
				t.Errorf("%s remedy unexpectedly succeeded", code)
			}
		}
	})
}

func TestNativeLogBufferBoundAndSecretRedaction(t *testing.T) {
	backendUnderTest := &Backend{}
	backendUnderTest.options.Now = func() time.Time { return time.Unix(1700000000, 0).UTC() }
	const secret = "SI_SECRET_LOG_P4X8M2VT"
	for i := 0; i < 505; i++ {
		backendUnderTest.addLog("info", fmt.Sprintf("entry-%d password=%s\x1b", i, secret))
	}
	logs, err := backendUnderTest.Logs(context.Background())
	if err != nil || len(logs) != 500 {
		t.Fatalf("logs len=%d err=%v", len(logs), err)
	}
	if !strings.Contains(logs[len(logs)-1].Message, "entry-504") || strings.Contains(logs[0].Message, "entry-0") {
		t.Fatalf("log retention is wrong: first=%q last=%q", logs[0].Message, logs[len(logs)-1].Message)
	}
	for _, entry := range logs {
		if strings.Contains(entry.Message, secret) || strings.Contains(entry.Message, "\x1b") || !strings.Contains(entry.Message, backend.Redacted) {
			t.Fatalf("unsafe log entry: %q", entry.Message)
		}
	}
	logs[0].Message = "caller mutation"
	fresh, _ := backendUnderTest.Logs(context.Background())
	if fresh[0].Message == "caller mutation" {
		t.Fatal("Logs exposed internal slice")
	}
}
