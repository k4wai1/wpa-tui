package diag

import (
	"context"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// Check status values. They are plain strings so results alias
// backend.HealthCheck without conversion.
const (
	StatusPass = "pass"
	StatusWarn = "warn"
	StatusFail = "fail"
	StatusSkip = "skip"
)

// Result is the outcome of a single diagnostic check. It aliases the shared
// backend health-check model so the UI, backend and diag package exchange the
// same type without conversion.
type Result = backend.HealthCheck

// Check is one independent, read-only diagnostic. Run must not mutate system
// state and must honor ctx cancellation.
type Check interface {
	ID() string
	Title() string
	Layer() string
	// Quick reports whether the check belongs to the fast assistant set.
	Quick() bool
	Run(ctx context.Context, b backend.Backend) Result
}

// CheckFunc adapts a function to the Check interface.
type CheckFunc struct {
	IDValue    string
	TitleValue string
	LayerValue string
	QuickValue bool
	RunFunc    func(ctx context.Context, b backend.Backend) Result
}

func (c CheckFunc) ID() string    { return c.IDValue }
func (c CheckFunc) Title() string { return c.TitleValue }
func (c CheckFunc) Layer() string { return c.LayerValue }
func (c CheckFunc) Quick() bool   { return c.QuickValue }
func (c CheckFunc) Run(ctx context.Context, b backend.Backend) Result {
	return c.RunFunc(ctx, b)
}

// NewResult builds a check result, filling remediation metadata from the
// catalog when a code is given.
func NewResult(id, title, layer, status, code, detail string) Result {
	r := Result{
		ID:        id,
		Title:     title,
		Layer:     layer,
		Status:    status,
		Detail:    detail,
		ErrorCode: code,
	}
	if code != "" {
		if spec, ok := Lookup(code); ok {
			r.Remediation = spec.Summary()
			r.RequiresConfirmation = spec.NeedsConfirmation()
		}
	}
	return r
}

// Pass builds a passing result.
func Pass(id, title, layer, detail string) Result {
	return NewResult(id, title, layer, StatusPass, "", detail)
}

// Fail builds a failing result tied to a catalog code.
func Fail(id, title, layer, code, detail string) Result {
	return NewResult(id, title, layer, StatusFail, code, detail)
}

// Warn builds a warning result tied to a catalog code.
func Warn(id, title, layer, code, detail string) Result {
	return NewResult(id, title, layer, StatusWarn, code, detail)
}

// Skip builds a skipped result (for example when permissions are missing).
func Skip(id, title, layer, detail string) Result {
	return NewResult(id, title, layer, StatusSkip, "", detail)
}
