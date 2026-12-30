package connect

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

type fakeBackend struct {
	mu sync.Mutex

	calls          []string
	failures       map[Stage][]error
	persistent     map[Stage]error
	blocks         map[Stage]bool
	hooks          map[Stage]func(context.Context) error
	preflight      backend.PreflightResult
	capabilities   backend.Capabilities
	readOnly       bool
	verification   backend.Verification
	state          backend.ConnectionState
	snapshot       backend.Snapshot
	restoreErr     error
	completeErr    error
	restoreState   *backend.ConnectionState
	restored       []backend.Snapshot
	remedyErr      error
	remedies       []string
	onRemedy       func()
	saved          []backend.Profile
	authError      func(backend.ConnectRequest) error
	skipStatusHook bool
}

func newFakeBackend() *fakeBackend {
	disconnected := backend.ConnectionState{Status: backend.ConnectionDisconnected}
	return &fakeBackend{
		failures:   make(map[Stage][]error),
		persistent: make(map[Stage]error),
		blocks:     make(map[Stage]bool),
		hooks:      make(map[Stage]func(context.Context) error),
		preflight: backend.PreflightResult{
			Root: true, Interface: true, Driver: true, Radio: backend.RadioOn,
			Supplicant: true, ControlReady: true,
		},
		capabilities: backend.Capabilities{
			Scan: true, WPA3: true, Enterprise: true, StaticIPv4: true,
			IPv6: true, Hostname: true, RadioControl: true, ServiceControl: true,
			BackupRestore: true, CaptivePortal: true,
		},
		verification: backend.Verification{
			Status: backend.ConnectionConnected, GatewayOK: true, DNSOK: true, HTTPOK: true,
			Message: "Connected",
		},
		state:    disconnected,
		snapshot: backend.Snapshot{ID: "snapshot-1", State: disconnected, Files: map[string][]byte{"managed": []byte("before")}},
	}
}

func (f *fakeBackend) runStage(ctx context.Context, stage Stage) error {
	f.mu.Lock()
	f.calls = append(f.calls, string(stage))
	var err error
	if queue := f.failures[stage]; len(queue) > 0 {
		err = queue[0]
		f.failures[stage] = queue[1:]
	}
	if err == nil {
		err = f.persistent[stage]
	}
	blocked := f.blocks[stage]
	hook := f.hooks[stage]
	f.mu.Unlock()
	if hook != nil {
		if hookErr := hook(ctx); hookErr != nil {
			return hookErr
		}
	}
	if blocked {
		<-ctx.Done()
		return ctx.Err()
	}
	return err
}

func (f *fakeBackend) callNames() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *fakeBackend) Name() string { return "fake" }
func (f *fakeBackend) Detect(context.Context) (backend.Detection, error) {
	return backend.Detection{Backend: "fake"}, nil
}
func (f *fakeBackend) Capabilities() backend.Capabilities { return f.capabilities }
func (f *fakeBackend) ReadOnly() bool                     { return f.readOnly }
func (f *fakeBackend) Interfaces(context.Context) ([]backend.InterfaceInfo, error) {
	return []backend.InterfaceInfo{{Name: "wlan0", LinkUp: true}}, nil
}
func (f *fakeBackend) Status(ctx context.Context, _ string) (backend.ConnectionState, error) {
	f.mu.Lock()
	skip := f.skipStatusHook
	f.skipStatusHook = false
	state := f.state
	f.mu.Unlock()
	if skip {
		f.mu.Lock()
		f.calls = append(f.calls, "RollbackStatus")
		f.mu.Unlock()
		return state, nil
	}
	if err := f.runStage(ctx, StageDone); err != nil {
		return state, err
	}
	return state, nil
}
func (f *fakeBackend) RadioState(context.Context) (backend.RadioState, error) {
	return backend.RadioOn, nil
}
func (f *fakeBackend) SetRadio(ctx context.Context, _ bool) error {
	f.mu.Lock()
	f.calls = append(f.calls, "SetRadio")
	f.mu.Unlock()
	return ctx.Err()
}
func (f *fakeBackend) SetLink(context.Context, string, bool) error { return nil }
func (f *fakeBackend) Scan(context.Context, string) (backend.ScanResult, error) {
	return backend.ScanResult{}, nil
}
func (f *fakeBackend) ListProfiles(context.Context) ([]backend.Profile, error) {
	return nil, nil
}
func (f *fakeBackend) GetProfile(context.Context, string) (backend.Profile, error) {
	return backend.Profile{}, nil
}
func (f *fakeBackend) PreviewProfile(context.Context, backend.Profile) (backend.ConfigPreview, error) {
	return backend.ConfigPreview{}, nil
}
func (f *fakeBackend) SaveProfile(ctx context.Context, profile backend.Profile) error {
	f.mu.Lock()
	f.calls = append(f.calls, "SaveProfile")
	f.saved = append(f.saved, profile)
	f.mu.Unlock()
	return ctx.Err()
}
func (f *fakeBackend) DeleteProfile(context.Context, string) error     { return nil }
func (f *fakeBackend) ReorderProfiles(context.Context, []string) error { return nil }
func (f *fakeBackend) Hostname(context.Context) (string, error)        { return "fake", nil }
func (f *fakeBackend) SetHostname(context.Context, string) error       { return nil }
func (f *fakeBackend) Preflight(ctx context.Context, _ string) (backend.PreflightResult, error) {
	err := f.runStage(ctx, StagePreflight)
	return f.preflight, err
}
func (f *fakeBackend) Prepare(ctx context.Context, _ string) error {
	return f.runStage(ctx, StagePrepare)
}
func (f *fakeBackend) Authenticate(ctx context.Context, request backend.ConnectRequest) error {
	f.mu.Lock()
	if request.SaveProfile && request.Profile != nil {
		f.calls = append(f.calls, "SaveProfile")
		f.saved = append(f.saved, *request.Profile)
	}
	f.mu.Unlock()
	if err := f.runStage(ctx, StageAuthenticate); err != nil {
		return err
	}
	if f.authError != nil {
		return f.authError(request)
	}
	f.mu.Lock()
	f.state = backend.ConnectionState{
		Status: backend.ConnectionConnected,
		SSID:   request.Network.SSID,
		IPv4:   "192.0.2.10", Gateway: "192.0.2.1", DNS: []string{"192.0.2.1"},
	}
	f.mu.Unlock()
	return nil
}
func (f *fakeBackend) ConfigureAddress(ctx context.Context, _ backend.ConnectRequest) error {
	return f.runStage(ctx, StageAddress)
}
func (f *fakeBackend) Resolve(ctx context.Context, _ string) error {
	return f.runStage(ctx, StageResolve)
}
func (f *fakeBackend) Verify(ctx context.Context, _ backend.VerifyOptions) (backend.Verification, error) {
	verification := f.verification
	err := f.runStage(ctx, StageVerify)
	if err != nil {
		return verification, err
	}
	f.mu.Lock()
	f.state.Status = verification.Status
	if f.state.Status == "" {
		f.state.Status = backend.ConnectionConnected
	}
	f.mu.Unlock()
	return verification, nil
}
func (f *fakeBackend) Disconnect(context.Context, string) error { return nil }
func (f *fakeBackend) ServiceStatus(context.Context, string) (backend.ServiceState, error) {
	return backend.ServiceActive, nil
}
func (f *fakeBackend) ServiceControl(context.Context, string, backend.ServiceAction) error {
	return nil
}
func (f *fakeBackend) WaitReady(ctx context.Context, _, _ string, _ time.Duration) error {
	return ctx.Err()
}
func (f *fakeBackend) Snapshot(ctx context.Context) (backend.Snapshot, error) {
	f.mu.Lock()
	f.calls = append(f.calls, "Snapshot")
	state := f.state
	f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return backend.Snapshot{}, err
	}
	snapshot := f.snapshot
	snapshot.State = state
	snapshot.CreatedAt = time.Unix(1, 0).UTC()
	snapshot.Pending = true
	return snapshot, nil
}
func (f *fakeBackend) RestoreSnapshot(ctx context.Context, snapshot backend.Snapshot) error {
	f.mu.Lock()
	f.calls = append(f.calls, "RestoreSnapshot")
	f.restored = append(f.restored, snapshot)
	contextErr := ctx.Err()
	f.mu.Unlock()
	if contextErr != nil {
		return contextErr
	}
	if f.restoreErr != nil {
		return f.restoreErr
	}
	f.mu.Lock()
	f.state = snapshot.State
	if f.restoreState != nil {
		f.state = *f.restoreState
	}
	f.skipStatusHook = true
	f.mu.Unlock()
	return nil
}
func (f *fakeBackend) PendingSnapshot(context.Context) (backend.Snapshot, bool, error) {
	return backend.Snapshot{}, false, nil
}

func (f *fakeBackend) CompletePending(ctx context.Context, id string) error {
	f.mu.Lock()
	f.calls = append(f.calls, "CompletePending")
	completeErr := f.completeErr
	contextErr := ctx.Err()
	f.mu.Unlock()
	if contextErr != nil {
		return contextErr
	}
	return completeErr
}
func (f *fakeBackend) Diagnose(context.Context, bool) ([]backend.HealthCheck, error) {
	return nil, nil
}
func (f *fakeBackend) ApplyRemedy(ctx context.Context, code string, index int) error {
	f.mu.Lock()
	f.calls = append(f.calls, "ApplyRemedy")
	f.remedies = append(f.remedies, code+":"+string(rune('0'+index)))
	err := f.remedyErr
	onRemedy := f.onRemedy
	f.mu.Unlock()
	if err != nil {
		return err
	}
	if onRemedy != nil {
		onRemedy()
	}
	return ctx.Err()
}
func (f *fakeBackend) Logs(context.Context) ([]backend.LogEntry, error) { return nil, nil }

var _ backend.Backend = (*fakeBackend)(nil)
var _ = errors.New
