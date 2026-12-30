// Package version exposes build-time version information injected via ldflags.
package version

import "fmt"

// Build-time variables. They are meant to be overridden at link time with:
//
//	-ldflags "-X github.com/k4wai1/wpa-tui/internal/version.Version=1.0.0 \
//	          -X github.com/k4wai1/wpa-tui/internal/version.Commit=abc1234 \
//	          -X github.com/k4wai1/wpa-tui/internal/version.Date=2026-12-30T00:00:00Z"
var (
	Version = "dev"
	Commit  = "unknown"
	Date    = "unknown"
)

// String returns a human-readable version string including commit and date.
func String() string {
	return fmt.Sprintf("wpa-tui %s (commit %s, built %s)", Version, Commit, Date)
}

// Short returns just the semantic version.
func Short() string {
	return Version
}
