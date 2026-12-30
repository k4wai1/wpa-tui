package ui

import (
	"strings"
	"time"
)

// ToastSeverity classifies a notification.
type ToastSeverity string

const (
	ToastInfo    ToastSeverity = "info"
	ToastSuccess ToastSeverity = "success"
	ToastWarning ToastSeverity = "warning"
	ToastError   ToastSeverity = "error"
)

// Toast is a transient (or persistent for errors) notification.
type Toast struct {
	ID       uint64
	Severity ToastSeverity
	Message  string
	Sticky   bool // error toasts stay until dismissed
	Action   string
	Created  time.Time
}

// ToastStack holds active toasts.
type ToastStack struct {
	items []Toast
	next  uint64
}

// NewToastStack creates an empty toast stack.
func NewToastStack() *ToastStack {
	return &ToastStack{}
}

// Push adds a toast and returns its ID.
func (ts *ToastStack) Push(severity ToastSeverity, message string, sticky bool, action string) uint64 {
	ts.next++
	ts.items = append(ts.items, Toast{
		ID:       ts.next,
		Severity: severity,
		Message:  SanitizeText(message),
		Sticky:   sticky || severity == ToastError,
		Action:   action,
		Created:  time.Now(),
	})
	return ts.next
}

// Dismiss removes a toast by ID.
func (ts *ToastStack) Dismiss(id uint64) {
	for i, t := range ts.items {
		if t.ID == id {
			ts.items = append(ts.items[:i], ts.items[i+1:]...)
			return
		}
	}
}

// DismissAll removes all non-sticky toasts.
func (ts *ToastStack) DismissAll() {
	kept := ts.items[:0]
	for _, t := range ts.items {
		if t.Sticky {
			kept = append(kept, t)
		}
	}
	ts.items = kept
}

// Items returns the current toasts.
func (ts *ToastStack) Items() []Toast {
	return append([]Toast(nil), ts.items...)
}

// Len returns the number of active toasts.
func (ts *ToastStack) Len() int {
	return len(ts.items)
}

// RenderToasts renders the toast area (one line per toast, most recent last).
func RenderToasts(s Styles, toasts []Toast, width int) string {
	if len(toasts) == 0 {
		return ""
	}
	var lines []string
	for _, t := range toasts {
		icon := s.Theme.StatusIcon(string(t.Severity))
		if t.Severity == ToastSuccess {
			icon = s.Theme.StatusIcon("ok")
		}
		msg := icon + " " + t.Message
		if t.Action != "" {
			msg += " (" + t.Action + ")"
		}
		var style = s.ToastInfo
		switch t.Severity {
		case ToastSuccess:
			style = s.ToastSuccess
		case ToastWarning:
			style = s.ToastWarning
		case ToastError:
			style = s.ToastError
		}
		lines = append(lines, style.Render(Truncate(msg, width, s.Theme.ASCII)))
	}
	return strings.Join(lines, "\n")
}
