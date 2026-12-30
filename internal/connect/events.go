package connect

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// EventType identifies a typed pipeline notification.
type EventType string

const (
	EventPipelineStarted  EventType = "pipeline-started"
	EventStageStarted     EventType = "stage-started"
	EventStageFinished    EventType = "stage-finished"
	EventStageSkipped     EventType = "stage-skipped"
	EventRemediation      EventType = "remediation"
	EventCredentialRetry  EventType = "credential-retry"
	EventRollbackStarted  EventType = "rollback-started"
	EventRollbackFinished EventType = "rollback-finished"
	EventDone             EventType = "done"
)

// RemedyClass is the safety classification of a remediation.
type RemedyClass string

const (
	RemedySafe        RemedyClass = "safe"
	RemedyDisruptive  RemedyClass = "disruptive"
	RemedyDestructive RemedyClass = "destructive"
)

// RepairPolicy controls automatic remediation.
type RepairPolicy string

const (
	RepairAsk      RepairPolicy = "ask"
	RepairSafeAuto RepairPolicy = "safe-auto"
	RepairOff      RepairPolicy = "off"
)

// Remedy describes one backend remediation. Index is passed unchanged to
// Backend.ApplyRemedy. MaxAttempts defaults to two when it is zero.
type Remedy struct {
	Index       int
	Class       RemedyClass
	Description string
	MaxAttempts int
}

// Remediator supplies the diagnostic remediation ladder without requiring
// connect to import internal/diag. Adapters can live in either package.
type Remediator interface {
	Remedies(code string) []Remedy
	Apply(context.Context, string, int) error
}

// ConfirmFunc authorizes a remediation. Safe remedies still require
// confirmation under RepairAsk; disruptive and destructive remedies always
// require confirmation. Destructive remedies are never automatic.
type ConfirmFunc func(context.Context, Stage, string, Remedy) (bool, error)

// SleepFunc waits between remediation attempts and must honor ctx.
type SleepFunc func(context.Context, time.Duration) error

// CredentialRetryFunc asks for replacement credentials. The pipeline allows
// at most three credential attempts in total, including the initial one.
// Implementations must not log or return the revealed secret in errors.
type CredentialRetryFunc func(context.Context, backend.Credentials, error) (backend.Credentials, error)

// RemediationEvent describes an attempted, rejected, or failed remedy.
type RemediationEvent struct {
	Code     string
	Remedy   Remedy
	Attempt  int
	Applied  bool
	Rejected bool
	Message  string
}

// ProgressEvent is a self-contained, logging-safe pipeline notification.
// Stages and State are snapshots; later pipeline mutations do not alter them.
type ProgressEvent struct {
	Type         EventType
	Time         time.Time
	Stage        Stage
	State        backend.StageState
	Stages       []backend.StageState
	Attempt      int
	Message      string
	Detail       string
	Err          error
	Remediation  *RemediationEvent
	Verification *backend.Verification
	Result       *backend.ConnectResult
}

// EventCallback receives synchronous progress notifications. A callback may
// cancel the parent context to request cancellation and rollback.
type EventCallback func(ProgressEvent)

// CloneEvent returns a deep copy suitable for retention by a UI or logger.
func CloneEvent(event ProgressEvent) ProgressEvent {
	event.Stages = cloneStages(event.Stages)
	event.State.Repairs = append([]string(nil), event.State.Repairs...)
	if event.Remediation != nil {
		remedy := *event.Remediation
		event.Remediation = &remedy
	}
	if event.Verification != nil {
		verification := *event.Verification
		event.Verification = &verification
	}
	if event.Result != nil {
		result := *event.Result
		result.Stages = cloneStages(result.Stages)
		event.Result = &result
	}
	return event
}

func cloneStages(stages []backend.StageState) []backend.StageState {
	out := make([]backend.StageState, len(stages))
	for i, stage := range stages {
		out[i] = stage
		out[i].Repairs = append([]string(nil), stage.Repairs...)
	}
	return out
}

// Redactor replaces every credential held by a request in observable text.
type Redactor struct {
	secrets []string
}

// NewRedactor builds a redactor for request credentials and profile secrets.
func NewRedactor(request backend.ConnectRequest) *Redactor {
	r := &Redactor{}
	r.add(request.Credentials.Secret)
	r.add(request.Credentials.PrivateKeySecret)
	if request.Profile != nil {
		r.add(request.Profile.Secret)
		r.add(request.Profile.PrivateKeySecret)
	}
	return r
}

func (r *Redactor) add(secret backend.Secret) {
	if r == nil || !secret.Set() {
		return
	}
	value := secret.Reveal()
	if value == "" {
		return
	}
	for _, existing := range r.secrets {
		if existing == value {
			return
		}
	}
	r.secrets = append(r.secrets, value)
	sort.Slice(r.secrets, func(i, j int) bool {
		return len(r.secrets[i]) > len(r.secrets[j])
	})
}

// Redact returns text with all known credentials replaced.
func (r *Redactor) Redact(text string) string {
	if r == nil {
		return text
	}
	for _, secret := range r.secrets {
		text = strings.ReplaceAll(text, secret, backend.Redacted)
	}
	return text
}

func (r *Redactor) error(err error) error {
	if err == nil {
		return nil
	}
	switch typed := err.(type) {
	case *stageErrors:
		return &stageErrors{operation: r.error(typed.operation), remedy: r.error(typed.remedy)}
	case *RollbackError:
		return &RollbackError{Operation: r.error(typed.Operation), Rollback: r.error(typed.Rollback)}
	}
	normalized := backend.Normalize(err)
	copy := *normalized
	copy.Code = r.Redact(copy.Code)
	copy.Title = r.Redact(copy.Title)
	copy.Cause = r.Redact(copy.Cause)
	copy.Action = r.Redact(copy.Action)
	copy.Technical = r.Redact(copy.Technical)
	copy.Severity = r.Redact(copy.Severity)
	if normalized.Err != nil {
		copy.Err = &redactedError{message: r.Redact(normalized.Err.Error()), err: normalized.Err}
	} else if err != normalized {
		copy.Err = &redactedError{message: r.Redact(err.Error()), err: err}
	}
	return &copy
}

type redactedError struct {
	message string
	err     error
}

func (e *redactedError) Error() string { return e.message }

// Is preserves sentinel matching without exposing the original error through
// errors.Unwrap; raw backend errors can contain credentials in their text.
func (e *redactedError) Is(target error) bool {
	return e.err != nil && errors.Is(e.err, target)
}

func (r *Redactor) verification(verification backend.Verification) backend.Verification {
	verification.Status = backend.ConnectionStatus(r.Redact(string(verification.Status)))
	verification.Message = r.Redact(verification.Message)
	verification.PortalURL = r.Redact(verification.PortalURL)
	return verification
}

func (r *Redactor) stage(stage backend.StageState) backend.StageState {
	stage.Name = r.Redact(stage.Name)
	stage.Status = backend.StageStatus(r.Redact(string(stage.Status)))
	stage.Message = r.Redact(stage.Message)
	stage.Detail = r.Redact(stage.Detail)
	for i, repair := range stage.Repairs {
		stage.Repairs[i] = r.Redact(repair)
	}
	return stage
}

func errorDetail(err error) string {
	if err == nil {
		return ""
	}
	var appErr *backend.Error
	if errors.As(err, &appErr) {
		return appErr.Technical
	}
	return fmt.Sprint(err)
}
