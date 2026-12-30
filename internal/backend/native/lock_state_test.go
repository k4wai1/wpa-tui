package native

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestFileLockerUsesDocumentedGlobalLockPath(t *testing.T) {
	dir := t.TempDir()
	locker := NewFileLocker(dir)
	release, err := locker.Acquire(context.Background(), "lock")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	assertNativeFileMode(t, filepath.Join(dir, "lock"), 0o600)
	if _, err := os.Stat(filepath.Join(dir, "lock.lock")); !os.IsNotExist(err) {
		t.Fatalf("unexpected lock.lock file: %v", err)
	}
}

func TestFileLockerExclusionCancellationAndIdempotentRelease(t *testing.T) {
	dir := t.TempDir()
	locker := NewFileLocker(dir)
	locker.PollInterval = 5 * time.Millisecond
	release, err := locker.Acquire(context.Background(), "operation")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "operation.lock")
	assertNativeFileMode(t, path, 0o600)
	assertNativeFileMode(t, dir, 0o700)
	pid, alive, err := locker.LockPID("operation")
	if err != nil || !alive || pid != os.Getpid() {
		t.Fatalf("LockPID = %d, %v, %v", pid, alive, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := locker.Acquire(ctx, "operation"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("contended Acquire error = %v", err)
	}

	acquired := make(chan backend.ReleaseFunc, 1)
	go func() {
		second, acquireErr := locker.Acquire(context.Background(), "operation")
		if acquireErr != nil {
			close(acquired)
			return
		}
		acquired <- second
	}()
	select {
	case second := <-acquired:
		if second != nil {
			_ = second()
		}
		t.Fatal("second lock acquired while first was held")
	case <-time.After(30 * time.Millisecond):
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatalf("second release: %v", err)
	}
	select {
	case second := <-acquired:
		if second == nil {
			t.Fatal("second acquisition failed")
		}
		if err := second(); err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("second lock was not acquired after release")
	}
}

func TestFileLockerStaleFileAndInjectedPIDCheck(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "stale.lock")
	writeNativeFixture(t, path, "4242\n", 0o600)
	locker := NewFileLocker(dir)
	locker.ProcessAlive = func(pid int) bool {
		if pid != 4242 {
			t.Errorf("PID check = %d", pid)
		}
		return false
	}
	pid, alive, err := locker.LockPID("stale")
	if err != nil || pid != 4242 || alive {
		t.Fatalf("LockPID = %d, %v, %v", pid, alive, err)
	}
	// A dead PID left by a crash does not prevent acquisition when the kernel
	// lock itself is free. Acquire rewrites the informational PID.
	release, err := locker.Acquire(context.Background(), "stale")
	if err != nil {
		t.Fatalf("stale file prevented Acquire: %v", err)
	}
	defer release()
	pid, _, err = locker.LockPID("stale")
	if err != nil || pid != os.Getpid() {
		t.Fatalf("rewritten LockPID = %d, %v", pid, err)
	}
}

func TestFileLockerLockPIDFailuresAndNameSanitization(t *testing.T) {
	locker := NewFileLocker(t.TempDir())
	if _, _, err := locker.LockPID("missing"); err != nil {
		t.Fatal(err)
	}
	if pid, ok, err := locker.LockPID("missing"); pid != 0 || ok || err != nil {
		t.Fatalf("missing lock = %d, %v, %v", pid, ok, err)
	}
	for _, contents := range []string{"not-a-pid", "0", "-2", ""} {
		writeNativeFixture(t, filepath.Join(locker.Dir, "bad.lock"), contents, 0o600)
		if _, _, err := locker.LockPID("bad"); err == nil {
			t.Errorf("LockPID accepted %q", contents)
		}
	}
	for input, want := range map[string]string{
		"": "lock", "  ": "lock", "lock": "lock", "operation": "operation.lock", "operation.lock": "operation.lock",
		"../escape": "lock", "a/b": "lock", ".": "lock", "..": "lock",
	} {
		if got := lockName(input); got != want {
			t.Errorf("lockName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestStateStoreJSONRoundTripPermissionsAndValidation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	store := NewStateStore(dir)
	value := map[string]any{"name": "demo", "count": 3}
	if err := store.SaveJSON("networks.json", value); err != nil {
		t.Fatal(err)
	}
	assertNativeFileMode(t, dir, 0o700)
	assertNativeFileMode(t, filepath.Join(dir, "networks.json"), 0o600)
	var loaded map[string]any
	if err := store.LoadJSON("networks.json", &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded["name"] != "demo" || loaded["count"] != float64(3) {
		t.Fatalf("loaded = %#v", loaded)
	}
	if !strings.HasSuffix(readNativeFile(t, filepath.Join(dir, "networks.json")), "\n") {
		t.Fatal("JSON does not end in newline")
	}
	for _, name := range []string{"../escape", "dir/file", ""} {
		if err := store.SaveJSON(name, value); err == nil {
			t.Errorf("SaveJSON accepted %q", name)
		}
		if err := store.LoadJSON(name, &loaded); err == nil {
			t.Errorf("LoadJSON accepted %q", name)
		}
	}
	writeNativeFixture(t, filepath.Join(dir, "bad.json"), "{", 0o600)
	if err := store.LoadJSON("bad.json", &loaded); err == nil {
		t.Fatal("malformed JSON was accepted")
	}
	if err := store.SaveJSON("bad-value.json", make(chan int)); err == nil {
		t.Fatal("unmarshalable value was accepted")
	}
}

func TestStateStoreSnapshotRoundTripPendingAndClearSemantics(t *testing.T) {
	dir := t.TempDir()
	store := NewStateStore(dir)
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	store.Now = func() time.Time { return now }
	original := backend.Snapshot{
		ID: "snapshot-test", CreatedAt: now, Pending: true,
		Files: map[string][]byte{"/z/config": {0, 1, 2, 255}, "/a/config": []byte("alpha\n")},
		State: backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "Example", DNS: []string{"192.0.2.1"}},
	}
	if err := store.SaveSnapshot(original); err != nil {
		t.Fatal(err)
	}
	pending, ok, err := store.PendingSnapshot()
	if err != nil || !ok {
		t.Fatalf("PendingSnapshot = %v, %v", ok, err)
	}
	if pending.ID != original.ID || !pending.CreatedAt.Equal(now) || pending.State.SSID != "Example" || len(pending.Files) != 2 {
		t.Fatalf("pending = %+v", pending)
	}
	for path, want := range original.Files {
		if got := pending.Files[path]; string(got) != string(want) {
			t.Errorf("file %s = %v, want %v", path, got, want)
		}
	}
	snapshotDir := filepath.Join(dir, "snapshots", original.ID)
	assertNativeFileMode(t, snapshotDir, 0o700)
	for _, name := range []string{"0000", "0001", "snapshot.json"} {
		assertNativeFileMode(t, filepath.Join(snapshotDir, name), 0o600)
	}
	manifest := readNativeFile(t, filepath.Join(dir, "pending-op.json"))
	if strings.Contains(manifest, "alpha") || strings.Contains(manifest, "file_names") || strings.Contains(manifest, "/a/config") {
		t.Fatalf("pending manifest leaked payload: %s", manifest)
	}
	var manifestFields map[string]any
	if err := json.Unmarshal([]byte(manifest), &manifestFields); err != nil {
		t.Fatal(err)
	}

	// Clearing a different operation is a no-op; clearing the matching ID
	// removes both the manifest and payload directory.
	if err := store.ClearPending("another-id"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.PendingSnapshot(); err != nil || !ok {
		t.Fatalf("wrong-ID clear removed pending snapshot: %v, %v", ok, err)
	}
	if err := store.ClearPending(original.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.PendingSnapshot(); err != nil || ok {
		t.Fatalf("cleared snapshot still pending: %v, %v", ok, err)
	}
	if _, err := os.Stat(snapshotDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("snapshot directory remains: %v", err)
	}
	if err := store.ClearPending(original.ID); err != nil {
		t.Fatalf("clear is not idempotent: %v", err)
	}
}

func TestStateStoreRejectsCorruptPendingSnapshot(t *testing.T) {
	dir := t.TempDir()
	store := NewStateStore(dir)
	writeNativeFixture(t, filepath.Join(dir, "pending-op.json"), `{"id":"../escape","created_at":"2026-01-01T00:00:00Z","pending":true}`, 0o600)
	if _, _, err := store.PendingSnapshot(); err == nil {
		t.Fatal("invalid snapshot ID was accepted")
	}
	writeNativeFixture(t, filepath.Join(dir, "pending-op.json"), `{"id":"missing","created_at":"2026-01-01T00:00:00Z","pending":true}`, 0o600)
	if _, ok, err := store.PendingSnapshot(); err == nil || ok {
		t.Fatalf("missing snapshot = ok %v, err %v", ok, err)
	}
}
