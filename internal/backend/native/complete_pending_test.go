package native

import (
	"context"
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/recovery"
)

// CompletePending is part of the Backend contract; this compile-time check
// complements the shared assertion in diagnose.go.
var _ backend.Backend = (*Backend)(nil)

func TestNativeCompletePendingPreventsRollbackOffer(t *testing.T) {
	runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
		if equalNativeArgv(call.Argv, []string{"iw", "dev"}) {
			return nativeResult(""), nil
		}
		return nativeResult("OK"), nil
	}}
	b, _, _, paths := newNativeTestBackend(t, runner)
	writeNativeFixture(t, paths.WPA, "wpa-before\n", 0o600)
	ctx := context.Background()
	snapshot, err := b.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.CompletePending(ctx, snapshot.ID); err != nil {
		t.Fatalf("CompletePending: %v", err)
	}
	op, exists, err := b.state.recoveryStore().LoadPendingOp()
	if err != nil || !exists || op.Status != recovery.StatusCompleted {
		t.Fatalf("manifest after CompletePending = %+v, exists=%v, err=%v", op, exists, err)
	}

	// The next start must clean up the completed operation without offering or
	// restoring a rollback.
	store := recovery.NewStore(paths.State)
	service := recovery.NewService(b, store)
	inspection, err := service.InspectOnStartup(ctx)
	if err != nil {
		t.Fatalf("InspectOnStartup: %v", err)
	}
	if inspection.Outcome != recovery.OutcomeCompleted || inspection.Offer != nil {
		t.Fatalf("inspection = %+v", inspection)
	}
	if got := readNativeFile(t, paths.WPA); got != "wpa-before\n" {
		t.Fatalf("configuration changed unexpectedly: %q", got)
	}
	if _, exists, err := store.LoadPendingOp(); err != nil || exists {
		t.Fatalf("completed manifest was not cleaned: exists=%v err=%v", exists, err)
	}
}
