package native

import (
	"context"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestDetectInitSystemPriorityAndControllerFallback(t *testing.T) {
	tests := []struct {
		name        string
		existing    map[string]bool
		controllers map[string]bool
		want        string
	}{
		{name: "runit directory", existing: map[string]bool{"/run/runit": true, "/run/systemd/system": true}, want: "runit"},
		{name: "systemd directory", existing: map[string]bool{"/run/systemd/system": true, "/run/openrc": true}, want: "systemd"},
		{name: "openrc directory", existing: map[string]bool{"/run/openrc": true}, want: "openrc"},
		{name: "sv fallback", controllers: map[string]bool{"sv": true, "systemctl": true}, want: "runit"},
		{name: "systemctl fallback", controllers: map[string]bool{"systemctl": true, "rc-service": true}, want: "systemd"},
		{name: "openrc fallback", controllers: map[string]bool{"rc-service": true}, want: "openrc"},
		{name: "unknown", want: "unknown"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := detectInitSystem(func(path string) bool { return test.existing[path] }, func(name string) (string, error) {
				if test.controllers[name] {
					return "/fake/" + name, nil
				}
				return "", errors.New("not found")
			})
			if got != test.want {
				t.Fatalf("detectInitSystem = %q, want %q", got, test.want)
			}
		})
	}
}

func TestToolResolverDetectionVersionsAndMissingMatrix(t *testing.T) {
	resolver := &ToolResolver{
		LookPath: func(name string) (string, error) {
			switch name {
			case "ip", "wpa_cli", "iw":
				return "/fake/" + name, nil
			default:
				return "", errors.New("not found")
			}
		},
		RunVersion: func(_ context.Context, path string) (string, error) {
			if strings.HasSuffix(path, "iw") {
				return "", errors.New("version failed")
			}
			return "version-" + filepath.Base(path), nil
		},
	}
	tools, missing := resolver.Detect(context.Background(), []string{"iw", "ip", "rfkill", "wpa_cli"})
	if fmt.Sprint(missing) != "[rfkill]" {
		t.Fatalf("missing = %v", missing)
	}
	if !tools["ip"].Present || tools["ip"].Version != "version-ip" || tools["ip"].Path != "/fake/ip" {
		t.Fatalf("ip info = %+v", tools["ip"])
	}
	if !tools["iw"].Present || tools["iw"].Version != "" {
		t.Fatalf("iw info = %+v", tools["iw"])
	}
	if tools["rfkill"].Present || tools["rfkill"].Path != "" {
		t.Fatalf("rfkill info = %+v", tools["rfkill"])
	}
}

func TestBackendDetectCapabilitiesAndReadOnlyMatrix(t *testing.T) {
	tests := []struct {
		name        string
		init        string
		uid         int
		present     map[string]bool
		wantMissing []string
		check       func(*testing.T, backend.Detection, backend.Capabilities)
	}{
		{
			name: "runit full", init: "runit", uid: 0,
			present: map[string]bool{"ip": true, "rfkill": true, "wpa_supplicant": true, "wpa_cli": true, "dhcpcd": true, "iw": true, "sv": true},
			check: func(t *testing.T, detection backend.Detection, capabilities backend.Capabilities) {
				if len(detection.Missing) != 0 || detection.Tools["sv"].Version != "version-sv" {
					t.Fatalf("detection = %+v", detection)
				}
				if !capabilities.Scan || !capabilities.WPA3 || !capabilities.Enterprise || !capabilities.IPv6 || !capabilities.RadioControl || !capabilities.ServiceControl {
					t.Fatalf("capabilities = %+v", capabilities)
				}
			},
		},
		{
			name: "wpa fallback and read only", init: "systemd", uid: 1000,
			present: map[string]bool{"ip": true, "wpa_cli": true, "systemctl": true}, wantMissing: []string{"dhcpcd", "iw", "rfkill", "wpa_supplicant"},
			check: func(t *testing.T, detection backend.Detection, capabilities backend.Capabilities) {
				if !detection.ReadOnly || !capabilities.Scan || capabilities.WPA3 || capabilities.RadioControl || capabilities.ServiceControl || !capabilities.IPv6 {
					t.Fatalf("detection=%+v capabilities=%+v", detection, capabilities)
				}
			},
		},
		{
			name: "openrc controller included", init: "openrc", uid: 0,
			present: map[string]bool{"ip": true, "rfkill": true, "wpa_supplicant": true, "wpa_cli": true, "rc-service": true}, wantMissing: []string{"dhcpcd", "iw"},
			check: func(t *testing.T, detection backend.Detection, capabilities backend.Capabilities) {
				if !detection.Tools["rc-service"].Present || !capabilities.ServiceControl || !capabilities.Scan {
					t.Fatalf("detection=%+v capabilities=%+v", detection, capabilities)
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
				if len(call.Argv) == 2 && call.Argv[1] == "--version" {
					return nativeResult("version-" + filepath.Base(call.Argv[0]) + "\nignored second line\n"), nil
				}
				return nativeResult(""), nil
			}}
			backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
			backendUnderTest.initSystem = test.init
			backendUnderTest.readOnly = test.uid != 0
			backendUnderTest.options.LookPath = func(name string) (string, error) {
				if test.present[name] {
					return "/fake/" + name, nil
				}
				return "", errors.New("not found")
			}
			detection, err := backendUnderTest.Detect(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprint(detection.Missing) != fmt.Sprint(test.wantMissing) {
				t.Fatalf("missing = %v, want %v", detection.Missing, test.wantMissing)
			}
			if detection.Backend != "native" || detection.InitSystem != test.init || detection.ControlPath != backendUnderTest.options.ControlDir {
				t.Fatalf("detection = %+v", detection)
			}
			test.check(t, detection, backendUnderTest.Capabilities())
		})
	}
}

func TestToolVersionBoundsOutputAndUsesStderr(t *testing.T) {
	runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
		if !equalNativeArgv(call.Argv, []string{"/fake/tool", "--version"}) || call.Timeout != 2*time.Second {
			t.Errorf("call = %+v", call)
		}
		return backend.CommandResult{Stderr: strings.Repeat("x", 300) + "\nsecond", ExitCode: 0}, nil
	}}
	version, err := toolVersion(context.Background(), runner, "/fake/tool")
	if err != nil || len(version) != 256 {
		t.Fatalf("version length=%d err=%v", len(version), err)
	}
}

func TestServiceManagerStatusAndControlArgvAcrossInitSystems(t *testing.T) {
	tests := []struct {
		init       string
		statusArgv []string
		startArgv  []string
		stopArgv   []string
		active     string
		inactive   string
	}{
		{init: "runit", statusArgv: []string{"sv", "status", "/fake/service/wpa_supplicant"}, startArgv: []string{"sv", "start", "/fake/service/wpa_supplicant"}, stopArgv: []string{"sv", "stop", "/fake/service/wpa_supplicant"}, active: "run: wpa_supplicant: (pid 1) 10s", inactive: "down: wpa_supplicant: 1s"},
		{init: "systemd", statusArgv: []string{"systemctl", "is-active", "wpa_supplicant"}, startArgv: []string{"systemctl", "start", "wpa_supplicant"}, stopArgv: []string{"systemctl", "stop", "wpa_supplicant"}, active: "active\n", inactive: "inactive\n"},
		{init: "openrc", statusArgv: []string{"rc-service", "wpa_supplicant", "status"}, startArgv: []string{"rc-service", "wpa_supplicant", "start"}, stopArgv: []string{"rc-service", "wpa_supplicant", "stop"}, active: "started\n", inactive: "stopped\n"},
	}
	for _, test := range tests {
		t.Run(test.init, func(t *testing.T) {
			var mu sync.Mutex
			active := false
			runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
				mu.Lock()
				defer mu.Unlock()
				switch {
				case equalNativeArgv(call.Argv, test.statusArgv):
					if active {
						return nativeResult(test.active), nil
					}
					return nativeResult(test.inactive), nil
				case equalNativeArgv(call.Argv, test.startArgv):
					active = true
					return nativeResult("OK"), nil
				case equalNativeArgv(call.Argv, test.stopArgv):
					active = false
					return nativeResult("OK"), nil
				default:
					return nativeErrorResult("unexpected argv", 99), nil
				}
			}}
			manager := NewServiceManager(test.init, runner)
			manager.ServiceDir = "/fake/service"
			state, err := manager.Status(context.Background(), "wpa_supplicant")
			if err != nil || state != backend.ServiceInactive {
				t.Fatalf("initial Status = %s, %v", state, err)
			}
			if err := manager.Start(context.Background(), "wpa_supplicant"); err != nil {
				t.Fatal(err)
			}
			calls := len(runner.Calls())
			if err := manager.Start(context.Background(), "wpa_supplicant"); err != nil {
				t.Fatalf("idempotent Start: %v", err)
			}
			if len(runner.Calls()) != calls+1 { // only the status poll
				t.Fatalf("idempotent Start executed control command: %+v", runner.Calls())
			}
			if err := manager.Stop(context.Background(), "wpa_supplicant"); err != nil {
				t.Fatal(err)
			}
			calls = len(runner.Calls())
			if err := manager.Stop(context.Background(), "wpa_supplicant"); err != nil {
				t.Fatal(err)
			}
			if len(runner.Calls()) != calls+1 {
				t.Fatal("idempotent Stop executed control command")
			}
			requireNativeCall(t, runner.Calls(), test.startArgv...)
			requireNativeCall(t, runner.Calls(), test.stopArgv...)
		})
	}
}

func TestServiceManagerFailuresAndInvalidInput(t *testing.T) {
	manager := NewServiceManager("unknown", &nativeTestRunner{})
	if _, err := manager.Status(context.Background(), "wpa_supplicant"); err == nil {
		t.Fatal("unknown init was accepted")
	}
	manager = NewServiceManager("runit", &nativeTestRunner{})
	for _, service := range []string{"", "../escape", "a/b", "a\x00b"} {
		if _, err := manager.Status(context.Background(), service); err == nil {
			t.Errorf("invalid service %q was accepted", service)
		}
	}
	if err := manager.Control(context.Background(), "wpa_supplicant", backend.ServiceAction("reload")); err == nil {
		t.Fatal("invalid action was accepted")
	}
	manager.Runner = nil
	if _, err := manager.Status(context.Background(), "wpa_supplicant"); backend.ErrorCode(err) != "WPA-TUI-E016" {
		t.Fatalf("nil runner error = %v", err)
	}

	runner := &nativeTestRunner{handler: func(nativeRunnerCall) (backend.CommandResult, error) {
		return nativeErrorResult("permission denied", 1), nil
	}}
	manager = NewRunitServiceManager(runner)
	manager.ServiceDir = t.TempDir()
	if err := manager.Restart(context.Background(), "wpa_supplicant"); err == nil || !strings.Contains(err.Error(), "WPA-TUI") {
		t.Fatalf("failed control error = %v", err)
	}
}

func TestServiceManagerWaitReadyRealSocketLeaseAndFalsePositive(t *testing.T) {
	t.Run("control socket", func(t *testing.T) {
		dir := t.TempDir()
		socketPath := filepath.Join(dir, "wlan0")
		listener, err := net.Listen("unix", socketPath)
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		runner := &nativeTestRunner{handler: func(nativeRunnerCall) (backend.CommandResult, error) {
			return nativeResult("run: wpa_supplicant"), nil
		}}
		manager := NewRunitServiceManager(runner)
		manager.ControlDir = dir
		manager.PollInterval = time.Millisecond
		if err := manager.WaitReady(context.Background(), "wpa_supplicant", "wlan0", 50*time.Millisecond); err != nil {
			t.Fatalf("real socket not ready: %v", err)
		}
		if err := manager.WaitReady(context.Background(), "wpa_supplicant", "missing", 10*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("missing socket error = %v", err)
		}
		writeNativeFixture(t, filepath.Join(dir, "regular"), "not a socket", 0o600)
		if err := manager.WaitReady(context.Background(), "wpa_supplicant", "regular", 10*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("regular file was a false positive: %v", err)
		}
	})

	t.Run("DHCP lease", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
			if len(call.Argv) > 1 && call.Argv[1] == "status" {
				return nativeResult("run: dhcpcd"), nil
			}
			if equalNativeArgv(call.Argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}) {
				return nativeResult(`[{"ifname":"wlan0","addr_info":[{"family":"inet","local":"192.0.2.10","prefixlen":24}]}]`), nil
			}
			return nativeErrorResult("unexpected", 1), nil
		}}
		manager := NewRunitServiceManager(runner)
		manager.PollInterval = time.Millisecond
		if err := manager.WaitReady(context.Background(), "dhcpcd", "wlan0", 30*time.Millisecond); err != nil {
			t.Fatalf("lease not ready: %v", err)
		}
	})

	t.Run("injected readiness cancellation and error", func(t *testing.T) {
		calls := 0
		manager := NewServiceManager("runit", &nativeTestRunner{}, func(context.Context, string, string) (bool, error) {
			calls++
			return calls >= 3, nil
		})
		manager.PollInterval = time.Millisecond
		if err := manager.WaitReady(context.Background(), "svc", "iface", 100*time.Millisecond); err != nil || calls != 3 {
			t.Fatalf("WaitReady err=%v calls=%d", err, calls)
		}
		sentinel := errors.New("readiness failed")
		manager.Ready = func(context.Context, string, string) (bool, error) { return false, sentinel }
		if err := manager.WaitReady(context.Background(), "svc", "iface", time.Second); !errors.Is(err, sentinel) {
			t.Fatalf("readiness error = %v", err)
		}
		manager.Ready = func(context.Context, string, string) (bool, error) { return false, nil }
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := manager.WaitReady(ctx, "svc", "iface", time.Second); !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation = %v", err)
		}
	})
}
