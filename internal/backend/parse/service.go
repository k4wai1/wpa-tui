package parse

import (
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// ParseServiceStatus normalizes the status output of sv, systemctl and
// rc-service. The init name selects the known failure/success vocabulary.
func ParseServiceStatus(initSystem, output string) backend.ServiceState {
	lower := strings.ToLower(strings.TrimSpace(output))
	if lower == "" {
		return backend.ServiceUnknown
	}
	failed := []string{"fail", "crashed", "supervise not running", "could not be started", "error"}
	for _, marker := range failed {
		if strings.Contains(lower, marker) {
			return backend.ServiceFailed
		}
	}
	if strings.Contains(lower, "activating") || strings.Contains(lower, "deactivating") {
		return backend.ServiceInactive
	}
	active := []string{"active", "run:", "started", "up ("}
	for _, marker := range active {
		if strings.Contains(lower, marker) {
			if strings.Contains(lower, "inactive") || strings.Contains(lower, "down") {
				continue
			}
			return backend.ServiceActive
		}
	}
	inactive := []string{"inactive", "down", "stopped", "failed", "not running"}
	for _, marker := range inactive {
		if strings.Contains(lower, marker) {
			return backend.ServiceInactive
		}
	}
	return backend.ServiceUnknown
}

func ParseService(initSystem, output string) backend.ServiceState {
	return ParseServiceStatus(initSystem, output)
}
