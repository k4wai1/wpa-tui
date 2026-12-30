package config

import (
	"fmt"
	"path/filepath"
)

// DefaultStateDir returns the persistent state directory for wpa-tui.
// It honors XDG_STATE_HOME when it is set to an absolute path and falls back
// to $HOME/.local/state/wpa-tui. The environment is passed explicitly so
// callers and tests never depend on the process environment.
func DefaultStateDir(env map[string]string) (string, error) {
	if xdg := env["XDG_STATE_HOME"]; xdg != "" && filepath.IsAbs(xdg) {
		return filepath.Join(xdg, "wpa-tui"), nil
	}
	home := env["HOME"]
	if home == "" {
		return "", fmt.Errorf("state directory: neither XDG_STATE_HOME nor HOME is set")
	}
	return filepath.Join(home, ".local", "state", "wpa-tui"), nil
}
