package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/app"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/backend/fake"
	"github.com/k4wai1/wpa-tui/internal/backend/native"
	"github.com/k4wai1/wpa-tui/internal/config"
	"github.com/k4wai1/wpa-tui/internal/logging"
	"github.com/k4wai1/wpa-tui/internal/recovery"
)

type stubBackend struct {
	backend.Backend
	diagnoseErr error
}

func (b *stubBackend) Name() string { return "fake" }
func (b *stubBackend) Capabilities() backend.Capabilities {
	return backend.Capabilities{Scan: true, BackupRestore: true}
}
func (b *stubBackend) Detect(context.Context) (backend.Detection, error) {
	return backend.Detection{Backend: "fake", InitSystem: "test", Tools: map[string]backend.ToolInfo{}}, nil
}
func (b *stubBackend) Diagnose(context.Context, bool) ([]backend.HealthCheck, error) {
	if b.diagnoseErr != nil {
		return nil, b.diagnoseErr
	}
	return []backend.HealthCheck{{ID: "runtime", Title: "Runtime", Layer: "System", Status: "pass", Detail: "psk=SI_SECRET_TOKEN_K9W32RXG"}}, nil
}
func (b *stubBackend) Logs(context.Context) ([]backend.LogEntry, error) {
	return []backend.LogEntry{{Time: time.Unix(0, 0), Level: "info", Message: "password=SI_SECRET_TOKEN_K9W32RXG"}}, nil
}
func (b *stubBackend) PendingSnapshot(context.Context) (backend.Snapshot, bool, error) {
	return backend.Snapshot{}, false, nil
}
func (b *stubBackend) ApplyRemedy(context.Context, string, int) error          { return nil }
func (b *stubBackend) RestoreSnapshot(context.Context, backend.Snapshot) error { return nil }
func (b *stubBackend) CompletePending(context.Context, string) error           { return nil }

func TestExitCodes(t *testing.T) {
	okFactory := func(config.Config) (backend.Backend, error) { return &stubBackend{}, nil }
	okTUI := func(backend.Backend, config.Config, *logging.Logger, string, startupRecovery) error { return nil }
	tests := []struct {
		name    string
		args    []string
		factory backendFactory
		tui     tuiRunner
		want    int
	}{
		{name: "success", factory: okFactory, tui: okTUI, want: exitOK},
		{name: "generic", factory: okFactory, tui: func(backend.Backend, config.Config, *logging.Logger, string, startupRecovery) error {
			return errors.New("failed")
		}, want: exitError},
		{name: "usage", args: []string{"--bad"}, factory: okFactory, tui: okTUI, want: exitUsage},
		{name: "backend", factory: func(config.Config) (backend.Backend, error) { return nil, errors.New("missing") }, tui: okTUI, want: exitBackend},
		{name: "permission", factory: okFactory, tui: func(backend.Backend, config.Config, *logging.Logger, string, startupRecovery) error {
			return backend.ErrPermissionDenied
		}, want: exitPermission},
		{name: "canceled", factory: okFactory, tui: func(backend.Backend, config.Config, *logging.Logger, string, startupRecovery) error {
			return context.Canceled
		}, want: exitCanceled},
		{name: "export", args: []string{"--export-diagnostics", filepath.Join(t.TempDir(), "report.txt")}, factory: func(config.Config) (backend.Backend, error) {
			return &stubBackend{diagnoseErr: errors.New("failed")}, nil
		}, tui: okTUI, want: exitDiagnostics},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := runWithDeps(test.args, map[string]string{"HOME": t.TempDir()}, io.Discard, io.Discard, test.factory, test.tui); got != test.want {
				t.Fatalf("exit code %d, want %d", got, test.want)
			}
		})
	}
	t.Run("configuration", func(t *testing.T) {
		args := []string{"--config", t.TempDir()}
		if got := runWithDeps(args, map[string]string{}, io.Discard, io.Discard, okFactory, okTUI); got != exitConfig {
			t.Fatalf("got %d", got)
		}
	})
}

func TestDefaultConfigPathIsPassedToTUI(t *testing.T) {
	env := map[string]string{"HOME": t.TempDir()}
	gotPath := ""
	factory := func(config.Config) (backend.Backend, error) { return &stubBackend{}, nil }
	tui := func(_ backend.Backend, _ config.Config, _ *logging.Logger, path string, _ startupRecovery) error {
		gotPath = path
		return nil
	}
	if code := runWithDeps(nil, env, io.Discard, io.Discard, factory, tui); code != exitOK {
		t.Fatalf("exit code = %d", code)
	}
	if want := config.DefaultConfigPath(env); gotPath != want {
		t.Fatalf("config path = %q, want %q", gotPath, want)
	}
}

func TestInteractiveReportExporter(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", stateDir)
	path, err := interactiveReportExporter(context.Background(), app.ReportExportRequest{
		Backend: &stubBackend{}, GeneratedAt: time.Unix(1700000000, 0),
		Checks: []backend.HealthCheck{{ID: "one", Title: "Check", Status: "pass", Detail: "psk=SI_SECRET_7Q29KXLM"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "SI_SECRET_7Q29KXLM") || !strings.Contains(string(data), "[redacted]") {
		t.Fatalf("unsafe report: %s", data)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
}

func TestHelpVersionAndExport(t *testing.T) {
	factory := func(config.Config) (backend.Backend, error) { return &stubBackend{}, nil }
	tui := func(backend.Backend, config.Config, *logging.Logger, string, startupRecovery) error {
		t.Fatal("TUI should not start")
		return nil
	}
	var stdout strings.Builder
	if code := runWithDeps([]string{"--help"}, map[string]string{}, &stdout, io.Discard, factory, tui); code != 0 || !strings.Contains(stdout.String(), "Usage:") {
		t.Fatalf("help code=%d output=%q", code, stdout.String())
	}
	stdout.Reset()
	if code := runWithDeps([]string{"--version"}, map[string]string{}, &stdout, io.Discard, factory, tui); code != 0 || !strings.Contains(stdout.String(), "wpa-tui") {
		t.Fatalf("version code=%d output=%q", code, stdout.String())
	}
	path := filepath.Join(t.TempDir(), "report.txt")
	stdout.Reset()
	if code := runWithDeps([]string{"--export-diagnostics", path}, map[string]string{"HOME": t.TempDir()}, &stdout, io.Discard, factory, tui); code != 0 {
		t.Fatalf("export code=%d", code)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "SI_SECRET_TOKEN_K9W32RXG") {
		t.Fatalf("report leaked secret: %s", data)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("report mode %o", info.Mode().Perm())
	}
}

func TestRunWithDepsCleansCompletedPendingBeforeTUI(t *testing.T) {
	stateHome := t.TempDir()
	env := map[string]string{"XDG_STATE_HOME": stateHome, "HOME": t.TempDir()}
	store := recovery.NewStore(filepath.Join(stateHome, "wpa-tui"))
	if err := store.SavePendingOp(recovery.PendingOp{
		ID: "completed-op", Status: recovery.StatusCompleted, CreatedAt: time.Unix(1700000000, 0).UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	b := fake.New()
	factory := func(config.Config) (backend.Backend, error) { return b, nil }
	var got startupRecovery
	tui := func(_ backend.Backend, _ config.Config, _ *logging.Logger, _ string, startup startupRecovery) error {
		got = startup
		return nil
	}
	if code := runWithDeps(nil, env, io.Discard, io.Discard, factory, tui); code != exitOK {
		t.Fatalf("exit code = %d", code)
	}
	if got.Err != nil || got.Offer != nil || got.Pending || got.Inspection == nil || got.Inspection.Outcome != recovery.OutcomeCompleted {
		t.Fatalf("startup recovery = %+v, err=%v", got, got.Err)
	}
	if _, exists, err := store.LoadPendingOp(); err != nil || exists {
		t.Fatalf("completed manifest was not cleaned: exists=%v err=%v", exists, err)
	}
}

func TestRunStartupRecoveryOffersWithoutApplyingAndReleasesLock(t *testing.T) {
	stateHome := t.TempDir()
	env := map[string]string{"XDG_STATE_HOME": stateHome, "HOME": t.TempDir()}
	store := recovery.NewStore(filepath.Join(stateHome, "wpa-tui"))
	snapshot := backend.Snapshot{
		ID: "op-1", CreatedAt: time.Unix(1700000000, 0).UTC(), Pending: true,
		Files: map[string][]byte{"/etc/wpa_supplicant.conf": []byte("network={}\n")},
		State: backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "Example"},
	}
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	locker := native.NewFileLocker(t.TempDir())
	b := fake.New()
	b.PendingValue = &snapshot
	b.LockerValue = locker
	logger := logging.New(logging.LevelError)
	defer logger.Close()

	startup := runStartupRecovery(b, env, config.Defaults(), logger)
	if startup.Err != nil || startup.Offer == nil || !startup.Pending {
		t.Fatalf("startup = %+v, err=%v", startup, startup.Err)
	}
	if startup.Offer.Kind != recovery.OfferRestoreSnapshot || startup.Offer.Severity != "disruptive" {
		t.Fatalf("offer = %+v", startup.Offer)
	}
	if countMethod(b, "RestoreSnapshot") != 0 || countMethod(b, "ApplyRemedy") != 0 {
		t.Fatalf("startup inspection mutated the backend: %+v", b.Calls)
	}
	if _, exists, err := store.LoadPendingOp(); err != nil || !exists {
		t.Fatalf("inspection removed the manifest: exists=%v err=%v", exists, err)
	}
	// The lock must be released before the TUI starts.
	release, err := locker.Acquire(context.Background(), "lock")
	if err != nil {
		t.Fatalf("lock still held after startup inspection: %v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}

	if startup.Apply == nil || startup.Decline == nil {
		t.Fatal("startup did not expose Apply/Decline callbacks")
	}
	// Decline must not mutate anything.
	startup.Decline(*startup.Offer)
	if _, exists, _ := store.LoadPendingOp(); !exists {
		t.Fatal("Decline removed the manifest")
	}
	if countMethod(b, "RestoreSnapshot") != 0 || countMethod(b, "ApplyRemedy") != 0 {
		t.Fatalf("Decline mutated the backend: %+v", b.Calls)
	}

	result, err := startup.Apply(context.Background(), *startup.Offer)
	if err != nil || result.Outcome != recovery.OutcomeRestored {
		t.Fatalf("Apply = %+v, %v", result, err)
	}
	if _, exists, _ := store.LoadPendingOp(); exists {
		t.Fatal("Apply did not clean the manifest")
	}
	release, err = locker.Acquire(context.Background(), "lock")
	if err != nil {
		t.Fatalf("lock still held after Apply: %v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
}

func TestRunWithDepsOffersPendingRecoveryToTUI(t *testing.T) {
	stateHome := t.TempDir()
	env := map[string]string{"XDG_STATE_HOME": stateHome, "HOME": t.TempDir()}
	store := recovery.NewStore(filepath.Join(stateHome, "wpa-tui"))
	snapshot := backend.Snapshot{
		ID: "op-1", CreatedAt: time.Unix(1700000000, 0).UTC(), Pending: true,
		Files: map[string][]byte{"/etc/wpa_supplicant.conf": []byte("network={}\n")},
		State: backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "Example"},
	}
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	locker := native.NewFileLocker(t.TempDir())
	b := fake.New()
	b.PendingValue = &snapshot
	b.LockerValue = locker
	factory := func(config.Config) (backend.Backend, error) { return b, nil }
	var got startupRecovery
	tui := func(_ backend.Backend, _ config.Config, _ *logging.Logger, _ string, startup startupRecovery) error {
		got = startup
		// The startup inspection lock must already be released when the TUI starts.
		release, err := locker.Acquire(context.Background(), "lock")
		if err != nil {
			t.Fatalf("lock still held when TUI started: %v", err)
		}
		return release()
	}
	if code := runWithDeps(nil, env, io.Discard, io.Discard, factory, tui); code != exitOK {
		t.Fatalf("exit code = %d", code)
	}
	if got.Err != nil || got.Offer == nil || !got.Pending {
		t.Fatalf("startup = %+v, err=%v", got, got.Err)
	}
	if countMethod(b, "RestoreSnapshot") != 0 || countMethod(b, "ApplyRemedy") != 0 {
		t.Fatalf("TUI startup mutated the backend before user confirmation: %+v", b.Calls)
	}
	if _, exists, _ := store.LoadPendingOp(); !exists {
		t.Fatal("startup cleaned the manifest before user confirmation")
	}
}

func TestNoTUIReportsPendingWithoutMutating(t *testing.T) {
	stateHome := t.TempDir()
	env := map[string]string{"XDG_STATE_HOME": stateHome, "HOME": t.TempDir()}
	store := recovery.NewStore(filepath.Join(stateHome, "wpa-tui"))
	snapshot := backend.Snapshot{
		ID: "op-1", CreatedAt: time.Unix(1700000000, 0).UTC(), Pending: true,
		Files: map[string][]byte{"/etc/wpa_supplicant.conf": []byte("network={}\n")},
	}
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	b := fake.New()
	b.PendingValue = &snapshot
	factory := func(config.Config) (backend.Backend, error) { return b, nil }
	tui := func(backend.Backend, config.Config, *logging.Logger, string, startupRecovery) error {
		t.Fatal("TUI must not start with --no-tui")
		return nil
	}
	var stdout, stderr strings.Builder
	if code := runWithDeps([]string{"--no-tui"}, env, &stdout, &stderr, factory, tui); code != exitOK {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stderr.String(), "Pending operation op-1 is awaiting recovery") || !strings.Contains(stderr.String(), "No changes were made") {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if len(b.Calls) != 0 {
		t.Fatalf("non-interactive path mutated the backend: %+v", b.Calls)
	}
	if _, exists, err := store.LoadPendingOp(); err != nil || !exists {
		t.Fatalf("non-interactive path removed the manifest: exists=%v err=%v", exists, err)
	}
	if _, err := os.Stat(filepath.Join(store.SnapshotsDir(), "op-1")); err != nil {
		t.Fatalf("non-interactive path removed the snapshot: %v", err)
	}
}

func TestNoTUIReportsInvalidManifestWithoutMutating(t *testing.T) {
	stateHome := t.TempDir()
	env := map[string]string{"XDG_STATE_HOME": stateHome, "HOME": t.TempDir()}
	store := recovery.NewStore(filepath.Join(stateHome, "wpa-tui"))
	if err := os.MkdirAll(store.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.PendingOpPath(), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	if code := runWithDeps([]string{"--no-tui"}, env, io.Discard, &stderr, func(config.Config) (backend.Backend, error) {
		t.Fatal("factory must not run with --no-tui and no export")
		return nil, nil
	}, nil); code != exitOK {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stderr.String(), "WPA-TUI-E019") || !strings.Contains(stderr.String(), store.PendingOpPath()) {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if data, err := os.ReadFile(store.PendingOpPath()); err != nil || string(data) != "{broken" {
		t.Fatalf("invalid manifest was mutated: %q, %v", data, err)
	}
}

func TestTerminalDetection(t *testing.T) {
	if terminalWriter(&strings.Builder{}) {
		t.Fatal("string builder reported as a terminal")
	}
	file, err := os.CreateTemp(t.TempDir(), "not-a-tty")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if terminalWriter(file) || terminalFile(file) {
		t.Fatal("regular file reported as a terminal")
	}
}

func countMethod(b *fake.Backend, method string) int {
	count := 0
	for _, call := range b.Calls {
		if call.Method == method {
			count++
		}
	}
	return count
}

func TestExportDiagnosticsReportsPendingWithoutMutating(t *testing.T) {
	stateHome := t.TempDir()
	env := map[string]string{"XDG_STATE_HOME": stateHome, "HOME": t.TempDir()}
	store := recovery.NewStore(filepath.Join(stateHome, "wpa-tui"))
	snapshot := backend.Snapshot{
		ID: "op-1", CreatedAt: time.Unix(1700000000, 0).UTC(), Pending: true,
		Files: map[string][]byte{"/etc/wpa_supplicant.conf": []byte("network={}\n")},
	}
	if err := store.SaveSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	b := fake.New()
	b.PendingValue = &snapshot
	reportPath := filepath.Join(t.TempDir(), "report.txt")
	var stdout, stderr strings.Builder
	tui := func(backend.Backend, config.Config, *logging.Logger, string, startupRecovery) error {
		t.Fatal("TUI must not start with --export-diagnostics")
		return nil
	}
	code := runWithDeps([]string{"--export-diagnostics", reportPath}, env, &stdout, &stderr, func(config.Config) (backend.Backend, error) {
		return b, nil
	}, tui)
	if code != exitOK {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stderr.String(), "Pending operation op-1 is awaiting recovery") || !strings.Contains(stderr.String(), "No changes were made") {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if _, err := os.Stat(reportPath); err != nil {
		t.Fatalf("diagnostics report missing: %v", err)
	}
	if countMethod(b, "RestoreSnapshot") != 0 || countMethod(b, "ApplyRemedy") != 0 {
		t.Fatalf("export mutated recovery state: %+v", b.Calls)
	}
	if _, exists, err := store.LoadPendingOp(); err != nil || !exists {
		t.Fatalf("export removed the manifest: exists=%v err=%v", exists, err)
	}
}

func TestMain(m *testing.M) {
	// Tests exercise the root TUI path; individual tests override this when
	// they need to simulate a non-root invocation.
	effectiveUID = func() int { return 0 }
	os.Exit(m.Run())
}

func TestNonRootRefusesToStartTUI(t *testing.T) {
	original := effectiveUID
	effectiveUID = func() int { return 1000 }
	defer func() { effectiveUID = original }()

	factory := func(config.Config) (backend.Backend, error) { return &stubBackend{}, nil }
	tui := func(backend.Backend, config.Config, *logging.Logger, string, startupRecovery) error {
		t.Fatal("TUI must not start without root")
		return nil
	}
	var stderr strings.Builder
	code := runWithDeps(nil, map[string]string{"HOME": t.TempDir()}, io.Discard, &stderr, factory, tui)
	if code != exitPermission {
		t.Fatalf("exit code = %d, want %d", code, exitPermission)
	}
	if !strings.Contains(stderr.String(), "requires root privileges") || !strings.Contains(stderr.String(), "sudo wpa-tui") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestNonRootDiagnosticsExportStillWorks(t *testing.T) {
	original := effectiveUID
	effectiveUID = func() int { return 1000 }
	defer func() { effectiveUID = original }()

	path := filepath.Join(t.TempDir(), "report.txt")
	var stdout, stderr strings.Builder
	factory := func(config.Config) (backend.Backend, error) { return &stubBackend{}, nil }
	tui := func(backend.Backend, config.Config, *logging.Logger, string, startupRecovery) error {
		t.Fatal("TUI must not start with --export-diagnostics")
		return nil
	}
	code := runWithDeps([]string{"--export-diagnostics", path}, map[string]string{"HOME": t.TempDir()}, &stdout, &stderr, factory, tui)
	if code != exitOK {
		t.Fatalf("exit code = %d stderr=%q", code, stderr.String())
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("report missing: %v", err)
	}
}
