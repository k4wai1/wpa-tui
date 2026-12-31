package native

import (
	"context"
	"fmt"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/diag"
)

// Diagnose delegates to the single diagnostic orchestrator. The shared
// contract's boolean is true for QUICK and false for FULL.
func (b *Backend) Diagnose(ctx context.Context, quick bool) ([]backend.HealthCheck, error) {
	engine := diag.NewEngine(b)
	if quick {
		return engine.Quick(ctx), nil
	}
	return engine.Full(ctx), nil
}

// ApplyRemedy executes one zero-based catalog remedy. Policy, confirmation,
// attempt limits and backoff belong exclusively to diag.Remediator.
func (b *Backend) ApplyRemedy(ctx context.Context, code string, remedyIndex int) error {
	spec, ok := diag.Lookup(code)
	if !ok {
		return unsupportedRemedy("E006", "Unknown diagnostic error code", "The diagnostic error code is not present in the catalog.")
	}
	if remedyIndex < 0 || remedyIndex >= len(spec.Remedies) {
		return unsupportedRemedy("E006", "Invalid remedy index", fmt.Sprintf("Remedy index %d is outside the catalog ladder for %s.", remedyIndex, spec.Code))
	}
	short := strings.TrimPrefix(spec.Code, "WPA-TUI-")
	switch short {
	case "E001":
		return b.SetRadio(ctx, true)
	case "E004":
		return unsupportedRemedy("E018", "Unsupported remedy", "Driver reload is not exposed by the native backend; reload the driver manually.")
	case "E005":
		action := backend.ServiceStart
		if remedyIndex == 1 {
			action = backend.ServiceRestart
		}
		if err := b.ServiceControl(ctx, "wpa_supplicant", action); err != nil {
			return err
		}
		iface, err := b.activeInterface(ctx)
		if err != nil {
			return err
		}
		return b.WaitReady(ctx, "wpa_supplicant", iface, b.options.CommandTimeout)
	case "E006":
		switch remedyIndex {
		case 0:
			return b.restoreLatestWPAConfig(ctx)
		case 1:
			return b.regenerateManagedProfiles(ctx)
		}
	case "E007":
		return unsupportedRemedy("E006", "Connection context required", "Credential entry and security correction require the original connection request.")
	case "E008":
		return unsupportedRemedy("E006", "Connection context required", "Rescan-and-retry requires the SSID and original connection request.")
	case "E009":
		switch remedyIndex {
		case 0:
			return b.renewDHCP(ctx)
		case 1:
			if err := b.ServiceControl(ctx, "dhcpcd", backend.ServiceRestart); err != nil {
				return err
			}
			iface, err := b.activeInterface(ctx)
			if err != nil {
				return err
			}
			return b.WaitReady(ctx, "dhcpcd", iface, b.options.DHCPTimeout)
		case 2:
			return b.releaseAndRenewDHCP(ctx)
		}
	case "E010":
		if err := b.reapplyAddress(ctx); err != nil {
			return err
		}
		iface, err := b.activeInterface(ctx)
		if err != nil {
			return err
		}
		return b.Resolve(ctx, iface)
	case "E011":
		if remedyIndex != 0 {
			return unsupportedRemedy("E006", "DNS context required", "An alternative DNS server must be supplied by the user configuration.")
		}
		if err := b.reapplyAddress(ctx); err != nil {
			return err
		}
		iface, err := b.activeInterface(ctx)
		if err != nil {
			return err
		}
		return b.Resolve(ctx, iface)
	case "E012":
		iface, err := b.activeInterface(ctx)
		if err != nil {
			return err
		}
		verification, err := b.Verify(ctx, backend.VerifyOptions{Interface: iface, VerifyInternet: true, Timeout: b.options.VerifyTimeout})
		if err != nil {
			return err
		}
		if verification.Status != backend.ConnectionConnected {
			return backend.NewError("E012", "No internet access", verification.Message, "Check the router and ISP, then review Diagnostics.", "")
		}
		return nil
	case "E014":
		return unsupportedRemedy("E018", "Unsupported remedy", "Stopping and disabling a conflicting manager is not exposed as a single native operation.")
	case "E017":
		return unsupportedRemedy("E006", "Operation context required", "Retrying a timeout requires the original stage or command context.")
	default:
		return unsupportedRemedy("E006", "No automatic remedy", "The catalog does not define an automatic remedy for "+spec.Code+".")
	}
	return unsupportedRemedy("E006", "Unsupported remedy", "The requested catalog remedy is not implemented by the native backend.")
}

func unsupportedRemedy(code, title, action string) error {
	return backend.NewError(code, title, "The requested remedy cannot be completed through the available backend operations.", action, "")
}

// activeInterface prefers the interface that exposes a live supplicant
// control socket, so remedies target the radio in use instead of an arbitrary
// first wireless device.
func (b *Backend) activeInterface(ctx context.Context) (string, error) {
	if iface := b.wpaInterface(); iface != "" {
		return iface, nil
	}
	return b.firstInterface(ctx)
}

func (b *Backend) firstInterface(ctx context.Context) (string, error) {
	interfaces, err := b.Interfaces(ctx)
	if err != nil {
		return "", err
	}
	if len(interfaces) == 0 {
		return "", backend.NewError("E003", "No wireless interface", "No wireless interface is available for this remedy.", "Check the adapter and driver in Diagnostics.", "")
	}
	return interfaces[0].Name, nil
}

func (b *Backend) restoreLatestWPAConfig(ctx context.Context) error {
	return b.mutate(ctx, "remedy", func() error {
		backups, err := b.config.Backups(b.options.WPAConfig)
		if err != nil {
			return err
		}
		if len(backups) == 0 {
			return unsupportedRemedy("E006", "No configuration backup", "No supplicant configuration backup is available to restore.")
		}
		return b.config.Restore(ctx, b.options.WPAConfig, backups[0], 0o600, b.config.ValidateWPA)
	})
}

func (b *Backend) regenerateManagedProfiles(ctx context.Context) error {
	profiles, err := b.ListProfiles(ctx)
	if err != nil {
		return err
	}
	managed := 0
	for _, profile := range profiles {
		if !profile.Managed {
			continue
		}
		managed++
		if err := b.SaveProfile(ctx, profile); err != nil {
			return err
		}
	}
	if managed == 0 {
		return unsupportedRemedy("E006", "No managed profiles", "There are no managed profile blocks to regenerate.")
	}
	return nil
}

func (b *Backend) renewDHCP(ctx context.Context) error {
	iface, err := b.activeInterface(ctx)
	if err != nil {
		return err
	}
	profile := backend.Profile{SSID: "dhcp-remedy", Security: backend.SecurityOpen, IPv4: backend.IPv4Config{Mode: backend.IPv4DHCP}, IPv6: backend.IPv6Config{Mode: backend.IPv6Auto}}
	return b.ConfigureAddress(ctx, backend.ConnectRequest{Interface: iface, Profile: &profile})
}

func (b *Backend) releaseAndRenewDHCP(ctx context.Context) error {
	iface, err := b.activeInterface(ctx)
	if err != nil {
		return err
	}
	if err := b.mutate(ctx, "remedy", func() error {
		result, err := b.run(ctx, []string{"dhcpcd", "-k", iface}, b.options.CommandTimeout)
		if err != nil || result.ExitCode != 0 {
			return commandError(result, err, "The DHCP lease could not be released.")
		}
		return nil
	}); err != nil {
		return err
	}
	return b.renewDHCP(ctx)
}

func (b *Backend) reapplyAddress(ctx context.Context) error {
	iface, err := b.activeInterface(ctx)
	if err != nil {
		return err
	}
	request := backend.ConnectRequest{Interface: iface}
	state, statusErr := b.Status(ctx, iface)
	profiles, profilesErr := b.ListProfiles(ctx)
	if statusErr == nil && profilesErr == nil {
		for _, profile := range profiles {
			if profile.SSID == state.SSID {
				copy := profile
				request.Profile = &copy
				break
			}
		}
	}
	if request.Profile == nil {
		profile := backend.Profile{SSID: "dhcp-remedy", Security: backend.SecurityOpen, IPv4: backend.IPv4Config{Mode: backend.IPv4DHCP}, IPv6: backend.IPv6Config{Mode: backend.IPv6Auto}}
		request.Profile = &profile
	}
	return b.ConfigureAddress(ctx, request)
}

var _ backend.Backend = (*Backend)(nil)
