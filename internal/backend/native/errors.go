package native

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

var secretAssignment = regexp.MustCompile(`(?i)(psk|password|passwd|wep_key[0-3]|private_key_passwd)(\s*=\s*)("[^"]*"|\S+)`)

// sanitizeTechnical removes common secret assignments and terminal control
// characters from tool output before it can be retained for debug diagnostics.
func sanitizeTechnical(value string) string {
	value = secretAssignment.ReplaceAllString(value, `$1$2`+backend.Redacted)
	value = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || r >= 0x20 && r != 0x7f {
			return r
		}
		return -1
	}, value)
	const maxTechnical = 4096
	if len(value) > maxTechnical {
		value = value[:maxTechnical] + "..."
	}
	return value
}

func commandError(result backend.CommandResult, err error, action string) error {
	if err != nil {
		var appErr *backend.Error
		if errors.As(err, &appErr) {
			return err
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return backend.Normalize(err)
		}
		return backend.NewError("E016", "Required tool unavailable", "The system tool could not be executed.", "Install the required tool and try again.", sanitizeTechnical(err.Error()))
	}
	technical := strings.TrimSpace(result.Stderr)
	if technical == "" {
		technical = strings.TrimSpace(result.Stdout)
	}
	if result.TimedOut {
		return backend.Normalize(context.DeadlineExceeded)
	}
	return &backend.Error{
		Code:      "WPA-TUI-E006",
		Title:     "System operation failed",
		Cause:     action,
		Action:    "Review Diagnostics and try again.",
		Technical: fmt.Sprintf("exit code %d: %s", result.ExitCode, sanitizeTechnical(technical)),
		Severity:  "error",
	}
}

func missingTool(name string) error {
	return backend.NewError("E016", "Required tool missing", "The required tool "+name+" is not installed.", "Install "+name+" and try again.", "")
}

func readOnlyError() error {
	err := backend.NewError("E015", "Read-only mode", "Changing the system requires root privileges.", "Run with sudo to make changes.", "")
	err.Err = backend.ErrPermissionDenied
	return err
}

func invalidConfig(format string, args ...any) error {
	return backend.NewError("E006", "Invalid configuration", fmt.Sprintf(format, args...), "Correct the configuration and try again.", "")
}
