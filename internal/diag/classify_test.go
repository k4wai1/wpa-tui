package diag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return string(data)
}

// TestClassifyDmesgFirmwareErrors verifies the dmesg fixture is classified as
// a driver/firmware problem (E004).
func TestClassifyDmesgFirmwareErrors(t *testing.T) {
	raw := readFixture(t, "dmesg-wifi-errors.txt")
	f := ClassifyDmesg(raw)
	if f.OK() {
		t.Fatalf("expected a finding from dmesg fixture, got none")
	}
	if f.Code != Code("E004") {
		t.Errorf("ClassifyDmesg code = %s, want %s", f.Code, Code("E004"))
	}
	if !strings.Contains(f.Detail, "firmware") && !strings.Contains(f.Detail, "driver") {
		t.Errorf("detail should mention firmware/driver: %q", f.Detail)
	}
}

func TestClassifyDmesgClean(t *testing.T) {
	clean := "[    1.0] Linux version 6.1\n[    2.0] eth0: link up\n"
	if f := ClassifyDmesg(clean); !f.OK() {
		t.Errorf("clean dmesg should produce no finding, got %+v", f)
	}
}

// extractDefaultGateway is test scaffolding that pulls the default route out
// of raw `ip route` text. Production parsing lives in backend/parse.
func extractDefaultGateway(t *testing.T, raw string) []backend.Route {
	t.Helper()
	var routes []backend.Route
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		r := backend.Route{Destination: fields[0]}
		for i := 0; i+1 < len(fields); i++ {
			if fields[i] == "via" {
				r.Gateway = fields[i+1]
			}
		}
		routes = append(routes, r)
	}
	if len(routes) == 0 {
		t.Fatalf("no routes extracted from fixture")
	}
	return routes
}

func TestClassifyRoutesFixture(t *testing.T) {
	raw := readFixture(t, "ip-route.txt")
	routes := extractDefaultGateway(t, raw)
	if f := ClassifyRoutes(routes); !f.OK() {
		t.Errorf("fixture has a default route; expected no finding, got %+v", f)
	}
	// Remove the default route and expect E010.
	var noDefault []backend.Route
	for _, r := range routes {
		if r.Destination != "default" {
			noDefault = append(noDefault, r)
		}
	}
	f := ClassifyRoutes(noDefault)
	if f.Code != Code("E010") {
		t.Errorf("no default route should classify as E010, got %+v", f)
	}
}

// extractNameservers is test scaffolding for resolv.conf content.
func extractNameservers(t *testing.T, raw string) []string {
	t.Helper()
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "nameserver" {
			out = append(out, fields[1])
		}
	}
	return out
}

func TestClassifyDNSFixture(t *testing.T) {
	raw := readFixture(t, "resolv.conf.sample")
	ns := extractNameservers(t, raw)
	if len(ns) == 0 {
		t.Fatalf("expected nameservers in resolv.conf fixture")
	}
	if f := ClassifyDNS(ns); !f.OK() {
		t.Errorf("fixture has nameservers; expected no finding, got %+v", f)
	}
	if f := ClassifyDNS(nil); f.Code != Code("E011") {
		t.Errorf("no nameservers should classify as E011, got %+v", f)
	}
}

// extractLink is test scaffolding for `iw dev <iface> link` output.
func extractLink(t *testing.T, raw string) (connected bool, ssid string) {
	t.Helper()
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "Not connected"):
			return false, ""
		case strings.HasPrefix(trimmed, "Connected to"):
			connected = true
		case strings.HasPrefix(trimmed, "SSID:"):
			ssid = strings.TrimSpace(strings.TrimPrefix(trimmed, "SSID:"))
		}
	}
	return connected, ssid
}

func TestClassifyLinkFixture(t *testing.T) {
	raw := readFixture(t, "iw-link.txt")
	connected, ssid := extractLink(t, raw)
	if !connected {
		t.Fatalf("expected iw-link fixture to be connected")
	}
	if ssid != "ExampleCafe" {
		t.Errorf("SSID = %q, want ExampleCafe", ssid)
	}
	if f := ClassifyLink(connected, ssid); !f.OK() {
		t.Errorf("connected link should produce no finding, got %+v", f)
	}
	// A failed association attempt maps to E008.
	if f := ClassifyLink(false, "ExampleCafe"); f.Code != Code("E008") {
		t.Errorf("disconnected link should classify as E008, got %+v", f)
	}
}
