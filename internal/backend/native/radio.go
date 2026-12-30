package native

import (
	"context"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/backend/parse"
)

func (b *Backend) RadioState(ctx context.Context) (backend.RadioState, error) {
	result, err := b.run(ctx, []string{"rfkill", "list"}, b.options.CommandTimeout)
	if err != nil {
		return backend.RadioOff, err
	}
	if result.ExitCode != 0 {
		return backend.RadioOff, commandError(result, nil, "Radio state could not be read.")
	}
	return parse.ParseRFKill(result.Stdout), nil
}

func (b *Backend) SetRadio(ctx context.Context, on bool) error {
	return b.mutate(ctx, "radio", func() error {
		return b.setRadioLocked(ctx, on)
	})
}

func (b *Backend) setRadioLocked(ctx context.Context, on bool) error {
	state, err := b.RadioState(ctx)
	if err != nil {
		return err
	}
	if state == backend.RadioHardBlocked {
		if !on {
			return nil
		}
		return backend.NewError("E002", "Radio hard-blocked", "A physical switch or firmware setting disables Wi-Fi.", "Enable Wi-Fi physically or in BIOS/UEFI.", "")
	}
	if on && state == backend.RadioOn || !on && (state == backend.RadioSoftBlocked || state == backend.RadioOff) {
		return nil
	}
	if state == backend.RadioOff {
		return backend.NewError("E003", "No wireless interface", "No Wi-Fi radio was detected.", "Check the adapter and driver in Diagnostics.", "")
	}
	action := "block"
	if on {
		action = "unblock"
	}
	result, err := b.run(ctx, []string{"rfkill", action, "wifi"}, b.options.CommandTimeout)
	if err != nil || result.ExitCode != 0 {
		return commandError(result, err, "The Wi-Fi radio state could not be changed.")
	}
	b.addLog("info", "Wi-Fi radio "+action+"ed")
	return nil
}
