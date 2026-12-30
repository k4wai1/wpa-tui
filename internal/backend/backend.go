package backend

import (
	"context"
	"time"
)

// Backend is the only system boundary used by the UI and orchestrators.
// Implementations must make mutations idempotent and honor context cancellation.
type Backend interface {
	Name() string
	Detect(context.Context) (Detection, error)
	Capabilities() Capabilities
	ReadOnly() bool

	Interfaces(context.Context) ([]InterfaceInfo, error)
	Status(context.Context, string) (ConnectionState, error)
	RadioState(context.Context) (RadioState, error)
	SetRadio(context.Context, bool) error
	SetLink(context.Context, string, bool) error
	Scan(context.Context, string) (ScanResult, error)

	ListProfiles(context.Context) ([]Profile, error)
	GetProfile(context.Context, string) (Profile, error)
	PreviewProfile(context.Context, Profile) (ConfigPreview, error)
	SaveProfile(context.Context, Profile) error
	DeleteProfile(context.Context, string) error
	ReorderProfiles(context.Context, []string) error

	Hostname(context.Context) (string, error)
	SetHostname(context.Context, string) error

	Preflight(context.Context, string) (PreflightResult, error)
	Prepare(context.Context, string) error
	Authenticate(context.Context, ConnectRequest) error
	ConfigureAddress(context.Context, ConnectRequest) error
	Resolve(context.Context, string) error
	Verify(context.Context, VerifyOptions) (Verification, error)
	Disconnect(context.Context, string) error

	ServiceStatus(context.Context, string) (ServiceState, error)
	ServiceControl(context.Context, string, ServiceAction) error
	WaitReady(context.Context, string, string, time.Duration) error

	Snapshot(context.Context) (Snapshot, error)
	RestoreSnapshot(context.Context, Snapshot) error
	PendingSnapshot(context.Context) (Snapshot, bool, error)
	CompletePending(context.Context, string) error

	Diagnose(context.Context, bool) ([]HealthCheck, error)
	ApplyRemedy(context.Context, string, int) error
	Logs(context.Context) ([]LogEntry, error)
}
