package parse

import (
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestParseRFKill(t *testing.T) {
	if got := ParseRFKill(fixture(t, "rfkill-list.txt")); got != backend.RadioSoftBlocked {
		t.Fatalf("state = %q", got)
	}
	if got := ParseRFKill(fixture(t, "rfkill-hard-blocked.txt")); got != backend.RadioHardBlocked {
		t.Fatalf("state = %q", got)
	}
	jsonState, err := ParseRFKillJSON(`[{"type":"wlan","soft":"unblocked","hard":"blocked"}]`)
	if err != nil || jsonState != backend.RadioHardBlocked {
		t.Fatalf("JSON state = %q, %v", jsonState, err)
	}
	if got := ParseRFKill("0: hci0: Bluetooth\n\tSoft blocked: yes\n\tHard blocked: yes\n"); got != backend.RadioOff {
		t.Fatalf("Bluetooth-only state = %q", got)
	}
}

func TestParseIPFixtures(t *testing.T) {
	addresses, err := ParseIPAddr(fixture(t, "ip-address.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(addresses) != 1 || !addresses[0].LinkUp || addresses[0].MAC != "02:00:00:00:00:ff" {
		t.Fatalf("unexpected addresses: %+v", addresses)
	}
	if len(addresses[0].IPv4) != 1 || addresses[0].IPv4[0] != "192.0.2.10/24" || len(addresses[0].IPv6) != 2 {
		t.Fatalf("unexpected IPs: %+v", addresses[0])
	}
	routes, err := ParseIPRoute(fixture(t, "ip-route.json"))
	if err != nil || DefaultGateway(routes) != "192.0.2.1" {
		t.Fatalf("routes = %+v, %v", routes, err)
	}
	dns := ParseResolvConf(fixture(t, "resolv.conf.sample"))
	if len(dns) != 2 || dns[0] != "192.0.2.1" {
		t.Fatalf("DNS = %v", dns)
	}
}

func TestParseServiceStatus(t *testing.T) {
	tests := []struct {
		init, output string
		want         backend.ServiceState
	}{
		{"runit", fixture(t, "sv-status.txt"), backend.ServiceActive},
		{"systemd", fixture(t, "systemctl-show.txt"), backend.ServiceActive},
		{"openrc", fixture(t, "rc-service-status.txt"), backend.ServiceActive},
		{"systemd", "inactive\n", backend.ServiceInactive},
		{"systemd", "activating\n", backend.ServiceInactive},
		{"runit", "down: /var/service/wpa_supplicant: 1s", backend.ServiceInactive},
		{"openrc", "status: crashed", backend.ServiceFailed},
	}
	for _, test := range tests {
		if got := ParseServiceStatus(test.init, test.output); got != test.want {
			t.Errorf("%s %q = %q, want %q", test.init, test.output, got, test.want)
		}
	}
}

func TestDefaultGatewayForInterfaceIgnoresOtherLinks(t *testing.T) {
	raw := `[{"dst":"default","gateway":"10.0.0.1","dev":"usb0","metric":100},{"dst":"default","gateway":"192.168.1.1","dev":"wlan0","metric":600}]`
	routes, err := ParseIPRoute(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := DefaultGatewayForInterface(routes, "wlan0"); got != "192.168.1.1" {
		t.Fatalf("gateway = %q", got)
	}
	if got := DefaultGatewayForInterface(routes, "usb0"); got != "10.0.0.1" {
		t.Fatalf("gateway = %q", got)
	}
	if got := DefaultGatewayForInterface(routes, "missing0"); got != "" {
		t.Fatalf("gateway for unknown device = %q", got)
	}
	// Routes without device metadata keep working for older iproute2 outputs.
	if got := DefaultGatewayForInterface([]backend.Route{{Destination: "default", Gateway: "192.0.2.1"}}, "wlan0"); got != "192.0.2.1" {
		t.Fatalf("fallback gateway = %q", got)
	}
}
