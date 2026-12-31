package native

import (
	"net"
	"testing"
	"time"
)

func TestInterfaceLocalIPTypes(t *testing.T) {
	info, err := net.InterfaceByName("lo")
	if err != nil {
		t.Skip("loopback interface unavailable")
	}
	addrs, err := info.Addrs()
	if err != nil {
		t.Fatal(err)
	}
	if len(addrs) == 0 {
		t.Skip("loopback has no addresses")
	}
	// interfaceLocalIP must return nil for unknown names and a transport must
	// be usable for any parsed IPv4 address.
	if got := interfaceLocalIP("nonexistent-iface-xyz"); got != nil {
		t.Fatalf("unknown interface returned %v", got)
	}
	transport := bindLocalAddressTransport(net.ParseIP("192.0.2.10"), time.Second)
	if transport == nil || transport.DialContext == nil {
		t.Fatal("bindLocalAddressTransport returned an unusable transport")
	}
	ip := net.ParseIP("192.0.2.10")
	if ip == nil {
		t.Fatal("invalid ip literal")
	}
}
