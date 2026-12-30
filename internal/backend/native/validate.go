package native

import (
	"fmt"
	"net"
	"regexp"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

var (
	hostnameLabel = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
	domainLabel   = regexp.MustCompile(`^[A-Za-z0-9_](?:[A-Za-z0-9_-]{0,61}[A-Za-z0-9_])?$`)
	profileID     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
)

func ValidateProfile(profile backend.Profile) error {
	p := profile
	if len([]byte(profile.SSID)) < 1 || len([]byte(profile.SSID)) > 32 {
		return invalidConfig("SSID must contain 1-32 bytes")
	}
	if profile.ID != "" && !profileID.MatchString(profile.ID) {
		return invalidConfig("Profile ID contains unsupported characters")
	}
	if profile.Priority < 0 || profile.Priority > 100 {
		return invalidConfig("Priority must be between 0 and 100")
	}
	credentials := backend.Credentials{
		Security:         profile.Security,
		Secret:           p.Secret,
		Identity:         profile.Identity,
		AnonymousID:      profile.AnonymousID,
		EAPMethod:        profile.EAPMethod,
		CACert:           profile.CACert,
		ClientCert:       profile.ClientCert,
		PrivateKey:       p.PrivateKey,
		PrivateKeySecret: p.PrivateKeySecret,
	}
	if err := backend.ValidateCredentials(credentials); err != nil {
		return err
	}
	if err := validateIPv4(profile.IPv4); err != nil {
		return err
	}
	if err := validateIPv6(profile.IPv6); err != nil {
		return err
	}
	if profile.MTU != 0 && (profile.MTU < 576 || profile.MTU > 9000) {
		return invalidConfig("MTU must be between 576 and 9000")
	}
	if profile.MAC != "" && !validMAC(profile.MAC) {
		return invalidConfig("MAC address must contain six hexadecimal octets")
	}
	if profile.BSSID != "" && !validMAC(profile.BSSID) {
		return invalidConfig("BSSID address must contain six hexadecimal octets")
	}
	return nil
}

func validateIPv4(config backend.IPv4Config) error {
	switch config.Mode {
	case "", backend.IPv4DHCP, backend.IPv4Disabled:
		return nil
	case backend.IPv4Manual:
	default:
		return invalidConfig("Unsupported IPv4 mode %q", config.Mode)
	}
	ip := net.ParseIP(config.Address)
	if ip == nil || ip.To4() == nil {
		return invalidConfig("Invalid static IPv4 address")
	}
	if config.Prefix < 0 || config.Prefix > 32 {
		return invalidConfig("IPv4 prefix must be between 0 and 32")
	}
	if config.Gateway != "" {
		gateway := net.ParseIP(config.Gateway)
		if gateway == nil || gateway.To4() == nil {
			return invalidConfig("Invalid IPv4 gateway")
		}
		_, subnet, err := net.ParseCIDR(fmt.Sprintf("%s/%d", config.Address, config.Prefix))
		if err != nil || !subnet.Contains(gateway) {
			return invalidConfig("IPv4 gateway must be inside the static subnet")
		}
	}
	for _, dns := range config.DNS {
		if net.ParseIP(dns) == nil {
			return invalidConfig("Invalid DNS server %q", dns)
		}
	}
	for _, domain := range config.Domains {
		if !validDomain(domain) {
			return invalidConfig("Invalid DNS search domain %q", domain)
		}
	}
	for _, route := range config.Routes {
		ip, network, err := net.ParseCIDR(route.Destination)
		if err != nil || ip.To4() == nil || network == nil {
			return invalidConfig("Invalid IPv4 route destination %q", route.Destination)
		}
		gateway := net.ParseIP(route.Gateway)
		if gateway == nil || gateway.To4() == nil {
			return invalidConfig("Invalid IPv4 route gateway %q", route.Gateway)
		}
	}
	return nil
}

func validateIPv6(config backend.IPv6Config) error {
	switch config.Mode {
	case "", backend.IPv6Auto, backend.IPv6LinkLocal, backend.IPv6Disabled:
		return nil
	case backend.IPv6Manual:
	default:
		return invalidConfig("Unsupported IPv6 mode %q", config.Mode)
	}
	ip := net.ParseIP(config.Address)
	if ip == nil || ip.To4() != nil {
		return invalidConfig("Invalid static IPv6 address")
	}
	if config.Prefix < 0 || config.Prefix > 128 {
		return invalidConfig("IPv6 prefix must be between 0 and 128")
	}
	if config.Gateway != "" {
		gateway := net.ParseIP(config.Gateway)
		if gateway == nil || gateway.To4() != nil {
			return invalidConfig("Invalid IPv6 gateway")
		}
	}
	for _, dns := range config.DNS {
		if net.ParseIP(dns) == nil {
			return invalidConfig("Invalid DNS server %q", dns)
		}
	}
	return nil
}

func validMAC(value string) bool {
	mac, err := net.ParseMAC(value)
	return err == nil && len(mac) == 6
}

func validDomain(value string) bool {
	if value == "" || len(value) > 253 || strings.HasPrefix(value, ".") || strings.HasSuffix(value, ".") {
		return false
	}
	for _, label := range strings.Split(value, ".") {
		if !domainLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func ValidateHostname(value string) error {
	if value == "" || len(value) > 253 {
		return invalidConfig("Hostname must contain 1-253 characters")
	}
	for _, label := range strings.Split(value, ".") {
		if !hostnameLabel.MatchString(label) {
			return invalidConfig("Hostname contains an invalid label")
		}
	}
	return nil
}

func validateInterfaceName(value string) error {
	if value == "" || len(value) > 15 || strings.ContainsAny(value, "/\\ \t\r\n\x00") || value == "." || value == ".." {
		return fmt.Errorf("invalid interface name")
	}
	return nil
}
