// Package diag implements the diagnostic engine, the stable error catalog,
// remediation policies, redacted reports, the connection assistant and
// pending-snapshot helpers. All system interaction goes through
// internal/backend.Backend; this package never executes commands or reads
// system files directly.
package diag

import "fmt"

// Severity is the stable severity label shown in the UI and reports.
type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityError    Severity = "error"
	SeverityCritical Severity = "critical"
)

// RemedyKind classifies how disruptive a remediation is.
type RemedyKind string

const (
	// RemedySafe does not interrupt connections or change unmanaged state.
	RemedySafe RemedyKind = "safe"
	// RemedyDisruptive may cut an active connection or change services.
	RemedyDisruptive RemedyKind = "disruptive"
	// RemedyDestructive deletes or overwrites configuration/state.
	RemedyDestructive RemedyKind = "destructive"
)

// Remedy describes one rung of a remediation ladder. Index is the position in
// ErrorSpec.Remedies and is passed to Backend.ApplyRemedy.
type Remedy struct {
	Kind        RemedyKind
	Description string
	MaxAttempts int
}

// ErrorSpec is the stable, user-facing description of one catalog error.
// Titles, causes and actions are English UI text and stay synchronized
// conceptually with docs/error-catalog.md.
type ErrorSpec struct {
	Code     string
	Title    string
	Layer    string
	Severity Severity
	Cause    string
	Action   string
	Remedies []Remedy
}

// NeedsConfirmation reports whether any remedy requires explicit confirmation.
func (s ErrorSpec) NeedsConfirmation() bool {
	for _, r := range s.Remedies {
		if r.Kind != RemedySafe {
			return true
		}
	}
	return false
}

// Summary returns the first remedy description, or the suggested action when
// no automatic remedy exists.
func (s ErrorSpec) Summary() string {
	if len(s.Remedies) == 0 {
		return s.Action
	}
	return s.Remedies[0].Description
}

var catalog = []ErrorSpec{
	{
		Code: "WPA-TUI-E001", Title: "Radio soft-blocked", Layer: "Radio", Severity: SeverityError,
		Cause:  "rfkill blocks the radio through software.",
		Action: "Unblock the radio and retry.",
		Remedies: []Remedy{
			{Kind: RemedySafe, Description: "Unblock the radio with rfkill and retry", MaxAttempts: 2},
		},
	},
	{
		Code: "WPA-TUI-E002", Title: "Radio hard-blocked", Layer: "Radio", Severity: SeverityError,
		Cause:  "A physical switch or BIOS/UEFI setting disables Wi-Fi.",
		Action: "Enable Wi-Fi physically or in BIOS/UEFI.",
	},
	{
		Code: "WPA-TUI-E003", Title: "No wireless interface", Layer: "Interface", Severity: SeverityCritical,
		Cause:  "No Wi-Fi adapter is present or its driver did not load.",
		Action: "Check hardware and driver in Diagnostics.",
	},
	{
		Code: "WPA-TUI-E004", Title: "Driver or firmware unavailable", Layer: "Interface", Severity: SeverityError,
		Cause:  "The driver is not loaded or its firmware is missing.",
		Action: "Review dmesg and install the firmware package (linux-firmware).",
		Remedies: []Remedy{
			{Kind: RemedyDisruptive, Description: "Reload the driver module", MaxAttempts: 1},
		},
	},
	{
		Code: "WPA-TUI-E005", Title: "Supplicant unavailable", Layer: "Service", Severity: SeverityError,
		Cause:  "wpa_supplicant is not running or does not expose a control interface.",
		Action: "Start or restart the service and verify the control socket.",
		Remedies: []Remedy{
			{Kind: RemedySafe, Description: "Start the supplicant service", MaxAttempts: 2},
			{Kind: RemedyDisruptive, Description: "Restart the supplicant service", MaxAttempts: 1},
		},
	},
	{
		Code: "WPA-TUI-E006", Title: "Invalid configuration", Layer: "Configuration", Severity: SeverityError,
		Cause:  "A configuration file or field is invalid.",
		Action: "Correct the field or restore a backup.",
		Remedies: []Remedy{
			{Kind: RemedyDisruptive, Description: "Restore the last valid configuration backup", MaxAttempts: 1},
			{Kind: RemedySafe, Description: "Regenerate the managed block from saved profiles", MaxAttempts: 2},
		},
	},
	{
		Code: "WPA-TUI-E007", Title: "Authentication failed", Layer: "Authentication", Severity: SeverityError,
		Cause:  "The password or credentials were rejected, or the security type mismatches.",
		Action: "Re-enter the password and verify the security type.",
		Remedies: []Remedy{
			{Kind: RemedySafe, Description: "Re-enter credentials", MaxAttempts: 3},
			{Kind: RemedySafe, Description: "Verify detected vs configured security type", MaxAttempts: 1},
		},
	},
	{
		Code: "WPA-TUI-E008", Title: "Network not found", Layer: "Authentication", Severity: SeverityWarning,
		Cause:  "The network is out of range or the SSID does not match.",
		Action: "Rescan and check the SSID, including hidden networks.",
		Remedies: []Remedy{
			{Kind: RemedySafe, Description: "Rescan and retry if the network appears", MaxAttempts: 2},
		},
	},
	{
		Code: "WPA-TUI-E009", Title: "DHCP timeout", Layer: "Addressing", Severity: SeverityError,
		Cause:  "The DHCP server did not respond or its address pool is exhausted.",
		Action: "Retry DHCP, check the router, or use a static IP.",
		Remedies: []Remedy{
			{Kind: RemedySafe, Description: "Renew the DHCP lease", MaxAttempts: 2},
			{Kind: RemedyDisruptive, Description: "Restart the DHCP service", MaxAttempts: 1},
			{Kind: RemedyDisruptive, Description: "Release and renew the lease", MaxAttempts: 1},
		},
	},
	{
		Code: "WPA-TUI-E010", Title: "No default gateway", Layer: "Routes", Severity: SeverityError,
		Cause:  "There is no default route after DHCP or the static configuration is wrong.",
		Action: "Check the gateway and IP, then reapply the configuration.",
		Remedies: []Remedy{
			{Kind: RemedySafe, Description: "Reapply interface and route configuration", MaxAttempts: 2},
		},
	},
	{
		Code: "WPA-TUI-E011", Title: "DNS failure", Layer: "DNS", Severity: SeverityWarning,
		Cause:  "No effective DNS servers are configured or they do not respond.",
		Action: "Apply the profile or DHCP DNS and review resolv.conf.",
		Remedies: []Remedy{
			{Kind: RemedySafe, Description: "Apply DNS from the profile or DHCP", MaxAttempts: 2},
			{Kind: RemedySafe, Description: "Try the user-configured alternative DNS", MaxAttempts: 1},
		},
	},
	{
		Code: "WPA-TUI-E012", Title: "No internet access", Layer: "Verification", Severity: SeverityWarning,
		Cause:  "The router is reachable but there is no internet access.",
		Action: "Check the router and ISP, then verify in Diagnostics.",
		Remedies: []Remedy{
			{Kind: RemedySafe, Description: "Repeat the connectivity verification", MaxAttempts: 1},
		},
	},
	{
		Code: "WPA-TUI-E013", Title: "Captive portal detected", Layer: "Verification", Severity: SeverityInfo,
		Cause:  "The network requires authentication through a web page.",
		Action: "Open the portal URL in a browser.",
	},
	{
		Code: "WPA-TUI-E014", Title: "Conflicting network manager", Layer: "System", Severity: SeverityWarning,
		Cause:  "NetworkManager, iwd or ConnMan is active and manages the interface.",
		Action: "Stop or disable the conflicting manager after confirmation.",
		Remedies: []Remedy{
			{Kind: RemedyDisruptive, Description: "Stop and disable the conflicting network manager", MaxAttempts: 1},
		},
	},
	{
		Code: "WPA-TUI-E015", Title: "Permission denied", Layer: "Privileges", Severity: SeverityError,
		Cause:  "A mutating operation was attempted without root privileges.",
		Action: "Run with sudo wpa-tui.",
	},
	{
		Code: "WPA-TUI-E016", Title: "Required tool missing", Layer: "System", Severity: SeverityError,
		Cause:  "A tool required by the backend is not installed.",
		Action: "Install the package listed in Diagnostics (see docs/backends.md).",
	},
	{
		Code: "WPA-TUI-E017", Title: "Operation timeout", Layer: "General", Severity: SeverityError,
		Cause:  "A command or stage exceeded its time limit.",
		Action: "Retry and review Diagnostics and Logs.",
		Remedies: []Remedy{
			{Kind: RemedySafe, Description: "Retry the stage or command once", MaxAttempts: 1},
		},
	},
	{
		Code: "WPA-TUI-E018", Title: "Unsupported security", Layer: "Authentication", Severity: SeverityError,
		Cause:  "The security type is not supported by wpa-tui or the tool.",
		Action: "Configure the network manually or update wpa-tui.",
	},
	{
		Code: "WPA-TUI-E019", Title: "Pending operation snapshot invalid", Layer: "Recovery", Severity: SeverityError,
		Cause:  "The pending operation snapshot is corrupt, incomplete, or does not match pending-op.json.",
		Action: "Review the snapshot in the state directory or restore the configuration manually; pending-op.json was kept for manual review.",
	},
}

var catalogByCode = func() map[string]ErrorSpec {
	m := make(map[string]ErrorSpec, len(catalog))
	for _, spec := range catalog {
		m[spec.Code] = spec
	}
	return m
}()

// All returns the complete catalog in stable code order.
func All() []ErrorSpec {
	out := make([]ErrorSpec, len(catalog))
	copy(out, catalog)
	return out
}

// Lookup returns the spec for a code. The code may be passed with or without
// the "WPA-TUI-" prefix.
func Lookup(code string) (ErrorSpec, bool) {
	if len(code) < len("WPA-TUI-") || code[:len("WPA-TUI-")] != "WPA-TUI-" {
		code = "WPA-TUI-" + code
	}
	spec, ok := catalogByCode[code]
	return spec, ok
}

// Code normalizes a short or full code to the canonical "WPA-TUI-Exxx" form.
func Code(short string) string {
	spec, ok := Lookup(short)
	if !ok {
		return "WPA-TUI-" + short
	}
	return spec.Code
}

// Validate checks that a spec is complete and internally consistent.
func (s ErrorSpec) Validate() error {
	if s.Code == "" || s.Title == "" || s.Cause == "" || s.Action == "" || s.Layer == "" {
		return fmt.Errorf("error spec %q has empty required fields", s.Code)
	}
	switch s.Severity {
	case SeverityInfo, SeverityWarning, SeverityError, SeverityCritical:
	default:
		return fmt.Errorf("error spec %q has invalid severity %q", s.Code, s.Severity)
	}
	for i, r := range s.Remedies {
		switch r.Kind {
		case RemedySafe, RemedyDisruptive, RemedyDestructive:
		default:
			return fmt.Errorf("error spec %q remedy %d has invalid kind %q", s.Code, i, r.Kind)
		}
		if r.Description == "" {
			return fmt.Errorf("error spec %q remedy %d has empty description", s.Code, i)
		}
		if r.MaxAttempts < 1 {
			return fmt.Errorf("error spec %q remedy %d has invalid max attempts %d", s.Code, i, r.MaxAttempts)
		}
	}
	return nil
}
