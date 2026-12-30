package parse

import (
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestParseWPAScanResults(t *testing.T) {
	bsss := ParseWPAScanResults(fixture(t, "wpa_cli-scan-results.txt"))
	if len(bsss) != 9 {
		t.Fatalf("got %d results", len(bsss))
	}
	want := []string{"WPA2", "WPA2", "WPA", "WPA3", "WPA2/WPA3", "WEP", "Open", "Open", "Enterprise"}
	for index, security := range want {
		if bsss[index].Security != security {
			t.Errorf("result %d security = %q, want %q", index, bsss[index].Security, security)
		}
	}
	if !bsss[7].WPS || bsss[7].SSID != "" {
		t.Errorf("unexpected hidden WPS result: %+v", bsss[7])
	}
}

func TestParseWPAStatusAndListNetworks(t *testing.T) {
	status := ParseWPAStatus(fixture(t, "wpa_cli-status.txt"))
	if got := WPAConnectionState(status); got != backend.ConnectionConnected {
		t.Fatalf("state = %q", got)
	}
	if status["ssid"] != "Cafe Guest" {
		t.Fatalf("SSID = %q", status["ssid"])
	}
	id, ok := ParseWPAListNetworks(fixture(t, "wpa_cli-list-networks.txt"), "Cafe Guest")
	if !ok || id != "0" {
		t.Fatalf("network lookup = %q, %v", id, ok)
	}
	if _, ok := ParseWPAListNetworks(fixture(t, "wpa_cli-list-networks.txt"), "missing"); ok {
		t.Fatal("unexpected network match")
	}
}
