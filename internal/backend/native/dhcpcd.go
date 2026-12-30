package native

import (
	"fmt"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func dhcpcdBegin(iface string) string { return "# >>> wpa-tui managed: " + iface + " >>>" }
func dhcpcdEnd(iface string) string   { return "# <<< wpa-tui managed: " + iface + " <<<" }

// updateDHCPCDBlock replaces only the named managed block. All other bytes,
// including unmanaged interface stanzas and comments, are preserved.
func updateDHCPCDBlock(original []byte, iface string, profile *backend.Profile) ([]byte, error) {
	if err := validateInterfaceName(iface); err != nil {
		return nil, err
	}
	text := string(original)
	begin, end := dhcpcdBegin(iface), dhcpcdEnd(iface)
	for {
		start := strings.Index(text, begin)
		if start < 0 {
			break
		}
		// Markers must start a line; avoid replacing similar text in comments.
		if start > 0 && text[start-1] != '\n' {
			next := strings.Index(text[start+len(begin):], "\n")
			if next < 0 {
				break
			}
			start += len(begin) + next
			continue
		}
		relativeEnd := strings.Index(text[start+len(begin):], end)
		if relativeEnd < 0 {
			return nil, invalidConfig("Unterminated dhcpcd managed block for %s", iface)
		}
		blockEnd := start + len(begin) + relativeEnd + len(end)
		if blockEnd < len(text) && text[blockEnd] == '\r' {
			blockEnd++
		}
		if blockEnd < len(text) && text[blockEnd] == '\n' {
			blockEnd++
		}
		text = text[:start] + text[blockEnd:]
	}
	if profile == nil || dhcpcdBlockEmpty(profile) {
		return []byte(text), nil
	}
	var block strings.Builder
	if len(text) != 0 && !strings.HasSuffix(text, "\n") {
		block.WriteByte('\n')
	}
	block.WriteString(begin)
	block.WriteByte('\n')
	block.WriteString("interface ")
	block.WriteString(iface)
	block.WriteByte('\n')
	ipv4 := profile.IPv4
	if ipv4.Mode == backend.IPv4Manual {
		fmt.Fprintf(&block, "static ip_address=%s/%d\n", ipv4.Address, ipv4.Prefix)
		if ipv4.Gateway != "" {
			fmt.Fprintf(&block, "static routers=%s\n", ipv4.Gateway)
		}
		if len(ipv4.DNS) != 0 {
			fmt.Fprintf(&block, "static domain_name_servers=%s\n", strings.Join(ipv4.DNS, " "))
		}
		if len(ipv4.Domains) != 0 {
			fmt.Fprintf(&block, "static domain_search=%s\n", strings.Join(ipv4.Domains, " "))
		}
		for _, route := range ipv4.Routes {
			fmt.Fprintf(&block, "static routes=%s %s\n", route.Destination, route.Gateway)
		}
	}
	ipv6 := profile.IPv6
	if ipv6.Mode == backend.IPv6Manual {
		fmt.Fprintf(&block, "static ip6_address=%s/%d\n", ipv6.Address, ipv6.Prefix)
		if ipv6.Gateway != "" {
			fmt.Fprintf(&block, "static ip6_routers=%s\n", ipv6.Gateway)
		}
		if len(ipv6.DNS) != 0 {
			fmt.Fprintf(&block, "static ip6_domain_name_servers=%s\n", strings.Join(ipv6.DNS, " "))
		}
	}
	if ipv6.Mode == backend.IPv6Disabled {
		block.WriteString("noipv6\n")
	} else if ipv6.Mode == backend.IPv6LinkLocal {
		block.WriteString("ipv6rs\n")
	}
	if ipv4.Mode == backend.IPv4Disabled {
		block.WriteString("noipv4\n")
	}
	block.WriteString(end)
	block.WriteByte('\n')
	return []byte(text + block.String()), nil
}

func dhcpcdBlockEmpty(profile *backend.Profile) bool {
	return profile.IPv4.Mode != backend.IPv4Manual && profile.IPv4.Mode != backend.IPv4Disabled && profile.IPv6.Mode != backend.IPv6Manual && profile.IPv6.Mode != backend.IPv6Disabled && profile.IPv6.Mode != backend.IPv6LinkLocal
}

func removeDHCPCDMarkerBlocks(original []byte) []byte {
	// Used only when deleting all application state; normal profile operations
	// always name an interface and preserve every other block.
	lines := strings.SplitAfter(string(original), "\n")
	var out strings.Builder
	inside := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# >>> wpa-tui managed:") {
			inside = true
			continue
		}
		if inside && strings.HasPrefix(trimmed, "# <<< wpa-tui managed:") {
			inside = false
			continue
		}
		if !inside {
			out.WriteString(line)
		}
	}
	return []byte(out.String())
}
