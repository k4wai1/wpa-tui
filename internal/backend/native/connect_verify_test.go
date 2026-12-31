package native

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestNativeAuthenticateArgvAssociationAndTemporaryCleanup(t *testing.T) {
	const secret = "SI_SECRET_CONNECT_K7V2Q9XM"
	t.Run("saved profile input never puts credentials in argv or logs", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
			argv := call.Argv
			switch {
			case argv[len(argv)-1] == "reconfigure" || len(argv) >= 2 && argv[len(argv)-2] == "select_network":
				return nativeResult("OK\n"), nil
			case argv[len(argv)-1] == "list_networks":
				return nativeResult("network id / ssid / bssid / flags\n0\tExample Net\t02:00:00:00:00:01\t[CURRENT]\n"), nil
			case argv[len(argv)-1] == "status":
				return nativeResult("wpa_state=COMPLETED\nssid=Example Net\n"), nil
			default:
				return nativeErrorResult("unexpected", 1), nil
			}
		}
		profile := &backend.Profile{SSID: "Example Net", Security: backend.SecurityWPA2, Secret: backend.NewSecret(secret)}
		request := backend.ConnectRequest{Interface: "wlan0", Profile: profile, Credentials: backend.Credentials{Security: backend.SecurityWPA2, Secret: backend.NewSecret(secret)}}
		if err := backendUnderTest.Authenticate(context.Background(), request); err != nil {
			t.Fatal(err)
		}
		requireNativeCall(t, runner.Calls(), "wpa_cli", "-p", paths.Control, "-i", "wlan0", "select_network", "0")
		for _, call := range runner.Calls() {
			if strings.Contains(strings.Join(call.Argv, " "), secret) {
				t.Fatalf("secret leaked in argv: %q", call.Argv)
			}
		}
		logs, _ := backendUnderTest.Logs(context.Background())
		for _, entry := range logs {
			if strings.Contains(entry.Message, secret) {
				t.Fatalf("secret leaked in log: %+v", entry)
			}
		}
	})

	t.Run("temporary profile is removed", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
			argv := call.Argv
			switch {
			case len(argv) > 0 && argv[0] == "wpa_supplicant":
				return nativeResult("OK"), nil
			case argv[len(argv)-1] == "reconfigure" || len(argv) >= 2 && argv[len(argv)-2] == "select_network":
				return nativeResult("OK\n"), nil
			case argv[len(argv)-1] == "list_networks":
				return nativeResult("0\tTemporary Net\t02:00:00:00:00:01\t\n"), nil
			case argv[len(argv)-1] == "status":
				return nativeResult("wpa_state=COMPLETED\nssid=Temporary Net\n"), nil
			default:
				return nativeResult("OK"), nil
			}
		}
		request := backend.ConnectRequest{
			Interface: "wlan0", Network: backend.Network{SSID: "Temporary Net", Security: "WPA3"},
			Credentials: backend.Credentials{Security: backend.SecurityWPA3, Secret: backend.NewSecret(secret)},
		}
		if err := backendUnderTest.Authenticate(context.Background(), request); err != nil {
			t.Fatal(err)
		}
		configuration := readNativeFile(t, paths.WPA)
		if strings.Contains(configuration, "# wpa-tui:") || strings.Contains(configuration, secret) {
			t.Fatalf("temporary profile was not cleaned: %q", configuration)
		}
	})
}

func TestNativeAssociationTimeoutAndCancellation(t *testing.T) {
	t.Run("timeout", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(nativeRunnerCall) (backend.CommandResult, error) {
			return nativeResult("wpa_state=DISCONNECTED\n"), nil
		}}
		backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
		backendUnderTest.options.AuthTimeout = 20 * time.Millisecond
		err := backendUnderTest.waitForAssociation(context.Background(), []string{"wpa_cli", "-i", "wlan0"}, "Example")
		requireErrorCode(t, err, "WPA-TUI-E007")
	})
	t.Run("rejected credentials fail fast after handshake", func(t *testing.T) {
		calls := 0
		runner := &nativeTestRunner{handler: func(nativeRunnerCall) (backend.CommandResult, error) {
			calls++
			if calls == 1 {
				return nativeResult("wpa_state=4WAY_HANDSHAKE\nssid=Example\n"), nil
			}
			return nativeResult("wpa_state=DISCONNECTED\nssid=\n"), nil
		}}
		backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
		backendUnderTest.options.AuthTimeout = 5 * time.Second
		start := time.Now()
		err := backendUnderTest.waitForAssociation(context.Background(), []string{"wpa_cli", "-i", "wlan0"}, "Example")
		requireErrorCode(t, err, "WPA-TUI-E007")
		if calls != 2 || time.Since(start) > time.Second {
			t.Fatalf("wrong key was not rejected quickly: calls=%d elapsed=%s", calls, time.Since(start))
		}
	})
	t.Run("cancellation", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := backendUnderTest.waitForAssociation(ctx, []string{"wpa_cli"}, "Example")
		if !errors.Is(err, context.Canceled) || backend.ErrorCode(err) != "WPA-TUI-E017" {
			t.Fatalf("cancellation error = %v", err)
		}
	})
}

func TestNativePrepareUnblocksLinkAndStartsService(t *testing.T) {
	runner := &nativeTestRunner{}
	backendUnderTest, services, _, _ := newNativeTestBackend(t, runner)
	services.states["wpa_supplicant"] = backend.ServiceInactive
	radioSoft := true
	linkUp := false
	runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
		argv := call.Argv
		switch {
		case equalNativeArgv(argv, []string{"rfkill", "list"}):
			if radioSoft {
				return nativeResult("0: phy0: Wireless LAN\nSoft blocked: yes\nHard blocked: no\n"), nil
			}
			return nativeResult("0: phy0: Wireless LAN\nSoft blocked: no\nHard blocked: no\n"), nil
		case equalNativeArgv(argv, []string{"rfkill", "unblock", "wifi"}):
			radioSoft = false
			return nativeResult("OK"), nil
		case equalNativeArgv(argv, []string{"ip", "-json", "link", "show", "dev", "wlan0"}):
			if linkUp {
				return nativeResult(`[{"ifname":"wlan0","state":"UP","flags":["UP"]}]`), nil
			}
			return nativeResult(`[{"ifname":"wlan0","state":"DOWN","flags":[]}]`), nil
		case equalNativeArgv(argv, []string{"ip", "link", "set", "wlan0", "up"}):
			linkUp = true
			return nativeResult("OK"), nil
		default:
			return nativeErrorResult("unexpected", 1), nil
		}
	}
	if err := backendUnderTest.Prepare(context.Background(), "wlan0"); err != nil {
		t.Fatal(err)
	}
	if radioSoft || !linkUp {
		t.Fatalf("Prepare did not mutate simulated state: radioSoft=%v linkUp=%v", radioSoft, linkUp)
	}
	if len(services.controls) != 1 || services.controls[0] != "wpa_supplicant:start" || len(services.waits) != 1 || services.waits[0] != "wpa_supplicant/wlan0" {
		t.Fatalf("services controls=%v waits=%v", services.controls, services.waits)
	}
}

func TestNativeConfigureAddressStaticAndRollback(t *testing.T) {
	t.Run("static address", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		original := "# foreign\ninterface eth0\nstatic ip_address=198.51.100.2/24\n"
		writeNativeFixture(t, paths.DHCPCD, original, 0o640)
		hasAddress := false
		runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
			argv := call.Argv
			switch {
			case equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}):
				if hasAddress {
					return nativeResult(`[{"ifname":"wlan0","addr_info":[{"family":"inet","local":"192.0.2.10","prefixlen":24}]}]`), nil
				}
				return nativeResult(`[{"ifname":"wlan0","addr_info":[]}]`), nil
			case equalNativeArgv(argv, []string{"dhcpcd", "-n", "wlan0"}):
				hasAddress = true
				return nativeResult("OK"), nil
			default:
				return nativeResult("OK"), nil
			}
		}
		profile := &backend.Profile{
			IPv4: backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 24, Gateway: "192.0.2.1", DNS: []string{"192.0.2.1"}},
			IPv6: backend.IPv6Config{Mode: backend.IPv6Auto}, MTU: 1400, MAC: "02:00:00:00:00:02",
		}
		if err := backendUnderTest.ConfigureAddress(context.Background(), backend.ConnectRequest{Interface: "wlan0", Profile: profile}); err != nil {
			t.Fatal(err)
		}
		configuration := readNativeFile(t, paths.DHCPCD)
		if !strings.HasPrefix(configuration, original) || !strings.Contains(configuration, "static ip_address=192.0.2.10/24\n") {
			t.Fatalf("dhcpcd configuration = %q", configuration)
		}
		assertNativeFileMode(t, paths.DHCPCD, 0o640)
		requireNativeCall(t, runner.Calls(), "ip", "link", "set", "dev", "wlan0", "mtu", "1400")
		requireNativeCall(t, runner.Calls(), "ip", "link", "set", "dev", "wlan0", "address", "02:00:00:00:00:02")
		requireNativeCall(t, runner.Calls(), "dhcpcd", "-n", "wlan0")
	})

	t.Run("switching networks renews DHCP even when config is unchanged", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
		hasAddress := true
		oldAddress := `[{"ifname":"wlan0","addr_info":[{"family":"inet","local":"192.168.100.150","prefixlen":24}]}]`
		newAddress := `[{"ifname":"wlan0","addr_info":[{"family":"inet","local":"192.168.1.8","prefixlen":24}]}]`
		runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
			argv := call.Argv
			switch {
			case equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}):
				if hasAddress {
					return nativeResult(oldAddress), nil
				}
				return nativeResult(`[{"ifname":"wlan0","addr_info":[]}]`), nil
			case equalNativeArgv(argv, []string{"dhcpcd", "-k", "wlan0"}):
				hasAddress = false
				return nativeResult("OK"), nil
			case equalNativeArgv(argv, []string{"dhcpcd", "-n", "wlan0"}):
				hasAddress = true
				return nativeResult("OK"), nil
			case equalNativeArgv(argv, []string{"ip", "-json", "address", "show"}):
				if hasAddress {
					return nativeResult(oldAddress), nil
				}
				return nativeResult(newAddress), nil
			default:
				return nativeResult("OK"), nil
			}
		}
		profile := &backend.Profile{SSID: "Other", Security: backend.SecurityOpen, IPv4: backend.IPv4Config{Mode: backend.IPv4DHCP}, IPv6: backend.IPv6Config{Mode: backend.IPv6Auto}}
		if err := backendUnderTest.ConfigureAddress(context.Background(), backend.ConnectRequest{Interface: "wlan0", Profile: profile}); err != nil {
			t.Fatal(err)
		}
		calls := runner.Calls()
		requireNativeCall(t, calls, "dhcpcd", "-k", "wlan0")
		requireNativeCall(t, calls, "dhcpcd", "-n", "wlan0")
	})

	t.Run("DHCP failure restores original", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		original := "# original\n"
		writeNativeFixture(t, paths.DHCPCD, original, 0o600)
		runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
			argv := call.Argv
			if equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}) {
				return nativeResult(`[{"ifname":"wlan0","addr_info":[]}]`), nil
			}
			if equalNativeArgv(argv, []string{"dhcpcd", "-n", "wlan0"}) {
				return backend.CommandResult{ExitCode: -1, TimedOut: true}, context.DeadlineExceeded
			}
			return nativeResult("OK"), nil
		}
		profile := &backend.Profile{IPv4: backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 24, Gateway: "192.0.2.1"}}
		err := backendUnderTest.ConfigureAddress(context.Background(), backend.ConnectRequest{Interface: "wlan0", Profile: profile})
		requireErrorCode(t, err, "WPA-TUI-E009")
		if got := readNativeFile(t, paths.DHCPCD); got != original {
			t.Fatalf("rollback = %q", got)
		}
	})
}

func TestNativeDisconnectAndResolve(t *testing.T) {
	t.Run("disconnect releases association and lease", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
			argv := call.Argv
			switch {
			case len(argv) == 6 && argv[0] == "wpa_cli" && argv[5] == "status":
				return nativeResult("wpa_state=COMPLETED\nssid=Example\n"), nil
			case equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}):
				return nativeResult(nativeFixture(t, "ip-address.json")), nil
			case equalNativeArgv(argv, []string{"ip", "-json", "route", "show", "default"}):
				return nativeResult(`[{"dst":"default","gateway":"192.0.2.1"}]`), nil
			default:
				return nativeResult("OK"), nil
			}
		}
		if err := backendUnderTest.Disconnect(context.Background(), "wlan0"); err != nil {
			t.Fatal(err)
		}
		requireNativeCall(t, runner.Calls(), "wpa_cli", "-p", paths.Control, "-i", "wlan0", "disconnect")
		requireNativeCall(t, runner.Calls(), "dhcpcd", "-k", "wlan0")
	})

	for _, test := range []struct {
		name    string
		route   string
		resolv  string
		wantErr string
	}{
		{name: "success", route: `[{"dst":"default","gateway":"192.0.2.1"}]`, resolv: "nameserver 192.0.2.1\n"},
		{name: "no gateway", route: `[]`, resolv: "nameserver 192.0.2.1\n", wantErr: "WPA-TUI-E010"},
		{name: "no DNS", route: `[{"dst":"default","gateway":"192.0.2.1"}]`, resolv: "# empty\n", wantErr: "WPA-TUI-E011"},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &nativeTestRunner{}
			backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
			writeNativeFixture(t, paths.Resolv, test.resolv, 0o600)
			runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
				argv := call.Argv
				switch {
				case len(argv) == 6 && argv[0] == "wpa_cli" && argv[5] == "status":
					return nativeResult("wpa_state=COMPLETED\nssid=Example\n"), nil
				case equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}):
					return nativeResult(`[]`), nil
				case equalNativeArgv(argv, []string{"ip", "-json", "route", "show", "default"}):
					return nativeResult(test.route), nil
				default:
					return nativeErrorResult("unexpected", 1), nil
				}
			}
			err := backendUnderTest.Resolve(context.Background(), "wlan0")
			if test.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if test.wantErr != "" {
				requireErrorCode(t, err, test.wantErr)
			}
		})
	}

	t.Run("waits for delayed default route", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
		backendUnderTest.options.DHCPTimeout = 500 * time.Millisecond
		routeCalls := 0
		runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
			argv := call.Argv
			switch {
			case len(argv) == 6 && argv[0] == "wpa_cli" && argv[5] == "status":
				return nativeResult("wpa_state=COMPLETED\nssid=Example\n"), nil
			case equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}):
				return nativeResult(`[]`), nil
			case equalNativeArgv(argv, []string{"ip", "-json", "route", "show", "default"}):
				routeCalls++
				if routeCalls < 2 {
					return nativeResult(`[]`), nil
				}
				return nativeResult(`[{"dst":"default","gateway":"192.0.2.1"}]`), nil
			default:
				return nativeErrorResult("unexpected", 1), nil
			}
		}
		if err := backendUnderTest.Resolve(context.Background(), "wlan0"); err != nil {
			t.Fatal(err)
		}
		if routeCalls < 2 {
			t.Fatalf("Resolve did not poll for the default route: calls=%d", routeCalls)
		}
	})
}

func TestNativeHostnameReadSetIdempotenceAndRollback(t *testing.T) {
	t.Run("file and fallback", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(nativeRunnerCall) (backend.CommandResult, error) {
			return nativeResult("fallback-host\n"), nil
		}}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		writeNativeFixture(t, paths.Hostname, "file-host\n", 0o644)
		if hostname, err := backendUnderTest.Hostname(context.Background()); err != nil || hostname != "file-host" {
			t.Fatalf("Hostname = %q, %v", hostname, err)
		}
		if err := os.Remove(paths.Hostname); err != nil {
			t.Fatal(err)
		}
		if hostname, err := backendUnderTest.Hostname(context.Background()); err != nil || hostname != "fallback-host" {
			t.Fatalf("fallback Hostname = %q, %v", hostname, err)
		}
	})

	t.Run("systemd set and idempotence", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		backendUnderTest.initSystem = "systemd"
		writeNativeFixture(t, paths.Hostname, "old-host\n", 0o644)
		if err := backendUnderTest.SetHostname(context.Background(), "new-host"); err != nil {
			t.Fatal(err)
		}
		requireNativeCall(t, runner.Calls(), "hostnamectl", "set-hostname", "new-host")
		if got := readNativeFile(t, paths.Hostname); got != "new-host\n" {
			t.Fatalf("hostname file = %q", got)
		}
		assertNativeFileMode(t, paths.Hostname, 0o644)
		calls := len(runner.Calls())
		if err := backendUnderTest.SetHostname(context.Background(), "new-host"); err != nil {
			t.Fatal(err)
		}
		if len(runner.Calls()) != calls {
			t.Fatal("idempotent SetHostname executed a command")
		}
	})

	t.Run("command failure restores file", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
			if len(call.Argv) == 2 && call.Argv[0] == "hostname" {
				return nativeErrorResult("failed", 1), nil
			}
			return nativeResult("old-host\n"), nil
		}}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		writeNativeFixture(t, paths.Hostname, "old-host\n", 0o600)
		if err := backendUnderTest.SetHostname(context.Background(), "new-host"); err == nil {
			t.Fatal("SetHostname unexpectedly succeeded")
		}
		if got := readNativeFile(t, paths.Hostname); got != "old-host\n" {
			t.Fatalf("rollback = %q", got)
		}
	})
}

func TestNativeVerifyInjectedAndHermeticEarlyExits(t *testing.T) {
	t.Run("injected verifier receives options and cancellation", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
		sentinel := errors.New("verification canceled")
		called := false
		backendUnderTest.options.Verify = func(ctx context.Context, options backend.VerifyOptions) (backend.Verification, error) {
			called = true
			if options.Interface != "wlan0" || !options.VerifyInternet || options.DNSHost != "example.test" || options.HTTPURL != "https://example.test/check" || options.Timeout != time.Second {
				t.Errorf("options = %+v", options)
			}
			return backend.Verification{}, sentinel
		}
		_, err := backendUnderTest.Verify(context.Background(), backend.VerifyOptions{Interface: "wlan0", VerifyInternet: true, DNSHost: "example.test", HTTPURL: "https://example.test/check", Timeout: time.Second})
		if !called || !errors.Is(err, sentinel) {
			t.Fatalf("called=%v err=%v", called, err)
		}
	})

	for _, test := range []struct {
		name       string
		wpa        string
		route      string
		wantStatus backend.ConnectionStatus
	}{
		{name: "not associated", wpa: "wpa_state=DISCONNECTED\n", route: `[]`, wantStatus: backend.ConnectionDisconnected},
		{name: "no gateway", wpa: "wpa_state=COMPLETED\nssid=Example\n", route: `[]`, wantStatus: backend.ConnectionNoGateway},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &nativeTestRunner{}
			backendUnderTest, _, _, _ := newNativeTestBackend(t, runner)
			backendUnderTest.options.Verify = nil
			runner.handler = func(call nativeRunnerCall) (backend.CommandResult, error) {
				argv := call.Argv
				switch {
				case len(argv) == 6 && argv[0] == "wpa_cli" && argv[5] == "status":
					return nativeResult(test.wpa), nil
				case equalNativeArgv(argv, []string{"ip", "-json", "address", "show", "dev", "wlan0"}):
					return nativeResult(`[]`), nil
				case equalNativeArgv(argv, []string{"ip", "-json", "route", "show", "default"}):
					return nativeResult(test.route), nil
				default:
					return nativeErrorResult("unexpected network access", 99), nil
				}
			}
			verification, err := backendUnderTest.Verify(context.Background(), backend.VerifyOptions{Interface: "wlan0", VerifyInternet: true, Timeout: 20 * time.Millisecond})
			if err != nil || verification.Status != test.wantStatus {
				t.Fatalf("verification = %+v, %v", verification, err)
			}
		})
	}
}

func TestNativeVerificationURLSanitizationWithoutNetwork(t *testing.T) {
	backendUnderTest := &Backend{}
	if ok, portal, err := backendUnderTest.httpConnectivity(context.Background(), "://bad"); err == nil || ok || portal != "" {
		t.Fatalf("invalid URL = %v, %q, %v", ok, portal, err)
	}
	if backendUnderTest.gatewayReachable(context.Background(), "not-an-ip") {
		t.Fatal("invalid gateway was reachable")
	}
	base, _ := url.Parse("https://user:password@example.test/start#fragment")
	portal := safePortalURL(base, "/login?next=/home#secret")
	if portal != "https://example.test/login?next=/home" {
		t.Fatalf("safePortalURL = %q", portal)
	}
	if strings.Contains(portal, "password") || strings.Contains(portal, "secret") {
		t.Fatalf("portal leaked credentials or fragment: %q", portal)
	}
}

func TestProfileForRequestPropagatesHiddenWithoutProfile(t *testing.T) {
	request := backend.ConnectRequest{
		Network: backend.Network{SSID: "HiddenNet", Security: string(backend.SecurityWPA2)},
		Credentials: backend.Credentials{
			Security: backend.SecurityWPA2,
			Secret:   backend.NewSecret("valid-password"),
		},
		Hidden: true,
	}
	profile, credentials, err := profileForRequest(request)
	if err != nil {
		t.Fatal(err)
	}
	if !profile.Hidden {
		t.Fatal("hidden flag was not propagated to the temporary profile")
	}
	if profile.ID != ProfileIDFromSSID("HiddenNet") || !credentials.Secret.Set() {
		t.Fatalf("unexpected profile=%+v credentials=%+v", profile, credentials)
	}
}
