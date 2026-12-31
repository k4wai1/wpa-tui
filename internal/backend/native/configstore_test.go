package native

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestConfigStoreAtomicWritePermissionsPreviewAndValidationFailure(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := NewConfigStore(filepath.Join(root, "backups"))
	path := filepath.Join(root, "etc", "wpa_supplicant.conf")

	if err := store.Write(ctx, path, []byte("first\n"), 0o600); err != nil {
		t.Fatalf("initial Write: %v", err)
	}
	assertNativeFileMode(t, path, 0o600)
	if got := readNativeFile(t, path); got != "first\n" {
		t.Fatalf("contents = %q", got)
	}
	backups, err := store.Backups(path)
	if err != nil || len(backups) != 0 {
		t.Fatalf("first write created backups: %v, %v", backups, err)
	}

	preview, err := store.Preview(path, []byte("second\n"))
	if err != nil {
		t.Fatal(err)
	}
	if preview.Before != "first\n" || preview.After != "second\n" || !strings.Contains(preview.Diff, "-first") || !strings.Contains(preview.Diff, "+second") {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if got := readNativeFile(t, path); got != "first\n" {
		t.Fatal("Preview modified the target")
	}

	validationCalled := false
	validationErr := errors.New("synthetic validation failure")
	err = store.ApplyAtomic(ctx, path, []byte("invalid\n"), 0o600, func(_ context.Context, temporary string) error {
		validationCalled = true
		if filepath.Dir(temporary) != filepath.Dir(path) {
			t.Errorf("validation file %q is not in destination directory", temporary)
		}
		if got := readNativeFile(t, temporary); got != "invalid\n" {
			t.Errorf("validation contents = %q", got)
		}
		assertNativeFileMode(t, temporary, 0o600)
		return validationErr
	})
	if !errors.Is(err, validationErr) || !validationCalled {
		t.Fatalf("ApplyAtomic error = %v, called = %v", err, validationCalled)
	}
	if got := readNativeFile(t, path); got != "first\n" {
		t.Fatalf("validation failure changed original to %q", got)
	}
	assertNativeNoTemporaryFiles(t, filepath.Dir(path), ".wpa-tui-")
	backups, err = store.Backups(path)
	if err != nil || len(backups) != 0 {
		t.Fatalf("validation failure created backups: %v, %v", backups, err)
	}

	if err := store.ApplyAtomic(ctx, path, []byte("second\n"), 0, nil); err != nil {
		t.Fatalf("second Write: %v", err)
	}
	assertNativeFileMode(t, path, 0o600)
	backups, err = store.Backups(path)
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups = %v, err=%v", backups, err)
	}
	if got := readNativeFile(t, backups[0]); got != "first\n" {
		t.Fatalf("backup contents = %q", got)
	}
	assertNativeFileMode(t, backups[0], 0o600)
}

func TestConfigStoreBackupRetentionAndRestore(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	path := filepath.Join(root, "config", "dhcpcd.conf")
	store := NewConfigStore(filepath.Join(root, "backup"))
	current := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	store.Now = func() time.Time { return current }
	writeNativeFixture(t, path, "version-0\n", 0o640)

	for version := 1; version <= 7; version++ {
		current = current.Add(time.Second)
		if err := store.Write(ctx, path, []byte(fmt.Sprintf("version-%d\n", version)), 0o640); err != nil {
			t.Fatalf("write version %d: %v", version, err)
		}
	}
	backups, err := store.Backups(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != BackupRetention || BackupRetention != 5 {
		t.Fatalf("retained %d backups, want %d", len(backups), BackupRetention)
	}
	for index, backup := range backups {
		want := fmt.Sprintf("version-%d\n", 6-index)
		if got := readNativeFile(t, backup); got != want {
			t.Errorf("backup %d = %q, want %q", index, got, want)
		}
		assertNativeFileMode(t, backup, 0o600)
	}
	assertNativeFileMode(t, path, 0o640)

	// Restoring the newest backup must recover version 6 and retain a backup of
	// the replaced version 7. Validation is performed before installation.
	current = current.Add(time.Second)
	if err := store.Restore(ctx, path, backups[0], 0, func(context.Context, string) error { return nil }); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if got := readNativeFile(t, path); got != "version-6\n" {
		t.Fatalf("restored contents = %q", got)
	}
	assertNativeFileMode(t, path, 0o640)
	backups, err = store.Backups(path)
	if err != nil || len(backups) != 5 {
		t.Fatalf("backups after restore = %v, err=%v", backups, err)
	}
	if got := readNativeFile(t, backups[0]); got != "version-7\n" {
		t.Fatalf("newest backup after restore = %q", got)
	}

	before := readNativeFile(t, path)
	validationErr := errors.New("reject restore")
	if err := store.Restore(ctx, path, backups[1], 0o600, func(context.Context, string) error { return validationErr }); !errors.Is(err, validationErr) {
		t.Fatalf("invalid Restore error = %v", err)
	}
	if got := readNativeFile(t, path); got != before {
		t.Fatal("failed restore changed target")
	}
}

func TestConfigStoreToolValidationArgvTimeoutAndSecretRedaction(t *testing.T) {
	ctx := context.Background()
	const secret = "correct-horse-test-only"
	t.Run("wpa success", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
			if !equalNativeArgv(call.Argv, []string{"wpa_supplicant", "-t", "-c", "/tmp/config"}) {
				t.Errorf("argv = %q", call.Argv)
			}
			if call.Timeout != DefaultCommandTimeout {
				t.Errorf("timeout = %s", call.Timeout)
			}
			return nativeResult("OK"), nil
		}}
		store := NewConfigStore(t.TempDir(), runner)
		if err := store.ValidateWPA(ctx, "/tmp/config"); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("dhcpcd failure is normalized and redacted", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(call nativeRunnerCall) (backend.CommandResult, error) {
			if !equalNativeArgv(call.Argv, []string{"dhcpcd", "-T", "-f", "/tmp/config"}) {
				t.Errorf("argv = %q", call.Argv)
			}
			return nativeErrorResult("\x1b[31m password="+secret, 2), nil
		}}
		store := NewConfigStore(t.TempDir(), runner)
		err := store.ValidateDHCPCD(ctx, "/tmp/config")
		requireErrorCode(t, err, "WPA-TUI-E006")
		var appErr *backend.Error
		if !errors.As(err, &appErr) {
			t.Fatalf("error type = %T", err)
		}
		if strings.Contains(appErr.Technical, secret) || strings.Contains(appErr.Technical, "\x1b") || !strings.Contains(appErr.Technical, backend.Redacted) {
			t.Fatalf("unsafe technical detail %q", appErr.Technical)
		}
	})

	t.Run("runner timeout", func(t *testing.T) {
		runner := &nativeTestRunner{handler: func(nativeRunnerCall) (backend.CommandResult, error) {
			return backend.CommandResult{ExitCode: -1, TimedOut: true}, context.DeadlineExceeded
		}}
		store := NewConfigStore(t.TempDir(), runner)
		if err := store.ValidateWPA(ctx, "config"); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("missing runner", func(t *testing.T) {
		store := NewConfigStore(t.TempDir())
		requireErrorCode(t, store.ValidateWPA(ctx, "config"), "WPA-TUI-E016")
	})
}

func TestUnifiedDiffDeterministicAndEmptyForEqualInput(t *testing.T) {
	if diff := UnifiedDiff("config", "same\n", "same\n"); diff != "" {
		t.Fatalf("equal diff = %q", diff)
	}
	before := "one\ntwo\nthree\n"
	after := "one\nchanged\nthree\nfour\n"
	first := UnifiedDiff("config", before, after)
	second := UnifiedDiff("config", before, after)
	if first != second {
		t.Fatal("diff is not deterministic")
	}
	for _, fragment := range []string{"--- config\n+++ config\n", " one\n", "-two\n", "+changed\n", " three\n", "+four\n"} {
		if !strings.Contains(first, fragment) {
			t.Errorf("diff missing %q:\n%s", fragment, first)
		}
	}
}

func assertNativeFileMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("%s mode = %04o, want %04o", path, got, want)
	}
}

func assertNativeNoTemporaryFiles(t *testing.T, dir, prefix string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), prefix) {
			t.Errorf("temporary file remains: %s", entry.Name())
		}
	}
}
