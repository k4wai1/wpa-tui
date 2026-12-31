package native

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/backend/parse"
)

func (b *Backend) Interfaces(ctx context.Context) ([]backend.InterfaceInfo, error) {
	result, err := b.run(ctx, []string{"iw", "dev"}, b.options.CommandTimeout)
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, commandError(result, nil, "Wireless interfaces could not be listed.")
	}
	names := parse.ParseIWDev(result.Stdout)
	if len(names) == 0 {
		return []backend.InterfaceInfo{}, nil
	}
	addressResult, err := b.run(ctx, []string{"ip", "-json", "address", "show"}, b.options.CommandTimeout)
	if err != nil {
		return nil, err
	}
	if addressResult.ExitCode != 0 {
		return nil, commandError(addressResult, nil, "Interface addresses could not be read.")
	}
	addresses, err := parse.ParseIPAddr(addressResult.Stdout)
	if err != nil {
		return nil, invalidConfig("ip returned invalid interface data")
	}
	byName := make(map[string]backend.InterfaceInfo, len(addresses))
	for _, info := range addresses {
		byName[info.Name] = info
	}
	interfaces := make([]backend.InterfaceInfo, 0, len(names))
	for _, name := range names {
		info := byName[name]
		info.Name = name
		if driver, err := os.Readlink(filepath.Join(b.options.SysClassNet, name, "device", "driver")); err == nil {
			info.Driver = filepath.Base(driver)
		}
		interfaces = append(interfaces, info)
	}
	return interfaces, nil
}

func (b *Backend) SetLink(ctx context.Context, iface string, up bool) error {
	return b.mutate(ctx, "link", func() error {
		if iface == "" || strings.ContainsAny(iface, "/\x00") {
			return invalidConfig("Invalid interface name")
		}
		current, err := b.run(ctx, []string{"ip", "-json", "link", "show", "dev", iface}, b.options.CommandTimeout)
		if err != nil {
			return err
		}
		if current.ExitCode == 0 {
			links, parseErr := parse.ParseIPLink(current.Stdout)
			if parseErr == nil && len(links) == 1 && links[0].LinkUp == up {
				return nil
			}
		}
		action := "down"
		if up {
			action = "up"
		}
		result, err := b.run(ctx, []string{"ip", "link", "set", iface, action}, b.options.CommandTimeout)
		if err != nil || result.ExitCode != 0 {
			return commandError(result, err, "The interface link state could not be changed.")
		}
		return nil
	})
}

func (b *Backend) setLinkLocked(ctx context.Context, iface string, up bool) error {
	// Prepare already holds the mutation lock. This variant performs the same
	// idempotent operation without recursively acquiring it.
	current, err := b.run(ctx, []string{"ip", "-json", "link", "show", "dev", iface}, b.options.CommandTimeout)
	if err == nil && current.ExitCode == 0 {
		links, parseErr := parse.ParseIPLink(current.Stdout)
		if parseErr == nil && len(links) == 1 && links[0].LinkUp == up {
			return nil
		}
	}
	action := "down"
	if up {
		action = "up"
	}
	result, err := b.run(ctx, []string{"ip", "link", "set", iface, action}, b.options.CommandTimeout)
	if err != nil || result.ExitCode != 0 {
		return commandError(result, err, "The interface link state could not be changed.")
	}
	return nil
}

func (b *Backend) Status(ctx context.Context, iface string) (backend.ConnectionState, error) {
	state := backend.ConnectionState{Status: backend.ConnectionDisconnected}
	base := []string{"wpa_cli", "-p", b.options.ControlDir, "-i", iface}
	wpaResult, wpaErr := b.run(ctx, appendArgv(base, "status"), b.options.CommandTimeout)
	if wpaErr == nil && wpaResult.ExitCode == 0 {
		values := parse.ParseWPAStatus(wpaResult.Stdout)
		state.Status = parse.WPAConnectionState(values)
		state.SSID = values["ssid"]
		if signal, ok := values["signal"]; ok {
			var value int
			if _, err := fmt.Sscanf(signal, "%d", &value); err == nil {
				state.SignalDBM, state.SignalKnown = value, true
			}
		}
	} else {
		linkResult, err := b.run(ctx, []string{"iw", "dev", iface, "link"}, b.options.CommandTimeout)
		if err != nil {
			if wpaErr != nil {
				return state, wpaErr
			}
			return state, err
		}
		if linkResult.ExitCode == 0 {
			ssid, signal, known, connected := parse.ParseIWLink(linkResult.Stdout)
			state.SSID, state.SignalDBM, state.SignalKnown = ssid, signal, known
			if connected {
				state.Status = backend.ConnectionConnected
			}
		} else if wpaErr != nil {
			return state, wpaErr
		}
	}
	addressResult, err := b.run(ctx, []string{"ip", "-json", "address", "show", "dev", iface}, b.options.CommandTimeout)
	if err == nil && addressResult.ExitCode == 0 {
		addresses, parseErr := parse.ParseIPAddr(addressResult.Stdout)
		if parseErr == nil {
			for _, info := range addresses {
				if info.Name == iface && len(info.IPv4) != 0 {
					state.IPv4 = strings.Split(info.IPv4[0], "/")[0]
					break
				}
			}
		}
	}
	routeResult, err := b.run(ctx, []string{"ip", "-json", "route", "show", "default"}, b.options.CommandTimeout)
	if err == nil && routeResult.ExitCode == 0 {
		routes, parseErr := parse.ParseIPRoute(routeResult.Stdout)
		if parseErr == nil {
			state.Gateway = parse.DefaultGatewayForInterface(routes, iface)
			if state.Gateway == "" {
				state.Gateway = parse.DefaultGateway(routes)
			}
		}
	}
	if data, err := os.ReadFile(b.options.ResolvConf); err == nil {
		state.DNS = parse.ParseResolvConf(string(data))
	} else if !errors.Is(err, os.ErrNotExist) {
		return state, err
	}
	return state, nil
}
