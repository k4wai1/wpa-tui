package connect

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// RollbackError reports both the operation failure and a rollback failure.
// Unwrap exposes both causes to errors.Is/errors.As without hiding either.
type RollbackError struct {
	Operation error
	Rollback  error
}

func (e *RollbackError) Error() string {
	return fmt.Sprintf("%v; rollback failed: %v", e.Operation, e.Rollback)
}

func (e *RollbackError) Unwrap() []error {
	return []error{e.Operation, e.Rollback}
}

func (e *execution) rollback(parent context.Context) error {
	e.emit(ProgressEvent{Type: EventRollbackStarted, Message: "Restoring the pre-connection snapshot"})
	timeout := e.options.RollbackTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	// Rollback must remain possible after the operation context is canceled.
	ctx := context.WithoutCancel(parent)
	_, restoreErr := callWithTimeout(ctx, timeout, func(callCtx context.Context) (struct{}, error) {
		return struct{}{}, e.backend.RestoreSnapshot(callCtx, e.snapshot)
	})
	if restoreErr != nil {
		e.emit(ProgressEvent{Type: EventRollbackFinished, Message: "Rollback failed", Err: restoreErr})
		return fmt.Errorf("restore snapshot: %w", restoreErr)
	}

	state, statusErr := callWithTimeout(ctx, timeout, func(callCtx context.Context) (backend.ConnectionState, error) {
		return e.backend.Status(callCtx, e.request.Interface)
	})
	if statusErr != nil {
		e.emit(ProgressEvent{Type: EventRollbackFinished, Message: "Rollback verification failed", Err: statusErr})
		return fmt.Errorf("verify restored connection: %w", statusErr)
	}
	if !sameConnectionState(state, e.snapshot.State) {
		err := backend.NewError("E006", "Rollback verification failed", "The restored connection does not match the pre-connection snapshot.", "Open Diagnostics and restore the pending snapshot before retrying.", "")
		e.emit(ProgressEvent{Type: EventRollbackFinished, Message: "Rollback verification failed", Err: err})
		return err
	}
	e.emit(ProgressEvent{Type: EventRollbackFinished, Message: "Rollback restored and verified"})
	return nil
}

func sameConnectionState(actual, expected backend.ConnectionState) bool {
	return actual.Status == expected.Status &&
		actual.SSID == expected.SSID &&
		actual.IPv4 == expected.IPv4 &&
		actual.Gateway == expected.Gateway &&
		slices.Equal(actual.DNS, expected.DNS)
}
