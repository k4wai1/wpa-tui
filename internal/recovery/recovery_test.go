package recovery_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/backend/fake"
	"github.com/k4wai1/wpa-tui/internal/backend/native"
	"github.com/k4wai1/wpa-tui/internal/diag"
	"github.com/k4wai1/wpa-tui/internal/recovery"
)

func fixedNow() time.Time { return time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC) }

func newStore(t *testing.T) *recovery.Store {
	t.Helper()
	store := recovery.NewStore(t.TempDir())
	store.Now = fixedNow
	return store
}

func validSnapshot() backend.Snapshot {
	return backend.Snapshot{
		ID:        "op-1",
		CreatedAt: fixedNow(),
		Pending:   true,
		Files: map[string][]byte{
			"/etc/wpa_supplicant/wpa_supplicant.conf": []byte("network={\npsk=SI_SECRET_SNAPSHOT_PSK\n}\n"),
			"/etc/dhcpcd.conf":                        []byte("interface wlan0\n"),
		},
		State: backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "Example", IPv4: "192.0.2.10"},
	}
}

func pendingOp(id, snapshotID string) recovery.PendingOp {
	return recovery.PendingOp{
		ID: id, Operation: "connect", Status: recovery.StatusInProgress,
		CreatedAt: fixedNow(), SnapshotID: snapshotID, Restorable: snapshotID != "", Pending: true,
	}
}

func savePending(t *testing.T, store *recovery.Store, op recovery.PendingOp) {
	t.Helper()
	if err := store.SavePendingOp(op); err != nil {
		t.Fatalf("SavePendingOp: %v", err)
	}
}

func assertFileMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("%s mode = %o, want %o", path, got, want)
	}
}

func callCount(b *fake.Backend, method string) int {
	count := 0
	for _, call := range b.Calls {
		if call.Method == method {
			count++
		}
	}
	return count
}

func mustInspect(t *testing.T, service *recovery.Service) recovery.Inspection {
	t.Helper()
	inspection, err := service.InspectOnStartup(context.Background())
	if err != nil {
		t.Fatalf("InspectOnStartup: %v", err)
	}
	return inspection
}

func TestInspectOnStartupNoPending(t *testing.T) {
	b := fake.New()
	service := recovery.NewService(b, newStore(t))
	inspection := mustInspect(t, service)
	if inspection.Outcome != recovery.OutcomeNoop || inspection.Offer != nil {
		t.Fatalf("inspection = %+v", inspection)
	}
	if len(b.Calls) != 0 {
		t.Fatalf("unexpected backend calls: %+v", b.Calls)
	}
}

func TestInspectOnStartupCompletedOperationCleansManifest(t *testing.T) {
	b := fake.New()
	store := newStore(t)
	if err := store.SaveSnapshot(validSnapshot()); err != nil {
		t.Fatal(err)
	}
	if err := store.CompletePending("op-1"); err != nil {
		t.Fatal(err)
	}
	service := recovery.NewService(b, store)

	inspection := mustInspect(t, service)
	if inspection.Outcome != recovery.OutcomeCompleted || inspection.Offer != nil || inspection.OpID != "op-1" {
		t.Fatalf("inspection = %+v", inspection)
	}
	if _, exists, err := store.LoadPendingOp(); err != nil || exists {
		t.Fatalf("manifest still exists: exists=%v err=%v", exists, err)
	}
	if _, err := os.Stat(filepath.Join(store.SnapshotsDir(), "op-1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("completed snapshot directory remains: %v", err)
	}
	if callCount(b, "RestoreSnapshot") != 0 {
		t.Fatal("completed operation must not restore the snapshot")
	}
	second := mustInspect(t, service)
	if second.Outcome != recovery.OutcomeNoop {
		t.Fatalf("second inspection = %+v", second)
	}
}

func TestInspectOffersRestoreWithoutMutatingThenApply(t *testing.T) {
	b := fake.New()
	store := newStore(t)
	snapshot := validSnapshot()
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	b.PendingValue = &snapshot
	service := recovery.NewService(b, store)

	inspection := mustInspect(t, service)
	if inspection.Outcome != recovery.OutcomeOffer || inspection.Offer == nil {
		t.Fatalf("inspection = %+v", inspection)
	}
	offer := inspection.Offer
	if offer.Kind != recovery.OfferRestoreSnapshot || offer.Severity != "disruptive" {
		t.Fatalf("offer = %+v", offer)
	}
	wantFiles := []string{"/etc/dhcpcd.conf", "/etc/wpa_supplicant/wpa_supplicant.conf"}
	if !reflect.DeepEqual(offer.Files, wantFiles) {
		t.Fatalf("offer files = %v, want %v", offer.Files, wantFiles)
	}
	// Offering must not mutate the system or clean the pending operation.
	if callCount(b, "RestoreSnapshot") != 0 || callCount(b, "ApplyRemedy") != 0 {
		t.Fatalf("inspection mutated the backend: %+v", b.Calls)
	}
	if _, exists, err := store.LoadPendingOp(); err != nil || !exists {
		t.Fatalf("inspection cleaned pending operation: exists=%v err=%v", exists, err)
	}

	result, err := service.Apply(context.Background(), *offer)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if result.Outcome != recovery.OutcomeRestored || result.OpID != "op-1" || result.SnapshotID != "op-1" {
		t.Fatalf("result = %+v", result)
	}
	if callCount(b, "RestoreSnapshot") != 1 {
		t.Fatalf("RestoreSnapshot calls = %d, want 1", callCount(b, "RestoreSnapshot"))
	}
	if _, exists, err := store.LoadPendingOp(); err != nil || exists {
		t.Fatalf("manifest not cleaned: exists=%v err=%v", exists, err)
	}
	if _, err := os.Stat(filepath.Join(store.SnapshotsDir(), "op-1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("snapshot directory remains: %v", err)
	}

	// Applying the same offer again is an idempotent no-op.
	second, err := service.Apply(context.Background(), *offer)
	if err != nil || second.Outcome != recovery.OutcomeNoop {
		t.Fatalf("second Apply = %+v, %v", second, err)
	}
	if callCount(b, "RestoreSnapshot") != 1 {
		t.Fatalf("RestoreSnapshot calls after second Apply = %d, want 1", callCount(b, "RestoreSnapshot"))
	}
}

func TestDeclineKeepsPendingAndOfferReappears(t *testing.T) {
	b := fake.New()
	store := newStore(t)
	snapshot := validSnapshot()
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	b.PendingValue = &snapshot
	service := recovery.NewService(b, store)

	inspection := mustInspect(t, service)
	offer := *inspection.Offer
	declined := service.Decline(offer)
	if declined.Outcome != recovery.OutcomeDeclined {
		t.Fatalf("decline result = %+v", declined)
	}
	if callCount(b, "RestoreSnapshot") != 0 || callCount(b, "ApplyRemedy") != 0 {
		t.Fatalf("decline mutated the backend: %+v", b.Calls)
	}
	if _, exists, err := store.LoadPendingOp(); err != nil || !exists {
		t.Fatalf("decline removed the manifest: exists=%v err=%v", exists, err)
	}
	if _, err := os.Stat(filepath.Join(store.SnapshotsDir(), "op-1")); err != nil {
		t.Fatalf("decline removed the snapshot: %v", err)
	}
	// A later start offers the same operation again.
	again := mustInspect(t, service)
	if again.Outcome != recovery.OutcomeOffer || again.Offer == nil || again.Offer.Op.ID != offer.Op.ID {
		t.Fatalf("re-inspection after decline = %+v", again)
	}
}

func TestInspectCorruptSnapshotReturnsE019AndKeepsManifest(t *testing.T) {
	t.Run("backend reports corrupt snapshot", func(t *testing.T) {
		b := fake.New()
		store := newStore(t)
		if err := store.SaveSnapshot(validSnapshot()); err != nil {
			t.Fatal(err)
		}
		b.Fail("PendingSnapshot", errors.New("corrupt snapshot payload"))
		service := recovery.NewService(b, store)

		_, err := service.InspectOnStartup(context.Background())
		if backend.ErrorCode(err) != "WPA-TUI-E019" {
			t.Fatalf("error code = %q, err = %v", backend.ErrorCode(err), err)
		}
		if _, exists, loadErr := store.LoadPendingOp(); loadErr != nil || !exists {
			t.Fatalf("pending-op.json must be kept: exists=%v err=%v", exists, loadErr)
		}
		if callCount(b, "RestoreSnapshot") != 0 || callCount(b, "ApplyRemedy") != 0 {
			t.Fatalf("corrupt snapshot caused mutation: %+v", b.Calls)
		}
	})

	t.Run("snapshot unavailable", func(t *testing.T) {
		b := fake.New()
		store := newStore(t)
		if err := store.SaveSnapshot(validSnapshot()); err != nil {
			t.Fatal(err)
		}
		// PendingValue stays nil: the declared snapshot is unavailable.
		service := recovery.NewService(b, store)
		_, err := service.InspectOnStartup(context.Background())
		if backend.ErrorCode(err) != "WPA-TUI-E019" {
			t.Fatalf("error code = %q, err = %v", backend.ErrorCode(err), err)
		}
		if _, exists, _ := store.LoadPendingOp(); !exists {
			t.Fatal("pending-op.json must be kept when the snapshot is unavailable")
		}
	})

	t.Run("snapshot id mismatch", func(t *testing.T) {
		b := fake.New()
		store := newStore(t)
		if err := store.SaveSnapshot(validSnapshot()); err != nil {
			t.Fatal(err)
		}
		other := validSnapshot()
		other.ID = "other-id"
		b.PendingValue = &other
		service := recovery.NewService(b, store)

		_, err := service.InspectOnStartup(context.Background())
		if backend.ErrorCode(err) != "WPA-TUI-E019" {
			t.Fatalf("error code = %q, err = %v", backend.ErrorCode(err), err)
		}
		if _, exists, _ := store.LoadPendingOp(); !exists {
			t.Fatal("pending-op.json must be kept on mismatch")
		}
	})

	t.Run("corrupt manifest", func(t *testing.T) {
		b := fake.New()
		store := newStore(t)
		if err := os.MkdirAll(store.Dir, 0o700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(store.Dir, recovery.PendingOpFilename)
		if err := os.WriteFile(path, []byte("{not-json"), 0o600); err != nil {
			t.Fatal(err)
		}
		service := recovery.NewService(b, store)

		_, err := service.InspectOnStartup(context.Background())
		if backend.ErrorCode(err) != "WPA-TUI-E019" {
			t.Fatalf("error code = %q, err = %v", backend.ErrorCode(err), err)
		}
		if _, statErr := os.Stat(path); statErr != nil {
			t.Fatalf("corrupt manifest must be kept: %v", statErr)
		}
	})
}

func TestNoSnapshotOffersSafeRollbackAndAppliesOnlyWhenAccepted(t *testing.T) {
	b := fake.New()
	b.ProfilesValue = []backend.Profile{{ID: "p1", SSID: "Example", Security: backend.SecurityWPA2, Managed: true}}
	store := newStore(t)
	savePending(t, store, pendingOp("op-1", ""))
	service := recovery.NewService(b, store)

	spec, ok := diag.Lookup("WPA-TUI-E006")
	if !ok || len(spec.Remedies) < 2 || spec.Remedies[1].Kind != diag.RemedySafe {
		t.Fatal("E006 remedy 1 is not classified as safe")
	}

	inspection := mustInspect(t, service)
	if inspection.Outcome != recovery.OutcomeOffer || inspection.Offer == nil {
		t.Fatalf("inspection = %+v", inspection)
	}
	offer := inspection.Offer
	if offer.Kind != recovery.OfferSafeRollback || offer.Severity != "safe" || len(offer.Files) != 0 {
		t.Fatalf("offer = %+v", offer)
	}
	if callCount(b, "ApplyRemedy") != 0 {
		t.Fatalf("safe rollback applied without acceptance: %+v", b.Calls)
	}
	if _, exists, _ := store.LoadPendingOp(); !exists {
		t.Fatal("offer cleaned the manifest before acceptance")
	}

	result, err := service.Apply(context.Background(), *offer)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if result.Outcome != recovery.OutcomeSafeRollback || !result.Remediated {
		t.Fatalf("result = %+v", result)
	}
	found := false
	for _, call := range b.Calls {
		if call.Method == "ApplyRemedy" && len(call.Args) == 2 && call.Args[0] == "WPA-TUI-E006" && call.Args[1] == "1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("safe remedy E006/1 was not applied: %+v", b.Calls)
	}
	if _, exists, err := store.LoadPendingOp(); err != nil || exists {
		t.Fatalf("accepted safe rollback did not clean the manifest: exists=%v err=%v", exists, err)
	}
	second := mustInspect(t, service)
	if second.Outcome != recovery.OutcomeNoop {
		t.Fatalf("second inspection = %+v", second)
	}
	if callCount(b, "ApplyRemedy") != 1 {
		t.Fatalf("ApplyRemedy calls = %d, want 1", callCount(b, "ApplyRemedy"))
	}
}

func TestSafeRollbackFailureKeepsManifestForRetry(t *testing.T) {
	b := fake.New()
	b.ProfilesValue = []backend.Profile{{ID: "p1", SSID: "Example", Security: backend.SecurityWPA2, Managed: true}}
	b.Fail("ApplyRemedy", errors.New("remedy failed"))
	store := newStore(t)
	savePending(t, store, pendingOp("op-1", ""))
	service := recovery.NewService(b, store)

	offer := *mustInspect(t, service).Offer
	if _, err := service.Apply(context.Background(), offer); err == nil {
		t.Fatal("Apply succeeded despite remedy failure")
	}
	if _, exists, _ := store.LoadPendingOp(); !exists {
		t.Fatal("failed safe rollback removed the manifest")
	}
	b.Fail("ApplyRemedy", nil)
	again := mustInspect(t, service)
	if again.Outcome != recovery.OutcomeOffer || again.Offer.Kind != recovery.OfferSafeRollback {
		t.Fatalf("re-inspection = %+v", again)
	}
}

func TestApplyRejectsChangedOffer(t *testing.T) {
	b := fake.New()
	store := newStore(t)
	snapshot := validSnapshot()
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	b.PendingValue = &snapshot
	service := recovery.NewService(b, store)
	offer := *mustInspect(t, service).Offer
	offer.Kind = recovery.OfferSafeRollback
	if _, err := service.Apply(context.Background(), offer); backend.ErrorCode(err) != "WPA-TUI-E006" {
		t.Fatalf("error code = %q, err = %v", backend.ErrorCode(err), err)
	}
	if callCount(b, "RestoreSnapshot") != 0 || callCount(b, "ApplyRemedy") != 0 {
		t.Fatalf("mismatched offer mutated the backend: %+v", b.Calls)
	}
	if _, exists, _ := store.LoadPendingOp(); !exists {
		t.Fatal("mismatched offer removed the manifest")
	}
}

func TestInspectAndApplyReleaseLockBeforeReturning(t *testing.T) {
	b := fake.New()
	snapshot := validSnapshot()
	b.PendingValue = &snapshot
	store := newStore(t)
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	locker := native.NewFileLocker(t.TempDir())
	service := recovery.NewService(b, store)
	service.Locker = locker
	service.Timeout = 2 * time.Second

	inspection := mustInspect(t, service)
	// The lock must be free as soon as inspection returns (before the TUI runs).
	release, err := locker.Acquire(context.Background(), "lock")
	if err != nil {
		t.Fatalf("lock still held after InspectOnStartup: %v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Apply(context.Background(), *inspection.Offer); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	release, err = locker.Acquire(context.Background(), "lock")
	if err != nil {
		t.Fatalf("lock still held after Apply: %v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentApplyIsSerializedByLock(t *testing.T) {
	b := fake.New()
	snapshot := validSnapshot()
	b.PendingValue = &snapshot
	b.SetDelay("RestoreSnapshot", 60*time.Millisecond)
	store := newStore(t)
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	locker := native.NewFileLocker(t.TempDir())
	service := recovery.NewService(b, store)
	service.Locker = locker
	service.Timeout = 5 * time.Second
	offer := *mustInspect(t, service).Offer

	results := make([]recovery.Result, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			results[index], errs[index] = service.Apply(context.Background(), offer)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("apply %d error: %v", i, err)
		}
	}
	restored, noops := 0, 0
	for _, result := range results {
		switch result.Outcome {
		case recovery.OutcomeRestored:
			restored++
		case recovery.OutcomeNoop:
			noops++
		default:
			t.Fatalf("unexpected outcome: %+v", result)
		}
	}
	if restored != 1 || noops != 1 {
		t.Fatalf("outcomes = %+v, want one restored and one noop", results)
	}
	if callCount(b, "RestoreSnapshot") != 1 {
		t.Fatalf("RestoreSnapshot calls = %d, want 1", callCount(b, "RestoreSnapshot"))
	}
}

func TestInspectLockTimeoutIsNormalized(t *testing.T) {
	b := fake.New()
	store := newStore(t)
	if err := store.SaveSnapshot(validSnapshot()); err != nil {
		t.Fatal(err)
	}
	b.PendingValue = func() *backend.Snapshot { s := validSnapshot(); return &s }()
	locker := native.NewFileLocker(t.TempDir())
	release, err := locker.Acquire(context.Background(), "lock")
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	service := recovery.NewService(b, store)
	service.Locker = locker
	service.Timeout = 80 * time.Millisecond
	_, err = service.InspectOnStartup(context.Background())
	if backend.ErrorCode(err) != "WPA-TUI-E017" {
		t.Fatalf("error code = %q, err = %v", backend.ErrorCode(err), err)
	}
	if _, exists, _ := store.LoadPendingOp(); !exists {
		t.Fatal("manifest must remain when the lock cannot be acquired")
	}
}

func TestPendingOpAndSnapshotPermissionsNoSecretLeak(t *testing.T) {
	b := fake.New()
	store := newStore(t)
	snapshot := validSnapshot()
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	assertFileMode(t, store.Dir, 0o700)
	assertFileMode(t, store.PendingOpPath(), 0o600)
	assertFileMode(t, filepath.Join(store.SnapshotsDir(), snapshot.ID), 0o700)
	assertFileMode(t, filepath.Join(store.SnapshotsDir(), snapshot.ID, "snapshot.json"), 0o600)
	assertFileMode(t, filepath.Join(store.SnapshotsDir(), snapshot.ID, "0000"), 0o600)
	manifest, err := os.ReadFile(store.PendingOpPath())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(manifest), "SI_SECRET_SNAPSHOT_PSK") || strings.Contains(string(manifest), "psk=") {
		t.Fatalf("manifest leaked snapshot contents: %s", manifest)
	}

	b.PendingValue = &snapshot
	service := recovery.NewService(b, store)
	inspection := mustInspect(t, service)
	if inspection.Offer == nil {
		t.Fatalf("inspection = %+v", inspection)
	}
	display := inspection.Message + inspection.Offer.Description + strings.Join(inspection.Offer.Files, " ")
	if strings.Contains(display, "SI_SECRET_SNAPSHOT_PSK") || strings.Contains(display, "psk=") {
		t.Fatalf("offer leaked secret: %q", display)
	}
}

func TestLegacyPendingManifestIsOfferedAndRestored(t *testing.T) {
	b := fake.New()
	store := newStore(t)
	snapshot := validSnapshot()
	snapshot.ID = "snap-1"
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	legacy := `{"id":"snap-1","created_at":"2026-12-30T12:00:00Z","pending":true}`
	if err := os.WriteFile(store.PendingOpPath(), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	b.PendingValue = &snapshot
	service := recovery.NewService(b, store)

	inspection := mustInspect(t, service)
	if inspection.Outcome != recovery.OutcomeOffer || inspection.Offer == nil || inspection.Offer.Op.ID != "snap-1" {
		t.Fatalf("inspection = %+v", inspection)
	}
	result, err := service.Apply(context.Background(), *inspection.Offer)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if result.Outcome != recovery.OutcomeRestored || result.OpID != "snap-1" {
		t.Fatalf("result = %+v", result)
	}
	if callCount(b, "RestoreSnapshot") != 1 {
		t.Fatalf("RestoreSnapshot calls = %d", callCount(b, "RestoreSnapshot"))
	}
}

func TestPendingOpValidationAndLegacyStatusNormalization(t *testing.T) {
	store := newStore(t)
	savePending(t, store, pendingOp("op-1", "op-1"))
	if err := store.SavePendingOp(recovery.PendingOp{ID: "../escape", Status: recovery.StatusInProgress}); err == nil {
		t.Fatal("path traversal id was accepted")
	}
	if err := store.SavePendingOp(recovery.PendingOp{ID: "op-2", Status: recovery.OpStatus("bogus")}); err == nil {
		t.Fatal("invalid status was accepted")
	}
	if err := store.SavePendingOp(recovery.PendingOp{ID: "op-3", Status: recovery.StatusInProgress, SnapshotID: "../x"}); err == nil {
		t.Fatal("path traversal snapshot id was accepted")
	}
	if err := store.CompletePending("op-1"); err != nil {
		t.Fatal(err)
	}
	op, exists, err := store.LoadPendingOp()
	if err != nil || !exists || op.Status != recovery.StatusCompleted || op.Pending {
		t.Fatalf("completed op = %+v, %v, %v", op, exists, err)
	}
}
