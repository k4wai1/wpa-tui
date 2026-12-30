package diag

import (
	"context"
	"fmt"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// Policy controls how remedies are applied.
type Policy string

const (
	// PolicyAsk offers every remedy and requires confirmation before applying.
	PolicyAsk Policy = "ask"
	// PolicySafeAuto applies safe remedies automatically and asks for the rest.
	PolicySafeAuto Policy = "safe-auto"
	// PolicyOff only reports; no remedy is applied.
	PolicyOff Policy = "off"
)

// Default remediation limits from docs/error-catalog.md.
const (
	DefaultMaxPerRemedy    = 2
	DefaultMaxPerOperation = 4
	DefaultBackoff         = 200 * time.Millisecond
)

// ConfirmFunc asks the user to confirm a remedy. It must return true only on
// explicit confirmation. Disruptive and destructive remedies always require it.
type ConfirmFunc func(ctx context.Context, code string, remedyIndex int, remedy Remedy) bool

// SleepFunc waits between retry attempts. It is injectable for deterministic
// tests; the default honors ctx cancellation.
type SleepFunc func(ctx context.Context, d time.Duration) error

// AttemptRecord logs one remediation decision or attempt.
type AttemptRecord struct {
	Code        string
	RemedyIndex int
	Description string
	Kind        RemedyKind
	Attempt     int
	Applied     bool
	Declined    bool
	Skipped     string
	Err         string
}

// RemediationResult summarizes a remediation run.
type RemediationResult struct {
	Code     string
	Attempts []AttemptRecord
	Applied  bool
}

// Remediator applies a catalog remediation ladder through Backend.ApplyRemedy,
// honoring policy, confirmation, attempt limits and backoff.
type Remediator struct {
	Backend         backend.Backend
	Policy          Policy
	Confirm         ConfirmFunc
	MaxPerRemedy    int
	MaxPerOperation int
	Backoff         time.Duration
	Sleep           SleepFunc
}

// NewRemediator returns a Remediator with default limits and the given policy.
func NewRemediator(b backend.Backend, policy Policy) *Remediator {
	return &Remediator{
		Backend:         b,
		Policy:          policy,
		MaxPerRemedy:    DefaultMaxPerRemedy,
		MaxPerOperation: DefaultMaxPerOperation,
		Backoff:         DefaultBackoff,
		Sleep:           defaultSleep,
	}
}

func defaultSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Remediate walks the ladder for code. It stops at the first successfully
// applied remedy. Safe remedies auto-apply only under PolicySafeAuto; under
// PolicyAsk everything requires confirmation; disruptive/destructive remedies
// always require confirmation and never auto-apply. PolicyOff applies nothing.
func (r *Remediator) Remediate(ctx context.Context, code string) RemediationResult {
	full := Code(code)
	spec, ok := Lookup(full)
	if !ok || len(spec.Remedies) == 0 {
		return RemediationResult{Code: full}
	}
	return r.remediateSpec(ctx, spec)
}

// remediateSpec executes the ladder for an already-resolved spec. It is
// separated from lookup so the safe/disruptive/destructive policy gates can be
// tested with synthetic specs (the shipped catalog has no destructive remedy).
func (r *Remediator) remediateSpec(ctx context.Context, spec ErrorSpec) RemediationResult {
	full := spec.Code
	res := RemediationResult{Code: full}
	if r.Policy == PolicyOff {
		for i, remedy := range spec.Remedies {
			res.Attempts = append(res.Attempts, AttemptRecord{
				Code: full, RemedyIndex: i, Description: remedy.Description,
				Kind: remedy.Kind, Skipped: "policy off",
			})
		}
		return res
	}

	maxPerRemedy := r.MaxPerRemedy
	if maxPerRemedy < 1 {
		maxPerRemedy = DefaultMaxPerRemedy
	}
	maxPerOp := r.MaxPerOperation
	if maxPerOp < 1 {
		maxPerOp = DefaultMaxPerOperation
	}
	sleep := r.Sleep
	if sleep == nil {
		sleep = defaultSleep
	}

	total := 0
	for i, remedy := range spec.Remedies {
		if total >= maxPerOp {
			res.Attempts = append(res.Attempts, AttemptRecord{
				Code: full, RemedyIndex: i, Description: remedy.Description,
				Kind: remedy.Kind, Skipped: "operation attempt budget exhausted",
			})
			break
		}

		// Decide whether this remedy needs explicit confirmation.
		needsConfirm := remedy.Kind != RemedySafe || r.Policy == PolicyAsk
		if needsConfirm {
			if r.Confirm == nil || !r.Confirm(ctx, full, i, remedy) {
				res.Attempts = append(res.Attempts, AttemptRecord{
					Code: full, RemedyIndex: i, Description: remedy.Description,
					Kind: remedy.Kind, Declined: true,
				})
				continue
			}
		}

		attempts := remedy.MaxAttempts
		if attempts < 1 || attempts > maxPerRemedy {
			attempts = maxPerRemedy
		}
		for attempt := 1; attempt <= attempts && total < maxPerOp; attempt++ {
			total++
			rec := AttemptRecord{
				Code: full, RemedyIndex: i, Description: remedy.Description,
				Kind: remedy.Kind, Attempt: attempt,
			}
			err := r.Backend.ApplyRemedy(ctx, full, i)
			if err != nil {
				rec.Err = err.Error()
				res.Attempts = append(res.Attempts, rec)
				if attempt < attempts && total < maxPerOp {
					_ = sleep(ctx, r.Backoff*time.Duration(attempt))
				}
				continue
			}
			rec.Applied = true
			res.Attempts = append(res.Attempts, rec)
			res.Applied = true
			return res
		}
	}
	return res
}

// String renders a compact, redacted summary of the remediation run.
func (res RemediationResult) String() string {
	if len(res.Attempts) == 0 {
		return fmt.Sprintf("%s: no remedies available", res.Code)
	}
	out := fmt.Sprintf("%s:", res.Code)
	for _, a := range res.Attempts {
		switch {
		case a.Applied:
			out += fmt.Sprintf(" applied[%s]", a.Description)
		case a.Declined:
			out += fmt.Sprintf(" declined[%s]", a.Description)
		case a.Skipped != "":
			out += fmt.Sprintf(" skipped[%s: %s]", a.Description, a.Skipped)
		default:
			out += fmt.Sprintf(" failed[%s attempt %d]", a.Description, a.Attempt)
		}
	}
	return out
}
