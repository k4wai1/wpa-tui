package native

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

type nativeRunnerCall struct {
	Argv    []string
	Env     map[string]string
	Timeout time.Duration
	Input   []byte
}

type nativeTestRunner struct {
	mu      sync.Mutex
	calls   []nativeRunnerCall
	handler func(nativeRunnerCall) (backend.CommandResult, error)
}

func (r *nativeTestRunner) Run(ctx context.Context, argv []string, env map[string]string, timeout time.Duration) (backend.CommandResult, error) {
	return r.run(ctx, argv, nil, env, timeout)
}

func (r *nativeTestRunner) RunInput(ctx context.Context, argv []string, input []byte, env map[string]string, timeout time.Duration) (backend.CommandResult, error) {
	return r.run(ctx, argv, input, env, timeout)
}

func (r *nativeTestRunner) run(ctx context.Context, argv []string, input []byte, env map[string]string, timeout time.Duration) (backend.CommandResult, error) {
	call := nativeRunnerCall{Argv: append([]string(nil), argv...), Env: copyNativeEnv(env), Timeout: timeout, Input: append([]byte(nil), input...)}
	r.mu.Lock()
	r.calls = append(r.calls, call)
	handler := r.handler
	r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return backend.CommandResult{ExitCode: -1}, err
	}
	if handler != nil {
		return handler(call)
	}
	return backend.CommandResult{ExitCode: 0}, nil
}

func (r *nativeTestRunner) Calls() []nativeRunnerCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	calls := make([]nativeRunnerCall, len(r.calls))
	for i, call := range r.calls {
		calls[i] = call
		calls[i].Argv = append([]string(nil), call.Argv...)
		calls[i].Env = copyNativeEnv(call.Env)
		calls[i].Input = append([]byte(nil), call.Input...)
	}
	return calls
}

func (r *nativeTestRunner) ResetCalls() {
	r.mu.Lock()
	r.calls = nil
	r.mu.Unlock()
}

func copyNativeEnv(input map[string]string) map[string]string {
	if input == nil {
		return nil
	}
	output := make(map[string]string, len(input))
	for key, value := range input {
		output[key] = value
	}
	return output
}

type nativeTestLocker struct {
	mu      sync.Mutex
	calls   int
	release int
	names   []string
	err     error
}

func (l *nativeTestLocker) Acquire(_ context.Context, name string) (backend.ReleaseFunc, error) {
	l.mu.Lock()
	l.calls++
	l.names = append(l.names, name)
	err := l.err
	l.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return func() error {
		l.mu.Lock()
		l.release++
		l.mu.Unlock()
		return nil
	}, nil
}

type nativeTestServices struct {
	mu         sync.Mutex
	states     map[string]backend.ServiceState
	controls   []string
	waits      []string
	controlErr error
	readyErr   error
}

func newNativeTestServices() *nativeTestServices {
	return &nativeTestServices{states: map[string]backend.ServiceState{
		"wpa_supplicant": backend.ServiceActive,
		"dhcpcd":         backend.ServiceActive,
	}}
}

func (s *nativeTestServices) Status(_ context.Context, service string) (backend.ServiceState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.states[service]
	if state == "" {
		return backend.ServiceUnknown, nil
	}
	return state, nil
}

func (s *nativeTestServices) Control(_ context.Context, service string, action backend.ServiceAction) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.controls = append(s.controls, service+":"+string(action))
	if s.controlErr != nil {
		return s.controlErr
	}
	if s.states == nil {
		s.states = make(map[string]backend.ServiceState)
	}
	if action == backend.ServiceStop {
		s.states[service] = backend.ServiceInactive
	} else {
		s.states[service] = backend.ServiceActive
	}
	return nil
}

func (s *nativeTestServices) WaitReady(_ context.Context, service, iface string, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waits = append(s.waits, service+"/"+iface)
	return s.readyErr
}

type nativeTestPaths struct {
	Root        string
	State       string
	Runtime     string
	Backup      string
	WPA         string
	DHCPCD      string
	Hostname    string
	Resolv      string
	Control     string
	SysClassNet string
	Service     string
}

func newNativeTestBackend(t *testing.T, runner *nativeTestRunner) (*Backend, *nativeTestServices, *nativeTestLocker, nativeTestPaths) {
	t.Helper()
	root := t.TempDir()
	paths := nativeTestPaths{
		Root: root, State: filepath.Join(root, "state"), Runtime: filepath.Join(root, "run"),
		Backup: filepath.Join(root, "backups"), WPA: filepath.Join(root, "etc", "wpa_supplicant.conf"),
		DHCPCD: filepath.Join(root, "etc", "dhcpcd.conf"), Hostname: filepath.Join(root, "etc", "hostname"),
		Resolv: filepath.Join(root, "etc", "resolv.conf"), Control: filepath.Join(root, "control"),
		SysClassNet: filepath.Join(root, "sys", "class", "net"), Service: filepath.Join(root, "service"),
	}
	for _, dir := range []string{paths.State, paths.Runtime, paths.Backup, filepath.Dir(paths.WPA), paths.Control, paths.SysClassNet, paths.Service} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(paths.Resolv, []byte("nameserver 192.0.2.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	services := newNativeTestServices()
	locker := &nativeTestLocker{}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	options := Options{
		Locker: locker, Services: services, StateDir: paths.State, RuntimeDir: paths.Runtime,
		BackupDir: paths.Backup, WPAConfig: paths.WPA, DHCPCDConfig: paths.DHCPCD,
		HostnameFile: paths.Hostname, ResolvConf: paths.Resolv, ControlDir: paths.Control,
		SysClassNet: paths.SysClassNet, ServiceDir: paths.Service, InitSystem: "runit",
		LookPath:   func(name string) (string, error) { return filepath.Join(root, "bin", name), nil },
		PathExists: func(string) bool { return false }, EffectiveUID: func() int { return 0 },
		Now: func() time.Time { return now }, CommandTimeout: 50 * time.Millisecond,
		ScanTimeout: 50 * time.Millisecond, AuthTimeout: 30 * time.Millisecond,
		DHCPTimeout: 30 * time.Millisecond, VerifyTimeout: 20 * time.Millisecond,
		Verify: func(context.Context, backend.VerifyOptions) (backend.Verification, error) {
			return backend.Verification{Status: backend.ConnectionConnected, GatewayOK: true, DNSOK: true, HTTPOK: true}, nil
		},
	}
	options.ConfigStore = NewConfigStore(paths.Backup, runner)
	options.ConfigStore.Now = options.Now
	options.StateStore = NewStateStore(paths.State)
	options.StateStore.Now = options.Now
	return NewBackend(runner, options), services, locker, paths
}

func writeNativeFixture(t *testing.T, path, contents string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), mode); err != nil {
		t.Fatal(err)
	}
}

func readNativeFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func requireNativeCall(t *testing.T, calls []nativeRunnerCall, want ...string) nativeRunnerCall {
	t.Helper()
	for _, call := range calls {
		if equalNativeArgv(call.Argv, want) {
			return call
		}
	}
	t.Fatalf("missing argv %q in calls %#v", want, calls)
	return nativeRunnerCall{}
}

func equalNativeArgv(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func nativeResult(stdout string) backend.CommandResult {
	return backend.CommandResult{Stdout: stdout, ExitCode: 0}
}

func nativeErrorResult(stderr string, code int) backend.CommandResult {
	return backend.CommandResult{Stderr: stderr, ExitCode: code}
}

func requireErrorCode(t *testing.T, err error, code string) {
	t.Helper()
	if !errors.Is(err, context.Canceled) && backend.ErrorCode(err) != code {
		t.Fatalf("error code = %q, want %q (err=%v)", backend.ErrorCode(err), code, err)
	}
}

func copyNativeReader(t *testing.T, reader io.Reader) []byte {
	t.Helper()
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
