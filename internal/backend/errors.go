package backend

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var ErrPermissionDenied = errors.New("permission denied")

// Error is the stable, user-safe error presented by the application.
type Error struct {
	Code      string
	Title     string
	Cause     string
	Action    string
	Technical string
	Severity  string
	Err       error
}

func NewError(code, title, cause, action, technical string) *Error {
	if !strings.HasPrefix(code, "WPA-TUI-") {
		code = "WPA-TUI-" + code
	}
	return &Error{Code: code, Title: title, Cause: cause, Action: action, Technical: technical, Severity: "error"}
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Title)
}

func (e *Error) Unwrap() error { return e.Err }

func (e *Error) Presentation(debug bool) string {
	text := fmt.Sprintf("[%s] %s\n%s\nAction: %s", e.Code, e.Title, e.Cause, e.Action)
	if debug && e.Technical != "" {
		text += "\nTechnical: " + e.Technical
	}
	return text
}

func Normalize(err error) *Error {
	if err == nil {
		return nil
	}
	var appErr *Error
	if errors.As(err, &appErr) {
		return appErr
	}
	technical := err.Error()
	switch {
	case errors.Is(err, context.Canceled):
		return &Error{Code: "WPA-TUI-E017", Title: "Operation canceled", Cause: "The operation was canceled.", Action: "Try again when ready.", Severity: "info", Err: err}
	case errors.Is(err, context.DeadlineExceeded):
		return &Error{Code: "WPA-TUI-E017", Title: "Operation timeout", Cause: "The operation exceeded its time limit.", Action: "Try again or review Diagnostics.", Technical: technical, Err: err}
	case strings.Contains(strings.ToLower(technical), "permission denied"):
		return &Error{Code: "WPA-TUI-E015", Title: "Permission denied", Cause: "The operation requires additional privileges.", Action: "Run with sudo to make changes.", Technical: technical, Err: err}
	case strings.Contains(strings.ToLower(technical), "executable file not found"):
		return &Error{Code: "WPA-TUI-E016", Title: "Required tool missing", Cause: "A required system tool is not installed.", Action: "Install the missing tool listed in Diagnostics.", Technical: technical, Err: err}
	default:
		return &Error{Code: "WPA-TUI-E006", Title: "Operation failed", Cause: "The system rejected the operation.", Action: "Review Diagnostics and try again.", Technical: technical, Err: err}
	}
}

func ErrorCode(err error) string {
	var appErr *Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}
