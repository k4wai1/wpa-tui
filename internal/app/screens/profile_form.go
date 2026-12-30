package screens

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/config/dhcpcd"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

// profileFieldError associates a validation message with a form field.
type profileFieldError struct {
	Field   string
	Message string
}

func addAdvancedFields(form *ui.FormModel) {
	form.AddField("ipv4_mode", "IPv4 Mode", "dhcp, manual or disabled", false)
	form.AddField("ipv4_addr", "IPv4 Address", "e.g. 192.168.1.100", false)
	form.AddField("ipv4_prefix", "IPv4 Prefix", "0-32", false)
	form.AddField("ipv4_gw", "IPv4 Gateway", "e.g. 192.168.1.1", false)
	form.AddField("ipv4_dns", "IPv4 DNS", "comma-separated addresses", false)
	form.AddField("ipv4_domains", "IPv4 Search Domains", "comma-separated domains", false)
	form.AddField("ipv4_routes", "IPv4 Routes", "CIDR via gateway; separate routes with ;", false)
	form.AddField("ipv6_mode", "IPv6 Mode", "auto, manual, link-local or disabled", false)
	form.AddField("ipv6_addr", "IPv6 Address", "e.g. 2001:db8::100", false)
	form.AddField("ipv6_prefix", "IPv6 Prefix", "0-128", false)
	form.AddField("ipv6_gw", "IPv6 Gateway", "e.g. 2001:db8::1", false)
	form.AddField("ipv6_dns", "IPv6 DNS", "comma-separated addresses", false)
	form.AddField("mtu", "MTU", "576-9000, or 0 for system default", false)
	form.AddField("mac", "MAC Address", "xx:xx:xx:xx:xx:xx, or blank", false)
}

func setAdvancedFormValues(form *ui.FormModel, profile backend.Profile) {
	if profile.IPv4.Mode == "" {
		profile.IPv4.Mode = backend.IPv4DHCP
	}
	if profile.IPv6.Mode == "" {
		profile.IPv6.Mode = backend.IPv6Auto
	}
	form.SetValue("ipv4_mode", string(profile.IPv4.Mode))
	form.SetValue("ipv4_addr", profile.IPv4.Address)
	form.SetValue("ipv4_prefix", strconv.Itoa(profile.IPv4.Prefix))
	form.SetValue("ipv4_gw", profile.IPv4.Gateway)
	form.SetValue("ipv4_dns", strings.Join(profile.IPv4.DNS, ","))
	form.SetValue("ipv4_domains", strings.Join(profile.IPv4.Domains, ","))
	form.SetValue("ipv4_routes", formatRoutes(profile.IPv4.Routes))
	form.SetValue("ipv6_mode", string(profile.IPv6.Mode))
	form.SetValue("ipv6_addr", profile.IPv6.Address)
	form.SetValue("ipv6_prefix", strconv.Itoa(profile.IPv6.Prefix))
	form.SetValue("ipv6_gw", profile.IPv6.Gateway)
	form.SetValue("ipv6_dns", strings.Join(profile.IPv6.DNS, ","))
	form.SetValue("mtu", strconv.Itoa(profile.MTU))
	form.SetValue("mac", profile.MAC)
}

// advancedProfileFromForm parses and validates every advanced field. It uses
// the configuration package validators so the connect flow and profile editor
// enforce exactly the same network rules.
func advancedProfileFromForm(form *ui.FormModel, base backend.Profile) (backend.Profile, []profileFieldError) {
	profile := base
	var errs []profileFieldError

	profile.IPv4.Mode = backend.IPv4Mode(strings.ToLower(strings.TrimSpace(form.Value("ipv4_mode"))))
	switch profile.IPv4.Mode {
	case backend.IPv4DHCP, backend.IPv4Manual, backend.IPv4Disabled:
	default:
		errs = append(errs, profileFieldError{Field: "ipv4_mode", Message: "IPv4 mode must be dhcp, manual or disabled"})
	}
	profile.IPv4.Address = strings.TrimSpace(form.Value("ipv4_addr"))
	profile.IPv4.Gateway = strings.TrimSpace(form.Value("ipv4_gw"))
	profile.IPv4.Prefix = parseIntField(form, "ipv4_prefix", 0, &errs)
	profile.IPv4.DNS = splitList(form.Value("ipv4_dns"))
	profile.IPv4.Domains = splitList(form.Value("ipv4_domains"))
	profile.IPv4.Routes, errs = parseRoutes(form.Value("ipv4_routes"), errs)

	profile.IPv6.Mode = backend.IPv6Mode(strings.ToLower(strings.TrimSpace(form.Value("ipv6_mode"))))
	switch profile.IPv6.Mode {
	case backend.IPv6Auto, backend.IPv6Manual, backend.IPv6LinkLocal, backend.IPv6Disabled:
	default:
		errs = append(errs, profileFieldError{Field: "ipv6_mode", Message: "IPv6 mode must be auto, manual, link-local or disabled"})
	}
	profile.IPv6.Address = strings.TrimSpace(form.Value("ipv6_addr"))
	profile.IPv6.Gateway = strings.TrimSpace(form.Value("ipv6_gw"))
	profile.IPv6.Prefix = parseIntField(form, "ipv6_prefix", 0, &errs)
	profile.IPv6.DNS = splitList(form.Value("ipv6_dns"))

	profile.MTU = parseIntField(form, "mtu", 0, &errs)
	profile.MAC = strings.TrimSpace(form.Value("mac"))

	for _, fieldErr := range dhcpcd.ValidateIPv4(profile.IPv4) {
		errs = append(errs, profileFieldError{Field: advancedFieldKey(fieldErr.Field), Message: fieldErr.Message})
	}
	for _, fieldErr := range dhcpcd.ValidateIPv6(profile.IPv6) {
		errs = append(errs, profileFieldError{Field: advancedFieldKey(fieldErr.Field), Message: fieldErr.Message})
	}
	if err := dhcpcd.ValidateMTU(profile.MTU); err != nil {
		errs = append(errs, profileFieldError{Field: "mtu", Message: err.Error()})
	}
	if err := dhcpcd.ValidateMAC(profile.MAC); err != nil {
		errs = append(errs, profileFieldError{Field: "mac", Message: err.Error()})
	}
	return profile, uniqueFieldErrors(errs)
}

func parseIntField(form *ui.FormModel, key string, defaultValue int, errs *[]profileFieldError) int {
	value := strings.TrimSpace(form.Value(key))
	if value == "" {
		return defaultValue
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		*errs = append(*errs, profileFieldError{Field: key, Message: "Must be a whole number"})
		return defaultValue
	}
	return parsed
}

func splitList(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if item := strings.TrimSpace(part); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func parseRoutes(value string, errs []profileFieldError) ([]backend.Route, []profileFieldError) {
	if strings.TrimSpace(value) == "" {
		return nil, errs
	}
	entries := strings.Split(value, ";")
	routes := make([]backend.Route, 0, len(entries))
	for _, entry := range entries {
		fields := strings.Fields(entry)
		if len(fields) != 3 || !strings.EqualFold(fields[1], "via") {
			errs = append(errs, profileFieldError{Field: "ipv4_routes", Message: fmt.Sprintf("Invalid route %q (expected CIDR via gateway)", strings.TrimSpace(entry))})
			continue
		}
		routes = append(routes, backend.Route{Destination: fields[0], Gateway: fields[2]})
	}
	return routes, errs
}

func formatRoutes(routes []backend.Route) string {
	entries := make([]string, len(routes))
	for i, route := range routes {
		entries[i] = route.Destination + " via " + route.Gateway
	}
	return strings.Join(entries, "; ")
}

func advancedFieldKey(field string) string {
	if index := strings.Index(field, "["); index >= 0 {
		field = field[:index]
	}
	switch field {
	case "ipv4.address":
		return "ipv4_addr"
	case "ipv4.prefix":
		return "ipv4_prefix"
	case "ipv4.gateway":
		return "ipv4_gw"
	case "ipv4.dns":
		return "ipv4_dns"
	case "ipv4.domains":
		return "ipv4_domains"
	case "ipv4.routes":
		return "ipv4_routes"
	case "ipv6.address":
		return "ipv6_addr"
	case "ipv6.prefix":
		return "ipv6_prefix"
	case "ipv6.gateway":
		return "ipv6_gw"
	case "ipv6.dns":
		return "ipv6_dns"
	default:
		return field
	}
}

func uniqueFieldErrors(errs []profileFieldError) []profileFieldError {
	seen := make(map[string]bool, len(errs))
	result := make([]profileFieldError, 0, len(errs))
	for _, err := range errs {
		key := err.Field + "\x00" + err.Message
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, err)
	}
	return result
}

func setProfileFieldErrors(form *ui.FormModel, errs []profileFieldError) {
	for _, err := range errs {
		form.SetError(err.Field, err.Message)
	}
}

func credentialsForProfile(profile backend.Profile) backend.Credentials {
	return backend.Credentials{
		Security:         profile.Security,
		Secret:           profile.Secret,
		Identity:         profile.Identity,
		AnonymousID:      profile.AnonymousID,
		EAPMethod:        profile.EAPMethod,
		CACert:           profile.CACert,
		ClientCert:       profile.ClientCert,
		PrivateKey:       profile.PrivateKey,
		PrivateKeySecret: profile.PrivateKeySecret,
	}
}

func applyCredentialsToProfile(profile *backend.Profile, credentials backend.Credentials) {
	profile.Security = credentials.Security
	profile.Secret = credentials.Secret
	profile.Identity = credentials.Identity
	profile.AnonymousID = credentials.AnonymousID
	profile.EAPMethod = credentials.EAPMethod
	profile.CACert = credentials.CACert
	profile.ClientCert = credentials.ClientCert
	profile.PrivateKey = credentials.PrivateKey
	profile.PrivateKeySecret = credentials.PrivateKeySecret
}

func normalizeSecurity(value string) backend.Security {
	normalized := strings.ToUpper(strings.TrimSpace(value))
	switch {
	case normalized == "", normalized == "OPEN", normalized == "NONE":
		return backend.SecurityOpen
	case strings.Contains(normalized, "ENTERPRISE"), strings.Contains(normalized, "802.1X"), strings.Contains(normalized, "EAP"):
		return backend.SecurityEnterprise
	case strings.Contains(normalized, "WEP"):
		return backend.SecurityWEP
	case strings.Contains(normalized, "SAE") && strings.Contains(normalized, "PSK"), strings.Contains(normalized, "WPA3") && strings.Contains(normalized, "WPA2"), normalized == "MIXED":
		return backend.SecurityMixed
	case strings.Contains(normalized, "SAE"), strings.Contains(normalized, "WPA3"):
		return backend.SecurityWPA3
	case strings.Contains(normalized, "WPA2"), strings.Contains(normalized, "RSN"):
		return backend.SecurityWPA2
	case strings.Contains(normalized, "WPA"):
		return backend.SecurityWPA
	default:
		return backend.Security(strings.TrimSpace(value))
	}
}

func parseYesNo(value string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "true", "enabled", "on", "1":
		return true, true
	case "no", "false", "disabled", "off", "0":
		return false, true
	default:
		return false, false
	}
}
