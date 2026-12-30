package diag

import (
	"context"
	"sort"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// PendingInfo is a safe-to-display summary of a pending operation snapshot.
// File contents are never exposed, only paths.
type PendingInfo struct {
	ID        string
	CreatedAt time.Time
	Files     []string
	Pending   bool
}

// InspectPending returns a redacted summary of any pending operation snapshot.
// The boolean reports whether a snapshot is waiting to be restored.
func InspectPending(ctx context.Context, b backend.Backend) (PendingInfo, error) {
	snap, ok, err := b.PendingSnapshot(ctx)
	if err != nil {
		return PendingInfo{}, err
	}
	if !ok {
		return PendingInfo{Pending: false}, nil
	}
	files := make([]string, 0, len(snap.Files))
	for path := range snap.Files {
		files = append(files, path)
	}
	sort.Strings(files)
	return PendingInfo{
		ID:        snap.ID,
		CreatedAt: snap.CreatedAt,
		Files:     files,
		Pending:   true,
	}, nil
}

// RestorePending restores the pending snapshot if one exists. It is a no-op
// when there is nothing pending. Restoration goes through the backend, which
// handles locking, atomicity and privilege checks.
func RestorePending(ctx context.Context, b backend.Backend) (restored bool, err error) {
	snap, ok, err := b.PendingSnapshot(ctx)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	if err := b.RestoreSnapshot(ctx, snap); err != nil {
		return false, err
	}
	return true, nil
}
