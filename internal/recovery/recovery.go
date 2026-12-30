package recovery

import (
	"context"
	"fmt"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/diag"
)

// DefaultTimeout bounds startup recovery when Service.Timeout is zero.
const DefaultTimeout = 15 * time.Second

// Outcome summarizes what RestoreOnStartup did.
type Outcome string

const (
	// OutcomeNoop means there was no pending operation.
	OutcomeNoop Outcome = "noop"
	// OutcomeCompleted means a completed operation manifest was cleaned up.
	OutcomeCompleted Outcome = "completed"
	// OutcomeRestored means the pending snapshot was restored and cleaned up.
	OutcomeRestored Outcome = "restored"
	// OutcomeNonRestorable means no snapshot was available; the operation was
	// marked non-restorable and only a safe rollback was attempted.
	OutcomeNonRestorable Outcome = "non_restorable"
)

// Result is safe to display: it contains identifiers and status only, never
// configuration bytes or credentials.
type Result struct {
	Outcome    Outcome
	OpID       string
	SnapshotID string
	Remediated bool
	Message    string
}

// LogFunc receives already-sanitized recovery events. Messages never include
// configuration contents or credentials.
type LogFunc func(level, message string)

// Service performs startup recovery through the backend contract.
type Service struct {
	Backend      backend.Backend
	Store        *Store
	Locker       backend.Locker
	Timeout      time.Duration
	Log          LogFunc
	SafeRollback func(ctx context.Context, op PendingOp) error
	Now          func() time.Time
}

// NewService creates a recovery service backed by b and store.
func NewService(b backend.Backend, store *Store) *Service {
	return &Service{Backend: b, Store: store, Now: time.Now}
}

// unlockedRestorer is implemented by backends whose restore mutation normally
// acquires the global lock. Startup recovery already holds that lock, so it
// uses this variant to avoid re-acquiring it in the same process.
type unlockedRestorer interface {
	RestoreSnapshotUnlocked(context.Context, backend.Snapshot) error
}

func (s *Service) log(level, format string, args ...any) {
	if s != nil && s.Log != nil {
		s.Log(level, fmt.Sprintf(format, args...))
	}
}

func (s *Service) now() time.Time {
	if s != nil && s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func invalidSnapshotError(detail string) *backend.Error {
	return backend.NewError(
		"WPA-TUI-E019",
		"Pending operation snapshot invalid",
		"The pending operation snapshot is corrupt, incomplete, or does not match pending-op.json.",
		"Review the snapshot in the state directory or restore the configuration manually; pending-op.json was kept for manual review.",
		detail,
	)
}

// applySafeRollback reverts an operation without a snapshot using only a
// catalog remedy classified as safe. Disruptive or destructive remedies are
// never invoked without explicit confirmation, so they are not used here.
func (s *Service) applySafeRollback(ctx context.Context, op PendingOp) error {
	if s.SafeRollback != nil {
		return s.SafeRollback(ctx, op)
	}
	const code = "WPA-TUI-E006"
	const remedyIndex = 1 // Regenerate managed blocks from saved profiles.
	spec, ok := diag.Lookup(code)
	if !ok || remedyIndex >= len(spec.Remedies) || spec.Remedies[remedyIndex].Kind != diag.RemedySafe {
		return backend.NewError("WPA-TUI-E006", "Safe recovery unavailable", "The catalog does not expose a safe recovery remedy for an operation without a snapshot.", "Review Diagnostics and restore the configuration manually.", "")
	}
	if err := s.Backend.ApplyRemedy(ctx, code, remedyIndex); err != nil {
		return backend.Normalize(err)
	}
	return nil
}

// RestoreOnStartup completes or reverts an interrupted operation. It is
// idempotent, runs under the exclusive operation lock when a Locker is
// configured, and honors context cancellation and Service.Timeout.
func (s *Service) RestoreOnStartup(ctx context.Context) (Result, error) {
	if s == nil || s.Backend == nil || s.Store == nil {
		return Result{}, backend.NewError("WPA-TUI-E006", "Recovery unavailable", "The recovery service is not configured.", "Review Diagnostics and restart wpa-tui.", "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if s.Locker != nil {
		release, err := s.Locker.Acquire(ctx, "lock")
		if err != nil {
			s.log("warn", "Startup recovery could not acquire the operation lock: %s", backend.Normalize(err).Title)
			return Result{}, backend.Normalize(err)
		}
		defer func() {
			if err := release(); err != nil {
				s.log("warn", "Startup recovery could not release the operation lock")
			}
		}()
	}

	op, exists, err := s.Store.LoadPendingOp()
	if err != nil {
		s.log("error", "Startup recovery found an unreadable pending operation manifest: WPA-TUI-E019")
		return Result{}, invalidSnapshotError(err.Error())
	}
	if !exists {
		return Result{Outcome: OutcomeNoop, Message: "No pending operation to recover."}, nil
	}

	switch op.Status {
	case StatusCompleted:
		if err := s.Store.DeletePendingOp(); err != nil {
			return Result{Outcome: OutcomeCompleted, OpID: op.ID, SnapshotID: op.SnapshotID}, backend.Normalize(err)
		}
		if op.SnapshotID != "" {
			_ = s.Store.DeleteSnapshot(op.SnapshotID)
		}
		s.log("info", "Startup recovery cleaned up completed operation %s", op.ID)
		return Result{Outcome: OutcomeCompleted, OpID: op.ID, SnapshotID: op.SnapshotID, Message: "Completed operation cleaned up."}, nil
	case StatusNonRestorable:
		return Result{Outcome: OutcomeNonRestorable, OpID: op.ID, SnapshotID: op.SnapshotID, Message: "The pending operation was already marked as non-restorable."}, nil
	}

	if op.SnapshotID == "" {
		return s.handleMissingSnapshot(ctx, op)
	}

	snapshot, ok, err := s.Backend.PendingSnapshot(ctx)
	if err != nil {
		s.log("error", "Startup recovery could not read snapshot for operation %s: WPA-TUI-E019", op.ID)
		return Result{Outcome: OutcomeNoop, OpID: op.ID, SnapshotID: op.SnapshotID}, invalidSnapshotError(err.Error())
	}
	if !ok {
		return s.handleMissingSnapshot(ctx, op)
	}
	if snapshot.ID == "" || snapshot.ID != op.SnapshotID {
		s.log("error", "Startup recovery rejected snapshot for operation %s: WPA-TUI-E019", op.ID)
		return Result{Outcome: OutcomeNoop, OpID: op.ID, SnapshotID: op.SnapshotID}, invalidSnapshotError("snapshot id does not match pending-op.json")
	}

	if restorer, ok := s.Backend.(unlockedRestorer); ok {
		err = restorer.RestoreSnapshotUnlocked(ctx, snapshot)
	} else {
		err = s.Backend.RestoreSnapshot(ctx, snapshot)
	}
	if err != nil {
		s.log("error", "Startup recovery failed to restore snapshot for operation %s", op.ID)
		return Result{Outcome: OutcomeNoop, OpID: op.ID, SnapshotID: op.SnapshotID}, backend.Normalize(err)
	}
	// Backends normally clear the manifest while restoring; ensure cleanup even
	// when a backend does not persist pending-op.json itself.
	if err := s.Store.DeletePendingOp(); err != nil {
		return Result{Outcome: OutcomeRestored, OpID: op.ID, SnapshotID: op.SnapshotID}, backend.Normalize(err)
	}
	if err := s.Store.DeleteSnapshot(op.SnapshotID); err != nil {
		return Result{Outcome: OutcomeRestored, OpID: op.ID, SnapshotID: op.SnapshotID}, backend.Normalize(err)
	}
	s.log("info", "Startup recovery restored pending operation %s", op.ID)
	return Result{Outcome: OutcomeRestored, OpID: op.ID, SnapshotID: op.SnapshotID, Message: "Recovered from an interrupted operation."}, nil
}

func (s *Service) handleMissingSnapshot(ctx context.Context, op PendingOp) (Result, error) {
	op.Status = StatusNonRestorable
	op.Restorable = false
	op.Pending = false
	op.UpdatedAt = s.now()
	if err := s.Store.SavePendingOp(op); err != nil {
		return Result{Outcome: OutcomeNonRestorable, OpID: op.ID}, backend.Normalize(err)
	}
	s.log("warn", "Startup recovery found no snapshot for operation %s; marked it as non-restorable", op.ID)
	if err := s.applySafeRollback(ctx, op); err != nil {
		s.log("warn", "Startup recovery safe rollback failed for operation %s", op.ID)
		return Result{
			Outcome: OutcomeNonRestorable, OpID: op.ID,
			Message: "The pending operation had no snapshot and could not be restored; it was marked as non-restorable.",
		}, backend.Normalize(err)
	}
	s.log("info", "Startup recovery applied a safe rollback for operation %s", op.ID)
	return Result{
		Outcome: OutcomeNonRestorable, OpID: op.ID, Remediated: true,
		Message: "The pending operation had no snapshot; a safe rollback was applied and the operation was marked as non-restorable.",
	}, nil
}
