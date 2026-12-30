package connect

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/diag"
)

const (
	maxRemediationsPerOperation = 4
	maxRemediationsPerRemedy    = 2
	maxAddressAttempts          = 3
)

type backendRemediator struct {
	backend backend.Backend
}

func (r backendRemediator) Remedies(code string) []Remedy {
	spec, ok := diag.Lookup(code)
	if !ok {
		return nil
	}
	remedies := make([]Remedy, len(spec.Remedies))
	for i, remedy := range spec.Remedies {
		class := RemedySafe
		switch remedy.Kind {
		case diag.RemedyDisruptive:
			class = RemedyDisruptive
		case diag.RemedyDestructive:
			class = RemedyDestructive
		}
		remedies[i] = Remedy{
			Index: i, Class: class, Description: remedy.Description, MaxAttempts: remedy.MaxAttempts,
		}
	}
	return remedies
}

func (r backendRemediator) Apply(ctx context.Context, code string, index int) error {
	// These remedies are operation-local: the pipeline already has the original
	// stage, interface, endpoints, and timeout and performs the retry itself.
	switch strings.TrimPrefix(code, "WPA-TUI-") {
	case "E012", "E017":
		return ctx.Err()
	default:
		return r.backend.ApplyRemedy(ctx, code, index)
	}
}

type remediationState struct {
	total  int
	counts map[string]int
}

func newRemediationState() *remediationState {
	return &remediationState{counts: make(map[string]int)}
}

func remedyKey(code string, remedy Remedy) string {
	return fmt.Sprintf("%s/%d", code, remedy.Index)
}

type stageOutcome struct {
	preflight     backend.PreflightResult
	snapshot      backend.Snapshot
	snapshotTaken bool
	verification  backend.Verification
	message       string
	detail        string
	warning       error
	repairs       []string
	events        []ProgressEvent
}

type stageRun struct {
	outcome stageOutcome
	repairs []string
}

func mergeStageRun(current, next stageRun) stageRun {
	current.outcome = mergeOutcome(current.outcome, next.outcome)
	current.repairs = append(current.repairs, next.repairs...)
	return current
}

// runStageOperation executes one stage with per-attempt timeouts and bounded
// remediation. The operation must honor ctx; callWithTimeout also prevents a
// non-compliant backend from blocking the UI indefinitely.
func (p *execution) runStageOperation(
	parent context.Context,
	request backend.ConnectRequest,
	stage Stage,
	state *remediationState,
	operation func(context.Context) (stageOutcome, error),
) (stageRun, error) {
	var run stageRun
	var lastErr error
	warningOnly := false
	maxAttempts := maxRemediationsPerOperation + 1
	if stage == StageAddress {
		maxAttempts = maxAddressAttempts
	}

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := parent.Err(); err != nil {
			return run, err
		}
		outcome, err := callWithTimeout(parent, p.timeout(stage), operation)
		for _, event := range outcome.events {
			p.emit(event)
		}
		run.outcome = mergeOutcome(run.outcome, outcome)
		if stage == StageVerify {
			// A successful retry replaces, rather than inherits, an earlier warning.
			run.outcome.warning = outcome.warning
		}
		if parent.Err() != nil {
			return run, parent.Err()
		}
		warningOnly = err == nil && outcome.warning != nil
		if err == nil && !warningOnly {
			return run, nil
		}

		cause := err
		if warningOnly {
			cause = outcome.warning
		}
		normalized := p.normalizeError(request, stage, cause)
		lastErr = normalized
		var permanentErr permanent
		if errors.As(err, &permanentErr) || stage == StageAuthenticate && backend.ErrorCode(normalized) == "WPA-TUI-E007" {
			return run, normalized
		}
		if attempt == maxAttempts {
			if warningOnly {
				return run, nil
			}
			return run, normalized
		}
		code := backend.ErrorCode(normalized)
		remedy, ok := p.nextRemedy(state, code)
		if !ok {
			if warningOnly {
				return run, nil
			}
			return run, normalized
		}

		allowed, confirmErr := p.remediationAllowed(parent, request, stage, code, remedy)
		if parent.Err() != nil {
			return run, parent.Err()
		}
		if confirmErr != nil {
			p.emitRemediation(request, stage, code, remedy, state.total+1, false, false, "Remediation confirmation failed", confirmErr)
			run.repairs = append(run.repairs, fmt.Sprintf("%s: %s (confirmation failed)", remedy.Class, remedy.Description))
			return run, p.redactor(request).error(confirmErr)
		}
		if !allowed {
			p.emitRemediation(request, stage, code, remedy, state.total+1, false, true, "Remediation declined", nil)
			run.repairs = append(run.repairs, fmt.Sprintf("%s: %s (declined)", remedy.Class, remedy.Description))
			if warningOnly {
				return run, nil
			}
			return run, normalized
		}

		state.total++
		state.counts[remedyKey(code, remedy)]++
		_, applyErr := callWithTimeout(parent, p.timeout(stage), func(ctx context.Context) (struct{}, error) {
			return struct{}{}, p.remediator().Apply(ctx, code, remedy.Index)
		})
		if applyErr != nil {
			p.emitRemediation(request, stage, code, remedy, state.total, false, false, "Remediation failed", applyErr)
			run.repairs = append(run.repairs, fmt.Sprintf("%s: %s (failed)", remedy.Class, remedy.Description))
			lastErr = combineStageErrors(normalized, p.redactor(request).error(applyErr))
		} else {
			p.emitRemediation(request, stage, code, remedy, state.total, true, false, "Remediation applied", nil)
			run.repairs = append(run.repairs, fmt.Sprintf("%s: %s", remedy.Class, remedy.Description))
		}
		if err := p.waitBackoff(parent, p.remediationBackoff()); err != nil {
			return run, err
		}
	}

	if warningOnly {
		return run, nil
	}
	if lastErr != nil {
		return run, lastErr
	}
	return run, p.normalizeError(request, stage, fmt.Errorf("stage %s exhausted its attempt limit", stage))
}

// callWithTimeout runs backend code asynchronously so even a backend that
// misses its cancellation contract cannot block progress or rollback forever.
func callWithTimeout[T any](parent context.Context, timeout time.Duration, operation func(context.Context) (T, error)) (T, error) {
	if timeout <= 0 {
		timeout = DefaultStageTimeouts()[StageDone]
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	return callWithCancellation(ctx, operation)
}

// callWithCancellation also bounds non-compliant confirmation and credential
// callbacks. A buffered result channel prevents a late callback from blocking
// while delivering its result after the pipeline has moved on.
func callWithCancellation[T any](parent context.Context, operation func(context.Context) (T, error)) (T, error) {
	var zero T
	type response struct {
		value T
		err   error
	}
	responses := make(chan response, 1)
	go func() {
		value, err := operation(parent)
		responses <- response{value: value, err: err}
	}()
	select {
	case response := <-responses:
		return response.value, response.err
	case <-parent.Done():
		return zero, parent.Err()
	}
}

func mergeOutcome(current, next stageOutcome) stageOutcome {
	if next.preflight.Interface || next.preflight.Root || next.preflight.Driver || next.preflight.Supplicant || next.preflight.ControlReady || next.preflight.Radio != "" || len(next.preflight.Conflicts) > 0 || len(next.preflight.MissingTools) > 0 {
		current.preflight = next.preflight
	}
	if next.snapshotTaken {
		current.snapshot = next.snapshot
		current.snapshotTaken = true
	}
	if next.verification.Status != "" || next.verification.Message != "" || next.verification.PortalURL != "" || next.verification.GatewayOK || next.verification.DNSOK || next.verification.HTTPOK || next.verification.ChecksSkipped {
		current.verification = next.verification
	}
	if next.message != "" {
		current.message = next.message
	}
	if next.detail != "" {
		current.detail = next.detail
	}
	if next.warning != nil {
		current.warning = next.warning
	}
	current.repairs = append(current.repairs, next.repairs...)
	return current
}

func (p *Pipeline) nextRemedy(state *remediationState, code string) (Remedy, bool) {
	if state.total >= maxRemediationsPerOperation || code == "" {
		return Remedy{}, false
	}
	for _, remedy := range p.remediator().Remedies(code) {
		maxAttempts := remedy.MaxAttempts
		if maxAttempts <= 0 {
			maxAttempts = maxRemediationsPerRemedy
		}
		if state.counts[remedyKey(code, remedy)] < maxAttempts {
			return remedy, true
		}
	}
	return Remedy{}, false
}

func (p *Pipeline) remediationAllowed(ctx context.Context, request backend.ConnectRequest, stage Stage, code string, remedy Remedy) (bool, error) {
	policy := repairPolicy(request.AutoRepair)
	if policy == RepairOff {
		return false, nil
	}
	automatic := policy == RepairSafeAuto && remedy.Class == RemedySafe
	if automatic {
		return true, nil
	}
	if p.options.Confirm == nil {
		return false, nil
	}
	return callWithCancellation(ctx, func(callCtx context.Context) (bool, error) {
		return p.options.Confirm(callCtx, stage, code, remedy)
	})
}

func (p *Pipeline) remediationBackoff() time.Duration {
	if p.options.RemediationBackoff < 0 {
		return 0
	}
	if p.options.RemediationBackoff > 0 {
		return p.options.RemediationBackoff
	}
	return diag.DefaultBackoff
}

func (p *Pipeline) waitBackoff(ctx context.Context, delay time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if delay <= 0 {
		return nil
	}
	sleep := p.options.Sleep
	if sleep == nil {
		sleep = func(ctx context.Context, delay time.Duration) error {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
				return nil
			}
		}
	}
	_, err := callWithCancellation(ctx, func(callCtx context.Context) (struct{}, error) {
		return struct{}{}, sleep(callCtx, delay)
	})
	return err
}

func repairPolicy(value string) RepairPolicy {
	switch RepairPolicy(strings.ToLower(strings.TrimSpace(value))) {
	case RepairSafeAuto:
		return RepairSafeAuto
	case RepairOff:
		return RepairOff
	default:
		return RepairAsk
	}
}

func combineStageErrors(operation, remedy error) error {
	return &stageErrors{operation: operation, remedy: remedy}
}

type stageErrors struct {
	operation error
	remedy    error
}

func (e *stageErrors) Error() string {
	return fmt.Sprintf("%v; remediation failed: %v", e.operation, e.remedy)
}

func (e *stageErrors) Unwrap() []error {
	return []error{e.operation, e.remedy}
}

// A compile-time assertion keeps errors.Join-compatible unwrapping visible.
var _ interface{ Unwrap() []error } = (*stageErrors)(nil)
