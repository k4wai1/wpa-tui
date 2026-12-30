package fake

import (
	"fmt"
	"net"
	"regexp"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

var (
	fakeProfileID   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
	fakeDomainLabel = regexp.MustCompile(`^[A-Za-z0-9_](?:[A-Za-z0-9_-]{0,61}[A-Za-z0-9_])?$`)
)

func fakeInvalidConfig(format string, args ...any) error {
	return backend.NewError("E006", "Invalid configuration", fmt.Sprintf(format, args...), "Correct the configuration and try again.", "")
}

// validateFakeProfile mirrors the native validation rules while keeping the
// fake independent of the native package and its operating-system dependencies.
func validateFakeProfile(profile backend.Profile) error {
	if len([]byte(profile.SSID)) < 1 || len([]byte(profile.SSID)) > 32 {
		return fakeInvalidConfig("SSID must contain 1-32 bytes")
	}
	if profile.ID != "" && !fakeProfileID.MatchString(profile.ID) {
		return fakeInvalidConfig("Profile ID contains unsupported characters")
	}
	if profile.Priority < 0 || profile.Priority > 100 {
		return fakeInvalidConfig("Priority must be between 0 and 100")
	}
	credentials := backend.Credentials{
		Security: profile.Security, Secret: profile.Secret, Identity: profile.Identity,
		AnonymousID: profile.AnonymousID, EAPMethod: profile.EAPMethod,
		CACert: profile.CACert, ClientCert: profile.ClientCert,
		PrivateKey: profile.PrivateKey, PrivateKeySecret: profile.PrivateKeySecret,
	}
	if err := backend.ValidateCredentials(credentials); err != nil {
		return err
	}
	if err := validateFakeIPv4(profile.IPv4); err != nil {
		return err
	}
	if err := validateFakeIPv6(profile.IPv6); err != nil {
		return err
	}
	if profile.MTU != 0 && (profile.MTU < 576 || profile.MTU > 9000) {
		return fakeInvalidConfig("MTU must be between 576 and 9000")
	}
	if profile.MAC != "" && !validFakeMAC(profile.MAC) {
		return fakeInvalidConfig("MAC address must contain six hexadecimal octets")
	}
	if profile.BSSID != "" && !validFakeMAC(profile.BSSID) {
		return fakeInvalidConfig("BSSID address must contain six hexadecimal octets")
	}
	return nil
}

func validateFakeIPv4(config backend.IPv4Config) error {
	switch config.Mode {
	case "", backend.IPv4DHCP, backend.IPv4Disabled:
		return nil
	case backend.IPv4Manual:
	default:
		return fakeInvalidConfig("Unsupported IPv4 mode %q", config.Mode)
	}
	ip := net.ParseIP(config.Address)
	if ip == nil || ip.To4() == nil {
		return fakeInvalidConfig("Invalid static IPv4 address")
	}
	if config.Prefix < 0 || config.Prefix > 32 {
		return fakeInvalidConfig("IPv4 prefix must be between 0 and 32")
	}
	if config.Gateway != "" {
		gateway := net.ParseIP(config.Gateway)
		if gateway == nil || gateway.To4() == nil {
			return fakeInvalidConfig("Invalid IPv4 gateway")
		}
		_, subnet, err := net.ParseCIDR(fmt.Sprintf("%s/%d", config.Address, config.Prefix))
		if err != nil || !subnet.Contains(gateway) {
			return fakeInvalidConfig("IPv4 gateway must be inside the static subnet")
		}
	}
	for _, dns := range config.DNS {
		if net.ParseIP(dns) == nil {
			return fakeInvalidConfig("Invalid DNS server %q", dns)
		}
	}
	for _, domain := range config.Domains {
		if !validFakeDomain(domain) {
			return fakeInvalidConfig("Invalid DNS search domain %q", domain)
		}
	}
	for _, route := range config.Routes {
		ip, network, err := net.ParseCIDR(route.Destination)
		if err != nil || ip.To4() == nil || network == nil {
			return fakeInvalidConfig("Invalid IPv4 route destination %q", route.Destination)
		}
		gateway := net.ParseIP(route.Gateway)
		if gateway == nil || gateway.To4() == nil {
			return fakeInvalidConfig("Invalid IPv4 route gateway %q", route.Gateway)
		}
	}
	return nil
}

func validateFakeIPv6(config backend.IPv6Config) error {
	switch config.Mode {
	case "", backend.IPv6Auto, backend.IPv6LinkLocal, backend.IPv6Disabled:
		return nil
	case backend.IPv6Manual:
	default:
		return fakeInvalidConfig("Unsupported IPv6 mode %q", config.Mode)
	}
	ip := net.ParseIP(config.Address)
	if ip == nil || ip.To4() != nil {
		return fakeInvalidConfig("Invalid static IPv6 address")
	}
	if config.Prefix < 0 || config.Prefix > 128 {
		return fakeInvalidConfig("IPv6 prefix must be between 0 and 128")
	}
	if config.Gateway != "" {
		gateway := net.ParseIP(config.Gateway)
		if gateway == nil || gateway.To4() != nil {
			return fakeInvalidConfig("Invalid IPv6 gateway")
		}
	}
	for _, dns := range config.DNS {
		if net.ParseIP(dns) == nil {
			return fakeInvalidConfig("Invalid DNS server %q", dns)
		}
	}
	return nil
}

func validFakeMAC(value string) bool {
	mac, err := net.ParseMAC(value)
	return err == nil && len(mac) == 6
}

func validFakeDomain(value string) bool {
	if value == "" || len(value) > 253 || strings.HasPrefix(value, ".") || strings.HasSuffix(value, ".") {
		return false
	}
	for _, label := range strings.Split(value, ".") {
		if !fakeDomainLabel.MatchString(label) {
			return false
		}
	}
	return true
}
