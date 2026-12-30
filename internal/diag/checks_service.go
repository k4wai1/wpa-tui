package diag

import (
	"context"
	"fmt"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// SupplicantCheck reports wpa_supplicant service health (E005).
func SupplicantCheck() Check {
	const id, title, layer = "supplicant", "Supplicant service", "Service"
	return CheckFunc{IDValue: id, TitleValue: title, LayerValue: layer, QuickValue: true,
		RunFunc: func(ctx context.Context, b backend.Backend) Result {
			state, err := b.ServiceStatus(ctx, "wpa_supplicant")
			if err != nil {
				return Skip(id, title, layer, "Service status unavailable: "+err.Error())
			}
			switch state {
			case backend.ServiceActive:
				return Pass(id, title, layer, "wpa_supplicant is active.")
			case backend.ServiceInactive:
				return Fail(id, title, layer, Code("E005"), "wpa_supplicant is not running.")
			case backend.ServiceFailed:
				return Fail(id, title, layer, Code("E005"), "wpa_supplicant is in a failed state.")
			default:
				return Warn(id, title, layer, Code("E005"), "wpa_supplicant state is unknown.")
			}
		}}
}

// DHCPCheck reports dhcpcd service health. An inactive service is only a
// warning because a static IP configuration is valid.
func DHCPCheck() Check {
	const id, title, layer = "dhcp", "DHCP service", "Service"
	return CheckFunc{IDValue: id, TitleValue: title, LayerValue: layer, QuickValue: false,
		RunFunc: func(ctx context.Context, b backend.Backend) Result {
			state, err := b.ServiceStatus(ctx, "dhcpcd")
			if err != nil {
				return Skip(id, title, layer, "Service status unavailable: "+err.Error())
			}
			switch state {
			case backend.ServiceActive:
				return Pass(id, title, layer, "dhcpcd is active.")
			case backend.ServiceInactive:
				return Warn(id, title, layer, "", "dhcpcd is inactive; a static IP configuration does not need it.")
			case backend.ServiceFailed:
				return Warn(id, title, layer, Code("E009"), "dhcpcd is in a failed state.")
			default:
				return Skip(id, title, layer, "dhcpcd state is unknown.")
			}
		}}
}

// ConflictsCheck reports other active network managers (E014) via preflight.
func ConflictsCheck() Check {
	const id, title, layer = "conflicts", "Network manager conflicts", "System"
	return CheckFunc{IDValue: id, TitleValue: title, LayerValue: layer, QuickValue: true,
		RunFunc: func(ctx context.Context, b backend.Backend) Result {
			ifaces, err := b.Interfaces(ctx)
			if err != nil {
				return Skip(id, title, layer, "Interface list unavailable: "+err.Error())
			}
			if len(ifaces) == 0 {
				return Skip(id, title, layer, "No interface to check for conflicts.")
			}
			pre, err := b.Preflight(ctx, ifaces[0].Name)
			if err != nil {
				return Skip(id, title, layer, "Preflight unavailable: "+err.Error())
			}
			if len(pre.Conflicts) == 0 {
				return Pass(id, title, layer, "No conflicting network manager detected.")
			}
			return Warn(id, title, layer, Code("E014"), "Conflicting manager(s): "+strings.Join(pre.Conflicts, ", "))
		}}
}

// ToolsCheck reports missing required tools (E016) from backend detection.
func ToolsCheck() Check {
	const id, title, layer = "tools", "Required tools", "System"
	return CheckFunc{IDValue: id, TitleValue: title, LayerValue: layer, QuickValue: false,
		RunFunc: func(ctx context.Context, b backend.Backend) Result {
			det, err := b.Detect(ctx)
			if err != nil {
				return Skip(id, title, layer, "Backend detection unavailable: "+err.Error())
			}
			if len(det.Missing) > 0 {
				return Fail(id, title, layer, Code("E016"), "Missing tool(s): "+strings.Join(det.Missing, ", "))
			}
			return Pass(id, title, layer, fmt.Sprintf("All required tools are present (init: %s).", det.InitSystem))
		}}
}

// PrivilegesCheck reports read-only mode (E015) when not running as root.
func PrivilegesCheck() Check {
	const id, title, layer = "privileges", "Privileges", "System"
	return CheckFunc{IDValue: id, TitleValue: title, LayerValue: layer, QuickValue: true,
		RunFunc: func(ctx context.Context, b backend.Backend) Result {
			if b.ReadOnly() {
				return Warn(id, title, layer, Code("E015"), "Read-only mode: mutations require root. Run with sudo wpa-tui.")
			}
			return Pass(id, title, layer, "Running with sufficient privileges for mutations.")
		}}
}
