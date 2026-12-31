package diag

import (
	"fmt"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// maxDetailLines bounds how many evidence lines a finding carries so reports
// stay readable and bounded.
const maxDetailLines = 3

// Finding is the result of classifying raw or parsed diagnostic data. An empty
// Code means no problem was detected.
type Finding struct {
	Code   string
	Detail string
}

// OK reports whether the finding detected no problem.
func (f Finding) OK() bool { return f.Code == "" }

// ClassifyDmesg filters kernel log output for Wi-Fi driver/firmware failures
// and maps them to WPA-TUI-E004. It is a pure function: no dmesg is read here.
func ClassifyDmesg(raw string) Finding {
	var evidence []string
	firmwareIssue := false
	driverIssue := false
	for _, line := range strings.Split(raw, "\n") {
		lower := strings.ToLower(line)
		if !wifiRelated(lower) {
			continue
		}
		isFirmware := strings.Contains(lower, "firmware") || strings.Contains(lower, "ucode")
		isDriver := strings.Contains(lower, "driver") || strings.Contains(lower, "module")
		failed := strings.Contains(lower, "fail") || strings.Contains(lower, "error") ||
			strings.Contains(lower, "missing") || strings.Contains(lower, "not found") ||
			strings.Contains(lower, "no suitable") || strings.Contains(lower, "unable")
		if !failed {
			continue
		}
		if isFirmware {
			firmwareIssue = true
		}
		if isDriver {
			driverIssue = true
		}
		if len(evidence) < maxDetailLines {
			evidence = append(evidence, strings.TrimSpace(line))
		}
	}
	if !firmwareIssue && !driverIssue {
		return Finding{}
	}
	detail := "Kernel log shows Wi-Fi driver/firmware errors."
	if len(evidence) > 0 {
		detail += " Evidence: " + strings.Join(evidence, " | ")
	}
	return Finding{Code: Code("E004"), Detail: detail}
}

func wifiRelated(lower string) bool {
	for _, marker := range []string{"wifi", "wlan", "wlp", "iwlwifi", "ath9k", "ath10k", "ath11k", "brcmfmac", "rtl", "mt76", "firmware", "ucode"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// ClassifyRoutes maps parsed routes to WPA-TUI-E010 when no default gateway
// exists. Parsing raw `ip route` output lives in backend/parse; this classifier
// consumes the already-parsed routes so diag stays independent of parser
// implementation details.
func ClassifyRoutes(routes []backend.Route) Finding {
	if defaultGatewayFor(routes, "") != "" {
		return Finding{}
	}
	return Finding{
		Code:   Code("E010"),
		Detail: "No default gateway is present in the routing table.",
	}
}

// defaultGatewayFor returns the default-route gateway for a specific device,
// or any default route when device is empty. Other interfaces' routes are
// ignored so a Wi-Fi route is not hidden by an unrelated link (for example a
// USB-tethered phone).
func defaultGatewayFor(routes []backend.Route, device string) string {
	for _, route := range routes {
		switch route.Destination {
		case "default", "0.0.0.0/0", "::/0":
			if route.Gateway == "" || (device != "" && route.Device != "" && route.Device != device) {
				continue
			}
			return route.Gateway
		}
	}
	return ""
}

// ClassifyDNS maps parsed nameservers to WPA-TUI-E011 when none are configured.
func ClassifyDNS(nameservers []string) Finding {
	if len(nameservers) > 0 {
		return Finding{}
	}
	return Finding{
		Code:   Code("E011"),
		Detail: "No DNS nameservers are configured.",
	}
}

// ClassifyLink maps an association result to WPA-TUI-E008 when a connection
// attempt finds the interface not connected to any network.
func ClassifyLink(connected bool, ssid string) Finding {
	if connected {
		return Finding{}
	}
	detail := "The interface is not associated with any network."
	if ssid != "" {
		detail = fmt.Sprintf("The interface is not associated with %q.", backend.SanitizeSSID(ssid))
	}
	return Finding{Code: Code("E008"), Detail: detail}
}
