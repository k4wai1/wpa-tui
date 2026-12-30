package diag

import (
	"context"
	"fmt"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// ConfigCheck validates saved profiles. Unsupported security types map to
// E018; other validation failures map to E006.
func ConfigCheck() Check {
	const id, title, layer = "config", "Saved configuration", "Configuration"
	return CheckFunc{IDValue: id, TitleValue: title, LayerValue: layer, QuickValue: false,
		RunFunc: func(ctx context.Context, b backend.Backend) Result {
			profiles, err := b.ListProfiles(ctx)
			if err != nil {
				return Skip(id, title, layer, "Profile list unavailable: "+err.Error())
			}
			for _, p := range profiles {
				if !knownSecurity(p.Security) {
					return Fail(id, title, layer, Code("E018"), fmt.Sprintf("Profile %q uses unsupported security %q.", p.SSID, p.Security))
				}
			}
			return Pass(id, title, layer, fmt.Sprintf("%d saved profile(s) use supported security types.", len(profiles)))
		}}
}

func knownSecurity(s backend.Security) bool {
	switch s {
	case backend.SecurityOpen, backend.SecurityWEP, backend.SecurityWPA,
		backend.SecurityWPA2, backend.SecurityWPA3, backend.SecurityMixed,
		backend.SecurityEnterprise:
		return true
	default:
		return false
	}
}
