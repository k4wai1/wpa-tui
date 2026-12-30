package dhcpcd

import (
	"fmt"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// RenderInterfaceBlock renders a managed dhcpcd block for the given interface.
func RenderInterfaceBlock(iface string, ipv4 backend.IPv4Config, ipv6 backend.IPv6Config, mtu int) ([]byte, error) {
	if iface == "" {
		return nil, fmt.Errorf("interface name is required")
	}
	if strings.ContainsAny(iface, "\n\r") {
		return nil, fmt.Errorf("interface name must not contain newlines")
	}

	var b strings.Builder
	b.WriteString(MarkerStart)
	b.WriteString(iface)
	b.WriteString(MarkerStartSuffix)
	b.WriteString("\n")
	b.WriteString("interface ")
	b.WriteString(iface)
	b.WriteString("\n")

	// IPv4 configuration
	if ipv4.Mode == backend.IPv4Manual {
		if ipv4.Address != "" {
			prefix := ipv4.Prefix
			if prefix == 0 {
				prefix = 24
			}
			fmt.Fprintf(&b, "static ip_address=%s/%d\n", ipv4.Address, prefix)
		}
		if ipv4.Gateway != "" {
			fmt.Fprintf(&b, "static routers=%s\n", ipv4.Gateway)
		}
		if len(ipv4.DNS) > 0 {
			fmt.Fprintf(&b, "static domain_name_servers=%s\n", strings.Join(ipv4.DNS, " "))
		}
		if len(ipv4.Domains) > 0 {
			fmt.Fprintf(&b, "static domain_search=%s\n", strings.Join(ipv4.Domains, " "))
		}
		for _, r := range ipv4.Routes {
			fmt.Fprintf(&b, "static routes=%s via %s\n", r.Destination, r.Gateway)
		}
	}

	// IPv6 configuration
	if ipv6.Mode == backend.IPv6Manual {
		if ipv6.Address != "" {
			prefix := ipv6.Prefix
			if prefix == 0 {
				prefix = 64
			}
			fmt.Fprintf(&b, "static ip6_address=%s/%d\n", ipv6.Address, prefix)
		}
		if ipv6.Gateway != "" {
			fmt.Fprintf(&b, "static ip6_routers=%s\n", ipv6.Gateway)
		}
		if len(ipv6.DNS) > 0 {
			// IPv6 DNS servers are appended to the same directive
			fmt.Fprintf(&b, "static domain_name_servers=%s\n", strings.Join(ipv6.DNS, " "))
		}
	}

	if mtu > 0 {
		fmt.Fprintf(&b, "mtu=%d\n", mtu)
	}

	b.WriteString(MarkerEnd)
	b.WriteString(iface)
	b.WriteString(MarkerEndSuffix)
	b.WriteString("\n")

	return []byte(b.String()), nil
}
