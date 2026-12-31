package connect

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// Options configures a Pipeline. Zero values use spec 003 defaults.
type Options struct {
	Timeouts           map[Stage]time.Duration
	OperationTimeout   time.Duration
	RollbackTimeout    time.Duration
	OnEvent            EventCallback
	Confirm            ConfirmFunc
	CredentialRetry    CredentialRetryFunc
	Remediator         Remediator
	RemediationBackoff time.Duration
	Sleep              SleepFunc
	Now                func() time.Time
}

// Pipeline executes connections. It is safe for concurrent callers; only one
// operation per Pipeline is admitted and the backend remains responsible for
// its inter-process lock.
type Pipeline struct {
	backend backend.Backend
	options Options
	token   chan struct{}
	once    sync.Once
}

// DefaultOperationTimeout bounds the complete pipeline, including retries.
const DefaultOperationTimeout = 90 * time.Second

// New creates a connection pipeline.
func New(backendInstance backend.Backend, options Options) *Pipeline {
	return &Pipeline{backend: backendInstance, options: options}
}

// NewPipeline is an explicit alias for New.
func NewPipeline(backendInstance backend.Backend, options Options) *Pipeline {
	return New(backendInstance, options)
}

func (p *Pipeline) init() {
	p.once.Do(func() {
		p.token = make(chan struct{}, 1)
	})
}

func (p *Pipeline) timeout(stage Stage) time.Duration {
	if timeout := p.options.Timeouts[stage]; timeout > 0 {
		return timeout
	}
	if timeout := DefaultStageTimeouts()[stage]; timeout > 0 {
		return timeout
	}
	return 5 * time.Second
}

func (p *Pipeline) remediator() Remediator {
	if p.options.Remediator != nil {
		return p.options.Remediator
	}
	return backendRemediator{backend: p.backend}
}

func (p *Pipeline) now() time.Time {
	if p.options.Now != nil {
		return p.options.Now()
	}
	return time.Now()
}

type execution struct {
	*Pipeline
	request       backend.ConnectRequest
	redact        *Redactor
	stages        []backend.StageState
	preflight     backend.PreflightResult
	snapshot      backend.Snapshot
	snapshotTaken bool
	verification  backend.Verification
}

// Run executes Preflight -> Prepare -> Authenticate -> Address ->
// Resolve/Routes -> Verify -> Done. Failures are returned in ConnectResult.Err;
// every failure or cancellation after a snapshot triggers verified rollback.
func (p *Pipeline) Run(ctx context.Context, request backend.ConnectRequest) backend.ConnectResult {
	p.init()
	if p.backend == nil {
		err := backend.NewError("E006", "Backend unavailable", "No system backend was configured.", "Select an available backend and try again.", "")
		return backend.ConnectResult{Status: backend.ConnectionDisconnected, Stages: initialStages(), Err: err}
	}
	select {
	case p.token <- struct{}{}:
		defer func() { <-p.token }()
	default:
		err := backend.NewError("E006", "Operation already in progress", "Another connection operation is using this pipeline.", "Wait for the current operation to finish or cancel it.", "")
		return backend.ConnectResult{Status: backend.ConnectionDisconnected, Stages: initialStages(), Err: err}
	}

	e := &execution{
		Pipeline: p,
		request:  request,
		redact:   NewRedactor(request),
		stages:   initialStages(),
	}
	timeout := p.options.OperationTimeout
	if timeout <= 0 {
		timeout = DefaultOperationTimeout
	}
	operationCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return e.run(operationCtx)
}

// Run is a convenience wrapper around a newly created Pipeline.
func Run(ctx context.Context, backendInstance backend.Backend, request backend.ConnectRequest, options Options) backend.ConnectResult {
	return New(backendInstance, options).Run(ctx, request)
}

func (e *execution) run(ctx context.Context) backend.ConnectResult {
	result := backend.ConnectResult{Status: backend.ConnectionDisconnected, Stages: cloneStages(e.stages)}
	e.emit(ProgressEvent{Type: EventPipelineStarted, Message: "Connection pipeline started"})
	remediations := newRemediationState()

	for index, stage := range PipelineStages() {
		if err := ctx.Err(); err != nil {
			return e.fail(ctx, result, index, err)
		}
		e.startStage(index)
		if err := ctx.Err(); err != nil {
			return e.fail(ctx, result, index, err)
		}

		var (
			run stageRun
			err error
		)
		switch stage {
		case StagePreflight:
			// The initial check and snapshot are deliberately not remediated:
			// no mutation may happen before the original state is captured.
			outcome, preflightErr := callWithTimeout(ctx, e.timeout(stage), e.preflightOperation)
			run.outcome = outcome
			err = preflightErr
			if err == nil {
				e.preflight = outcome.preflight
				if outcome.snapshotTaken {
					e.snapshot = outcome.snapshot
					e.snapshotTaken = true
				}
				if len(e.preflight.Conflicts) > 0 {
					conflictRun, conflictErr := e.runStageOperation(ctx, e.request, stage, remediations, e.conflictOperation)
					run = mergeStageRun(run, conflictRun)
					err = conflictErr
					e.preflight = run.outcome.preflight
				}
			}
		case StagePrepare:
			preflight := e.preflight
			if preflight.Radio == backend.RadioSoftBlocked {
				run, err = e.runStageOperation(ctx, e.request, stage, remediations, func(callCtx context.Context) (stageOutcome, error) {
					return e.radioOperation(callCtx, preflight)
				})
				preflight = run.outcome.preflight
			}
			if err == nil {
				prepareRun, prepareErr := e.runStageOperation(ctx, e.request, stage, remediations, func(callCtx context.Context) (stageOutcome, error) {
					return e.prepareOperation(callCtx, preflight)
				})
				run = mergeStageRun(run, prepareRun)
				err = prepareErr
			}
			e.preflight = run.outcome.preflight
		case StageAuthenticate:
			run, err = e.authenticate(ctx, remediations)
		case StageAddress:
			run, err = e.runStageOperation(ctx, e.request, stage, remediations, func(callCtx context.Context) (stageOutcome, error) {
				return stageOutcome{}, e.backend.ConfigureAddress(callCtx, e.request)
			})
		case StageResolve:
			run, err = e.runStageOperation(ctx, e.request, stage, remediations, func(callCtx context.Context) (stageOutcome, error) {
				return stageOutcome{}, e.backend.Resolve(callCtx, e.request.Interface)
			})
		case StageVerify:
			run, err = e.runStageOperation(ctx, e.request, stage, remediations, e.verifyOperation)
			e.verification = e.redact.verification(run.outcome.verification)
		case StageDone:
			run, err = e.runStageOperation(ctx, e.request, stage, remediations, e.doneOperation)
		}

		if err != nil {
			e.stages[index].Repairs = append(e.stages[index].Repairs, run.repairs...)
			e.stages[index].Repairs = append(e.stages[index].Repairs, run.outcome.repairs...)
			return e.fail(ctx, result, index, err)
		}

		status := backend.StageOK
		repairs := append(append([]string(nil), run.repairs...), run.outcome.repairs...)
		if hasAppliedRepair(repairs) {
			status = backend.StageRepaired
		}
		message := run.outcome.message
		if message == "" {
			message = defaultStageMessage(stage, status)
		}
		if stage == StageVerify || stage == StageDone {
			if run.outcome.warning != nil || e.verification.Status != backend.ConnectionConnected {
				status = backend.StageWarn
				if message == defaultStageMessage(stage, backend.StageOK) || message == "" {
					message = verificationMessage(e.verification.Status)
				}
			}
		}
		e.finishStage(index, status, message, run.outcome.detail, repairs, nil)
	}

	result.Success = e.verification.Status == backend.ConnectionConnected
	result.Status = e.verification.Status
	result.Verification = e.redact.verification(e.verification)
	result.Stages = cloneStages(e.stages)
	if result.Status != backend.ConnectionConnected {
		result.Err = e.classificationError(result.Status)
	}
	e.emit(ProgressEvent{Type: EventDone, Stage: StageDone, Message: verificationMessage(result.Status), Result: &result})
	return e.safeResult(result)
}

func (e *execution) preflightOperation(ctx context.Context) (stageOutcome, error) {
	var outcome stageOutcome
	if strings.TrimSpace(e.request.Interface) == "" {
		return outcome, backend.NewError("E006", "Interface required", "Select a wireless interface before connecting.", "Choose an interface and try again.", "")
	}
	preflight, err := e.backend.Preflight(ctx, e.request.Interface)
	if err != nil {
		return outcome, err
	}
	outcome.preflight = preflight
	if err := validatePreflightBase(e.backend, preflight); err != nil {
		return outcome, err
	}
	if !e.backend.Capabilities().BackupRestore {
		return outcome, backend.NewError("E006", "Rollback unavailable", "The backend cannot capture the state required for a safe connection.", "Use a backend with snapshot and restore support.", "")
	}
	snapshot, err := e.backend.Snapshot(ctx)
	if err != nil {
		return outcome, err
	}
	outcome.snapshot = snapshot
	outcome.snapshotTaken = true
	outcome.message = "Preflight snapshot captured"
	return outcome, nil
}

func (e *execution) conflictOperation(ctx context.Context) (stageOutcome, error) {
	preflight, err := e.backend.Preflight(ctx, e.request.Interface)
	outcome := stageOutcome{preflight: preflight}
	if err != nil {
		return outcome, err
	}
	if err := validatePreflightBase(e.backend, preflight); err != nil {
		return outcome, err
	}
	if len(preflight.Conflicts) > 0 {
		return outcome, conflictingManagersError(preflight.Conflicts)
	}
	outcome.message = "Preflight checks passed"
	return outcome, nil
}

func validatePreflightBase(backendInstance backend.Backend, preflight backend.PreflightResult) error {
	if backendInstance.ReadOnly() || !preflight.Root {
		return backend.NewError("E015", "Permission denied", "Connection changes require root privileges.", "Run wpa-tui with sudo and try again.", "")
	}
	if !preflight.Interface {
		return backend.NewError("E003", "No wireless interface", "The selected wireless interface is unavailable.", "Check the adapter and driver in Diagnostics.", "")
	}
	if !preflight.Driver {
		return backend.NewError("E004", "Driver or firmware unavailable", "The interface driver or firmware is not ready.", "Review Diagnostics and install the required firmware or driver.", "")
	}
	if preflight.Radio == backend.RadioHardBlocked {
		return backend.NewError("E002", "Radio hard-blocked", "A physical switch or firmware setting disables Wi-Fi.", "Enable Wi-Fi with the hardware switch or in BIOS/UEFI.", "")
	}
	if preflight.Radio == backend.RadioOff {
		return backend.NewError("E003", "No active wireless radio", "No active Wi-Fi radio was detected.", "Check the adapter, driver, and rfkill state in Diagnostics.", "")
	}
	if len(preflight.MissingTools) > 0 {
		return backend.NewError("E016", "Required tool missing", "Required backend tools are missing: "+strings.Join(preflight.MissingTools, ", "), "Install the missing packages listed in Diagnostics.", "")
	}
	return nil
}

func conflictingManagersError(conflicts []string) error {
	return backend.NewError("E014", "Conflicting network manager", "Another network manager controls the interface: "+strings.Join(conflicts, ", "), "Stop the conflicting manager only after confirming the impact.", "")
}

func (e *execution) radioOperation(ctx context.Context, preflight backend.PreflightResult) (stageOutcome, error) {
	outcome := stageOutcome{preflight: preflight}
	// Radio enablement is required Prepare work, not an optional remediation
	// attempt; the operation-wide remedy budget is tracked separately.
	remedy := Remedy{Index: 0, Class: RemedySafe, Description: "Unblock the Wi-Fi radio"}
	const code = "WPA-TUI-E001"
	allowed, err := e.remediationAllowed(ctx, e.request, StagePrepare, code, remedy)
	if err != nil {
		return outcome, permanent{err: err}
	}
	if !allowed {
		outcome.events = append(outcome.events, e.remediationEvent(StagePrepare, code, remedy, 1, false, true, "Radio preparation declined", nil))
		outcome.repairs = append(outcome.repairs, "safe: Unblock the Wi-Fi radio (declined)")
		return outcome, permanent{err: backend.NewError("E001", "Radio soft-blocked", "The Wi-Fi radio is disabled.", "Allow wpa-tui to unblock the radio or enable it manually.", "")}
	}
	if err := e.backend.SetRadio(ctx, true); err != nil {
		return outcome, err
	}
	outcome.events = append(outcome.events, e.remediationEvent(StagePrepare, code, remedy, 1, true, false, "Radio unblocked", nil))
	outcome.repairs = append(outcome.repairs, "safe: Unblock the Wi-Fi radio")
	outcome.preflight.Radio = backend.RadioOn
	outcome.message = "Radio unlocked"
	return outcome, nil
}

func (e *execution) prepareOperation(ctx context.Context, preflight backend.PreflightResult) (stageOutcome, error) {
	outcome := stageOutcome{preflight: preflight}
	if err := e.backend.Prepare(ctx, e.request.Interface); err != nil {
		return outcome, err
	}
	outcome.message = "Radio, link, supplicant, and control interface are ready"
	return outcome, nil
}

func (e *execution) verifyOperation(ctx context.Context) (stageOutcome, error) {
	verification, err := e.backend.Verify(ctx, backend.VerifyOptions{
		Interface:      e.request.Interface,
		VerifyInternet: e.request.VerifyInternet,
		DNSHost:        e.request.DNSHost,
		HTTPURL:        e.request.HTTPURL,
		Timeout:        e.timeout(StageVerify),
	})
	outcome := stageOutcome{verification: e.redact.verification(verification)}
	if err != nil {
		return outcome, err
	}
	if !e.request.VerifyInternet {
		outcome.verification.ChecksSkipped = true
	}
	status, classificationErr := ClassifyVerification(outcome.verification, e.request.VerifyInternet)
	outcome.verification.Status = status
	outcome.message = verificationMessage(status)
	if status == backend.ConnectionNoGateway {
		return outcome, classificationErr
	}
	outcome.warning = classificationErr
	return outcome, nil
}

func (e *execution) doneOperation(ctx context.Context) (stageOutcome, error) {
	state, err := e.backend.Status(ctx, e.request.Interface)
	if err != nil {
		return stageOutcome{}, err
	}
	if state.Status == backend.ConnectionDisconnected {
		return stageOutcome{}, backend.NewError("E012", "Connection not established", "The interface disconnected before the pipeline completed.", "Review Diagnostics and try again.", "")
	}
	// Mark the persisted operation completed so a later startup does not offer
	// or apply a rollback for a successful connection. CompletePending is part
	// of the Backend contract; if the marker cannot be written, the stage fails
	// and the regular rollback path restores the pre-connection state.
	if e.snapshotTaken {
		if err := e.backend.CompletePending(ctx, e.snapshot.ID); err != nil {
			return stageOutcome{}, err
		}
	}
	return stageOutcome{message: "Connection result confirmed"}, nil
}

func hasAppliedRepair(repairs []string) bool {
	for _, repair := range repairs {
		if !strings.HasSuffix(repair, " (declined)") && !strings.HasSuffix(repair, " (failed)") && !strings.HasSuffix(repair, " (confirmation failed)") {
			return true
		}
	}
	return false
}

func defaultStageMessage(stage Stage, status backend.StageStatus) string {
	if status == backend.StageRepaired {
		return string(stage) + " completed after remediation"
	}
	switch stage {
	case StagePreflight:
		return "Preflight checks passed"
	case StagePrepare:
		return "System preparation completed"
	case StageAuthenticate:
		return "Authentication completed"
	case StageAddress:
		return "Network address configured"
	case StageResolve:
		return "Routes and DNS resolved"
	case StageVerify:
		return "Connectivity verified"
	case StageDone:
		return "Connection pipeline completed"
	default:
		return string(stage)
	}
}

func verificationMessage(status backend.ConnectionStatus) string {
	switch status {
	case backend.ConnectionConnected:
		return "Connected"
	case backend.ConnectionNoInternet:
		return "No internet access"
	case backend.ConnectionNoDNS:
		return "No DNS"
	case backend.ConnectionNoGateway:
		return "No gateway"
	case backend.ConnectionCaptivePortal:
		return "Captive portal detected"
	default:
		return "Disconnected"
	}
}

// ClassifyVerification applies gateway -> DNS -> HTTP/portal classification.
// No-gateway is fatal; DNS, internet, and captive-portal results are warnings
// that leave the associated connection available to the user.
func ClassifyVerification(verification backend.Verification, verifyInternet bool) (backend.ConnectionStatus, error) {
	if !verification.GatewayOK || verification.Status == backend.ConnectionNoGateway {
		return backend.ConnectionNoGateway, newVerificationError("E010", "error", "No default gateway", "The gateway is unreachable or no default route exists.", "Review the address and gateway configuration in Diagnostics.")
	}
	if verification.Status == backend.ConnectionCaptivePortal || verification.PortalURL != "" {
		return backend.ConnectionCaptivePortal, newVerificationError("E013", "info", "Captive portal detected", "The network requires authentication on a web portal.", "Open the portal URL in a browser and sign in.")
	}
	checksSkipped := !verifyInternet || verification.ChecksSkipped
	if !checksSkipped && (verification.Status == backend.ConnectionNoDNS || !verification.DNSOK) {
		return backend.ConnectionNoDNS, newVerificationError("E011", "warning", "DNS failure", "The configured DNS servers did not resolve the verification host.", "Review DNS settings in Diagnostics.")
	}
	if !checksSkipped && (verification.Status == backend.ConnectionNoInternet || !verification.HTTPOK) {
		return backend.ConnectionNoInternet, newVerificationError("E012", "warning", "No internet access", "The gateway is reachable but the HTTP connectivity check failed.", "Review the router and ISP connection in Diagnostics.")
	}
	return backend.ConnectionConnected, nil
}

func newVerificationError(code, severity, title, cause, action string) *backend.Error {
	err := backend.NewError(code, title, cause, action, "")
	err.Severity = severity
	return err
}

func (e *execution) classificationError(status backend.ConnectionStatus) error {
	_, err := ClassifyVerification(e.verification, e.request.VerifyInternet)
	if err != nil && status != backend.ConnectionConnected {
		return e.redact.error(err)
	}
	switch status {
	case backend.ConnectionNoGateway:
		return backend.NewError("E010", "No default gateway", "The gateway is unreachable.", "Review Routes in Diagnostics.", "")
	case backend.ConnectionNoDNS:
		return newVerificationError("E011", "warning", "DNS failure", "DNS verification failed.", "Review DNS in Diagnostics.")
	case backend.ConnectionNoInternet:
		return newVerificationError("E012", "warning", "No internet access", "Internet verification failed.", "Review connectivity in Diagnostics.")
	case backend.ConnectionCaptivePortal:
		return newVerificationError("E013", "info", "Captive portal detected", "Portal authentication is required.", "Open the portal URL in a browser.")
	default:
		return nil
	}
}

func (e *execution) normalizeError(request backend.ConnectRequest, stage Stage, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return e.redact.error(err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		if stage == StageAddress {
			wrapped := backend.NewError("E009", "DHCP timeout", "The address stage exceeded its time limit.", "Retry DHCP, check the router, or configure a static IP.", err.Error())
			wrapped.Err = err
			return e.redact.error(wrapped)
		}
		return e.redact.error(err)
	}
	if backend.ErrorCode(err) != "" {
		return e.redact.error(err)
	}
	normalized := backend.Normalize(err)
	if normalized.Code != "WPA-TUI-E006" {
		return e.redact.error(normalized)
	}
	code, title, cause, action := "E006", "Operation failed", "The system rejected the operation.", "Review Diagnostics and try again."
	switch stage {
	case StagePrepare:
		code, title, cause, action = "E005", "Supplicant unavailable", "The supplicant could not be prepared.", "Start the supplicant service and verify its control interface."
	case StageAuthenticate:
		code, title, cause, action = "E007", "Authentication failed", "The network rejected authentication.", "Check the credentials and security type."
	case StageAddress:
		code, title, cause, action = "E009", "DHCP timeout", "The network did not provide a usable address.", "Retry DHCP, check the router, or configure a static IP."
	case StageResolve:
		code, title, cause, action = "E010", "No default gateway", "Routes or DNS could not be resolved.", "Review gateway and DNS settings in Diagnostics."
	case StageVerify, StageDone:
		code, title, cause, action = "E012", "No internet access", "Connectivity verification failed.", "Review connectivity in Diagnostics."
	}
	wrapped := backend.NewError(code, title, cause, action, err.Error())
	wrapped.Err = err
	return e.redact.error(wrapped)
}

func (e *execution) redactor(request backend.ConnectRequest) *Redactor {
	// Requests produced by the credential hook are registered by authenticate.
	// Keeping this method makes all remediation paths use the same redactor.
	return e.redact
}

func (e *execution) startStage(index int) {
	stage := &e.stages[index]
	stage.Status = backend.StageRunning
	stage.StartedAt = e.now()
	stage.FinishedAt = time.Time{}
	stage.Message = "Running"
	e.emit(ProgressEvent{Type: EventStageStarted, Stage: Stage(stage.Name), State: *stage, Message: stage.Message})
}

func (e *execution) finishStage(index int, status backend.StageStatus, message, detail string, repairs []string, err error) {
	stage := &e.stages[index]
	stage.Status = status
	stage.Message = message
	stage.Detail = detail
	stage.Repairs = append(stage.Repairs, repairs...)
	stage.FinishedAt = e.now()
	e.emit(ProgressEvent{Type: EventStageFinished, Stage: Stage(stage.Name), State: *stage, Message: message, Detail: detail, Err: err})
}

func (e *execution) fail(ctx context.Context, result backend.ConnectResult, index int, err error) backend.ConnectResult {
	normalized := e.normalizeError(e.request, Stage(e.stages[index].Name), err)
	failureMessage := normalizedTitle(normalized)
	if title, cause := normalizedTitle(normalized), normalizedCause(normalized); cause != "" {
		failureMessage = title + ": " + cause
	}
	e.finishStage(index, backend.StageFailed, failureMessage, errorDetail(normalized), nil, normalized)
	result.Success = false
	result.Status = backend.ConnectionDisconnected
	if e.verification.Status != "" {
		result.Status = e.verification.Status
	}
	result.Verification = e.redact.verification(e.verification)
	result.Err = normalized

	if e.snapshotTaken {
		rollbackErr := e.rollback(ctx)
		if rollbackErr != nil {
			result.Err = &RollbackError{Operation: normalized, Rollback: e.redact.error(rollbackErr)}
		} else if e.verification.Status == "" {
			result.Status = e.snapshot.State.Status
		}
	}
	for i := index + 1; i < len(e.stages); i++ {
		e.stages[i].Status = backend.StageSkipped
		e.stages[i].Message = "Skipped because the pipeline did not complete"
		e.stages[i].FinishedAt = e.now()
		e.emit(ProgressEvent{Type: EventStageSkipped, Stage: Stage(e.stages[i].Name), State: e.stages[i], Message: e.stages[i].Message})
	}
	result.Stages = cloneStages(e.stages)
	e.emit(ProgressEvent{Type: EventDone, Stage: Stage(e.stages[index].Name), Message: normalizedTitle(result.Err), Err: result.Err, Result: &result})
	return e.safeResult(result)
}

func normalizedCause(err error) string {
	var appErr *backend.Error
	if errors.As(err, &appErr) {
		return appErr.Cause
	}
	return ""
}

func normalizedTitle(err error) string {
	var appErr *backend.Error
	if errors.As(err, &appErr) {
		return appErr.Title
	}
	if err == nil {
		return ""
	}
	return err.Error()
}

func (e *execution) emit(event ProgressEvent) {
	if e.options.OnEvent == nil {
		return
	}
	event.Time = e.now()
	event.Stage = Stage(e.redact.Redact(string(event.Stage)))
	event.Stages = cloneStages(e.stages)
	event.State = e.redact.stage(event.State)
	for i := range event.Stages {
		event.Stages[i] = e.redact.stage(event.Stages[i])
	}
	event.Message = e.redact.Redact(event.Message)
	event.Detail = e.redact.Redact(event.Detail)
	event.Err = e.redact.error(event.Err)
	if event.Remediation != nil {
		remedy := *event.Remediation
		remedy.Code = e.redact.Redact(remedy.Code)
		remedy.Message = e.redact.Redact(remedy.Message)
		remedy.Remedy.Class = RemedyClass(e.redact.Redact(string(remedy.Remedy.Class)))
		remedy.Remedy.Description = e.redact.Redact(remedy.Remedy.Description)
		event.Remediation = &remedy
	}
	if event.Verification != nil {
		verification := e.redact.verification(*event.Verification)
		event.Verification = &verification
	}
	if event.Result != nil {
		result := e.safeResult(*event.Result)
		event.Result = &result
	}
	e.options.OnEvent(CloneEvent(event))
}

func (e *execution) remediationEvent(stage Stage, code string, remedy Remedy, attempt int, applied, rejected bool, message string, err error) ProgressEvent {
	return ProgressEvent{
		Type:    EventRemediation,
		Stage:   stage,
		Attempt: attempt,
		Message: message,
		Err:     err,
		Remediation: &RemediationEvent{
			Code: code, Remedy: remedy, Attempt: attempt, Applied: applied, Rejected: rejected, Message: message,
		},
	}
}

func (e *execution) emitRemediation(request backend.ConnectRequest, stage Stage, code string, remedy Remedy, attempt int, applied, rejected bool, message string, err error) {
	e.emit(e.remediationEvent(stage, code, remedy, attempt, applied, rejected, message, err))
}

func (e *execution) safeResult(result backend.ConnectResult) backend.ConnectResult {
	result.Status = backend.ConnectionStatus(e.redact.Redact(string(result.Status)))
	result.Stages = cloneStages(result.Stages)
	for i := range result.Stages {
		result.Stages[i] = e.redact.stage(result.Stages[i])
	}
	result.Verification = e.redact.verification(result.Verification)
	result.Err = e.redact.error(result.Err)
	return result
}

// permanent marks an error for which another automatic remedy would repeat a
// declined or otherwise non-retryable action.
type permanent struct{ err error }

func (p permanent) Error() string { return fmt.Sprint(p.err) }
func (p permanent) Unwrap() error { return p.err }
