package diag

import (
	"context"
	"fmt"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// NetworkCheck maps the current connection state to catalog codes: no gateway
// (E010), no DNS (E011), no internet (E012) and captive portal (E013).
func NetworkCheck() Check {
	const id, title, layer = "network", "Network connectivity", "Network"
	return CheckFunc{IDValue: id, TitleValue: title, LayerValue: layer, QuickValue: false,
		RunFunc: func(ctx context.Context, b backend.Backend) Result {
			ifaces, err := b.Interfaces(ctx)
			if err != nil {
				return Skip(id, title, layer, "Interface list unavailable: "+err.Error())
			}
			if len(ifaces) == 0 {
				return Skip(id, title, layer, "No interface to check connectivity.")
			}
			state, err := b.Status(ctx, ifaces[0].Name)
			if err != nil {
				return Skip(id, title, layer, "Connection status unavailable: "+err.Error())
			}
			switch state.Status {
			case backend.ConnectionConnected:
				return Pass(id, title, layer, fmt.Sprintf("Connected to %q with address %s.", backend.SanitizeSSID(state.SSID), state.IPv4))
			case backend.ConnectionNoGateway:
				return Fail(id, title, layer, Code("E010"), "Connected but there is no default gateway.")
			case backend.ConnectionNoDNS:
				return Warn(id, title, layer, Code("E011"), "Connected but DNS is not working.")
			case backend.ConnectionNoInternet:
				return Warn(id, title, layer, Code("E012"), "Connected to the router but there is no internet access.")
			case backend.ConnectionCaptivePortal:
				return Warn(id, title, layer, Code("E013"), "A captive portal requires authentication.")
			case backend.ConnectionConnecting:
				return Warn(id, title, layer, "", "A connection attempt is in progress.")
			default:
				return Pass(id, title, layer, "The interface is disconnected; no active connection to verify.")
			}
		}}
}
