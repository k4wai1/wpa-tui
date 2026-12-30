package diag

import (
	"context"
	"sync"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// remedyCall records one ApplyRemedy invocation.
type remedyCall struct {
	code  string
	index int
}

// fakeBackend is a deterministic, in-memory backend.Backend for tests. It
// never touches the network or the real system.
type fakeBackend struct {
	mu sync.Mutex

	name         string
	detect       backend.Detection
	detectErr    error
	caps         backend.Capabilities
	readOnly     bool
	ifaces       []backend.InterfaceInfo
	ifacesErr    error
	status       backend.ConnectionState
	statusErr    error
	radio        backend.RadioState
	radioErr     error
	services     map[string]backend.ServiceState
	serviceErr   error
	preflight    backend.PreflightResult
	preflightErr error
	profiles     []backend.Profile
	profilesErr  error
	logs         []backend.LogEntry

	pendingSnap backend.Snapshot
	hasPending  bool
	pendingErr  error
	restoreErr  error
	restored    []backend.Snapshot

	// remedyErrs maps remedy index to the error ApplyRemedy returns for it.
	remedyErrs  map[int]error
	remedyCalls []remedyCall
}

func (f *fakeBackend) Name() string { return f.name }
func (f *fakeBackend) Detect(context.Context) (backend.Detection, error) {
	return f.detect, f.detectErr
}
func (f *fakeBackend) Capabilities() backend.Capabilities { return f.caps }
func (f *fakeBackend) ReadOnly() bool                     { return f.readOnly }

func (f *fakeBackend) Interfaces(context.Context) ([]backend.InterfaceInfo, error) {
	return f.ifaces, f.ifacesErr
}
func (f *fakeBackend) Status(context.Context, string) (backend.ConnectionState, error) {
	return f.status, f.statusErr
}
func (f *fakeBackend) RadioState(context.Context) (backend.RadioState, error) {
	return f.radio, f.radioErr
}
func (f *fakeBackend) SetRadio(context.Context, bool) error        { return nil }
func (f *fakeBackend) SetLink(context.Context, string, bool) error { return nil }
func (f *fakeBackend) Scan(context.Context, string) (backend.ScanResult, error) {
	return backend.ScanResult{}, nil
}

func (f *fakeBackend) ListProfiles(context.Context) ([]backend.Profile, error) {
	return f.profiles, f.profilesErr
}
func (f *fakeBackend) GetProfile(context.Context, string) (backend.Profile, error) {
	return backend.Profile{}, nil
}
func (f *fakeBackend) PreviewProfile(context.Context, backend.Profile) (backend.ConfigPreview, error) {
	return backend.ConfigPreview{}, nil
}
func (f *fakeBackend) SaveProfile(context.Context, backend.Profile) error { return nil }
func (f *fakeBackend) DeleteProfile(context.Context, string) error        { return nil }
func (f *fakeBackend) ReorderProfiles(context.Context, []string) error    { return nil }

func (f *fakeBackend) Hostname(context.Context) (string, error)  { return "host", nil }
func (f *fakeBackend) SetHostname(context.Context, string) error { return nil }

func (f *fakeBackend) Preflight(context.Context, string) (backend.PreflightResult, error) {
	return f.preflight, f.preflightErr
}
func (f *fakeBackend) Prepare(context.Context, string) error { return nil }
func (f *fakeBackend) Authenticate(context.Context, backend.ConnectRequest) error {
	return nil
}
func (f *fakeBackend) ConfigureAddress(context.Context, backend.ConnectRequest) error {
	return nil
}
func (f *fakeBackend) Resolve(context.Context, string) error { return nil }
func (f *fakeBackend) Verify(context.Context, backend.VerifyOptions) (backend.Verification, error) {
	return backend.Verification{}, nil
}
func (f *fakeBackend) Disconnect(context.Context, string) error { return nil }

func (f *fakeBackend) ServiceStatus(_ context.Context, name string) (backend.ServiceState, error) {
	if f.serviceErr != nil {
		return backend.ServiceUnknown, f.serviceErr
	}
	if f.services == nil {
		return backend.ServiceUnknown, nil
	}
	if s, ok := f.services[name]; ok {
		return s, nil
	}
	return backend.ServiceUnknown, nil
}
func (f *fakeBackend) ServiceControl(context.Context, string, backend.ServiceAction) error {
	return nil
}
func (f *fakeBackend) WaitReady(context.Context, string, string, time.Duration) error {
	return nil
}

func (f *fakeBackend) Snapshot(context.Context) (backend.Snapshot, error) {
	return backend.Snapshot{}, nil
}
func (f *fakeBackend) RestoreSnapshot(_ context.Context, s backend.Snapshot) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.restoreErr != nil {
		return f.restoreErr
	}
	f.restored = append(f.restored, s)
	return nil
}
func (f *fakeBackend) PendingSnapshot(context.Context) (backend.Snapshot, bool, error) {
	return f.pendingSnap, f.hasPending, f.pendingErr
}

func (f *fakeBackend) CompletePending(context.Context, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hasPending = false
	f.pendingSnap = backend.Snapshot{}
	return nil
}

func (f *fakeBackend) Diagnose(context.Context, bool) ([]backend.HealthCheck, error) {
	return nil, nil
}
func (f *fakeBackend) ApplyRemedy(_ context.Context, code string, index int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.remedyCalls = append(f.remedyCalls, remedyCall{code: code, index: index})
	if f.remedyErrs != nil {
		if err, ok := f.remedyErrs[index]; ok {
			return err
		}
	}
	return nil
}
func (f *fakeBackend) Logs(context.Context) ([]backend.LogEntry, error) { return f.logs, nil }

// remedyCallCount returns how many times ApplyRemedy was invoked.
func (f *fakeBackend) remedyCallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.remedyCalls)
}
