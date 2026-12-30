package recovery

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/diag"
)

// DefaultTimeout bounds startup recovery when Service.Timeout is zero.
const DefaultTimeout = 15 * time.Second

// Outcome summarizes what inspection, application or decline did.
type Outcome string

const (
	// OutcomeNoop means there was no pending operation.
	OutcomeNoop Outcome = "noop"
	// OutcomeCompleted means a completed operation manifest was cleaned up.
	OutcomeCompleted Outcome = "completed"
	// OutcomeOffer means a pending operation is waiting for an explicit user
	// decision; nothing was applied.
	OutcomeOffer Outcome = "offer"
	// OutcomeRestored means the pending snapshot was restored and cleaned up.
	OutcomeRestored Outcome = "restored"
	// OutcomeSafeRollback means the safe catalog remedy was applied to an
	// operation without a snapshot and the manifest was cleaned up.
	OutcomeSafeRollback Outcome = "safe_rollback"
	// OutcomeDeclined means the user declined the offer; pending-op.json and
	// the snapshot were kept intact for the next start.
	OutcomeDeclined Outcome = "declined"
)

// OfferKind identifies what the user is being asked to confirm.
type OfferKind string

const (
	// OfferRestoreSnapshot restores configuration files from a valid snapshot.
	OfferRestoreSnapshot OfferKind = "restore_snapshot"
	// OfferSafeRollback applies the catalog-classified safe remedy E006/1.
	OfferSafeRollback OfferKind = "safe_rollback"
)

// Offer is a safe-to-display recovery proposal. It contains metadata and file
// paths only, never configuration bytes or credentials.
type Offer struct {
	Kind        OfferKind
	Op          PendingOp
	Severity    string
	Files       []string
	Description string
}

// Inspection is the result of InspectOnStartup. Nothing is applied unless the
// user later accepts the offer through Apply.
type Inspection struct {
	Outcome Outcome
	Offer   *Offer
	OpID    string
	Message string
}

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

// Service inspects pending operations and applies or declines offers through
// the backend contract.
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
// acquires the global lock. Recovery already holds that lock, so it uses this
// variant to avoid re-acquiring it in the same process.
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

func (s *Service) validate() error {
	if s == nil || s.Backend == nil || s.Store == nil {
		return backend.NewError("WPA-TUI-E006", "Recovery unavailable", "The recovery service is not configured.", "Review Diagnostics and restart wpa-tui.", "")
	}
	return nil
}

func (s *Service) timeoutContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return context.WithTimeout(ctx, timeout)
}

// withLock runs fn under the exclusive operation lock when a Locker is
// configured. The lock is always released before returning to the caller.
func (s *Service) withLock(ctx context.Context, fn func() error) error {
	if s.Locker == nil {
		return fn()
	}
	release, err := s.Locker.Acquire(ctx, "lock")
	if err != nil {
		s.log("warn", "Startup recovery could not acquire the operation lock: %s", backend.Normalize(err).Title)
		return backend.Normalize(err)
	}
	defer func() {
		if err := release(); err != nil {
			s.log("warn", "Startup recovery could not release the operation lock")
		}
	}()
	return fn()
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

// InspectOnStartup reads pending-op.json and prepares an offer for the user.
// It never restores a snapshot or applies a remedy; the only mutation it may
// perform is cleaning up an operation already marked completed. The lock is
// held only while inspecting and is released before returning.
func (s *Service) InspectOnStartup(ctx context.Context) (Inspection, error) {
	if err := s.validate(); err != nil {
		return Inspection{}, err
	}
	ctx, cancel := s.timeoutContext(ctx)
	defer cancel()

	var inspection Inspection
	var op PendingOp
	var exists bool
	var loadErr error
	err := s.withLock(ctx, func() error {
		op, exists, loadErr = s.Store.LoadPendingOp()
		if loadErr != nil {
			s.log("error", "Startup recovery found an unreadable pending operation manifest: WPA-TUI-E019")
			return invalidSnapshotError(loadErr.Error())
		}
		if !exists {
			inspection = Inspection{Outcome: OutcomeNoop, Message: "No pending operation to recover."}
			return nil
		}
		if op.Status == StatusCompleted {
			if err := s.Store.DeletePendingOp(); err != nil {
				return backend.Normalize(err)
			}
			if op.SnapshotID != "" {
				_ = s.Store.DeleteSnapshot(op.SnapshotID)
			}
			s.log("info", "Startup recovery cleaned up completed operation %s", op.ID)
			inspection = Inspection{Outcome: OutcomeCompleted, OpID: op.ID, Message: "Completed operation cleaned up."}
			return nil
		}
		offer, offerErr := s.buildOffer(ctx, op)
		if offerErr != nil {
			return offerErr
		}
		inspection = Inspection{
			Outcome: OutcomeOffer, Offer: offer, OpID: op.ID,
			Message: "A pending operation is waiting for your decision.",
		}
		s.log("info", "Startup recovery offering %s for operation %s", offer.Kind, op.ID)
		return nil
	})
	if err != nil {
		return Inspection{}, err
	}
	return inspection, nil
}

func (s *Service) buildOffer(ctx context.Context, op PendingOp) (*Offer, error) {
	if op.SnapshotID == "" {
		return &Offer{
			Kind:        OfferSafeRollback,
			Op:          op,
			Severity:    "safe",
			Description: "Apply the safe recovery remedy: regenerate managed configuration blocks from saved profiles.",
		}, nil
	}
	snapshot, ok, err := s.Backend.PendingSnapshot(ctx)
	if err != nil {
		s.log("error", "Startup recovery could not read snapshot for operation %s: WPA-TUI-E019", op.ID)
		return nil, invalidSnapshotError(err.Error())
	}
	if !ok {
		s.log("error", "Startup recovery found no readable snapshot for operation %s: WPA-TUI-E019", op.ID)
		return nil, invalidSnapshotError("pending snapshot is unavailable")
	}
	if snapshot.ID == "" || snapshot.ID != op.SnapshotID {
		s.log("error", "Startup recovery rejected snapshot for operation %s: WPA-TUI-E019", op.ID)
		return nil, invalidSnapshotError("snapshot id does not match pending-op.json")
	}
	files := make([]string, 0, len(snapshot.Files))
	for path := range snapshot.Files {
		files = append(files, path)
	}
	sort.Strings(files)
	return &Offer{
		Kind:        OfferRestoreSnapshot,
		Op:          op,
		Severity:    "disruptive",
		Files:       files,
		Description: "Restore configuration files from the pre-operation snapshot and reload the affected services.",
	}, nil
}

// Apply executes an accepted offer under the exclusive lock. It is idempotent:
// if the pending operation is already gone it returns OutcomeNoop. Nothing is
// applied when the manifest no longer matches the offer.
func (s *Service) Apply(ctx context.Context, offer Offer) (Result, error) {
	if err := s.validate(); err != nil {
		return Result{}, err
	}
	ctx, cancel := s.timeoutContext(ctx)
	defer cancel()

	var result Result
	err := s.withLock(ctx, func() error {
		op, exists, err := s.Store.LoadPendingOp()
		if err != nil {
			s.log("error", "Recovery could not read the pending operation manifest: WPA-TUI-E019")
			return invalidSnapshotError(err.Error())
		}
		if !exists || op.Status == StatusCompleted {
			result = Result{Outcome: OutcomeNoop, OpID: offer.Op.ID, Message: "No pending operation to restore."}
			return nil
		}
		if op.ID != offer.Op.ID {
			return backend.NewError("WPA-TUI-E006", "Pending operation changed", "The pending operation no longer matches the recovery offer.", "Restart wpa-tui to review the pending operation again.", "")
		}
		wantKind := OfferRestoreSnapshot
		if op.SnapshotID == "" {
			wantKind = OfferSafeRollback
		}
		if offer.Kind != wantKind {
			return backend.NewError("WPA-TUI-E006", "Pending operation changed", "The pending operation no longer matches the recovery offer.", "Restart wpa-tui to review the pending operation again.", "")
		}

		switch offer.Kind {
		case OfferSafeRollback:
			if err := s.applySafeRollback(ctx, op); err != nil {
				s.log("warn", "Safe rollback failed for operation %s", op.ID)
				return backend.Normalize(err)
			}
			op.Status = StatusNonRestorable
			op.Restorable = false
			op.Pending = false
			op.UpdatedAt = s.now()
			if err := s.Store.SavePendingOp(op); err != nil {
				return backend.Normalize(err)
			}
			if err := s.Store.DeletePendingOp(); err != nil {
				return backend.Normalize(err)
			}
			s.log("info", "Safe rollback applied for operation %s and marked non-restorable; manifest cleaned up", op.ID)
			result = Result{
				Outcome: OutcomeSafeRollback, OpID: op.ID, Remediated: true,
				Message: "Safe rollback applied. The pending operation was marked as non-restorable and cleared.",
			}
			return nil

		case OfferRestoreSnapshot:
			snapshot, ok, err := s.Backend.PendingSnapshot(ctx)
			if err != nil {
				s.log("error", "Recovery could not read snapshot for operation %s: WPA-TUI-E019", op.ID)
				return invalidSnapshotError(err.Error())
			}
			if !ok {
				s.log("error", "Recovery found no readable snapshot for operation %s: WPA-TUI-E019", op.ID)
				return invalidSnapshotError("pending snapshot is unavailable")
			}
			if snapshot.ID == "" || snapshot.ID != op.SnapshotID {
				s.log("error", "Recovery rejected snapshot for operation %s: WPA-TUI-E019", op.ID)
				return invalidSnapshotError("snapshot id does not match pending-op.json")
			}
			if restorer, ok := s.Backend.(unlockedRestorer); ok {
				err = restorer.RestoreSnapshotUnlocked(ctx, snapshot)
			} else {
				err = s.Backend.RestoreSnapshot(ctx, snapshot)
			}
			if err != nil {
				s.log("error", "Recovery failed to restore snapshot for operation %s", op.ID)
				return backend.Normalize(err)
			}
			if err := s.Store.DeletePendingOp(); err != nil {
				return backend.Normalize(err)
			}
			if err := s.Store.DeleteSnapshot(op.SnapshotID); err != nil {
				return backend.Normalize(err)
			}
			s.log("info", "Startup recovery restored pending operation %s", op.ID)
			result = Result{
				Outcome: OutcomeRestored, OpID: op.ID, SnapshotID: op.SnapshotID,
				Message: "Configuration restored from the pending snapshot.",
			}
			return nil
		}
		return backend.NewError("WPA-TUI-E006", "Unknown recovery offer", "The recovery offer type is not recognized.", "Restart wpa-tui and try again.", "")
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

// Decline rejects an offer without mutating pending-op.json or the snapshot.
// The same operation is offered again on the next start.
func (s *Service) Decline(offer Offer) Result {
	s.log("info", "Startup recovery offer declined for operation %s; pending operation kept for the next start", offer.Op.ID)
	return Result{
		Outcome: OutcomeDeclined, OpID: offer.Op.ID, SnapshotID: offer.Op.SnapshotID,
		Message: "Restore declined. The pending operation is kept and will be offered again on the next start.",
	}
}
