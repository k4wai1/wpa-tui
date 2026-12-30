package parse

import (
	"os"
	"strings"
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("../../../testdata/fixtures/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestParseIWFixture(t *testing.T) {
	bsss := ParseIW(fixture(t, "iw-scan.txt"))
	if len(bsss) != 11 {
		t.Fatalf("got %d BSSs, want 11", len(bsss))
	}
	byBSSID := make(map[string]backend.BSS)
	for _, bss := range bsss {
		byBSSID[bss.BSSID] = bss
	}
	tests := map[string]string{
		"02:00:00:00:00:01": "WPA2", "02:00:00:00:00:03": "WPA3",
		"02:00:00:00:00:04": "WPA2/WPA3", "02:00:00:00:00:05": "WPA",
		"02:00:00:00:00:06": "WEP", "02:00:00:00:00:07": "Open",
	}
	for bssid, want := range tests {
		if got := byBSSID[bssid].Security; got != want {
			t.Errorf("%s security = %q, want %q", bssid, got, want)
		}
	}
	if got := byBSSID["02:00:00:00:00:01"]; got.Frequency != 2412 || got.Channel != 1 || got.Band != "2.4 GHz" || got.SignalDBM != -42 {
		t.Errorf("unexpected first BSS: %+v", got)
	}
	if got := byBSSID["02:00:00:00:00:03"].Band; got != "6 GHz" {
		t.Errorf("band = %q", got)
	}
	if got := byBSSID["02:00:00:00:00:09"].SSID; got != "Café 🚀" {
		t.Errorf("decoded SSID = %q", got)
	}
	if got := byBSSID["02:00:00:00:00:0a"].SSID; strings.Contains(backend.SanitizeSSID(got), "\x1b") {
		t.Errorf("sanitized SSID contains escape: %q", got)
	}
	if got := byBSSID["02:00:00:00:00:0b"].SSID; got != "Incomplete Example" {
		t.Errorf("incomplete block was discarded: %q", got)
	}
}

func TestParseIWToleratesMalformedLines(t *testing.T) {
	input := "BSS 02:00:00:00:00:01(on wlan0)\n\tfreq:\n\tsignal:\n\tSSID: test\nBSS invalid\n"
	if got := ParseIW(input); len(got) != 2 {
		t.Fatalf("got %d blocks", len(got))
	}
}

func TestGroupNetworksStrongestBSS(t *testing.T) {
	networks := backend.GroupNetworks(ParseIW(fixture(t, "iw-scan.txt")))
	for _, network := range networks {
		if network.RawSSID == "Cafe Guest" {
			if len(network.BSSs) != 2 || network.SignalDBM != -42 || network.Channel != 1 {
				t.Fatalf("unexpected group: %+v", network)
			}
			return
		}
	}
	t.Fatal("Cafe Guest group not found")
}
