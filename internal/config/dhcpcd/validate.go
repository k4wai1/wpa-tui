package dhcpcd

import (
	"fmt"
	"net"
	"regexp"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// FieldError represents a validation error for a specific field.
type FieldError struct {
	Field   string
	Message string
}

func (e FieldError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// ValidateIPv4 validates an IPv4Config according to FR-004.
func ValidateIPv4(c backend.IPv4Config) []FieldError {
	var errs []FieldError

	if c.Mode == backend.IPv4Manual {
		if c.Address == "" {
			errs = append(errs, FieldError{Field: "ipv4.address", Message: "IPv4 address is required for manual configuration"})
		} else if ip := net.ParseIP(c.Address); ip == nil || ip.To4() == nil {
			errs = append(errs, FieldError{Field: "ipv4.address", Message: fmt.Sprintf("Invalid IPv4 address %q", c.Address)})
		}

		if c.Prefix < 0 || c.Prefix > 32 {
			errs = append(errs, FieldError{Field: "ipv4.prefix", Message: "IPv4 prefix must be between 0 and 32"})
		}

		// Gateway must be within the subnet
		if c.Gateway != "" {
			gw := net.ParseIP(c.Gateway)
			if gw == nil || gw.To4() == nil {
				errs = append(errs, FieldError{Field: "ipv4.gateway", Message: fmt.Sprintf("Invalid IPv4 gateway %q", c.Gateway)})
			} else if c.Address != "" && c.Prefix > 0 {
				addr := net.ParseIP(c.Address)
				if addr != nil && !sameSubnet(addr, gw, c.Prefix) {
					errs = append(errs, FieldError{Field: "ipv4.gateway", Message: "Gateway must be within the same subnet as the IPv4 address"})
				}
			}
		}
	}

	// DNS servers
	for i, dns := range c.DNS {
		if ip := net.ParseIP(dns); ip == nil {
			errs = append(errs, FieldError{Field: fmt.Sprintf("ipv4.dns[%d]", i), Message: fmt.Sprintf("Invalid DNS server address %q", dns)})
		}
	}

	// Search domains
	for i, domain := range c.Domains {
		if !ValidDomain(domain) {
			errs = append(errs, FieldError{Field: fmt.Sprintf("ipv4.domains[%d]", i), Message: fmt.Sprintf("Invalid search domain %q", domain)})
		}
	}

	// Static routes
	for i, r := range c.Routes {
		if err := ValidateRoute(r); err != nil {
			errs = append(errs, FieldError{Field: fmt.Sprintf("ipv4.routes[%d]", i), Message: err.Error()})
		}
	}

	return errs
}

// ValidateIPv6 validates an IPv6Config according to FR-004.
func ValidateIPv6(c backend.IPv6Config) []FieldError {
	var errs []FieldError

	if c.Mode == backend.IPv6Manual {
		if c.Address == "" {
			errs = append(errs, FieldError{Field: "ipv6.address", Message: "IPv6 address is required for manual configuration"})
		} else if ip := net.ParseIP(c.Address); ip == nil || ip.To4() != nil {
			errs = append(errs, FieldError{Field: "ipv6.address", Message: fmt.Sprintf("Invalid IPv6 address %q", c.Address)})
		}

		if c.Prefix < 0 || c.Prefix > 128 {
			errs = append(errs, FieldError{Field: "ipv6.prefix", Message: "IPv6 prefix must be between 0 and 128"})
		}

		if c.Gateway != "" {
			gw := net.ParseIP(c.Gateway)
			if gw == nil || gw.To4() != nil {
				errs = append(errs, FieldError{Field: "ipv6.gateway", Message: fmt.Sprintf("Invalid IPv6 gateway %q", c.Gateway)})
			}
		}
	}

	for i, dns := range c.DNS {
		if ip := net.ParseIP(dns); ip == nil {
			errs = append(errs, FieldError{Field: fmt.Sprintf("ipv6.dns[%d]", i), Message: fmt.Sprintf("Invalid DNS server address %q", dns)})
		}
	}

	return errs
}

// ValidateRoute validates a static route entry.
func ValidateRoute(r backend.Route) error {
	if r.Destination == "" {
		return fmt.Errorf("route destination is required")
	}

	// Destination must be a valid CIDR
	_, _, err := net.ParseCIDR(r.Destination)
	if err != nil {
		// Try parsing as plain IP
		if ip := net.ParseIP(r.Destination); ip == nil {
			return fmt.Errorf("invalid route destination %q (expected CIDR like 10.0.0.0/8)", r.Destination)
		}
	}

	if r.Gateway == "" {
		return fmt.Errorf("route gateway is required")
	}
	if ip := net.ParseIP(r.Gateway); ip == nil {
		return fmt.Errorf("invalid route gateway %q", r.Gateway)
	}

	return nil
}

// ValidateMTU validates the MTU value (576-9000 per FR-004).
func ValidateMTU(mtu int) error {
	if mtu == 0 {
		return nil // not set
	}
	if mtu < 576 || mtu > 9000 {
		return fmt.Errorf("MTU must be between 576 and 9000")
	}
	return nil
}

// ValidateMAC validates a MAC address in xx:xx:xx:xx:xx:xx format.
func ValidateMAC(mac string) error {
	if mac == "" {
		return nil // not set
	}
	parts := strings.Split(mac, ":")
	if len(parts) != 6 {
		return fmt.Errorf("MAC address must be in format xx:xx:xx:xx:xx:xx")
	}
	for _, p := range parts {
		if len(p) != 2 {
			return fmt.Errorf("MAC address must be in format xx:xx:xx:xx:xx:xx")
		}
		for _, r := range p {
			if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
				return fmt.Errorf("MAC address contains invalid hexadecimal digit")
			}
		}
	}
	return nil
}

// ValidateHostname validates a hostname according to RFC 1123 (FR-004).
// Each label must be 1-63 characters, total length at most 253.
// Labels may contain letters, digits and hyphens, but must not start or end with a hyphen.
func ValidateHostname(hostname string) error {
	if hostname == "" {
		return fmt.Errorf("hostname is required")
	}
	if len(hostname) > 253 {
		return fmt.Errorf("hostname must be at most 253 characters")
	}

	labelRe := regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?$`)
	labels := strings.Split(hostname, ".")
	for _, label := range labels {
		if len(label) == 0 {
			return fmt.Errorf("hostname contains an empty label")
		}
		if len(label) > 63 {
			return fmt.Errorf("hostname label %q exceeds 63 characters", label)
		}
		if !labelRe.MatchString(label) {
			return fmt.Errorf("hostname label %q contains invalid characters (use letters, digits, hyphens; no leading/trailing hyphen)", label)
		}
	}
	return nil
}

// ValidDomain checks if a domain name is valid for use as a search domain.
func ValidDomain(domain string) bool {
	if domain == "" || len(domain) > 253 {
		return false
	}
	labelRe := regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?$`)
	labels := strings.Split(domain, ".")
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || !labelRe.MatchString(label) {
			return false
		}
	}
	return true
}

// ValidateSSID validates an SSID (1-32 bytes per FR-004).
func ValidateSSID(ssid string) error {
	if ssid == "" {
		return fmt.Errorf("SSID is required")
	}
	if len(ssid) > 32 {
		return fmt.Errorf("SSID must be at most 32 bytes")
	}
	return nil
}

// sameSubnet checks if two IPs are in the same subnet given a prefix length.
func sameSubnet(a, b net.IP, prefix int) bool {
	a4 := a.To4()
	b4 := b.To4()
	if a4 == nil || b4 == nil {
		return false
	}
	mask := net.CIDRMask(prefix, 32)
	return net.IP(a4.Mask(mask)).Equal(net.IP(b4.Mask(mask)))
}
