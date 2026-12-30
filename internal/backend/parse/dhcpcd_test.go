package parse

import "testing"

func TestParseDHCPCDStatusFixture(t *testing.T) {
	status := ParseDHCPCDStatus(fixture(t, "dhcpcd-status.txt"))
	if status["ip_address"] != "192.0.2.25" || status["routers"] != "192.0.2.1" {
		t.Fatalf("unexpected lease status: %+v", status)
	}
	if status["domain_name_servers"] != "192.0.2.1 192.0.2.2" || status["subnet_cidr"] != "24" {
		t.Fatalf("unexpected lease options: %+v", status)
	}
	if len(status) != 8 {
		t.Fatalf("got %d keys, want 8: %+v", len(status), status)
	}
}

func TestParseDHCPCDStatusIgnoresMalformedLines(t *testing.T) {
	status := ParseDHCPCDStatus("# comment\n\nbroken\n=value\nip_address='192.0.2.9'\nip_address=192.0.2.10\n")
	if len(status) != 1 || status["ip_address"] != "192.0.2.10" {
		t.Fatalf("status = %+v", status)
	}
}
