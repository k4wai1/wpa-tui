package native

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/backend/parse"
)

// ReadyFunc reports the real readiness condition for a service, such as a
// supplicant control socket or an address/lease on an interface.
type ReadyFunc func(ctx context.Context, service, iface string) (bool, error)

type ServiceController interface {
	Status(context.Context, string) (backend.ServiceState, error)
	Control(context.Context, string, backend.ServiceAction) error
	WaitReady(context.Context, string, string, time.Duration) error
}

// ServiceManager implements identical service semantics for runit, systemd
// and OpenRC. ServiceDir, ControlDir and Ready are injectable for tests.
type ServiceManager struct {
	InitSystem   string
	Runner       backend.Runner
	ServiceDir   string
	ControlDir   string
	Ready        ReadyFunc
	PollInterval time.Duration
	Timeout      time.Duration
}

func NewServiceManager(initSystem string, runner backend.Runner, ready ...ReadyFunc) *ServiceManager {
	manager := &ServiceManager{InitSystem: initSystem, Runner: runner, ServiceDir: "/var/service", ControlDir: "/run/wpa_supplicant", PollInterval: 100 * time.Millisecond, Timeout: 10 * time.Second}
	if len(ready) != 0 {
		manager.Ready = ready[0]
	}
	return manager
}

func NewRunitServiceManager(runner backend.Runner) *ServiceManager {
	return NewServiceManager("runit", runner)
}
func NewSystemdServiceManager(runner backend.Runner) *ServiceManager {
	return NewServiceManager("systemd", runner)
}
func NewOpenRCServiceManager(runner backend.Runner) *ServiceManager {
	return NewServiceManager("openrc", runner)
}

func (m *ServiceManager) serviceArgv(action backend.ServiceAction, service string, statusOnly bool) ([]string, error) {
	if service == "" || strings.ContainsAny(service, "/\x00") {
		return nil, fmt.Errorf("invalid service name")
	}
	switch m.InitSystem {
	case "runit":
		path := filepath.Join(m.ServiceDir, service)
		if m.ServiceDir == "" {
			path = filepath.Join("/var/service", service)
		}
		if statusOnly {
			return []string{"sv", "status", path}, nil
		}
		return []string{"sv", string(action), path}, nil
	case "systemd":
		if statusOnly {
			return []string{"systemctl", "is-active", service}, nil
		}
		return []string{"systemctl", string(action), service}, nil
	case "openrc":
		if statusOnly {
			return []string{"rc-service", service, "status"}, nil
		}
		return []string{"rc-service", service, string(action)}, nil
	default:
		return nil, fmt.Errorf("unsupported init system %q", m.InitSystem)
	}
}

func (m *ServiceManager) Status(ctx context.Context, service string) (backend.ServiceState, error) {
	if m.Runner == nil {
		return backend.ServiceUnknown, missingTool("service manager")
	}
	argv, err := m.serviceArgv("", service, true)
	if err != nil {
		return backend.ServiceUnknown, err
	}
	result, err := m.Runner.Run(ctx, argv, nil, DefaultCommandTimeout)
	if err != nil {
		return backend.ServiceUnknown, backend.Normalize(err)
	}
	state := parse.ParseServiceStatus(m.InitSystem, result.Stdout+"\n"+result.Stderr)
	if state == backend.ServiceUnknown && result.ExitCode != 0 {
		return backend.ServiceInactive, nil
	}
	return state, nil
}

func (m *ServiceManager) Control(ctx context.Context, service string, action backend.ServiceAction) error {
	switch action {
	case backend.ServiceStart, backend.ServiceStop, backend.ServiceRestart:
	default:
		return fmt.Errorf("invalid service action %q", action)
	}
	current, err := m.Status(ctx, service)
	if err != nil {
		return err
	}
	if action == backend.ServiceStart && current == backend.ServiceActive || action == backend.ServiceStop && current == backend.ServiceInactive {
		return nil
	}
	argv, err := m.serviceArgv(action, service, false)
	if err != nil {
		return err
	}
	result, err := m.Runner.Run(ctx, argv, nil, DefaultCommandTimeout)
	if err != nil || result.ExitCode != 0 || result.TimedOut {
		return commandError(result, err, "Service "+service+" could not be "+string(action)+"ed.")
	}
	return nil
}

func (m *ServiceManager) Start(ctx context.Context, service string) error {
	return m.Control(ctx, service, backend.ServiceStart)
}
func (m *ServiceManager) Stop(ctx context.Context, service string) error {
	return m.Control(ctx, service, backend.ServiceStop)
}
func (m *ServiceManager) Restart(ctx context.Context, service string) error {
	return m.Control(ctx, service, backend.ServiceRestart)
}

func (m *ServiceManager) WaitReady(ctx context.Context, service, iface string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = m.Timeout
		if timeout <= 0 {
			timeout = 10 * time.Second
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	interval := m.PollInterval
	if interval <= 0 {
		interval = 100 * time.Millisecond
	}
	for {
		ready, err := m.ready(ctx, service, iface)
		if err != nil {
			return err
		}
		if ready {
			return nil
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return backend.Normalize(ctx.Err())
		case <-timer.C:
		}
	}
}

func (m *ServiceManager) ready(ctx context.Context, service, iface string) (bool, error) {
	if m.Ready != nil {
		return m.Ready(ctx, service, iface)
	}
	state, err := m.Status(ctx, service)
	if err != nil {
		return false, err
	}
	if state != backend.ServiceActive {
		return false, nil
	}
	switch service {
	case "wpa_supplicant":
		if iface == "" {
			return false, nil
		}
		dir := m.ControlDir
		if dir == "" {
			dir = "/run/wpa_supplicant"
		}
		info, err := os.Stat(filepath.Join(dir, iface))
		return err == nil && info.Mode()&os.ModeSocket != 0, nil
	case "dhcpcd":
		if iface == "" || m.Runner == nil {
			return false, nil
		}
		result, err := m.Runner.Run(ctx, []string{"ip", "-json", "address", "show", "dev", iface}, nil, DefaultCommandTimeout)
		if err != nil || result.ExitCode != 0 {
			return false, err
		}
		addresses, err := parse.ParseIPAddr(result.Stdout)
		if err != nil {
			return false, nil
		}
		for _, info := range addresses {
			if info.Name == iface && len(info.IPv4)+len(info.IPv6) != 0 {
				return true, nil
			}
		}
		return false, nil
	default:
		// For services without a network-specific condition, active is the
		// only meaningful generic condition. Wi-Fi services never use it.
		return true, nil
	}
}
