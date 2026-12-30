package fake

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// Call records a backend operation without credentials or other secrets.
type Call struct {
	Sequence int
	Method   string
	Args     []string
}

// Backend is a deterministic in-memory Backend. Errors and Delays are keyed
// by method name (for example "Scan" or "SaveProfile"). Method-specific keys
// such as "Scan:wlan0" take precedence.
type Backend struct {
	mu sync.Mutex

	NameValue         string
	DetectionValue    backend.Detection
	CapabilitiesValue backend.Capabilities
	ReadOnlyValue     bool
	InterfacesValue   []backend.InterfaceInfo
	States            map[string]backend.ConnectionState
	RadioValue        backend.RadioState
	ScanValue         backend.ScanResult
	Scans             map[string]backend.ScanResult
	ProfilesValue     []backend.Profile
	HostnameValue     string
	PreflightValue    backend.PreflightResult
	VerificationValue backend.Verification
	VerifyFunc        func(context.Context, backend.VerifyOptions) (backend.Verification, error)
	ServiceStates     map[string]backend.ServiceState
	Ready             map[string]bool
	SnapshotValue     backend.Snapshot
	PendingValue      *backend.Snapshot
	LockerValue       backend.Locker
	HealthChecks      []backend.HealthCheck
	LogEntries        []backend.LogEntry
	Errors            map[string]error
	Delays            map[string]time.Duration
	Calls             []Call
	Now               func() time.Time

	nextProfile  int
	nextSnapshot int

	// snapshotStates preserves per-interface state in addition to the single
	// State value required by the shared Snapshot contract.
	snapshotStates map[string]map[string]backend.ConnectionState
}

func New() *Backend {
	return &Backend{
		NameValue:         "fake",
		DetectionValue:    backend.Detection{Backend: "fake", InitSystem: "runit", Tools: map[string]backend.ToolInfo{}, ControlPath: "/fake/wpa_supplicant"},
		CapabilitiesValue: backend.Capabilities{Scan: true, WPA3: true, Enterprise: true, StaticIPv4: true, IPv6: true, Hostname: true, RadioControl: true, ServiceControl: true, BackupRestore: true, CaptivePortal: true},
		States:            make(map[string]backend.ConnectionState), RadioValue: backend.RadioOn,
		Scans: make(map[string]backend.ScanResult), HostnameValue: "fake-host",
		PreflightValue:    backend.PreflightResult{Root: true, Interface: true, Driver: true, Radio: backend.RadioOn, Supplicant: true, ControlReady: true},
		VerificationValue: backend.Verification{Status: backend.ConnectionConnected, GatewayOK: true, DNSOK: true, HTTPOK: true, Message: "All checks passed."},
		ServiceStates:     map[string]backend.ServiceState{"wpa_supplicant": backend.ServiceActive, "dhcpcd": backend.ServiceActive},
		Ready:             make(map[string]bool), Errors: make(map[string]error), Delays: make(map[string]time.Duration),
		Now:         func() time.Time { return time.Unix(1700000000, 0).UTC() },
		nextProfile: 1, nextSnapshot: 1,
		snapshotStates: make(map[string]map[string]backend.ConnectionState),
	}
}

func NewBackend() *Backend { return New() }

// OperationLocker exposes the injected locker so startup recovery tests can
// exercise the real FileLocker with the fake backend.
func (b *Backend) OperationLocker() backend.Locker { return b.LockerValue }

func (b *Backend) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Unix(1700000000, 0).UTC()
}

func (b *Backend) Fail(method string, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Errors == nil {
		b.Errors = make(map[string]error)
	}
	b.Errors[method] = err
}

func (b *Backend) SetDelay(method string, delay time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Delays == nil {
		b.Delays = make(map[string]time.Duration)
	}
	b.Delays[method] = delay
}

func (b *Backend) beginContext(ctx context.Context, method string, args ...string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	key := method
	if len(args) != 0 {
		key += ":" + strings.Join(args, ":")
	}
	b.mu.Lock()
	b.Calls = append(b.Calls, Call{Sequence: len(b.Calls) + 1, Method: method, Args: append([]string(nil), args...)})
	err := b.Errors[key]
	if err == nil {
		err = b.Errors[method]
	}
	delay := b.Delays[key]
	if delay == 0 {
		delay = b.Delays[method]
	}
	b.mu.Unlock()
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *Backend) mutationAllowed() error {
	b.mu.Lock()
	readonly := b.ReadOnlyValue
	b.mu.Unlock()
	if readonly {
		return backend.NewError("E015", "Read-only mode", "The fake backend is in read-only mode.", "Run with sudo to make changes.", "")
	}
	return nil
}

func (b *Backend) Name() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.NameValue == "" {
		return "fake"
	}
	return b.NameValue
}

func (b *Backend) Detect(ctx context.Context) (backend.Detection, error) {
	if err := b.beginContext(ctx, "Detect"); err != nil {
		return backend.Detection{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	detection := b.DetectionValue
	detection.ReadOnly = b.ReadOnlyValue
	detection.Tools = copyTools(detection.Tools)
	detection.Missing = append([]string(nil), detection.Missing...)
	return detection, nil
}

func copyTools(input map[string]backend.ToolInfo) map[string]backend.ToolInfo {
	output := make(map[string]backend.ToolInfo, len(input))
	for key, value := range input {
		output[key] = value
	}
	return output
}

func (b *Backend) Capabilities() backend.Capabilities {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.CapabilitiesValue
}
func (b *Backend) ReadOnly() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.ReadOnlyValue }

func (b *Backend) Interfaces(ctx context.Context) ([]backend.InterfaceInfo, error) {
	if err := b.beginContext(ctx, "Interfaces"); err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return cloneInterfaces(b.InterfacesValue), nil
}

func cloneInterfaces(input []backend.InterfaceInfo) []backend.InterfaceInfo {
	output := make([]backend.InterfaceInfo, len(input))
	for i, info := range input {
		output[i] = info
		output[i].IPv4 = append([]string(nil), info.IPv4...)
		output[i].IPv6 = append([]string(nil), info.IPv6...)
	}
	return output
}

func (b *Backend) Status(ctx context.Context, iface string) (backend.ConnectionState, error) {
	if err := b.beginContext(ctx, "Status", iface); err != nil {
		return backend.ConnectionState{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	state := b.States[iface]
	state.DNS = append([]string(nil), state.DNS...)
	return state, nil
}

func (b *Backend) RadioState(ctx context.Context) (backend.RadioState, error) {
	if err := b.beginContext(ctx, "RadioState"); err != nil {
		return backend.RadioOff, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.RadioValue, nil
}

func (b *Backend) SetRadio(ctx context.Context, on bool) error {
	if err := b.beginContext(ctx, "SetRadio", fmt.Sprint(on)); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if on {
		if b.RadioValue == backend.RadioHardBlocked {
			return backend.NewError("E002", "Radio hard-blocked", "The radio is hard-blocked.", "Enable Wi-Fi physically.", "")
		}
		b.RadioValue = backend.RadioOn
	} else if b.RadioValue != backend.RadioHardBlocked {
		b.RadioValue = backend.RadioSoftBlocked
	}
	return nil
}

func (b *Backend) SetLink(ctx context.Context, iface string, up bool) error {
	if err := b.beginContext(ctx, "SetLink", iface, fmt.Sprint(up)); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for index := range b.InterfacesValue {
		if b.InterfacesValue[index].Name == iface {
			b.InterfacesValue[index].LinkUp = up
			return nil
		}
	}
	return backend.NewError("E003", "No wireless interface", "The requested interface does not exist.", "Select an available interface.", "")
}

func (b *Backend) Scan(ctx context.Context, iface string) (backend.ScanResult, error) {
	if err := b.beginContext(ctx, "Scan", iface); err != nil {
		return backend.ScanResult{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	result, ok := b.Scans[iface]
	if !ok {
		result = b.ScanValue
	}
	result = cloneScan(result)
	result.Interface = iface
	if result.Timestamp.IsZero() {
		result.Timestamp = b.now()
	}
	connected := b.States[iface].SSID
	seen := make(map[string]bool)
	for index := range result.Networks {
		raw := result.Networks[index].RawSSID
		if raw == "" {
			raw = result.Networks[index].SSID
		}
		seen[raw] = true
		result.Networks[index].Connected = connected != "" && (raw == connected || result.Networks[index].SSID == connected)
		for _, profile := range b.ProfilesValue {
			if profile.SSID == raw || profile.SSID == result.Networks[index].SSID {
				result.Networks[index].Saved = true
				break
			}
		}
	}
	for _, profile := range b.ProfilesValue {
		if !seen[profile.SSID] {
			result.Networks = append(result.Networks, backend.Network{SSID: profile.SSID, RawSSID: profile.SSID, Security: string(profile.Security), Saved: true, InRange: false, Connected: connected == profile.SSID})
		}
	}
	if len(result.Networks) > backend.MaxNetworks {
		result.Networks = result.Networks[:backend.MaxNetworks]
		result.Truncated = true
	}
	return result, nil
}

func cloneScan(input backend.ScanResult) backend.ScanResult {
	input.Networks = cloneNetworks(input.Networks)
	return input
}
func cloneNetworks(input []backend.Network) []backend.Network {
	output := make([]backend.Network, len(input))
	for i, network := range input {
		output[i] = network
		output[i].BSSs = append([]backend.BSS(nil), network.BSSs...)
	}
	return output
}

func (b *Backend) RecordedCalls() []Call {
	b.mu.Lock()
	defer b.mu.Unlock()
	calls := make([]Call, len(b.Calls))
	for i, call := range b.Calls {
		calls[i] = call
		calls[i].Args = append([]string(nil), call.Args...)
	}
	return calls
}

var _ backend.Backend = (*Backend)(nil)
