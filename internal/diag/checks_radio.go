package diag

import (
	"context"
	"fmt"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// RadioCheck reports rfkill state: soft block (E001), hard block (E002) or on.
func RadioCheck() Check {
	const id, title, layer = "radio", "Radio", "Radio"
	return CheckFunc{IDValue: id, TitleValue: title, LayerValue: layer, QuickValue: true,
		RunFunc: func(ctx context.Context, b backend.Backend) Result {
			state, err := b.RadioState(ctx)
			if err != nil {
				return Skip(id, title, layer, "Radio state unavailable: "+err.Error())
			}
			switch state {
			case backend.RadioSoftBlocked:
				return Fail(id, title, layer, Code("E001"), "The radio is soft-blocked by rfkill.")
			case backend.RadioHardBlocked:
				return Fail(id, title, layer, Code("E002"), "The radio is hard-blocked by a physical switch or BIOS/UEFI.")
			case backend.RadioOff:
				return Warn(id, title, layer, "", "The radio is off.")
			default:
				return Pass(id, title, layer, "The radio is on and not blocked.")
			}
		}}
}

// InterfaceCheck reports whether any wireless interface exists (E003).
func InterfaceCheck() Check {
	const id, title, layer = "interface", "Wireless interface", "Interface"
	return CheckFunc{IDValue: id, TitleValue: title, LayerValue: layer, QuickValue: true,
		RunFunc: func(ctx context.Context, b backend.Backend) Result {
			ifaces, err := b.Interfaces(ctx)
			if err != nil {
				return Skip(id, title, layer, "Interface list unavailable: "+err.Error())
			}
			if len(ifaces) == 0 {
				return Fail(id, title, layer, Code("E003"), "No wireless interface was detected.")
			}
			names := make([]string, 0, len(ifaces))
			for _, iface := range ifaces {
				names = append(names, iface.Name)
			}
			return Pass(id, title, layer, fmt.Sprintf("Detected %d interface(s): %s.", len(ifaces), strings.Join(names, ", ")))
		}}
}

// DriverCheck reports whether every interface has a bound driver (E004).
func DriverCheck() Check {
	const id, title, layer = "driver", "Driver", "Interface"
	return CheckFunc{IDValue: id, TitleValue: title, LayerValue: layer, QuickValue: true,
		RunFunc: func(ctx context.Context, b backend.Backend) Result {
			ifaces, err := b.Interfaces(ctx)
			if err != nil {
				return Skip(id, title, layer, "Interface list unavailable: "+err.Error())
			}
			if len(ifaces) == 0 {
				return Skip(id, title, layer, "No interface to inspect for a driver.")
			}
			var missing []string
			for _, iface := range ifaces {
				if strings.TrimSpace(iface.Driver) == "" {
					missing = append(missing, iface.Name)
				}
			}
			if len(missing) > 0 {
				return Fail(id, title, layer, Code("E004"), "No driver bound to: "+strings.Join(missing, ", "))
			}
			return Pass(id, title, layer, "All interfaces have a bound driver.")
		}}
}
