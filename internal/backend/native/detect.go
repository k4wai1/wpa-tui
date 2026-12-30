package native

import (
	"context"
	"os"
	"sort"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func (b *Backend) Detect(ctx context.Context) (backend.Detection, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.detectLocked(ctx)
}

func (b *Backend) detectLocked(ctx context.Context) (backend.Detection, error) {
	names := append([]string(nil), requiredToolNames...)
	switch b.initSystem {
	case "runit":
		names = append(names, "sv")
	case "systemd":
		names = append(names, "systemctl")
	case "openrc":
		names = append(names, "rc-service")
	}
	resolver := &ToolResolver{LookPath: b.options.LookPath}
	tools, missing := resolver.Detect(ctx, uniqueStrings(names))
	for name, info := range tools {
		if info.Present && b.runner != nil {
			info.Version, _ = toolVersion(ctx, b.runner, info.Path)
			tools[name] = info
		}
	}
	// iw has a documented wpa_cli fallback; static addressing can work
	// without dhcpcd. Neither is hidden from Diagnostics.
	requiredMissing := make([]string, 0, len(missing))
	for _, name := range missing {
		if name == "iw" || name == "dhcpcd" {
			continue
		}
		requiredMissing = append(requiredMissing, name)
	}
	sort.Strings(requiredMissing)
	detection := backend.Detection{
		Backend:     "native",
		InitSystem:  b.initSystem,
		Tools:       tools,
		Missing:     missing,
		ControlPath: b.options.ControlDir,
		ReadOnly:    b.readOnly,
	}
	b.tools = tools
	b.capabilities = backend.Capabilities{
		Scan:           tools["iw"].Present || tools["wpa_cli"].Present,
		WPA3:           tools["wpa_supplicant"].Present,
		Enterprise:     tools["wpa_supplicant"].Present,
		StaticIPv4:     true,
		IPv6:           tools["ip"].Present,
		Hostname:       true,
		RadioControl:   tools["rfkill"].Present && !b.readOnly,
		ServiceControl: b.initSystem != "unknown" && !b.readOnly,
		BackupRestore:  true,
		CaptivePortal:  true,
	}
	return detection, nil
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

func defaultPathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
