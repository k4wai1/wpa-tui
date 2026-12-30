package dhcpcd

import (
	"os"
	"strings"
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func loadFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../../../testdata/fixtures/" + name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func TestParseMixedFixture(t *testing.T) {
	data := loadFixture(t, "dhcpcd.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	chunk := doc.FindManaged("wlp2s0")
	if chunk == nil {
		t.Fatal("wlp2s0 managed block not found")
	}
	if chunk.Config.Mode != backend.IPv4Manual {
		t.Errorf("expected manual mode, got %q", chunk.Config.Mode)
	}
	if chunk.Config.Address != "192.168.1.50" {
		t.Errorf("expected address 192.168.1.50, got %q", chunk.Config.Address)
	}
	if chunk.Config.Prefix != 24 {
		t.Errorf("expected prefix 24, got %d", chunk.Config.Prefix)
	}
	if chunk.Config.Gateway != "192.168.1.1" {
		t.Errorf("expected gateway 192.168.1.1, got %q", chunk.Config.Gateway)
	}
}

func TestParseRoundTripPreservesUnmanaged(t *testing.T) {
	data := loadFixture(t, "dhcpcd.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	out := doc.Bytes()
	if string(out) != string(data) {
		t.Errorf("round-trip mismatch:\n--- original ---\n%s\n--- got ---\n%s", data, out)
	}
}

func TestRenderInterfaceBlockStatic(t *testing.T) {
	ipv4 := backend.IPv4Config{
		Mode:    backend.IPv4Manual,
		Address: "192.168.1.50",
		Prefix:  24,
		Gateway: "192.168.1.1",
		DNS:     []string{"8.8.8.8", "1.1.1.1"},
		Domains: []string{"home.lan", "local"},
	}
	ipv6 := backend.IPv6Config{Mode: backend.IPv6Auto}

	data, err := RenderInterfaceBlock("wlp2s0", ipv4, ipv6, 0)
	if err != nil {
		t.Fatalf("RenderInterfaceBlock: %v", err)
	}
	s := string(data)

	if !strings.Contains(s, "# >>> wpa-tui managed: wlp2s0 >>>") {
		t.Error("missing start marker")
	}
	if !strings.Contains(s, "# <<< wpa-tui managed: wlp2s0 <<<") {
		t.Error("missing end marker")
	}
	if !strings.Contains(s, "interface wlp2s0") {
		t.Error("missing interface line")
	}
	if !strings.Contains(s, "static ip_address=192.168.1.50/24") {
		t.Error("missing ip_address")
	}
	if !strings.Contains(s, "static routers=192.168.1.1") {
		t.Error("missing routers")
	}
	if !strings.Contains(s, "static domain_name_servers=") {
		t.Error("missing DNS")
	}
	if !strings.Contains(s, "static domain_search=home.lan local") {
		t.Error("missing domain_search")
	}
}

func TestRenderInterfaceBlockWithMTU(t *testing.T) {
	ipv4 := backend.IPv4Config{
		Mode:    backend.IPv4Manual,
		Address: "10.0.0.5",
		Prefix:  24,
	}
	ipv6 := backend.IPv6Config{Mode: backend.IPv6Auto}

	data, err := RenderInterfaceBlock("eth0", ipv4, ipv6, 1400)
	if err != nil {
		t.Fatalf("RenderInterfaceBlock: %v", err)
	}
	if !strings.Contains(string(data), "mtu=1400") {
		t.Error("missing mtu")
	}
}

func TestRenderInterfaceBlockWithRoutes(t *testing.T) {
	ipv4 := backend.IPv4Config{
		Mode:    backend.IPv4Manual,
		Address: "10.0.0.5",
		Prefix:  24,
		Routes: []backend.Route{
			{Destination: "10.1.0.0/16", Gateway: "10.0.0.1"},
		},
	}
	ipv6 := backend.IPv6Config{Mode: backend.IPv6Auto}

	data, err := RenderInterfaceBlock("eth0", ipv4, ipv6, 0)
	if err != nil {
		t.Fatalf("RenderInterfaceBlock: %v", err)
	}
	if !strings.Contains(string(data), "static routes=10.1.0.0/16 via 10.0.0.1") {
		t.Error("missing static routes")
	}
}

func TestRenderInterfaceBlockIPv6(t *testing.T) {
	ipv4 := backend.IPv4Config{Mode: backend.IPv4DHCP}
	ipv6 := backend.IPv6Config{
		Mode:    backend.IPv6Manual,
		Address: "2001:db8::5",
		Prefix:  64,
		Gateway: "2001:db8::1",
	}

	data, err := RenderInterfaceBlock("wlp2s0", ipv4, ipv6, 0)
	if err != nil {
		t.Fatalf("RenderInterfaceBlock: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "static ip6_address=2001:db8::5/64") {
		t.Error("missing ip6_address")
	}
	if !strings.Contains(s, "static ip6_routers=2001:db8::1") {
		t.Error("missing ip6_routers")
	}
}

func TestUpsertInterfaceNew(t *testing.T) {
	doc := &Document{}
	ipv4 := backend.IPv4Config{
		Mode:    backend.IPv4Manual,
		Address: "192.168.1.100",
		Prefix:  24,
		Gateway: "192.168.1.1",
	}
	ipv6 := backend.IPv6Config{Mode: backend.IPv6Auto}

	if err := doc.UpsertInterface("wlan0", ipv4, ipv6, 0); err != nil {
		t.Fatalf("UpsertInterface: %v", err)
	}

	chunk := doc.FindManaged("wlan0")
	if chunk == nil {
		t.Fatal("wlan0 block not found after upsert")
	}
}

func TestUpsertInterfaceUpdate(t *testing.T) {
	data := loadFixture(t, "dhcpcd.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	ipv4 := backend.IPv4Config{
		Mode:    backend.IPv4Manual,
		Address: "192.168.1.200",
		Prefix:  24,
		Gateway: "192.168.1.1",
	}
	ipv6 := backend.IPv6Config{Mode: backend.IPv6Auto}

	if err := doc.UpsertInterface("wlp2s0", ipv4, ipv6, 0); err != nil {
		t.Fatalf("UpsertInterface: %v", err)
	}

	chunk := doc.FindManaged("wlp2s0")
	if chunk.Config.Address != "192.168.1.200" {
		t.Errorf("expected updated address, got %q", chunk.Config.Address)
	}
}

func TestUpsertInterfaceDHCPRemovesBlock(t *testing.T) {
	data := loadFixture(t, "dhcpcd.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	// Setting to DHCP should remove the managed block
	ipv4 := backend.IPv4Config{Mode: backend.IPv4DHCP}
	ipv6 := backend.IPv6Config{Mode: backend.IPv6Auto}

	if err := doc.UpsertInterface("wlp2s0", ipv4, ipv6, 0); err != nil {
		t.Fatalf("UpsertInterface: %v", err)
	}

	if doc.FindManaged("wlp2s0") != nil {
		t.Error("wlp2s0 block should be removed for DHCP mode")
	}
}

func TestDeleteInterface(t *testing.T) {
	data := loadFixture(t, "dhcpcd.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if !doc.DeleteInterface("wlp2s0") {
		t.Error("DeleteInterface should return true")
	}
	if doc.FindManaged("wlp2s0") != nil {
		t.Error("wlp2s0 should be deleted")
	}

	// Unmanaged content must be preserved
	out := string(doc.Bytes())
	if !strings.Contains(out, "interface eth0") {
		t.Error("unmanaged eth0 block was removed")
	}
	if !strings.Contains(out, "interface wlan0") {
		t.Error("unmanaged wlan0 block was removed")
	}
	if !strings.Contains(out, "# Global dhcpcd configuration") {
		t.Error("global comment was removed")
	}
}

func TestDeleteInterfaceNonExistent(t *testing.T) {
	doc := &Document{}
	if doc.DeleteInterface("nonexistent") {
		t.Error("should return false for non-existent interface")
	}
}

func TestDiffNoChanges(t *testing.T) {
	data := loadFixture(t, "dhcpcd.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if diff := doc.Diff(data); diff != "No changes" {
		t.Errorf("expected 'No changes', got %q", diff)
	}
}

func TestDiffWithChanges(t *testing.T) {
	data := loadFixture(t, "dhcpcd.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	doc.DeleteInterface("wlp2s0")
	diff := doc.Diff(data)
	if diff == "No changes" {
		t.Error("expected diff output")
	}
	if !strings.Contains(diff, "--- original") {
		t.Error("diff missing header")
	}
}

func TestParseEmptyFile(t *testing.T) {
	doc, err := Parse([]byte(""))
	if err != nil {
		t.Fatalf("Parse empty: %v", err)
	}
	if len(doc.Chunks) != 0 {
		t.Errorf("expected 0 chunks, got %d", len(doc.Chunks))
	}
}

func TestParseUnterminatedBlock(t *testing.T) {
	// Start marker without end marker should be treated as raw
	data := []byte("# >>> wpa-tui managed: wlp2s0 >>>\ninterface wlp2s0\n")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if doc.FindManaged("wlp2s0") != nil {
		t.Error("unterminated block should not be parsed as managed")
	}
	if string(doc.Bytes()) != string(data) {
		t.Error("round-trip mismatch")
	}
}

// --- Validation tests (FR-004) ---

func TestValidateIPv4Valid(t *testing.T) {
	tests := []struct {
		name string
		cfg  backend.IPv4Config
	}{
		{"dhcp", backend.IPv4Config{Mode: backend.IPv4DHCP}},
		{"manual", backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.168.1.50", Prefix: 24, Gateway: "192.168.1.1"}},
		{"manual-with-dns", backend.IPv4Config{Mode: backend.IPv4Manual, Address: "10.0.0.5", Prefix: 8, Gateway: "10.0.0.1", DNS: []string{"8.8.8.8", "2001:4860:4860::8888"}}},
		{"manual-with-domains", backend.IPv4Config{Mode: backend.IPv4Manual, Address: "10.0.0.5", Prefix: 24, Domains: []string{"home.lan", "example.com"}}},
		{"manual-with-routes", backend.IPv4Config{Mode: backend.IPv4Manual, Address: "10.0.0.5", Prefix: 24, Routes: []backend.Route{{Destination: "10.1.0.0/16", Gateway: "10.0.0.1"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if errs := ValidateIPv4(tt.cfg); len(errs) > 0 {
				t.Errorf("expected valid, got: %v", errs)
			}
		})
	}
}

func TestValidateIPv4Invalid(t *testing.T) {
	tests := []struct {
		name          string
		cfg           backend.IPv4Config
		expectedField string
	}{
		{"no-address", backend.IPv4Config{Mode: backend.IPv4Manual, Prefix: 24}, "ipv4.address"},
		{"bad-address", backend.IPv4Config{Mode: backend.IPv4Manual, Address: "999.999.999.999", Prefix: 24}, "ipv4.address"},
		{"bad-prefix", backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.168.1.5", Prefix: 33}, "ipv4.prefix"},
		{"negative-prefix", backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.168.1.5", Prefix: -1}, "ipv4.prefix"},
		{"bad-gateway", backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.168.1.5", Prefix: 24, Gateway: "invalid"}, "ipv4.gateway"},
		{"gateway-outside-subnet", backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.168.1.5", Prefix: 24, Gateway: "10.0.0.1"}, "ipv4.gateway"},
		{"bad-dns", backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.168.1.5", Prefix: 24, DNS: []string{"not-an-ip"}}, "ipv4.dns[0]"},
		{"bad-domain", backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.168.1.5", Prefix: 24, Domains: []string{"-invalid-"}}, "ipv4.domains[0]"},
		{"bad-route-dest", backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.168.1.5", Prefix: 24, Routes: []backend.Route{{Destination: "invalid", Gateway: "192.168.1.1"}}}, "ipv4.routes[0]"},
		{"bad-route-gw", backend.IPv4Config{Mode: backend.IPv4Manual, Address: "192.168.1.5", Prefix: 24, Routes: []backend.Route{{Destination: "10.0.0.0/8", Gateway: "invalid"}}}, "ipv4.routes[0]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := ValidateIPv4(tt.cfg)
			if len(errs) == 0 {
				t.Fatal("expected validation errors")
			}
			found := false
			for _, e := range errs {
				if e.Field == tt.expectedField {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("expected error on %q, got: %v", tt.expectedField, errs)
			}
		})
	}
}

func TestValidateIPv6Valid(t *testing.T) {
	tests := []struct {
		name string
		cfg  backend.IPv6Config
	}{
		{"auto", backend.IPv6Config{Mode: backend.IPv6Auto}},
		{"link-local", backend.IPv6Config{Mode: backend.IPv6LinkLocal}},
		{"disabled", backend.IPv6Config{Mode: backend.IPv6Disabled}},
		{"manual", backend.IPv6Config{Mode: backend.IPv6Manual, Address: "2001:db8::5", Prefix: 64, Gateway: "2001:db8::1"}},
		{"manual-with-dns", backend.IPv6Config{Mode: backend.IPv6Manual, Address: "2001:db8::5", Prefix: 64, DNS: []string{"2001:4860:4860::8888"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if errs := ValidateIPv6(tt.cfg); len(errs) > 0 {
				t.Errorf("expected valid, got: %v", errs)
			}
		})
	}
}

func TestValidateIPv6Invalid(t *testing.T) {
	tests := []struct {
		name          string
		cfg           backend.IPv6Config
		expectedField string
	}{
		{"no-address", backend.IPv6Config{Mode: backend.IPv6Manual, Prefix: 64}, "ipv6.address"},
		{"bad-address", backend.IPv6Config{Mode: backend.IPv6Manual, Address: "not-an-ipv6", Prefix: 64}, "ipv6.address"},
		{"ipv4-as-ipv6", backend.IPv6Config{Mode: backend.IPv6Manual, Address: "192.168.1.1", Prefix: 64}, "ipv6.address"},
		{"bad-prefix", backend.IPv6Config{Mode: backend.IPv6Manual, Address: "2001:db8::5", Prefix: 129}, "ipv6.prefix"},
		{"bad-gateway", backend.IPv6Config{Mode: backend.IPv6Manual, Address: "2001:db8::5", Prefix: 64, Gateway: "invalid"}, "ipv6.gateway"},
		{"bad-dns", backend.IPv6Config{Mode: backend.IPv6Manual, Address: "2001:db8::5", Prefix: 64, DNS: []string{"invalid"}}, "ipv6.dns[0]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := ValidateIPv6(tt.cfg)
			if len(errs) == 0 {
				t.Fatal("expected validation errors")
			}
			found := false
			for _, e := range errs {
				if e.Field == tt.expectedField {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("expected error on %q, got: %v", tt.expectedField, errs)
			}
		})
	}
}

func TestValidateMTU(t *testing.T) {
	valid := []int{0, 576, 1500, 9000}
	for _, mtu := range valid {
		if err := ValidateMTU(mtu); err != nil {
			t.Errorf("MTU %d should be valid: %v", mtu, err)
		}
	}
	invalid := []int{1, 575, 9001, 65536}
	for _, mtu := range invalid {
		if err := ValidateMTU(mtu); err == nil {
			t.Errorf("MTU %d should be invalid", mtu)
		}
	}
}

func TestValidateMAC(t *testing.T) {
	valid := []string{"", "00:11:22:33:44:55", "aa:bb:cc:dd:ee:ff", "AA:BB:CC:DD:EE:FF"}
	for _, mac := range valid {
		if err := ValidateMAC(mac); err != nil {
			t.Errorf("MAC %q should be valid: %v", mac, err)
		}
	}
	invalid := []string{"00:11:22:33:44", "00:11:22:33:44:55:66", "gg:11:22:33:44:55", "0:11:22:33:44:55", "00-11-22-33-44-55"}
	for _, mac := range invalid {
		if err := ValidateMAC(mac); err == nil {
			t.Errorf("MAC %q should be invalid", mac)
		}
	}
}

func TestValidateHostname(t *testing.T) {
	valid := []string{
		"localhost",
		"my-hostname",
		"host.example.com",
		"a",
		"123",
		"host-123.example-domain.org",
		strings.Repeat("a", 63) + ".example.com",
	}
	for _, h := range valid {
		if err := ValidateHostname(h); err != nil {
			t.Errorf("hostname %q should be valid: %v", h, err)
		}
	}
	invalid := []string{
		"",
		"-hostname",
		"hostname-",
		"host..example.com",
		"host_name",
		"host name",
		strings.Repeat("a", 64) + ".com",
		strings.Repeat("a", 254),
	}
	for _, h := range invalid {
		if err := ValidateHostname(h); err == nil {
			t.Errorf("hostname %q should be invalid", h)
		}
	}
}

func TestValidateSSID(t *testing.T) {
	valid := []string{"a", "MyNetwork", strings.Repeat("x", 32), "Red WiFi 5G"}
	for _, s := range valid {
		if err := ValidateSSID(s); err != nil {
			t.Errorf("SSID %q should be valid: %v", s, err)
		}
	}
	invalid := []string{"", strings.Repeat("x", 33)}
	for _, s := range invalid {
		if err := ValidateSSID(s); err == nil {
			t.Errorf("SSID %q should be invalid", s)
		}
	}
}

func TestValidDomain(t *testing.T) {
	valid := []string{"example.com", "home.lan", "a.b.c.d", "sub-domain.example.org"}
	for _, d := range valid {
		if !ValidDomain(d) {
			t.Errorf("domain %q should be valid", d)
		}
	}
	invalid := []string{"", "-invalid.com", "invalid-.com", "host..com", strings.Repeat("a", 64) + ".com"}
	for _, d := range invalid {
		if ValidDomain(d) {
			t.Errorf("domain %q should be invalid", d)
		}
	}
}

func TestValidateRoute(t *testing.T) {
	valid := []backend.Route{
		{Destination: "10.0.0.0/8", Gateway: "192.168.1.1"},
		{Destination: "2001:db8::/32", Gateway: "2001:db8::1"},
		{Destination: "0.0.0.0/0", Gateway: "192.168.1.1"},
	}
	for _, r := range valid {
		if err := ValidateRoute(r); err != nil {
			t.Errorf("route %+v should be valid: %v", r, err)
		}
	}
	invalid := []backend.Route{
		{Destination: "", Gateway: "192.168.1.1"},
		{Destination: "invalid", Gateway: "192.168.1.1"},
		{Destination: "10.0.0.0/8", Gateway: ""},
		{Destination: "10.0.0.0/8", Gateway: "invalid"},
	}
	for _, r := range invalid {
		if err := ValidateRoute(r); err == nil {
			t.Errorf("route %+v should be invalid", r)
		}
	}
}
