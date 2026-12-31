package native

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/backend/parse"
)

func (b *Backend) Preflight(ctx context.Context, iface string) (backend.PreflightResult, error) {
	result := backend.PreflightResult{Root: !b.ReadOnly(), Radio: backend.RadioOff}
	detection, err := b.Detect(ctx)
	if err == nil {
		result.MissingTools = detection.Missing
	}
	interfaces, err := b.Interfaces(ctx)
	if err == nil {
		for _, info := range interfaces {
			if info.Name == iface {
				result.Interface = true
				result.Driver = info.Driver != ""
				break
			}
		}
	}
	if radio, err := b.RadioState(ctx); err == nil {
		result.Radio = radio
	}
	if state, err := b.services.Status(ctx, "wpa_supplicant"); err == nil {
		result.Supplicant = state == backend.ServiceActive
	}
	base := []string{"wpa_cli", "-p", b.options.ControlDir, "-i", iface}
	if status, err := b.run(ctx, appendArgv(base, "status"), b.options.CommandTimeout); err == nil && status.ExitCode == 0 {
		result.ControlReady = true
	} else if info, statErr := os.Stat(b.options.ControlDir + string(os.PathSeparator) + iface); statErr == nil && info.Mode()&os.ModeSocket != 0 {
		result.ControlReady = true
	}
	for _, service := range []string{"NetworkManager", "iwd", "connman"} {
		if state, err := b.services.Status(ctx, service); err == nil && state == backend.ServiceActive {
			result.Conflicts = append(result.Conflicts, service)
		}
	}
	return result, nil
}

func (b *Backend) Prepare(ctx context.Context, iface string) error {
	return b.mutate(ctx, "connection", func() error {
		if err := validateInterfaceName(iface); err != nil {
			return invalidConfig("Invalid interface name")
		}
		radio, err := b.RadioState(ctx)
		if err != nil {
			return err
		}
		switch radio {
		case backend.RadioHardBlocked:
			return backend.NewError("E002", "Radio hard-blocked", "Wi-Fi is disabled by a physical switch or firmware.", "Enable Wi-Fi physically or in BIOS/UEFI.", "")
		case backend.RadioSoftBlocked:
			if err := b.setRadioLocked(ctx, true); err != nil {
				return err
			}
		case backend.RadioOff:
			return backend.NewError("E003", "No wireless interface", "No active Wi-Fi radio was detected.", "Check the adapter and driver in Diagnostics.", "")
		}
		if err := b.setLinkLocked(ctx, iface, true); err != nil {
			return err
		}
		state, err := b.services.Status(ctx, "wpa_supplicant")
		if err != nil {
			return err
		}
		if state != backend.ServiceActive {
			if err := b.services.Control(ctx, "wpa_supplicant", backend.ServiceStart); err != nil {
				return backend.NewError("E005", "Supplicant unavailable", "wpa_supplicant could not be started.", "Review Diagnostics and start the service.", sanitizeTechnical(err.Error()))
			}
		}
		if err := b.services.WaitReady(ctx, "wpa_supplicant", iface, b.options.CommandTimeout); err != nil {
			return backend.NewError("E005", "Supplicant unavailable", "wpa_supplicant did not expose a ready control interface.", "Review the supplicant service and control socket.", sanitizeTechnical(err.Error()))
		}
		return nil
	})
}

func (b *Backend) Authenticate(ctx context.Context, request backend.ConnectRequest) error {
	return b.mutate(ctx, "connection", func() error {
		if err := validateInterfaceName(request.Interface); err != nil {
			return invalidConfig("Invalid interface name")
		}
		profile, credentials, err := profileForRequest(request)
		if err != nil {
			return err
		}
		if err := backend.ValidateCredentials(credentials); err != nil {
			return err
		}
		profile.Security = credentials.Security
		profile.Secret = credentials.Secret
		profile.Identity = credentials.Identity
		profile.AnonymousID = credentials.AnonymousID
		profile.EAPMethod = credentials.EAPMethod
		profile.CACert = credentials.CACert
		profile.ClientCert = credentials.ClientCert
		profile.PrivateKey = credentials.PrivateKey
		profile.PrivateKeySecret = credentials.PrivateKeySecret
		temporary := !request.SaveProfile && request.Profile == nil
		needsWrite := temporary || request.SaveProfile
		if needsWrite {
			profile.Managed = true
			if err := b.saveProfileLocked(ctx, profile, false); err != nil {
				return err
			}
		}
		if temporary {
			defer b.cleanupTemporaryProfile(profile.ID)
		}
		base := []string{"wpa_cli", "-p", b.options.ControlDir, "-i", request.Interface}
		reconfigure, err := b.run(ctx, appendArgv(base, "reconfigure"), b.options.CommandTimeout)
		if err != nil || reconfigure.ExitCode != 0 || wpaFailed(reconfigure.Stdout) {
			return commandError(reconfigure, err, "The supplicant rejected the network configuration.")
		}
		list, err := b.run(ctx, appendArgv(base, "list_networks"), b.options.CommandTimeout)
		if err != nil || list.ExitCode != 0 {
			return commandError(list, err, "Saved supplicant networks could not be listed.")
		}
		id, found := parse.ParseWPAListNetworks(list.Stdout, profile.SSID)
		if !found {
			return backend.NewError("E008", "Network not found", "The configured network is not present in the supplicant.", "Rescan and check the SSID and security.", sanitizeTechnical(list.Stdout))
		}
		selected, err := b.run(ctx, appendArgv(base, "select_network", id), b.options.CommandTimeout)
		if err != nil || selected.ExitCode != 0 || wpaFailed(selected.Stdout) {
			return commandError(selected, err, "The supplicant could not select the network.")
		}
		if err := b.waitForAssociation(ctx, base, profile.SSID); err != nil {
			return err
		}
		if request.SaveProfile {
			metadata, metaErr := b.loadMetadata()
			if metaErr == nil {
				meta := metadata.Networks[profile.ID]
				meta.LastConnected = b.now()
				metadata.Networks[profile.ID] = meta
				_ = b.saveMetadata(metadata)
			}
		}
		b.addLog("info", "Authenticated to Wi-Fi network "+backend.SanitizeSSID(profile.SSID))
		return nil
	})
}

func profileForRequest(request backend.ConnectRequest) (backend.Profile, backend.Credentials, error) {
	profile := backend.Profile{}
	if request.Profile != nil {
		profile = *request.Profile
	}
	if profile.SSID == "" {
		profile.SSID = request.Network.SSID
	}
	if profile.SSID == "" {
		profile.SSID = request.Network.RawSSID
	}
	credentials := request.Credentials
	if credentials.Security == "" {
		credentials.Security = profile.Security
	}
	if credentials.Security == "" {
		credentials.Security = backend.Security(request.Network.Security)
	}
	if credentials.Security == "" {
		credentials.Security = backend.SecurityOpen
	}
	if !credentials.Secret.Set() {
		credentials.Secret = profile.Secret
	}
	if credentials.Identity == "" {
		credentials.Identity = profile.Identity
	}
	if credentials.AnonymousID == "" {
		credentials.AnonymousID = profile.AnonymousID
	}
	if credentials.EAPMethod == "" {
		credentials.EAPMethod = profile.EAPMethod
	}
	if credentials.CACert == "" {
		credentials.CACert = profile.CACert
	}
	if credentials.ClientCert == "" {
		credentials.ClientCert = profile.ClientCert
	}
	if credentials.PrivateKey == "" {
		credentials.PrivateKey = profile.PrivateKey
	}
	if !credentials.PrivateKeySecret.Set() {
		credentials.PrivateKeySecret = profile.PrivateKeySecret
	}
	profile.Security = credentials.Security
	if request.Hidden {
		profile.Hidden = true
	}
	if profile.ID == "" {
		profile.ID = profileIDFromSSID(profile.SSID)
	}
	return profile, credentials, nil
}

func wpaFailed(output string) bool {
	return strings.Contains(strings.ToUpper(output), "FAIL")
}

func (b *Backend) waitForAssociation(ctx context.Context, base []string, ssid string) error {
	timeout := b.options.AuthTimeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	lastState := "UNKNOWN"
	handshakeSeen := false
	for {
		result, err := b.run(ctx, appendArgv(base, "status"), b.options.CommandTimeout)
		if err != nil {
			return err
		}
		values := parse.ParseWPAStatus(result.Stdout)
		lastState = values["wpa_state"]
		switch strings.ToUpper(lastState) {
		case "COMPLETED":
			if values["ssid"] == "" || values["ssid"] == ssid {
				return nil
			}
		case "4WAY_HANDSHAKE", "AUTHENTICATION":
			// These states can be transient. Remember that the supplicant
			// reached the handshake so a following disconnect can be
			// attributed to rejected credentials instead of a slow AP.
			handshakeSeen = true
		case "DISCONNECTED", "INTERFACE_DISABLED", "SCANNING":
			if strings.EqualFold(lastState, "INTERFACE_DISABLED") {
				return backend.NewError("E005", "Supplicant unavailable", "The supplicant interface is disabled.", "Review Diagnostics and try again.", "")
			}
			if handshakeSeen {
				return backend.NewError("E007", "Authentication failed", "The network rejected the credentials or security configuration.", "Check the password and security type, then try again.", "Supplicant left the handshake with state: "+sanitizeTechnical(lastState))
			}
		}
		timer := time.NewTimer(200 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			if errors.Is(ctx.Err(), context.Canceled) {
				return backend.Normalize(ctx.Err())
			}
			return backend.NewError("E007", "Authentication failed", "The network did not complete authentication; the credentials or security may be incorrect.", "Check the password and security type, then try again.", "Last supplicant state: "+sanitizeTechnical(lastState))
		case <-timer.C:
		}
	}
}

func (b *Backend) cleanupTemporaryProfile(id string) {
	original, err := os.ReadFile(b.options.WPAConfig)
	if err != nil {
		return
	}
	updated, found := removeWPABlock(original, id)
	if found {
		_ = b.config.ApplyAtomic(context.Background(), b.options.WPAConfig, updated, 0o600, nil)
	}
	metadata, err := b.loadMetadata()
	if err == nil {
		delete(metadata.Networks, id)
		_ = b.saveMetadata(metadata)
	}
}

func (b *Backend) ConfigureAddress(ctx context.Context, request backend.ConnectRequest) error {
	return b.mutate(ctx, "connection", func() error {
		if err := validateInterfaceName(request.Interface); err != nil {
			return invalidConfig("Invalid interface name")
		}
		profile := backend.Profile{IPv4: backend.IPv4Config{Mode: backend.IPv4DHCP}, IPv6: backend.IPv6Config{Mode: backend.IPv6Auto}}
		if request.Profile != nil {
			profile = *request.Profile
		}
		if profile.IPv4.Mode == "" {
			profile.IPv4.Mode = backend.IPv4DHCP
		}
		if err := validateIPv4(profile.IPv4); err != nil {
			return err
		}
		if err := validateIPv6(profile.IPv6); err != nil {
			return err
		}
		if err := b.configureLinkOptions(ctx, request.Interface, profile); err != nil {
			return err
		}
		original, err := os.ReadFile(b.options.DHCPCDConfig)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		updated, err := updateDHCPCDBlock(original, request.Interface, &profile)
		if err != nil {
			return err
		}
		changed := !bytes.Equal(original, updated)
		if changed {
			if err := b.config.ApplyAtomic(ctx, b.options.DHCPCDConfig, updated, 0, b.config.ValidateDHCPCD); err != nil {
				return err
			}
		}
		hasAddress, err := b.interfaceHasAddress(ctx, request.Interface)
		if err != nil {
			return err
		}
		if hasAddress {
			// The interface may still hold a lease from the previous network.
			// Release and deconfigure it (best effort) before rebinding so the
			// new SSID always gets a fresh address, default route and DNS.
			_, _ = b.run(ctx, []string{"dhcpcd", "-k", request.Interface}, b.options.CommandTimeout)
		}
		result, err := b.run(ctx, []string{"dhcpcd", "-n", request.Interface}, b.options.DHCPTimeout)
		if err != nil || result.ExitCode != 0 || result.TimedOut {
			_ = b.config.ApplyAtomic(context.Background(), b.options.DHCPCDConfig, original, 0, nil)
			if result.TimedOut || errors.Is(err, context.DeadlineExceeded) {
				return backend.NewError("E009", "DHCP timeout", "The network did not assign an address before the timeout.", "Check the router or configure a static IP.", sanitizeTechnical(result.Stderr))
			}
			return commandError(result, err, "The DHCP client could not configure the interface.")
		}
		if err := b.waitForAddress(ctx, request.Interface); err != nil {
			_ = b.config.ApplyAtomic(context.Background(), b.options.DHCPCDConfig, original, 0, nil)
			return backend.NewError("E009", "DHCP timeout", "No usable IP address appeared after DHCP configuration.", "Check the router or configure a static IP.", sanitizeTechnical(err.Error()))
		}
		return nil
	})
}

func (b *Backend) configureLinkOptions(ctx context.Context, iface string, profile backend.Profile) error {
	if profile.MTU != 0 {
		result, err := b.run(ctx, []string{"ip", "link", "set", "dev", iface, "mtu", fmt.Sprint(profile.MTU)}, b.options.CommandTimeout)
		if err != nil || result.ExitCode != 0 {
			return commandError(result, err, "The interface MTU could not be changed.")
		}
	}
	if profile.MAC != "" {
		result, err := b.run(ctx, []string{"ip", "link", "set", "dev", iface, "address", profile.MAC}, b.options.CommandTimeout)
		if err != nil || result.ExitCode != 0 {
			return commandError(result, err, "The interface MAC address could not be changed.")
		}
	}
	return nil
}

func (b *Backend) interfaceHasAddress(ctx context.Context, iface string) (bool, error) {
	result, err := b.run(ctx, []string{"ip", "-json", "address", "show", "dev", iface}, b.options.CommandTimeout)
	if err != nil || result.ExitCode != 0 {
		return false, commandError(result, err, "Interface addresses could not be read.")
	}
	addresses, err := parse.ParseIPAddr(result.Stdout)
	if err != nil {
		return false, err
	}
	for _, info := range addresses {
		if info.Name == iface {
			for _, address := range info.IPv4 {
				if !strings.HasPrefix(address, "169.254.") {
					return true, nil
				}
			}
			for _, address := range info.IPv6 {
				if !strings.HasPrefix(strings.ToLower(address), "fe80:") {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

func (b *Backend) waitForAddress(ctx context.Context, iface string) error {
	timeout := b.options.DHCPTimeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		has, err := b.interfaceHasAddress(ctx, iface)
		if err == nil && has {
			return nil
		}
		timer := time.NewTimer(200 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (b *Backend) Resolve(ctx context.Context, iface string) error {
	// dhcpcd applies the default route and DNS shortly after the lease. Poll
	// briefly so a transient race right after binding is not reported as E010.
	wait := 2 * time.Second
	if b.options.DHCPTimeout > 0 && b.options.DHCPTimeout < wait {
		wait = b.options.DHCPTimeout
	}
	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		state, err := b.Status(ctx, iface)
		if err != nil {
			return err
		}
		if state.Gateway != "" {
			if len(state.DNS) == 0 {
				return backend.NewError("E011", "DNS failure", "No DNS servers are configured.", "Apply the profile or DHCP DNS settings.", "")
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return backend.NewError("E010", "No default gateway", "No default route is configured for the interface.", "Review the IP and gateway settings.", "")
		case <-ticker.C:
		}
	}
}

func (b *Backend) Disconnect(ctx context.Context, iface string) error {
	return b.mutate(ctx, "connection", func() error {
		if err := validateInterfaceName(iface); err != nil {
			return invalidConfig("Invalid interface name")
		}
		state, err := b.Status(ctx, iface)
		if err != nil {
			return err
		}
		base := []string{"wpa_cli", "-p", b.options.ControlDir, "-i", iface}
		if state.Status != backend.ConnectionDisconnected {
			result, err := b.run(ctx, appendArgv(base, "disconnect"), b.options.CommandTimeout)
			if err != nil || result.ExitCode != 0 || wpaFailed(result.Stdout) {
				return commandError(result, err, "The supplicant could not disconnect.")
			}
		}
		if state.IPv4 != "" {
			result, err := b.run(ctx, []string{"dhcpcd", "-k", iface}, b.options.CommandTimeout)
			if err != nil || result.ExitCode != 0 {
				return commandError(result, err, "The DHCP lease could not be released.")
			}
		}
		b.addLog("info", "Disconnected Wi-Fi interface "+iface)
		return nil
	})
}

func (b *Backend) ServiceStatus(ctx context.Context, service string) (backend.ServiceState, error) {
	return b.services.Status(ctx, service)
}

func (b *Backend) ServiceControl(ctx context.Context, service string, action backend.ServiceAction) error {
	return b.mutate(ctx, "service", func() error {
		return b.services.Control(ctx, service, action)
	})
}

func (b *Backend) WaitReady(ctx context.Context, service, iface string, timeout time.Duration) error {
	return b.services.WaitReady(ctx, service, iface, timeout)
}
