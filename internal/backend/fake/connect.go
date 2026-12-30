package fake

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/diag"
)

func (b *Backend) Preflight(ctx context.Context, iface string) (backend.PreflightResult, error) {
	if err := b.beginContext(ctx, "Preflight", iface); err != nil {
		return backend.PreflightResult{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	result := b.PreflightValue
	result.Root = !b.ReadOnlyValue
	result.Conflicts = append([]string(nil), result.Conflicts...)
	result.MissingTools = append([]string(nil), result.MissingTools...)
	return result, nil
}

func (b *Backend) Prepare(ctx context.Context, iface string) error {
	if err := b.beginContext(ctx, "Prepare", iface); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.RadioValue == backend.RadioHardBlocked {
		return backend.NewError("E002", "Radio hard-blocked", "The radio is hard-blocked.", "Enable Wi-Fi physically.", "")
	}
	if b.RadioValue == backend.RadioSoftBlocked {
		b.RadioValue = backend.RadioOn
	}
	for index := range b.InterfacesValue {
		if b.InterfacesValue[index].Name == iface {
			b.InterfacesValue[index].LinkUp = true
		}
	}
	state := b.States[iface]
	if state.Status == "" {
		state.Status = backend.ConnectionConnecting
		b.States[iface] = state
	}
	return nil
}

func (b *Backend) Authenticate(ctx context.Context, request backend.ConnectRequest) error {
	if err := b.beginContext(ctx, "Authenticate", request.Interface, request.Network.SSID); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	credentials := request.Credentials
	profile := backend.Profile{}
	if request.Profile != nil {
		profile = *request.Profile
	}
	if credentials.Security == "" {
		credentials.Security = profile.Security
	}
	if credentials.Security == "" {
		credentials.Security = backend.Security(request.Network.Security)
	}
	if credentials.Security == "" {
		credentials.Security = backend.SecurityOpen
	}
	if !credentials.Secret.Set() {
		credentials.Secret = profile.Secret
	}
	if credentials.Identity == "" {
		credentials.Identity = profile.Identity
	}
	if credentials.AnonymousID == "" {
		credentials.AnonymousID = profile.AnonymousID
	}
	if credentials.EAPMethod == "" {
		credentials.EAPMethod = profile.EAPMethod
	}
	if credentials.CACert == "" {
		credentials.CACert = profile.CACert
	}
	if credentials.ClientCert == "" {
		credentials.ClientCert = profile.ClientCert
	}
	if credentials.PrivateKey == "" {
		credentials.PrivateKey = profile.PrivateKey
	}
	if !credentials.PrivateKeySecret.Set() {
		credentials.PrivateKeySecret = profile.PrivateKeySecret
	}
	if err := backend.ValidateCredentials(credentials); err != nil {
		return err
	}
	ssid := request.Network.SSID
	if ssid == "" {
		ssid = request.Network.RawSSID
	}
	if ssid == "" {
		ssid = profile.SSID
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if request.SaveProfile {
		profile.SSID = ssid
		profile.Security = credentials.Security
		profile.Secret = credentials.Secret
		profile.Identity = credentials.Identity
		profile.AnonymousID = credentials.AnonymousID
		profile.EAPMethod = credentials.EAPMethod
		profile.CACert = credentials.CACert
		profile.ClientCert = credentials.ClientCert
		profile.PrivateKey = credentials.PrivateKey
		profile.PrivateKeySecret = credentials.PrivateKeySecret
		if err := b.saveProfileLocked(profile); err != nil {
			return err
		}
	}
	state := b.States[request.Interface]
	state.Status = backend.ConnectionConnected
	state.SSID = ssid
	state.IPv4 = "192.0.2.10"
	state.Gateway = "192.0.2.1"
	state.DNS = []string{"192.0.2.1"}
	state.SignalDBM = request.Network.SignalDBM
	state.SignalKnown = request.Network.SignalKnown
	b.States[request.Interface] = state
	return nil
}

func (b *Backend) ConfigureAddress(ctx context.Context, request backend.ConnectRequest) error {
	if err := b.beginContext(ctx, "ConfigureAddress", request.Interface); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	state := b.States[request.Interface]
	if request.Profile != nil && request.Profile.IPv4.Mode == backend.IPv4Manual {
		state.IPv4 = request.Profile.IPv4.Address
		state.Gateway = request.Profile.IPv4.Gateway
		if len(request.Profile.IPv4.DNS) != 0 {
			state.DNS = append([]string(nil), request.Profile.IPv4.DNS...)
		}
	} else {
		if state.IPv4 == "" {
			state.IPv4 = "192.0.2.10"
		}
		if state.Gateway == "" {
			state.Gateway = "192.0.2.1"
		}
		if len(state.DNS) == 0 {
			state.DNS = []string{"192.0.2.1"}
		}
	}
	b.States[request.Interface] = state
	return nil
}

func (b *Backend) Resolve(ctx context.Context, iface string) error {
	if err := b.beginContext(ctx, "Resolve", iface); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	state := b.States[iface]
	if state.Gateway == "" {
		return backend.NewError("E010", "No default gateway", "No default route is configured.", "Review the gateway settings.", "")
	}
	if len(state.DNS) == 0 {
		return backend.NewError("E011", "DNS failure", "No DNS servers are configured.", "Review the DNS settings.", "")
	}
	return nil
}

func (b *Backend) Verify(ctx context.Context, options backend.VerifyOptions) (backend.Verification, error) {
	if err := b.beginContext(ctx, "Verify", options.Interface); err != nil {
		return backend.Verification{}, err
	}
	b.mu.Lock()
	verify := b.VerifyFunc
	verification := b.VerificationValue
	state := b.States[options.Interface]
	b.mu.Unlock()
	if verify != nil {
		return verify(ctx, options)
	}
	if verification.Status == "" {
		verification.Status = state.Status
		verification.GatewayOK = state.Gateway != ""
		verification.DNSOK = len(state.DNS) != 0
		verification.HTTPOK = options.VerifyInternet
	}
	if !options.VerifyInternet {
		verification.ChecksSkipped = true
		verification.DNSOK = false
		verification.HTTPOK = false
	}
	return verification, nil
}

func (b *Backend) Disconnect(ctx context.Context, iface string) error {
	if err := b.beginContext(ctx, "Disconnect", iface); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	state := b.States[iface]
	state.Status = backend.ConnectionDisconnected
	state.SSID = ""
	state.IPv4 = ""
	state.Gateway = ""
	state.DNS = nil
	b.States[iface] = state
	return nil
}

func (b *Backend) ServiceStatus(ctx context.Context, service string) (backend.ServiceState, error) {
	if err := b.beginContext(ctx, "ServiceStatus", service); err != nil {
		return backend.ServiceUnknown, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	state := b.ServiceStates[service]
	if state == "" {
		state = backend.ServiceUnknown
	}
	return state, nil
}

func (b *Backend) ServiceControl(ctx context.Context, service string, action backend.ServiceAction) error {
	if err := b.beginContext(ctx, "ServiceControl", service, string(action)); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	switch action {
	case backend.ServiceStart, backend.ServiceStop, backend.ServiceRestart:
	default:
		return fmt.Errorf("invalid service action %q", action)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ServiceStates == nil {
		b.ServiceStates = make(map[string]backend.ServiceState)
	}
	if action == backend.ServiceStop {
		b.ServiceStates[service] = backend.ServiceInactive
	} else {
		b.ServiceStates[service] = backend.ServiceActive
	}
	return nil
}

func (b *Backend) WaitReady(ctx context.Context, service, iface string, timeout time.Duration) error {
	if err := b.beginContext(ctx, "WaitReady", service, iface); err != nil {
		return err
	}
	b.mu.Lock()
	ready, mapped := b.Ready[service+"/"+iface]
	if !mapped {
		ready, mapped = b.Ready[service]
	}
	b.mu.Unlock()
	if !mapped || ready {
		return nil
	}
	if timeout <= 0 {
		timeout = 10 * time.Millisecond
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-timer.C:
		return context.DeadlineExceeded
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *Backend) Snapshot(ctx context.Context) (backend.Snapshot, error) {
	if err := b.beginContext(ctx, "Snapshot"); err != nil {
		return backend.Snapshot{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	// SnapshotValue contains the fake's current file contents. Clone them
	// before replacing it with the new pending snapshot so later mutations
	// cannot alter the saved bytes.
	snapshot := cloneSnapshot(b.SnapshotValue)
	sequence := b.nextSnapshot
	if sequence < 1 {
		sequence = 1
	}
	b.nextSnapshot = sequence + 1
	if snapshot.ID == "" || sequence > 1 || b.PendingValue != nil {
		snapshot.ID = fmt.Sprintf("snapshot-%d", sequence)
	}
	snapshot.CreatedAt = b.now()
	snapshot.Pending = true
	if snapshot.Files == nil {
		snapshot.Files = make(map[string][]byte)
	} else {
		snapshot.Files = cloneFiles(snapshot.Files)
	}

	states := cloneConnectionStates(b.States)
	if b.snapshotStates == nil {
		b.snapshotStates = make(map[string]map[string]backend.ConnectionState)
	}
	b.snapshotStates[snapshot.ID] = states
	snapshot.State = firstConnectionState(states, b.InterfacesValue)

	b.SnapshotValue = cloneSnapshot(snapshot)
	pending := cloneSnapshot(snapshot)
	b.PendingValue = &pending
	return cloneSnapshot(snapshot), nil
}

func firstConnectionState(states map[string]backend.ConnectionState, interfaces []backend.InterfaceInfo) backend.ConnectionState {
	if len(interfaces) != 0 {
		if state, ok := states[interfaces[0].Name]; ok {
			return cloneConnectionState(state)
		}
	}
	names := make([]string, 0, len(states))
	for name := range states {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return backend.ConnectionState{Status: backend.ConnectionDisconnected}
	}
	return cloneConnectionState(states[names[0]])
}

func cloneConnectionState(input backend.ConnectionState) backend.ConnectionState {
	input.DNS = append([]string(nil), input.DNS...)
	return input
}

func cloneConnectionStates(input map[string]backend.ConnectionState) map[string]backend.ConnectionState {
	output := make(map[string]backend.ConnectionState, len(input))
	for name, state := range input {
		output[name] = cloneConnectionState(state)
	}
	return output
}

func cloneFiles(input map[string][]byte) map[string][]byte {
	output := make(map[string][]byte, len(input))
	for path, data := range input {
		output[path] = append([]byte(nil), data...)
	}
	return output
}

func cloneSnapshot(input backend.Snapshot) backend.Snapshot {
	input.Files = cloneFiles(input.Files)
	input.State = cloneConnectionState(input.State)
	return input
}

func (b *Backend) RestoreSnapshot(ctx context.Context, snapshot backend.Snapshot) error {
	if err := b.beginContext(ctx, "RestoreSnapshot", snapshot.ID); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.restoreSnapshotLocked(snapshot)
	return nil
}

func (b *Backend) restoreSnapshotLocked(snapshot backend.Snapshot) {
	// Files and every field of ConnectionState are restored, not just the
	// status/SSID/IPv4 subset. Per-interface state captured by Snapshot takes
	// precedence over the shared contract's single representative State.
	b.SnapshotValue = cloneSnapshot(snapshot)
	b.SnapshotValue.Pending = false
	b.PendingValue = nil
	if states, ok := b.snapshotStates[snapshot.ID]; ok {
		b.States = cloneConnectionStates(states)
		return
	}
	if snapshot.State.Status == "" {
		return
	}
	target := ""
	if len(b.InterfacesValue) != 0 {
		target = b.InterfacesValue[0].Name
	} else {
		names := make([]string, 0, len(b.States))
		for name := range b.States {
			names = append(names, name)
		}
		sort.Strings(names)
		if len(names) != 0 {
			target = names[0]
		}
	}
	if target == "" {
		target = "wlan0"
	}
	if b.States == nil {
		b.States = make(map[string]backend.ConnectionState)
	}
	b.States[target] = cloneConnectionState(snapshot.State)
}

func (b *Backend) PendingSnapshot(ctx context.Context) (backend.Snapshot, bool, error) {
	if err := b.beginContext(ctx, "PendingSnapshot"); err != nil {
		return backend.Snapshot{}, false, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.PendingValue == nil {
		return backend.Snapshot{}, false, nil
	}
	return cloneSnapshot(*b.PendingValue), true, nil
}

// CompletePending marks the finished operation as completed and drops the
// in-memory pending snapshot, matching the native persistence contract.
func (b *Backend) CompletePending(ctx context.Context, id string) error {
	if err := b.beginContext(ctx, "CompletePending", id); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.PendingValue != nil && (id == "" || b.PendingValue.ID == id) {
		b.PendingValue = nil
	}
	return nil
}

func (b *Backend) Diagnose(ctx context.Context, quick bool) ([]backend.HealthCheck, error) {
	if err := b.beginContext(ctx, "Diagnose", fmt.Sprint(quick)); err != nil {
		return nil, err
	}
	b.mu.Lock()
	configured := append([]backend.HealthCheck(nil), b.HealthChecks...)
	b.mu.Unlock()
	if len(configured) != 0 {
		return configured, nil
	}
	engine := diag.NewEngine(b)
	if quick {
		return engine.Quick(ctx), nil
	}
	return engine.Full(ctx), nil
}

// ApplyRemedy executes one zero-based catalog remedy. Confirmation and retry
// policy belong to diag.Remediator, not to this method.
func (b *Backend) ApplyRemedy(ctx context.Context, code string, remedyIndex int) error {
	if err := b.beginContext(ctx, "ApplyRemedy", code, fmt.Sprint(remedyIndex)); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	spec, ok := diag.Lookup(code)
	if !ok {
		return fakeUnsupportedRemedy("E006", "Unknown diagnostic error code", "Choose an error from the diagnostic catalog.")
	}
	if remedyIndex < 0 || remedyIndex >= len(spec.Remedies) {
		return fakeUnsupportedRemedy("E006", "Invalid remedy index", "Choose an index from the catalog remediation ladder.")
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	switch spec.Code {
	case "WPA-TUI-E001":
		b.RadioValue = backend.RadioOn
	case "WPA-TUI-E005":
		b.ServiceStates["wpa_supplicant"] = backend.ServiceActive
	case "WPA-TUI-E006":
		if remedyIndex == 0 {
			if b.PendingValue == nil {
				return fakeUnsupportedRemedy("E006", "No configuration backup", "Create a snapshot before requesting restoration.")
			}
			b.restoreSnapshotLocked(*b.PendingValue)
		} else if len(b.ProfilesValue) == 0 {
			return fakeUnsupportedRemedy("E006", "No managed profiles", "There are no managed profile blocks to regenerate.")
		}
	case "WPA-TUI-E009":
		switch remedyIndex {
		case 0, 2:
			for iface, state := range b.States {
				if state.IPv4 == "" {
					state.IPv4 = "192.0.2.10"
					b.States[iface] = state
				}
			}
		case 1:
			b.ServiceStates["dhcpcd"] = backend.ServiceActive
		}
	case "WPA-TUI-E010":
		for iface, state := range b.States {
			if state.Gateway == "" {
				state.Gateway = "192.0.2.1"
				b.States[iface] = state
			}
		}
	case "WPA-TUI-E011":
		if remedyIndex == 0 {
			for iface, state := range b.States {
				if len(state.DNS) == 0 {
					state.DNS = []string{"192.0.2.1"}
					b.States[iface] = state
				}
			}
		} else {
			return fakeUnsupportedRemedy("E006", "DNS context required", "Supply the alternative DNS server in the user configuration.")
		}
	case "WPA-TUI-E012":
		b.VerificationValue = backend.Verification{Status: backend.ConnectionConnected, GatewayOK: true, DNSOK: true, HTTPOK: true, Message: "All checks passed."}
	default:
		return fakeUnsupportedRemedy("E006", "Unsupported remedy", "The requested action needs additional context or is not exposed by the fake backend.")
	}
	return nil
}

func fakeUnsupportedRemedy(code, title, action string) error {
	return backend.NewError(code, title, "The requested remedy cannot be completed through the available backend operations.", action, "")
}

func (b *Backend) Logs(ctx context.Context) ([]backend.LogEntry, error) {
	if err := b.beginContext(ctx, "Logs"); err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]backend.LogEntry(nil), b.LogEntries...), nil
}
