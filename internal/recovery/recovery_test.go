package recovery_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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
			"/etc/wpa_supplicant/wpa_supplicant.conf": []byte("network={}\n"),
			"/etc/dhcpcd.conf":                        []byte("interface wlan0\n"),
		},
		State: backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "Example", IPv4: "192.0.2.10"},
	}
}

func pendingOp(id, snapshotID string) recovery.PendingOp {
	return recovery.PendingOp{
		ID: id, Operation: "connect", Status: recovery.StatusInProgress,
		CreatedAt: fixedNow(), SnapshotID: snapshotID, Restorable: true, Pending: true,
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

func TestRestoreOnStartupNoPending(t *testing.T) {
	b := fake.New()
	store := newStore(t)
	service := recovery.NewService(b, store)

	result, err := service.RestoreOnStartup(context.Background())
	if err != nil {
		t.Fatalf("RestoreOnStartup: %v", err)
	}
	if result.Outcome != recovery.OutcomeNoop {
		t.Fatalf("outcome = %q, want %q", result.Outcome, recovery.OutcomeNoop)
	}
	if len(b.Calls) != 0 {
		t.Fatalf("unexpected backend calls: %+v", b.Calls)
	}
}

func TestRestoreOnStartupCompletedOperationCleansManifest(t *testing.T) {
	b := fake.New()
	store := newStore(t)
	if err := store.SaveSnapshot(validSnapshot()); err != nil {
		t.Fatal(err)
	}
	if err := store.CompletePending("op-1"); err != nil {
		t.Fatal(err)
	}
	service := recovery.NewService(b, store)

	result, err := service.RestoreOnStartup(context.Background())
	if err != nil {
		t.Fatalf("RestoreOnStartup: %v", err)
	}
	if result.Outcome != recovery.OutcomeCompleted || result.OpID != "op-1" {
		t.Fatalf("result = %+v", result)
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

	// Idempotent second run.
	second, err := service.RestoreOnStartup(context.Background())
	if err != nil || second.Outcome != recovery.OutcomeNoop {
		t.Fatalf("second run = %+v, %v", second, err)
	}
}

func TestRestoreOnStartupRestoresValidSnapshot(t *testing.T) {
	b := fake.New()
	store := newStore(t)
	snapshot := validSnapshot()
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	b.PendingValue = &snapshot
	service := recovery.NewService(b, store)

	result, err := service.RestoreOnStartup(context.Background())
	if err != nil {
		t.Fatalf("RestoreOnStartup: %v", err)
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
	if state, _ := b.Status(context.Background(), "wlan0"); state.SSID != "Example" {
		t.Fatalf("restored state = %+v", state)
	}

	// Idempotent second run: nothing pending, no extra restore.
	second, err := service.RestoreOnStartup(context.Background())
	if err != nil || second.Outcome != recovery.OutcomeNoop {
		t.Fatalf("second run = %+v, %v", second, err)
	}
	if callCount(b, "RestoreSnapshot") != 1 {
		t.Fatalf("RestoreSnapshot calls after second run = %d, want 1", callCount(b, "RestoreSnapshot"))
	}
}

func TestRestoreOnStartupCorruptSnapshotKeepsManifest(t *testing.T) {
	t.Run("backend reports corrupt snapshot", func(t *testing.T) {
		b := fake.New()
		store := newStore(t)
		if err := store.SaveSnapshot(validSnapshot()); err != nil {
			t.Fatal(err)
		}
		b.Fail("PendingSnapshot", errors.New("corrupt snapshot payload"))
		service := recovery.NewService(b, store)

		_, err := service.RestoreOnStartup(context.Background())
		if backend.ErrorCode(err) != "WPA-TUI-E019" {
			t.Fatalf("error code = %q, err = %v", backend.ErrorCode(err), err)
		}
		if _, exists, loadErr := store.LoadPendingOp(); loadErr != nil || !exists {
			t.Fatalf("pending-op.json must be kept: exists=%v err=%v", exists, loadErr)
		}
		if callCount(b, "RestoreSnapshot") != 0 {
			t.Fatal("corrupt snapshot must not be restored")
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

		_, err := service.RestoreOnStartup(context.Background())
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

		_, err := service.RestoreOnStartup(context.Background())
		if backend.ErrorCode(err) != "WPA-TUI-E019" {
			t.Fatalf("error code = %q, err = %v", backend.ErrorCode(err), err)
		}
		if _, statErr := os.Stat(path); statErr != nil {
			t.Fatalf("corrupt manifest must be kept: %v", statErr)
		}
	})
}

func TestRestoreOnStartupNoSnapshotAppliesSafeRemedy(t *testing.T) {
	b := fake.New()
	b.ProfilesValue = []backend.Profile{{ID: "p1", SSID: "Example", Security: backend.SecurityWPA2, Managed: true}}
	store := newStore(t)
	savePending(t, store, pendingOp("op-1", ""))
	service := recovery.NewService(b, store)

	// The remedy used by default must be catalog-classified as safe.
	spec, ok := diag.Lookup("WPA-TUI-E006")
	if !ok || len(spec.Remedies) < 2 || spec.Remedies[1].Kind != diag.RemedySafe {
		t.Fatal("E006 remedy 1 is not classified as safe")
	}

	result, err := service.RestoreOnStartup(context.Background())
	if err != nil {
		t.Fatalf("RestoreOnStartup: %v", err)
	}
	if result.Outcome != recovery.OutcomeNonRestorable || !result.Remediated {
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
	op, exists, err := store.LoadPendingOp()
	if err != nil || !exists {
		t.Fatalf("non-restorable manifest must be kept: exists=%v err=%v", exists, err)
	}
	if op.Status != recovery.StatusNonRestorable || op.Restorable || op.Pending {
		t.Fatalf("op not marked non-restorable: %+v", op)
	}

	// Second startup: already marked non-restorable, no extra remedy call.
	remedyCalls := 0
	for _, call := range b.Calls {
		if call.Method == "ApplyRemedy" {
			remedyCalls++
		}
	}
	second, err := service.RestoreOnStartup(context.Background())
	if err != nil || second.Outcome != recovery.OutcomeNonRestorable || second.Remediated {
		t.Fatalf("second run = %+v, %v", second, err)
	}
	after := 0
	for _, call := range b.Calls {
		if call.Method == "ApplyRemedy" {
			after++
		}
	}
	if after != remedyCalls {
		t.Fatalf("second startup re-applied remedies: before=%d after=%d", remedyCalls, after)
	}
}

func TestRestoreOnStartupConcurrentRunsAreSerialized(t *testing.T) {
	b := fake.New()
	snapshot := validSnapshot()
	b.PendingValue = &snapshot
	b.SetDelay("RestoreSnapshot", 60*time.Millisecond)
	store := newStore(t)
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	locker := native.NewFileLocker(t.TempDir())

	results := make([]recovery.Result, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			service := recovery.NewService(b, store)
			service.Locker = locker
			service.Timeout = 5 * time.Second
			results[index], errs[index] = service.RestoreOnStartup(context.Background())
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("run %d error: %v", i, err)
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

func TestRestoreOnStartupLockTimeoutIsNormalized(t *testing.T) {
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
	_, err = service.RestoreOnStartup(context.Background())
	if backend.ErrorCode(err) != "WPA-TUI-E017" {
		t.Fatalf("error code = %q, err = %v", backend.ErrorCode(err), err)
	}
	if _, exists, _ := store.LoadPendingOp(); !exists {
		t.Fatal("manifest must remain when the lock cannot be acquired")
	}
}

func TestPendingOpFilePermissionsAndValidation(t *testing.T) {
	store := newStore(t)
	savePending(t, store, pendingOp("op-1", "op-1"))
	assertFileMode(t, store.Dir, 0o700)
	assertFileMode(t, store.PendingOpPath(), 0o600)

	if err := store.SavePendingOp(recovery.PendingOp{ID: "../escape", Status: recovery.StatusInProgress}); err == nil {
		t.Fatal("path traversal id was accepted")
	}
	if err := store.SavePendingOp(recovery.PendingOp{ID: "op-2", Status: recovery.OpStatus("bogus")}); err == nil {
		t.Fatal("invalid status was accepted")
	}
	if err := store.SavePendingOp(recovery.PendingOp{ID: "op-3", Status: recovery.StatusInProgress, SnapshotID: "../x"}); err == nil {
		t.Fatal("path traversal snapshot id was accepted")
	}
}

func TestLegacyPendingManifestIsRestored(t *testing.T) {
	b := fake.New()
	store := newStore(t)
	snapshot := validSnapshot()
	snapshot.ID = "snap-1"
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	// Overwrite with the legacy manifest shape: no status/snapshot_id fields.
	legacy := `{"id":"snap-1","created_at":"2026-12-30T12:00:00Z","pending":true}`
	if err := os.WriteFile(store.PendingOpPath(), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	b.PendingValue = &snapshot
	service := recovery.NewService(b, store)

	result, err := service.RestoreOnStartup(context.Background())
	if err != nil {
		t.Fatalf("RestoreOnStartup: %v", err)
	}
	if result.Outcome != recovery.OutcomeRestored || result.OpID != "snap-1" {
		t.Fatalf("result = %+v", result)
	}
	if callCount(b, "RestoreSnapshot") != 1 {
		t.Fatalf("RestoreSnapshot calls = %d", callCount(b, "RestoreSnapshot"))
	}
}
