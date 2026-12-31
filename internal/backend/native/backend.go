package native

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// Options makes every host path and host dependency injectable. The zero
// value uses the documented Linux paths; tests should always override them.
type Options struct {
	Locker      backend.Locker
	ConfigStore *ConfigStore
	StateStore  *StateStore
	Services    ServiceController

	StateDir     string
	RecoveryDir  string
	RuntimeDir   string
	BackupDir    string
	WPAConfig    string
	DHCPCDConfig string
	HostnameFile string
	ResolvConf   string
	ControlDir   string
	SysClassNet  string
	ServiceDir   string
	ProcDir      string

	InitSystem   string
	LookPath     func(string) (string, error)
	PathExists   func(string) bool
	EffectiveUID func() int
	Now          func() time.Time

	CommandTimeout time.Duration
	ScanTimeout    time.Duration
	AuthTimeout    time.Duration
	DHCPTimeout    time.Duration
	VerifyTimeout  time.Duration

	Verify VerifyFunc
}

func DefaultOptions() Options {
	return Options{
		StateDir:       "/var/lib/wpa-tui",
		RuntimeDir:     "/run/wpa-tui",
		BackupDir:      "/var/lib/wpa-tui/backups",
		WPAConfig:      "/etc/wpa_supplicant/wpa_supplicant.conf",
		DHCPCDConfig:   "/etc/dhcpcd.conf",
		HostnameFile:   "/etc/hostname",
		ResolvConf:     "/etc/resolv.conf",
		ControlDir:     "/run/wpa_supplicant",
		SysClassNet:    "/sys/class/net",
		ServiceDir:     "/var/service",
		ProcDir:        "/proc",
		CommandTimeout: DefaultCommandTimeout,
		ScanTimeout:    10 * time.Second,
		// Keep the supplicant wait below the pipeline's 20s default
		// Authenticate stage budget so rejected credentials are reported as
		// WPA-TUI-E007 instead of racing into WPA-TUI-E017.
		AuthTimeout:   15 * time.Second,
		DHCPTimeout:   15 * time.Second,
		VerifyTimeout: 5 * time.Second,
		EffectiveUID:  os.Geteuid,
		Now:           time.Now,
	}
}

// Backend is the native wpa_supplicant/dhcpcd implementation.
type Backend struct {
	runner   backend.Runner
	options  Options
	locker   backend.Locker
	config   *ConfigStore
	state    *StateStore
	services ServiceController

	mu           sync.RWMutex
	readOnly     bool
	initSystem   string
	tools        map[string]backend.ToolInfo
	capabilities backend.Capabilities
	logs         []backend.LogEntry
}

func NewBackend(runner backend.Runner, optionValues ...Options) *Backend {
	options := DefaultOptions()
	detectWPA := true
	if len(optionValues) != 0 {
		options = mergeOptions(options, optionValues[0])
		detectWPA = optionValues[0].WPAConfig == ""
	}
	if runner == nil {
		runner = NewExecRunner()
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.EffectiveUID == nil {
		options.EffectiveUID = os.Geteuid
	}
	if options.PathExists == nil {
		options.PathExists = defaultPathExists
	}
	if detectWPA {
		if detected := detectWPAConfigPath(options.ProcDir, options.PathExists); detected != "" {
			options.WPAConfig = detected
		}
	}
	initSystem := options.InitSystem
	if initSystem == "" {
		initSystem = detectInitSystem(options.PathExists, options.LookPath)
	}
	effectiveUID := options.EffectiveUID()
	b := &Backend{
		runner:     runner,
		options:    options,
		readOnly:   effectiveUID != 0,
		initSystem: initSystem,
		tools:      make(map[string]backend.ToolInfo),
		capabilities: backend.Capabilities{
			Scan: true, WPA3: true, Enterprise: true, StaticIPv4: true,
			IPv6: true, Hostname: true, RadioControl: effectiveUID == 0,
			ServiceControl: effectiveUID == 0 && initSystem != "unknown",
			BackupRestore:  true, CaptivePortal: true,
		},
	}
	b.locker = options.Locker
	if b.locker == nil {
		b.locker = NewFileLocker(options.RuntimeDir)
	}
	b.config = options.ConfigStore
	if b.config == nil {
		b.config = NewConfigStore(options.BackupDir, runner)
	}
	if b.config.Now == nil {
		b.config.Now = options.Now
	}
	b.state = options.StateStore
	if b.state == nil {
		b.state = NewStateStore(options.StateDir)
	}
	if b.state.Now == nil {
		b.state.Now = options.Now
	}
	if options.RecoveryDir != "" {
		b.state.PendingDir = options.RecoveryDir
	}
	b.services = options.Services
	if b.services == nil {
		manager := NewServiceManager(initSystem, runner)
		manager.ServiceDir = options.ServiceDir
		manager.ControlDir = options.ControlDir
		b.services = manager
	}
	return b
}

// New is a concise alias for NewBackend.
func New(runner backend.Runner, options ...Options) *Backend { return NewBackend(runner, options...) }

func mergeOptions(defaults, supplied Options) Options {
	// Selective overrides are cumbersome with a large options struct. A
	// supplied Options is treated as complete only for nonzero fields; empty
	// path fields retain safe documented defaults.
	if supplied.StateDir != "" {
		defaults.StateDir = supplied.StateDir
	}
	if supplied.RecoveryDir != "" {
		defaults.RecoveryDir = supplied.RecoveryDir
	}
	if supplied.RuntimeDir != "" {
		defaults.RuntimeDir = supplied.RuntimeDir
	}
	if supplied.BackupDir != "" {
		defaults.BackupDir = supplied.BackupDir
	}
	if supplied.WPAConfig != "" {
		defaults.WPAConfig = supplied.WPAConfig
	}
	if supplied.DHCPCDConfig != "" {
		defaults.DHCPCDConfig = supplied.DHCPCDConfig
	}
	if supplied.HostnameFile != "" {
		defaults.HostnameFile = supplied.HostnameFile
	}
	if supplied.ResolvConf != "" {
		defaults.ResolvConf = supplied.ResolvConf
	}
	if supplied.ControlDir != "" {
		defaults.ControlDir = supplied.ControlDir
	}
	if supplied.SysClassNet != "" {
		defaults.SysClassNet = supplied.SysClassNet
	}
	if supplied.ServiceDir != "" {
		defaults.ServiceDir = supplied.ServiceDir
	}
	if supplied.ProcDir != "" {
		defaults.ProcDir = supplied.ProcDir
	}
	if supplied.InitSystem != "" {
		defaults.InitSystem = supplied.InitSystem
	}
	if supplied.Locker != nil {
		defaults.Locker = supplied.Locker
	}
	if supplied.ConfigStore != nil {
		defaults.ConfigStore = supplied.ConfigStore
	}
	if supplied.StateStore != nil {
		defaults.StateStore = supplied.StateStore
	}
	if supplied.Services != nil {
		defaults.Services = supplied.Services
	}
	if supplied.LookPath != nil {
		defaults.LookPath = supplied.LookPath
	}
	if supplied.PathExists != nil {
		defaults.PathExists = supplied.PathExists
	}
	if supplied.EffectiveUID != nil {
		defaults.EffectiveUID = supplied.EffectiveUID
	}
	if supplied.Now != nil {
		defaults.Now = supplied.Now
	}
	if supplied.CommandTimeout != 0 {
		defaults.CommandTimeout = supplied.CommandTimeout
	}
	if supplied.ScanTimeout != 0 {
		defaults.ScanTimeout = supplied.ScanTimeout
	}
	if supplied.AuthTimeout != 0 {
		defaults.AuthTimeout = supplied.AuthTimeout
	}
	if supplied.DHCPTimeout != 0 {
		defaults.DHCPTimeout = supplied.DHCPTimeout
	}
	if supplied.VerifyTimeout != 0 {
		defaults.VerifyTimeout = supplied.VerifyTimeout
	}
	if supplied.Verify != nil {
		defaults.Verify = supplied.Verify
	}
	return defaults
}

func (b *Backend) Name() string { return "native" }

func (b *Backend) Capabilities() backend.Capabilities {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.capabilities
}

func (b *Backend) ReadOnly() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.readOnly
}

func (b *Backend) timeout(configured time.Duration) time.Duration {
	if configured > 0 {
		return configured
	}
	if b.options.CommandTimeout > 0 {
		return b.options.CommandTimeout
	}
	return DefaultCommandTimeout
}

func (b *Backend) now() time.Time {
	if b.options.Now != nil {
		return b.options.Now()
	}
	return time.Now()
}

func (b *Backend) mutate(ctx context.Context, name string, operation func() error) (resultErr error) {
	if b.ReadOnly() {
		return readOnlyError()
	}
	// All mutation classes share one host-wide lock. The name remains in the
	// call site for readability but must not create independent lock domains.
	release, err := b.locker.Acquire(ctx, "lock")
	if err != nil {
		return backend.Normalize(err)
	}
	defer func() {
		if err := release(); resultErr == nil && err != nil {
			resultErr = fmt.Errorf("release operation lock: %w", err)
		}
	}()
	return operation()
}

func (b *Backend) run(ctx context.Context, argv []string, timeout time.Duration) (backend.CommandResult, error) {
	result, err := b.runner.Run(ctx, argv, nil, b.timeout(timeout))
	if err != nil {
		return result, backend.Normalize(err)
	}
	return result, nil
}

func (b *Backend) addLog(level, message string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	entry := backend.LogEntry{Time: b.now(), Level: level, Message: sanitizeTechnical(message)}
	b.logs = append(b.logs, entry)
	if len(b.logs) > 500 {
		copy(b.logs, b.logs[len(b.logs)-500:])
		b.logs = b.logs[:500]
	}
}

func (b *Backend) Logs(context.Context) ([]backend.LogEntry, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return append([]backend.LogEntry(nil), b.logs...), nil
}
