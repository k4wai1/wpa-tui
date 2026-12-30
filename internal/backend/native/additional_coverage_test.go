package native

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestNativePreflightDetectionConflictsAndControlReady(t *testing.T) {
	runner := &nativeTestRunner{}
	backendUnderTest, services, _, paths := newNativeTestBackend(t, runner)
	driverTarget := filepath.Join(paths.Root, "driver", "iwlwifi")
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
	services.states["NetworkManager"] = backend.ServiceActive
	services.states["iwd"] = backend.ServiceInactive
	services.states["connman"] = backend.ServiceActive
	runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
		argv := call.Argv
		switch {
		case len(argv) == 2 && argv[1] == "--version":
			return nativeResult("version\n"), nil
		case equalNativeArgv(argv, []string{"iw", "dev"}):
			return nativeResult("Interface wlan0\n"), nil
		case equalNativeArgv(argv, []string{"ip", "-json", "address", "show"}):
			return nativeResult(nativeFixture(t, "ip-address.json")), nil
		case equalNativeArgv(argv, []string{"rfkill", "list"}):
			return nativeResult(nativeFixture(t, "rfkill-list.txt")), nil
		case equalNativeArgv(argv, []string{"wpa_cli", "-p", paths.Control, "-i", "wlan0", "status"}):
			return nativeResult("wpa_state=DISCONNECTED\n"), nil
		default:
			return nativeErrorResult("unexpected "+strings.Join(argv, " "), 1), nil
		}
	}
	result, err := backendUnderTest.Preflight(context.Background(), "wlan0")
	if err != nil {
		t.Fatal(err)
	}
	if !result.Root || !result.Interface || !result.Driver || result.Radio != backend.RadioOn || !result.Supplicant || !result.ControlReady || len(result.MissingTools) != 0 {
		t.Fatalf("preflight = %+v", result)
	}
	if len(result.Conflicts) != 2 || result.Conflicts[0] != "NetworkManager" || result.Conflicts[1] != "connman" {
		t.Fatalf("conflicts = %v", result.Conflicts)
	}

	missing, err := backendUnderTest.Preflight(context.Background(), "missing0")
	if err != nil || missing.Interface || missing.Driver {
		t.Fatalf("missing interface preflight = %+v, %v", missing, err)
	}
}

func TestNativeValidationBranchMatrix(t *testing.T) {
	validIPv4 := backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 24, Gateway: "192.0.2.1", DNS: []string{"192.0.2.1", "2001:db8::1"}, Domains: []string{"example.test", "lab_example.test"}, Routes: []backend.Route{{Destination: "203.0.113.0/24", Gateway: "192.0.2.254"}}}
	if err := validateIPv4(validIPv4); err != nil {
		t.Fatalf("valid IPv4: %v", err)
	}
	invalidIPv4 := []backend.IPv4Config{
		{Mode: backend.IPv4Mode("bad")},
		{Mode: backend.IPv4Manual, Address: "2001:db8::1", Prefix: 24},
		{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 33},
		{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 24, Gateway: "bad"},
		{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 24, Gateway: "2001:db8::1"},
		{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 24, DNS: []string{"bad"}},
		{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 24, Domains: []string{".bad.example"}},
		{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 24, Domains: []string{"bad.example."}},
		{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 24, Domains: []string{"bad..example"}},
		{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 24, Routes: []backend.Route{{Destination: "bad", Gateway: "192.0.2.1"}}},
		{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 24, Routes: []backend.Route{{Destination: "2001:db8::/64", Gateway: "192.0.2.1"}}},
		{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 24, Routes: []backend.Route{{Destination: "203.0.113.0/24", Gateway: "bad"}}},
	}
	for index, config := range invalidIPv4 {
		if err := validateIPv4(config); err == nil {
			t.Errorf("invalid IPv4 %d accepted: %+v", index, config)
		}
	}
	for _, mode := range []backend.IPv4Mode{"", backend.IPv4DHCP, backend.IPv4Disabled} {
		if err := validateIPv4(backend.IPv4Config{Mode: mode}); err != nil {
			t.Errorf("IPv4 mode %q: %v", mode, err)
		}
	}

	validIPv6 := backend.IPv6Config{Mode: backend.IPv6Manual, Address: "2001:db8::10", Prefix: 64, Gateway: "2001:db8::1", DNS: []string{"2001:db8::1", "192.0.2.1"}}
	if err := validateIPv6(validIPv6); err != nil {
		t.Fatalf("valid IPv6: %v", err)
	}
	invalidIPv6 := []backend.IPv6Config{
		{Mode: backend.IPv6Mode("bad")},
		{Mode: backend.IPv6Manual, Address: "192.0.2.10", Prefix: 64},
		{Mode: backend.IPv6Manual, Address: "bad", Prefix: 64},
		{Mode: backend.IPv6Manual, Address: "2001:db8::10", Prefix: 129},
		{Mode: backend.IPv6Manual, Address: "2001:db8::10", Prefix: 64, Gateway: "192.0.2.1"},
		{Mode: backend.IPv6Manual, Address: "2001:db8::10", Prefix: 64, Gateway: "bad"},
		{Mode: backend.IPv6Manual, Address: "2001:db8::10", Prefix: 64, DNS: []string{"bad"}},
	}
	for index, config := range invalidIPv6 {
		if err := validateIPv6(config); err == nil {
			t.Errorf("invalid IPv6 %d accepted: %+v", index, config)
		}
	}
	for _, mode := range []backend.IPv6Mode{"", backend.IPv6Auto, backend.IPv6LinkLocal, backend.IPv6Disabled} {
		if err := validateIPv6(backend.IPv6Config{Mode: mode}); err != nil {
			t.Errorf("IPv6 mode %q: %v", mode, err)
		}
	}
	for _, domain := range []string{"", ".example", "example.", "bad..example", "bad!.example", strings.Repeat("a", 254)} {
		if validDomain(domain) {
			t.Errorf("invalid domain %q accepted", domain)
		}
	}
}

func TestNativeDerivedPSKAndQuotingHelpers(t *testing.T) {
	// Independently calculated PBKDF2-HMAC-SHA1 test vector (4096 rounds,
	// 32 bytes), used to verify the wpa_supplicant passphrase derivation.
	const want = "92e7db04250a0934e1d9c254f75cc2706b263a476bda6d008b6aa03dff8e0a7b"
	if got := deriveWPAPSK("password", "Example Net"); got != want {
		t.Fatalf("deriveWPAPSK = %q, want %q", got, want)
	}
	profile := backend.Profile{SSID: "quote\"\\\n\t\x01", Security: backend.SecurityWPA2, Secret: backend.NewSecret("password")}
	rendered := string(renderWPABlock(profile))
	if !strings.Contains(rendered, `ssid="quote\"\\\x0a\x09\x01"`) {
		t.Fatalf("SSID was not safely quoted: %q", rendered)
	}
	blocks := parseWPABlocks([]byte(rendered))
	if len(blocks) != 1 || profileFromWPABlock(blocks[0]).SSID != profile.SSID {
		t.Fatalf("quoted SSID did not round trip: %+v", blocks)
	}
	if got := unquoteWPA("\"unterminated"); got != "\"unterminated" {
		t.Fatalf("unquoteWPA = %q", got)
	}
	if isHexString("") || isHexString("xyz") || !isHexString("0123456789abcdef") {
		t.Fatal("isHexString classification is wrong")
	}
	if ProfileIDFromSSID("Example") != profileIDFromSSID("Example") || ProfileIDFromSSID("Example") == ProfileIDFromSSID("Other") {
		t.Fatal("profile IDs are not stable and distinct")
	}
}

func TestNativeRemedyRenewReleaseReapplyAndRegenerate(t *testing.T) {
	ctx := context.Background()
	newRemedyBackend := func(t *testing.T) (*Backend, *nativeTestRunner, nativeTestPaths) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
			argv := call.Argv
			switch {
			case equalNativeArgv(argv, []string{"iw", "dev"}):
				return nativeResult("Interface wlan0\n"), nil
			case equalNativeArgv(argv, []string{"ip", "-json", "address", "show"}):
				return nativeResult(nativeFixture(t, "ip-address.json")), nil
			case equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}):
				return nativeResult(nativeFixture(t, "ip-address.json")), nil
			case equalNativeArgv(argv, []string{"ip", "-json", "route", "show", "default"}):
				return nativeResult(`[{"dst":"default","gateway":"192.0.2.1"}]`), nil
			case len(argv) == 6 && argv[0] == "wpa_cli" && argv[5] == "status":
				return nativeResult("wpa_state=COMPLETED\nssid=Example\n"), nil
			default:
				return nativeResult("OK"), nil
			}
		}
		return backendUnderTest, runner, paths
	}
	for _, test := range []struct {
		code  string
		index int
		call  string
	}{{"E009", 0, ""}, {"E009", 2, "dhcpcd -k wlan0"}, {"E010", 0, ""}, {"E011", 0, ""}} {
		t.Run(fmt.Sprintf("%s/%d", test.code, test.index), func(t *testing.T) {
			backendUnderTest, runner, _ := newRemedyBackend(t)
			if err := backendUnderTest.ApplyRemedy(ctx, test.code, test.index); err != nil {
				t.Fatal(err)
			}
			if test.call != "" {
				requireNativeCall(t, runner.Calls(), "dhcpcd", "-k", "wlan0")
			}
		})
	}

	t.Run("regenerate managed profiles", func(t *testing.T) {
		backendUnderTest, _, _ := newRemedyBackend(t)
		if err := backendUnderTest.SaveProfile(ctx, backend.Profile{SSID: "Managed", Security: backend.SecurityOpen}); err != nil {
			t.Fatal(err)
		}
		if err := backendUnderTest.ApplyRemedy(ctx, "E006", 1); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("regenerate requires managed profile", func(t *testing.T) {
		backendUnderTest, _, _ := newRemedyBackend(t)
		requireErrorCode(t, backendUnderTest.ApplyRemedy(ctx, "E006", 1), "WPA-TUI-E006")
	})
	t.Run("restore requires backup", func(t *testing.T) {
		backendUnderTest, _, _ := newRemedyBackend(t)
		requireErrorCode(t, backendUnderTest.ApplyRemedy(ctx, "E006", 0), "WPA-TUI-E006")
	})
	t.Run("DNS alternative requires context", func(t *testing.T) {
		backendUnderTest, _, _ := newRemedyBackend(t)
		requireErrorCode(t, backendUnderTest.ApplyRemedy(ctx, "E011", 1), "WPA-TUI-E006")
	})
	t.Run("first interface required", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
			if equalNativeArgv(call.Argv, []string{"iw", "dev"}) {
				return nativeResult(""), nil
			}
			return nativeResult("OK"), nil
		}}
		backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
		requireErrorCode(t, backendUnderTest.ApplyRemedy(ctx, "E012", 0), "WPA-TUI-E003")
	})
}

func TestNativeHelperAliasesErrorsAndPureCleanup(t *testing.T) {
	options := Options{InitSystem: "unknown", ProcDir: t.TempDir(), EffectiveUID: func() int { return 0 }, PathExists: func(string) bool { return false }, LookPath: func(name string) (string, error) { return "", errors.New("not found") }, Now: func() time.Time { return time.Unix(1700000000, 0).UTC() }}
	if New(&nativeTestRunner{}, options) == nil || NewRunner(10) == nil || NewLocker(t.TempDir()) == nil || NewBackend(&nativeTestRunner{}, options) == nil {
		t.Fatal("constructor alias returned nil")
	}
	// Do not call the default resolver or backend: those would inspect the host.
	if NewToolResolver() == nil || NewSystemdServiceManager(&nativeTestRunner{}).InitSystem != "systemd" || NewOpenRCServiceManager(&nativeTestRunner{}).InitSystem != "openrc" {
		t.Fatal("constructor defaults are wrong")
	}
	temporary := filepath.Join(t.TempDir(), "present")
	writeNativeFixture(t, temporary, "ok", 0o600)
	if !defaultPathExists(temporary) || defaultPathExists(temporary+"-missing") {
		t.Fatal("defaultPathExists returned wrong result")
	}
	if !processAlive(os.Getpid()) || processAlive(-1) {
		t.Fatal("processAlive returned wrong result")
	}

	store := NewConfigStore(t.TempDir())
	path := filepath.Join(t.TempDir(), "config")
	writeNativeFixture(t, path, "contents", 0o600)
	if data, err := store.Read(path); err != nil || string(data) != "contents" {
		t.Fatalf("Read = %q, %v", data, err)
	}
	if _, err := store.Read(path + "-missing"); err == nil {
		t.Fatal("Read missing file succeeded")
	}
	if preview, err := store.Preview(path+"-missing", []byte("new")); err != nil || preview.Before != "" || preview.After != "new" {
		t.Fatalf("Preview missing = %+v, %v", preview, err)
	}
	if err := store.ApplyAtomic(context.Background(), "", nil, 0o600, nil); err == nil {
		t.Fatal("empty config path was accepted")
	}
	if _, err := store.Backup(path + "-missing"); err == nil {
		t.Fatal("Backup missing file succeeded")
	}

	sentinel := errors.New("sentinel")
	if err := commandError(backend.CommandResult{}, sentinel, "action"); backend.ErrorCode(err) != "WPA-TUI-E016" {
		t.Fatalf("commandError sentinel = %v", err)
	}
	if err := commandError(backend.CommandResult{}, context.Canceled, "action"); !errors.Is(err, context.Canceled) {
		t.Fatalf("commandError cancellation = %v", err)
	}
	appErr := backend.NewError("E006", "existing", "cause", "action", "")
	if err := commandError(backend.CommandResult{}, appErr, "action"); err != appErr {
		t.Fatalf("commandError replaced application error: %v", err)
	}
	if err := commandError(backend.CommandResult{TimedOut: true}, nil, "action"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("commandError timeout = %v", err)
	}
	const secret = "SI_SECRET_SANITIZE_M8V3Q6ZT"
	technical := sanitizeTechnical("password=" + secret + "\x1b" + strings.Repeat("x", 5000))
	if strings.Contains(technical, secret) || strings.Contains(technical, "\x1b") || len(technical) > 4099 {
		t.Fatalf("unsafe technical sanitization length=%d", len(technical))
	}

	input := "before\n# >>> wpa-tui managed: wlan0 >>>\nsecret\n# <<< wpa-tui managed: wlan0 <<<\nafter\n"
	if got := string(removeDHCPCDMarkerBlocks([]byte(input))); got != "before\nafter\n" {
		t.Fatalf("removeDHCPCDMarkerBlocks = %q", got)
	}
}

func TestNativeBackendTimeoutFallbackAndLockError(t *testing.T) {
	runner := &nativeTestRunner{}
	backendUnderTest, _, locker, _ := newNativeTestBackend(t, runner)
	if backendUnderTest.Name() != "native" {
		t.Fatalf("Name = %q", backendUnderTest.Name())
	}
	backendUnderTest.options.CommandTimeout = 0
	if got := backendUnderTest.timeout(0); got != DefaultCommandTimeout {
		t.Fatalf("timeout = %s", got)
	}
	if got := backendUnderTest.timeout(25 * time.Millisecond); got != 25*time.Millisecond {
		t.Fatalf("configured timeout = %s", got)
	}
	locker.err = errors.New("lock failed")
	if err := backendUnderTest.SetHostname(context.Background(), "host"); err == nil {
		t.Fatal("mutation ignored locker failure")
	}
}
