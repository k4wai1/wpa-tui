package connect

import (
	"context"
	"fmt"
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

	// Restoring files is the rollback contract. Re-associating with the
	// previous network and renewing DHCP is asynchronous and time-bounded, so
	// verify it when the backend finished synchronously but never turn a
	// still-reconnecting interface into a rollback failure.
	state, statusErr := callWithTimeout(ctx, timeout, func(callCtx context.Context) (backend.ConnectionState, error) {
		return e.backend.Status(callCtx, e.request.Interface)
	})
	if statusErr != nil {
		e.emit(ProgressEvent{Type: EventRollbackFinished, Message: "Rollback restored; connection state unavailable", Err: statusErr})
		return nil
	}
	if !sameConnectionState(state, e.snapshot.State) {
		e.emit(ProgressEvent{Type: EventRollbackFinished, Message: "Rollback restored; reconnection is still settling"})
		return nil
	}
	e.emit(ProgressEvent{Type: EventRollbackFinished, Message: "Rollback restored and verified"})
	return nil
}

func sameConnectionState(actual, expected backend.ConnectionState) bool {
	return actual.Status == expected.Status &&
		actual.SSID == expected.SSID &&
		actual.IPv4 == expected.IPv4 &&
		actual.Gateway == expected.Gateway
}
