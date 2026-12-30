package native

import (
	"context"
	"sort"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/backend/parse"
)

func (b *Backend) Scan(ctx context.Context, iface string) (backend.ScanResult, error) {
	result := backend.ScanResult{Interface: iface, Timestamp: b.now()}
	if iface == "" {
		return result, backend.NewError("E003", "No wireless interface", "Select a wireless interface before scanning.", "Select an interface and try again.", "")
	}
	radio, err := b.RadioState(ctx)
	if err != nil {
		return result, err
	}
	switch radio {
	case backend.RadioHardBlocked:
		return result, backend.NewError("E002", "Radio hard-blocked", "A physical switch or firmware setting disables Wi-Fi.", "Enable Wi-Fi physically or in BIOS/UEFI.", "")
	case backend.RadioSoftBlocked:
		return result, backend.NewError("E001", "Radio soft-blocked", "Wi-Fi is blocked by the operating system.", "Unblock the radio and try again.", "")
	case backend.RadioOff:
		return result, backend.NewError("E003", "No wireless interface", "No active Wi-Fi radio was detected.", "Check the adapter and driver in Diagnostics.", "")
	}

	iwResult, iwErr := b.run(ctx, []string{"iw", "dev", iface, "scan"}, b.options.ScanTimeout)
	if iwErr == nil && iwResult.ExitCode == 0 && !iwResult.TimedOut {
		result.Networks = backend.GroupNetworks(parse.ParseIW(iwResult.Stdout))
	} else {
		wpaResult, err := b.scanWPA(ctx, iface)
		if err != nil {
			if iwErr != nil {
				return result, iwErr
			}
			return result, commandError(iwResult, nil, "The wireless scan failed.")
		}
		result.Networks = backend.GroupNetworks(parse.ParseWPAScanResults(wpaResult))
	}
	b.annotateNetworks(ctx, iface, result.Networks)
	sort.SliceStable(result.Networks, func(i, j int) bool {
		a, c := result.Networks[i], result.Networks[j]
		if a.Connected != c.Connected {
			return a.Connected
		}
		if a.Saved != c.Saved {
			return a.Saved
		}
		if a.SignalDBM != c.SignalDBM {
			return a.SignalDBM > c.SignalDBM
		}
		return a.SSID < c.SSID
	})
	if len(result.Networks) > backend.MaxNetworks {
		result.Networks = result.Networks[:backend.MaxNetworks]
		result.Truncated = true
	}
	return result, nil
}

func (b *Backend) scanWPA(ctx context.Context, iface string) (string, error) {
	base := []string{"wpa_cli", "-p", b.options.ControlDir, "-i", iface}
	scan, err := b.run(ctx, appendArgv(base, "scan"), b.options.ScanTimeout)
	if err != nil {
		return "", err
	}
	if scan.ExitCode != 0 {
		return "", commandError(scan, nil, "The supplicant could not start a scan.")
	}
	results, err := b.run(ctx, appendArgv(base, "scan_results"), b.options.ScanTimeout)
	if err != nil {
		return "", err
	}
	if results.ExitCode != 0 {
		return "", commandError(results, nil, "The supplicant scan results could not be read.")
	}
	return results.Stdout, nil
}

func appendArgv(base []string, values ...string) []string {
	result := append([]string(nil), base...)
	return append(result, values...)
}

func (b *Backend) annotateNetworks(ctx context.Context, iface string, networks []backend.Network) {
	profiles, err := b.ListProfiles(ctx)
	saved := make(map[string]bool)
	if err == nil {
		for _, profile := range profiles {
			saved[profile.SSID] = true
		}
	}
	state, err := b.Status(ctx, iface)
	connectedSSID := ""
	if err == nil && state.Status == backend.ConnectionConnected {
		connectedSSID = state.SSID
	}
	for index := range networks {
		networks[index].Saved = saved[networks[index].RawSSID] || saved[networks[index].SSID]
		networks[index].Connected = connectedSSID != "" && (networks[index].RawSSID == connectedSSID || networks[index].SSID == connectedSSID)
	}
}
