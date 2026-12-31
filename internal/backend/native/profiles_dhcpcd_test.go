package native

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestRenderWPAManagedSecurityRoundTripAndForeignBytes(t *testing.T) {
	const foreign = "# foreign comment\nnetwork={\n    ssid=\"Outside\"\n    key_mgmt=NONE\n    custom=value\n}\n"
	tests := []struct {
		name     string
		profile  backend.Profile
		security backend.Security
	}{
		{name: "open", profile: backend.Profile{SSID: "Open Net", Security: backend.SecurityOpen}, security: backend.SecurityOpen},
		{name: "WEP", profile: backend.Profile{SSID: "WEP Net", Security: backend.SecurityWEP, Secret: backend.NewSecret("abcde")}, security: backend.SecurityWEP},
		{name: "WPA", profile: backend.Profile{SSID: "WPA Net", Security: backend.SecurityWPA, Secret: backend.NewSecret(strings.Repeat("a", 64))}, security: backend.SecurityWPA},
		{name: "WPA2", profile: backend.Profile{SSID: "WPA2 Net", Security: backend.SecurityWPA2, Secret: backend.NewSecret(strings.Repeat("b", 64))}, security: backend.SecurityWPA2},
		{name: "WPA3", profile: backend.Profile{SSID: "WPA3 Net", Security: backend.SecurityWPA3, Secret: backend.NewSecret("password123")}, security: backend.SecurityWPA3},
		{name: "mixed", profile: backend.Profile{SSID: "Mixed Net", Security: backend.SecurityMixed, Secret: backend.NewSecret("password123")}, security: backend.SecurityMixed},
		{name: "enterprise", profile: backend.Profile{SSID: "Enterprise Net", Security: backend.SecurityEnterprise, Secret: backend.NewSecret("enterprise-password"), Identity: "user@example.test", AnonymousID: "anon@example.test", EAPMethod: "PEAP", CACert: "/fake/ca.pem", ClientCert: "/fake/client.pem", PrivateKey: "/fake/key.pem", PrivateKeySecret: backend.NewSecret("key-password")}, security: backend.SecurityEnterprise},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			profile := test.profile
			profile.Priority = 42
			profile.Hidden = true
			profile.BSSID = "02:00:00:00:00:01"
			profile.MAC = "02:00:00:00:00:02"
			updated, changed, err := renderWPAManaged([]byte(foreign), &profile)
			if err != nil || !changed {
				t.Fatalf("renderWPAManaged changed=%v err=%v", changed, err)
			}
			if !strings.HasPrefix(string(updated), foreign) {
				t.Fatal("foreign configuration bytes were not preserved")
			}
			blocks := parseWPABlocks(updated)
			if len(blocks) != 2 || !blocks[1].Managed {
				t.Fatalf("blocks = %+v", blocks)
			}
			roundTrip := profileFromWPABlock(blocks[1])
			if roundTrip.SSID != profile.SSID || roundTrip.Security != test.security || roundTrip.Priority != 42 || !roundTrip.Hidden || roundTrip.BSSID != profile.BSSID || roundTrip.MAC != profile.MAC {
				t.Fatalf("round trip = %+v", roundTrip)
			}
			if test.security == backend.SecurityEnterprise {
				if roundTrip.Identity != profile.Identity || roundTrip.AnonymousID != profile.AnonymousID || roundTrip.EAPMethod != "PEAP" || roundTrip.CACert != profile.CACert || roundTrip.ClientCert != profile.ClientCert || roundTrip.PrivateKey != profile.PrivateKey || roundTrip.Secret.Reveal() != profile.Secret.Reveal() || roundTrip.PrivateKeySecret.Reveal() != profile.PrivateKeySecret.Reveal() {
					t.Fatalf("enterprise round trip = %+v", roundTrip)
				}
			} else if roundTrip.Secret.Reveal() != profile.Secret.Reveal() {
				t.Fatalf("secret round trip changed for %s", test.name)
			}
			again, changed, err := renderWPAManaged(updated, &profile)
			if err != nil || changed || string(again) != string(updated) {
				t.Fatalf("render is not idempotent: changed=%v err=%v", changed, err)
			}
		})
	}
}

func TestProfileFromWPABlockInfersExternalSecurity(t *testing.T) {
	tests := []struct {
		name string
		body string
		want backend.Security
	}{
		{name: "psk without key_mgmt defaults to WPA2", body: "ssid=\"Diaz\"\n    psk=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", want: backend.SecurityWPA2},
		{name: "legacy proto WPA", body: "ssid=\"Old\"\n    proto=WPA\n    psk=\"password123\"", want: backend.SecurityWPA},
		{name: "explicit key_mgmt WPA-PSK RSN", body: "ssid=\"Managed\"\n    key_mgmt=WPA-PSK\n    proto=RSN\n    psk=\"password123\"", want: backend.SecurityWPA2},
		{name: "WEP key with key_mgmt NONE", body: "ssid=\"Wep\"\n    key_mgmt=NONE\n    wep_key0=\"abcde\"", want: backend.SecurityWEP},
		{name: "open key_mgmt NONE", body: "ssid=\"Open\"\n    key_mgmt=NONE", want: backend.SecurityOpen},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := []byte("network={\n    " + test.body + "\n}\n")
			blocks := parseWPABlocks(config)
			if len(blocks) != 1 {
				t.Fatalf("blocks = %d", len(blocks))
			}
			profile := profileFromWPABlock(blocks[0])
			if profile.Security != test.want {
				t.Fatalf("security = %q, want %q", profile.Security, test.want)
			}
		})
	}
}

func TestNativeSaveProfileAtomicMetadataPreviewAndRollback(t *testing.T) {
	ctx := context.Background()
	const secret = "SI_SECRET_PROFILE_U9K4V2XN"
	t.Run("save and redacted preview", func(t *testing.T) {
		runner := &nativeTestRunner{}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		profile := backend.Profile{SSID: "Saved Net", Security: backend.SecurityWPA3, Secret: backend.NewSecret(secret), Priority: 10, Autoconnect: true}
		preview, err := backendUnderTest.PreviewProfile(ctx, profile)
		if err != nil {
			t.Fatal(err)
		}
		if len(preview.Files) != 1 || strings.Contains(preview.Files[0].After+preview.Files[0].Diff, secret) || !strings.Contains(preview.Files[0].After, backend.Redacted) {
			t.Fatalf("unsafe preview = %+v", preview)
		}
		if _, err := os.Stat(paths.WPA); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("Preview wrote configuration: %v", err)
		}
		if err := backendUnderTest.SaveProfile(ctx, profile); err != nil {
			t.Fatal(err)
		}
		assertNativeFileMode(t, paths.WPA, 0o600)
		configuration := readNativeFile(t, paths.WPA)
		if !strings.Contains(configuration, secret) || !strings.Contains(configuration, "# wpa-tui:") {
			t.Fatalf("saved configuration = %q", configuration)
		}
		metadata := readNativeFile(t, paths.State+"/networks.json")
		if strings.Contains(metadata, secret) {
			t.Fatalf("metadata leaked secret: %s", metadata)
		}
		stored, err := backendUnderTest.GetProfile(ctx, profile.SSID)
		if err != nil || !stored.Managed || stored.Security != backend.SecurityWPA3 || stored.Secret.Reveal() != secret || stored.Priority != 10 {
			t.Fatalf("stored profile = %+v, err=%v", stored, err)
		}
		logs, _ := backendUnderTest.Logs(ctx)
		for _, entry := range logs {
			if strings.Contains(entry.Message, secret) {
				t.Fatalf("log leaked secret: %+v", entry)
			}
		}
		for _, call := range runner.Calls() {
			if strings.Contains(strings.Join(call.Argv, " "), secret) {
				t.Fatalf("argv leaked secret: %q", call.Argv)
			}
		}
	})

	t.Run("validation failure leaves original", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
			if len(call.Argv) > 0 && call.Argv[0] == "wpa_supplicant" {
				return nativeErrorResult("invalid", 1), nil
			}
			return nativeResult("OK"), nil
		}}
		backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
		original := "# keep me\nnetwork={\n    ssid=\"Outside\"\n    key_mgmt=NONE\n}\n"
		writeNativeFixture(t, paths.WPA, original, 0o600)
		err := backendUnderTest.SaveProfile(ctx, backend.Profile{SSID: "New", Security: backend.SecurityOpen})
		requireErrorCode(t, err, "WPA-TUI-E006")
		if got := readNativeFile(t, paths.WPA); got != original {
			t.Fatalf("validation failure changed original: %q", got)
		}
	})

	t.Run("apply failure restores configuration and metadata", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
			if len(call.Argv) >= 2 && call.Argv[0] == "wpa_cli" && call.Argv[len(call.Argv)-1] == "reconfigure" {
				return nativeErrorResult("reconfigure failed", 1), nil
			}
			return nativeResult("OK"), nil
		}}
		backendUnderTest, services, _, paths := newNativeTestBackend(t, runner)
		services.controlErr = errors.New("restart failed")
		original := "# external bytes\n"
		writeNativeFixture(t, paths.WPA, original, 0o600)
		err := backendUnderTest.SaveProfile(ctx, backend.Profile{SSID: "New", Security: backend.SecurityOpen})
		if err == nil {
			t.Fatal("SaveProfile unexpectedly succeeded")
		}
		if got := readNativeFile(t, paths.WPA); got != original {
			t.Fatalf("rollback configuration = %q", got)
		}
		profiles, listErr := backendUnderTest.ListProfiles(ctx)
		if listErr != nil || len(profiles) != 0 {
			t.Fatalf("rollback metadata left profiles: %+v, %v", profiles, listErr)
		}
	})
}

func TestNativeProfileDeleteReorderAndUnmanagedSafety(t *testing.T) {
	ctx := context.Background()
	runner := &nativeTestRunner{}
	backendUnderTest, _, _, paths := newNativeTestBackend(t, runner)
	external := "network={\n    ssid=\"Outside\"\n    key_mgmt=NONE\n}\n"
	writeNativeFixture(t, paths.WPA, external, 0o600)
	for _, ssid := range []string{"One", "Two"} {
		if err := backendUnderTest.SaveProfile(ctx, backend.Profile{SSID: ssid, Security: backend.SecurityOpen}); err != nil {
			t.Fatal(err)
		}
	}
	profiles, err := backendUnderTest.ListProfiles(ctx)
	if err != nil || len(profiles) != 3 {
		t.Fatalf("profiles = %+v, %v", profiles, err)
	}
	managed := make([]string, 0, 2)
	for _, profile := range profiles {
		if profile.Managed {
			managed = append(managed, profile.ID)
		}
	}
	if len(managed) != 2 {
		t.Fatalf("managed IDs = %v", managed)
	}
	before := readNativeFile(t, paths.WPA)
	if err := backendUnderTest.ReorderProfiles(ctx, []string{managed[0], managed[0], managed[1]}); err == nil {
		t.Fatal("duplicate/incomplete reorder was accepted")
	}
	if got := readNativeFile(t, paths.WPA); got != before {
		t.Fatal("invalid reorder changed configuration")
	}
	// The native implementation deliberately refuses to reorder unmanaged
	// blocks, so use a managed-only file for the successful ordering case.
	managedOnly := ""
	for _, profile := range profiles {
		if profile.Managed {
			blocks := parseWPABlocks([]byte(readNativeFile(t, paths.WPA)))
			for _, block := range blocks {
				if block.ID == profile.ID {
					managedOnly += readNativeFile(t, paths.WPA)[block.Start:block.End]
				}
			}
		}
	}
	writeNativeFixture(t, paths.WPA, managedOnly, 0o600)
	if err := backendUnderTest.ReorderProfiles(ctx, []string{managed[1], managed[0]}); err != nil {
		t.Fatal(err)
	}
	reordered, err := backendUnderTest.ListProfiles(ctx)
	if err != nil || len(reordered) != 2 || reordered[0].ID != managed[1] || reordered[0].Priority <= reordered[1].Priority {
		t.Fatalf("reordered = %+v, %v", reordered, err)
	}
	if err := backendUnderTest.DeleteProfile(ctx, managed[0]); err != nil {
		t.Fatal(err)
	}
	remaining, _ := backendUnderTest.ListProfiles(ctx)
	if len(remaining) != 1 || remaining[0].ID != managed[1] {
		t.Fatalf("remaining = %+v", remaining)
	}

	writeNativeFixture(t, paths.WPA, external, 0o600)
	externalProfile, err := backendUnderTest.GetProfile(ctx, "Outside")
	if err != nil || externalProfile.Managed {
		t.Fatalf("external profile = %+v, %v", externalProfile, err)
	}
	if err := backendUnderTest.DeleteProfile(ctx, externalProfile.ID); err == nil {
		t.Fatal("unmanaged profile was deleted")
	}
	if got := readNativeFile(t, paths.WPA); got != external {
		t.Fatal("unmanaged delete changed foreign bytes")
	}
}

func TestUpdateDHCPCDBlockPreservesForeignConfiguration(t *testing.T) {
	original := "# heading\r\ninterface eth0\r\nstatic ip_address=198.51.100.2/24\r\n" +
		"# >>> wpa-tui managed: wlan1 >>>\r\ninterface wlan1\r\nnoipv6\r\n# <<< wpa-tui managed: wlan1 <<<\r\n" +
		"# >>> wpa-tui managed: wlan0 >>>\r\nold\r\n# <<< wpa-tui managed: wlan0 <<<\r\n# footer\r\n"
	profile := &backend.Profile{
		IPv4: backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.0.2.10", Prefix: 24, Gateway: "192.0.2.1", DNS: []string{"192.0.2.1", "198.51.100.1"}, Domains: []string{"example.test"}, Routes: []backend.Route{{Destination: "203.0.113.0/24", Gateway: "192.0.2.254"}}},
		IPv6: backend.IPv6Config{Mode: backend.IPv6Manual, Address: "2001:db8::10", Prefix: 64, Gateway: "2001:db8::1", DNS: []string{"2001:db8::1"}},
		MTU:  1400,
	}
	updated, err := updateDHCPCDBlock([]byte(original), "wlan0", profile)
	if err != nil {
		t.Fatal(err)
	}
	text := string(updated)
	for _, wanted := range []string{
		"# heading\r\ninterface eth0\r\nstatic ip_address=198.51.100.2/24\r\n",
		"# >>> wpa-tui managed: wlan1 >>>\r\ninterface wlan1\r\nnoipv6\r\n# <<< wpa-tui managed: wlan1 <<<\r\n",
		"# footer\r\n", "interface wlan0\n", "static ip_address=192.0.2.10/24\n",
		"static routers=192.0.2.1\n", "static domain_name_servers=192.0.2.1 198.51.100.1\n",
		"static domain_search=example.test\n", "static routes=203.0.113.0/24 192.0.2.254\n",
		"static ip6_address=2001:db8::10/64\n", "static ip6_routers=2001:db8::1\n",
		"static ip6_domain_name_servers=2001:db8::1\n",
	} {
		if !strings.Contains(text, wanted) {
			t.Errorf("updated dhcpcd config missing %q:\n%q", wanted, text)
		}
	}
	if strings.Contains(text, "\r\nold\r\n") || strings.Count(text, dhcpcdBegin("wlan0")) != 1 {
		t.Fatalf("old block was not replaced exactly once: %q", text)
	}
	removed, err := updateDHCPCDBlock(updated, "wlan0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(removed), dhcpcdBegin("wlan0")) || !strings.Contains(string(removed), dhcpcdBegin("wlan1")) {
		t.Fatalf("block removal damaged other interfaces: %q", removed)
	}

	for _, test := range []struct {
		name     string
		original string
		iface    string
	}{
		{name: "unterminated", original: dhcpcdBegin("wlan0") + "\ninterface wlan0\n", iface: "wlan0"},
		{name: "invalid interface", original: "", iface: "../wlan0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := updateDHCPCDBlock([]byte(test.original), test.iface, profile); err == nil {
				t.Fatal("invalid input was accepted")
			}
		})
	}
}

func TestDHCPCDModesAndMarkerHelpers(t *testing.T) {
	profile := &backend.Profile{IPv4: backend.IPv4Config{Mode: backend.IPv4Disabled}, IPv6: backend.IPv6Config{Mode: backend.IPv6Disabled}}
	updated, err := updateDHCPCDBlock(nil, "wlan0", profile)
	if err != nil || !strings.Contains(string(updated), "noipv4\n") || !strings.Contains(string(updated), "noipv6\n") {
		t.Fatalf("disabled modes = %q, %v", updated, err)
	}
	profile = &backend.Profile{IPv6: backend.IPv6Config{Mode: backend.IPv6LinkLocal}}
	updated, err = updateDHCPCDBlock(nil, "wlan0", profile)
	if err != nil || !strings.Contains(string(updated), "ipv6rs\n") {
		t.Fatalf("link-local mode = %q, %v", updated, err)
	}
	empty := &backend.Profile{IPv4: backend.IPv4Config{Mode: backend.IPv4DHCP}, IPv6: backend.IPv6Config{Mode: backend.IPv6Auto}}
	if !dhcpcdBlockEmpty(empty) {
		t.Fatal("DHCP/auto profile should not need a managed block")
	}
	if dhcpcdBegin("wlan0") != "# >>> wpa-tui managed: wlan0 >>>" || dhcpcdEnd("wlan0") != "# <<< wpa-tui managed: wlan0 <<<" {
		t.Fatal("unexpected marker format")
	}
}

func TestValidateProfileHostnameAndInterfaceTables(t *testing.T) {
	valid := backend.Profile{SSID: "Valid", Security: backend.SecurityOpen}
	if err := ValidateProfile(valid); err != nil {
		t.Fatalf("valid profile: %v", err)
	}
	invalidProfiles := []backend.Profile{
		{SSID: "", Security: backend.SecurityOpen},
		{SSID: strings.Repeat("x", 33), Security: backend.SecurityOpen},
		{SSID: "Valid", ID: "../bad", Security: backend.SecurityOpen},
		{SSID: "Valid", Security: backend.SecurityOpen, Priority: 101},
		{SSID: "Valid", Security: backend.SecurityWPA2, Secret: backend.NewSecret("short")},
		{SSID: "Valid", Security: backend.SecurityOpen, MTU: 100},
		{SSID: "Valid", Security: backend.SecurityOpen, MAC: "bad"},
		{SSID: "Valid", Security: backend.SecurityOpen, IPv4: backend.IPv4Config{Mode: backend.IPv4Manual, Address: "bad", Prefix: 24}},
		{SSID: "Valid", Security: backend.SecurityOpen, IPv4: backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.0.2.2", Prefix: 24, Gateway: "198.51.100.1"}},
		{SSID: "Valid", Security: backend.SecurityOpen, IPv6: backend.IPv6Config{Mode: backend.IPv6Manual, Address: "192.0.2.2", Prefix: 64}},
	}
	for index, profile := range invalidProfiles {
		if err := ValidateProfile(profile); err == nil {
			t.Errorf("invalid profile %d was accepted: %+v", index, profile)
		}
	}
	for _, hostname := range []string{"host", "host.example.test", "a-b"} {
		if err := ValidateHostname(hostname); err != nil {
			t.Errorf("valid hostname %q: %v", hostname, err)
		}
	}
	for _, hostname := range []string{"", "-bad", "bad-", "bad..host", "bad_host", strings.Repeat("a", 254)} {
		if err := ValidateHostname(hostname); err == nil {
			t.Errorf("invalid hostname %q was accepted", hostname)
		}
	}
	for _, iface := range []string{"wlan0", "wlp2s0", "a"} {
		if err := validateInterfaceName(iface); err != nil {
			t.Errorf("valid interface %q: %v", iface, err)
		}
	}
	for _, iface := range []string{"", "../x", "a/b", "a b", "abcdefghijklmnop", ".", ".."} {
		if err := validateInterfaceName(iface); err == nil {
			t.Errorf("invalid interface %q was accepted", iface)
		}
	}
}
