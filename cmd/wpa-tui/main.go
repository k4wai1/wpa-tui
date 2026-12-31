package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/app"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/backend/native"
	"github.com/k4wai1/wpa-tui/internal/config"
	"github.com/k4wai1/wpa-tui/internal/diag"
	"github.com/k4wai1/wpa-tui/internal/logging"
	"github.com/k4wai1/wpa-tui/internal/recovery"
	versioninfo "github.com/k4wai1/wpa-tui/internal/version"
)

var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

const (
	exitOK = iota
	exitError
	exitUsage
	exitBackend
	exitPermission
	exitCanceled
	exitConfig
	exitDiagnostics
)

type backendFactory func(config.Config) (backend.Backend, error)

// startupRecovery carries the result of inspecting pending operations before
// the TUI starts. Nothing is restored until the user accepts the offer.
type startupRecovery struct {
	Inspection *recovery.Inspection
	Offer      *recovery.Offer
	Pending    bool
	Err        error
	Apply      func(context.Context, recovery.Offer) (recovery.Result, error)
	Decline    func(recovery.Offer)
}

type tuiRunner func(backend.Backend, config.Config, *logging.Logger, string, startupRecovery) error

func main() {
	os.Exit(run(os.Args[1:], environment(), os.Stdout, os.Stderr))
}

func run(args []string, env map[string]string, stdout, stderr io.Writer) int {
	if !terminalFile(os.Stdin) || !terminalWriter(stdout) {
		args = append(args, "--no-tui")
	}
	factory := func(cfg config.Config) (backend.Backend, error) {
		return defaultBackendWithEnv(cfg, env)
	}
	return runWithDeps(args, env, stdout, stderr, factory, runTUI)
}

// terminalFile reports whether f is attached to a character device (a TTY).
// Non-terminal paths never start the TUI and never mutate recovery state.
func terminalFile(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func terminalWriter(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && terminalFile(f)
}

// effectiveUID returns the real effective UID; tests may override it.
var effectiveUID = os.Geteuid

func runWithDeps(args []string, env map[string]string, stdout, stderr io.Writer, factory backendFactory, startTUI tuiRunner) (code int) {
	defer func() {
		if recovered := recover(); recovered != nil {
			fmt.Fprintln(stderr, "wpa-tui stopped after an unexpected error. Review Diagnostics and restart the application.")
			code = exitError
		}
	}()
	versioninfo.Version, versioninfo.Commit, versioninfo.Date = version, commit, date
	opts, err := parseOptions(args, stderr)
	if err != nil {
		return exitUsage
	}
	if opts.Help {
		fmt.Fprint(stdout, helpText())
		return exitOK
	}
	if opts.Version {
		fmt.Fprintln(stdout, versioninfo.String())
		return exitOK
	}

	configPath := opts.ConfigPath
	if configPath == "" {
		configPath = env["WPA_TUI_CONFIG"]
	}
	if configPath == "" {
		configPath = config.DefaultConfigPath(env)
	}
	overrides := config.Overrides{}
	setString := func(name string, target **string, value string) {
		if opts.set[name] || opts.set[shortFlag(name)] {
			*target = &value
		}
	}
	setString("backend", &overrides.Backend, opts.Backend)
	setString("interface", &overrides.Interface, opts.Interface)
	setString("log-file", &overrides.LogFile, opts.LogFile)
	if opts.set["no-color"] {
		value := opts.NoColor
		overrides.NoColor = &value
	}
	if opts.set["ascii"] {
		value := opts.ASCII
		overrides.ASCII = &value
	}
	if opts.set["debug"] {
		value := opts.Debug
		overrides.Debug = &value
	}
	cfg, warnings, err := config.Load(configPath, env, overrides)
	for _, warning := range warnings {
		fmt.Fprintf(stderr, "Warning: %s\n", warning.Error())
	}
	if err != nil {
		fmt.Fprintf(stderr, "Configuration error: %v\n", err)
		return exitConfig
	}

	logger := logging.New(logging.Level(cfg.LogLevel))
	defer logger.Close()
	if cfg.LogFile != "" {
		if err := logger.SetFile(cfg.LogFile); err != nil {
			fmt.Fprintf(stderr, "Could not open log file: %v\n", err)
			return exitError
		}
	}
	for _, warning := range warnings {
		logger.Warn("%s", warning.Error())
	}

	// Non-interactive paths never offer, apply or clean up recovery state.
	if opts.NoTUI || opts.ExportPath != "" {
		reportPendingNonInteractive(env, stderr)
	}

	// wpa-tui never escalates privileges: without root it refuses to start,
	// except for read-only diagnostics export which needs no mutation.
	if opts.ExportPath == "" && effectiveUID() != 0 {
		fmt.Fprintln(stderr, "wpa-tui requires root privileges to run. Start it with: sudo wpa-tui")
		return exitPermission
	}
	if opts.NoTUI && opts.ExportPath == "" {
		return exitOK
	}

	b, err := factory(cfg)
	if err != nil {
		fmt.Fprintf(stderr, "Backend unavailable: %v\n", err)
		logger.Error("backend unavailable: %v", err)
		return exitBackend
	}
	if opts.ExportPath != "" {
		if cfg.Interface != "" {
			ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeouts.Command)
			interfaces, interfaceErr := b.Interfaces(ctx)
			cancel()
			if interfaceErr != nil {
				fmt.Fprintf(stderr, "Could not validate interface: %v\n", interfaceErr)
				return exitUsage
			}
			found := false
			for _, iface := range interfaces {
				found = found || iface.Name == cfg.Interface
			}
			if !found {
				fmt.Fprintf(stderr, "Unknown interface %q; available interfaces: %s\n", cfg.Interface, interfaceNames(interfaces))
				return exitUsage
			}
		}
		if err := exportDiagnostics(b, cfg, opts.ExportPath, opts.ExportJSON); err != nil {
			fmt.Fprintf(stderr, "Diagnostics export failed: %v\n", err)
			return exitDiagnostics
		}
		fmt.Fprintf(stdout, "Diagnostics written to %s\n", opts.ExportPath)
		return exitOK
	}
	startup := runStartupRecovery(b, env, cfg, logger)
	if err := startTUI(b, cfg, logger, configPath, startup); err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			return exitCanceled
		case errors.Is(err, backend.ErrPermissionDenied):
			return exitPermission
		default:
			fmt.Fprintf(stderr, "wpa-tui: %v\n", err)
			return exitError
		}
	}
	return exitOK
}

func interfaceNames(interfaces []backend.InterfaceInfo) string {
	names := make([]string, 0, len(interfaces))
	for _, iface := range interfaces {
		names = append(names, iface.Name)
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

func shortFlag(name string) string {
	switch name {
	case "help":
		return "h"
	case "version":
		return "v"
	default:
		return "\x00"
	}
}

func defaultBackend(cfg config.Config) (backend.Backend, error) {
	return defaultBackendWithEnv(cfg, environment())
}

func defaultBackendWithEnv(cfg config.Config, env map[string]string) (backend.Backend, error) {
	if cfg.Backend != "auto" && cfg.Backend != "native" {
		return nil, fmt.Errorf("backend %q is not implemented in v1", cfg.Backend)
	}
	recoveryDir, _ := config.DefaultStateDir(env)
	b := native.NewBackend(nil, native.Options{
		RecoveryDir:    recoveryDir,
		CommandTimeout: cfg.Timeouts.Command,
		ScanTimeout:    cfg.Timeouts.Command,
		AuthTimeout:    cfg.Timeouts.Authenticate,
		DHCPTimeout:    cfg.Timeouts.Address,
		VerifyTimeout:  cfg.Timeouts.Verify,
	})
	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeouts.Command)
	defer cancel()
	detection, err := b.Detect(ctx)
	if err != nil {
		return nil, err
	}
	missing := make([]string, 0, len(detection.Missing))
	wpaMissing := 0
	for _, tool := range detection.Missing {
		switch tool {
		case "iw", "dhcpcd":
			// Documented fallbacks: wpa_cli scanning and static addressing.
		case "wpa_supplicant", "wpa_cli":
			wpaMissing++
		default:
			missing = append(missing, tool)
		}
	}
	if wpaMissing == 2 {
		missing = append(missing, "wpa_supplicant or wpa_cli")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required tools: %s", strings.Join(missing, ", "))
	}
	return b, nil
}

func exportDiagnostics(b backend.Backend, cfg config.Config, path string, jsonOutput bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	detection, err := b.Detect(ctx)
	if err != nil {
		return err
	}
	checks, err := b.Diagnose(ctx, false)
	if err != nil {
		return err
	}
	logs, _ := b.Logs(ctx)
	report := diag.NewReport(versioninfo.String(), time.Now(), b, detection, checks, logs, "")
	var data []byte
	if jsonOutput || strings.EqualFold(filepath.Ext(path), ".json") {
		data, err = report.JSON()
	} else {
		data = []byte(report.Text())
	}
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data, 0o600)
}

func interactiveReportExporter(ctx context.Context, request app.ReportExportRequest) (string, error) {
	if request.Backend == nil {
		return "", fmt.Errorf("backend unavailable")
	}
	detection, err := request.Backend.Detect(ctx)
	if err != nil {
		return "", err
	}
	report := diag.NewReport(versioninfo.String(), request.GeneratedAt, request.Backend, detection, request.Checks, request.Logs, "")
	stateHome := os.Getenv("XDG_STATE_HOME")
	if stateHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("locate state directory: %w", err)
		}
		stateHome = filepath.Join(home, ".local", "state")
	}
	directory := filepath.Join(stateHome, "wpa-tui")
	path := filepath.Join(directory, "diagnostics-"+request.GeneratedAt.Format("20060102-150405")+".txt")
	if err := writeFileAtomic(path, []byte(report.Text()), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, ".wpa-tui-report-*")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err := temporary.Chmod(mode); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryName, path); err != nil {
		return err
	}
	dir, err := os.Open(directory)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

// runStartupRecovery inspects pending operations before the UI is shown and
// prepares the offer the TUI will present. It never restores or applies
// anything on its own; the lock is held only while inspecting.
func runStartupRecovery(b backend.Backend, env map[string]string, cfg config.Config, logger *logging.Logger) startupRecovery {
	if b == nil {
		return startupRecovery{}
	}
	stateDir, err := config.DefaultStateDir(env)
	if err != nil {
		logger.Warn("%s", err.Error())
		return startupRecovery{Err: backend.Normalize(err)}
	}
	service := recovery.NewService(b, recovery.NewStore(stateDir))
	if cfg.Timeouts.Command > 0 {
		service.Timeout = cfg.Timeouts.Command
	}
	service.Log = func(level, message string) {
		switch level {
		case "error":
			logger.Error("%s", message)
		case "warn":
			logger.Warn("%s", message)
		default:
			logger.Info("%s", message)
		}
	}
	if provider, ok := b.(interface{ OperationLocker() backend.Locker }); ok {
		service.Locker = provider.OperationLocker()
	}
	timeout := service.Timeout
	if timeout <= 0 {
		timeout = recovery.DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	inspection, inspectErr := service.InspectOnStartup(ctx)
	cancel()
	startup := startupRecovery{
		Apply: func(ctx context.Context, offer recovery.Offer) (recovery.Result, error) {
			return service.Apply(ctx, offer)
		},
		Decline: func(offer recovery.Offer) { service.Decline(offer) },
	}
	if inspectErr != nil {
		startup.Err = inspectErr
		startup.Pending = true
		return startup
	}
	startup.Inspection = &inspection
	startup.Offer = inspection.Offer
	startup.Pending = inspection.Offer != nil
	if inspection.Outcome == recovery.OutcomeNoop {
		logger.Info("%s", inspection.Message)
	}
	return startup
}

// reportPendingNonInteractive reports a pending operation on stderr without
// mutating anything. It is used for --no-tui, pipes, CI and export paths.
func reportPendingNonInteractive(env map[string]string, stderr io.Writer) {
	stateDir, err := config.DefaultStateDir(env)
	if err != nil {
		return
	}
	store := recovery.NewStore(stateDir)
	op, exists, loadErr := store.LoadPendingOp()
	if loadErr != nil {
		fmt.Fprintf(stderr, "Pending operation manifest is invalid (WPA-TUI-E019); review %s. No changes were made.\n", store.PendingOpPath())
		return
	}
	if !exists || op.Status == recovery.StatusCompleted {
		return
	}
	fmt.Fprintf(stderr, "Pending operation %s is awaiting recovery; start wpa-tui in an interactive terminal to restore or decline it. No changes were made.\n", op.ID)
}

func runTUI(b backend.Backend, cfg config.Config, logger *logging.Logger, configPath string, startup startupRecovery) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("the interface stopped unexpectedly; restart wpa-tui")
		}
	}()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer stop()
	model := app.NewModel(b)
	model.Configure(cfg, logger, configPath)
	model.ExportReport = interactiveReportExporter
	model.Interface = cfg.Interface
	model.Debug = cfg.Debug
	if startup.Err != nil {
		model.QueueStartupNotice(app.ToastError, backend.Normalize(startup.Err).Presentation(cfg.Debug))
		if startup.Pending {
			model.SetPendingRecovery(true)
		}
	} else if startup.Offer != nil {
		model.ApplyRecovery = startup.Apply
		model.DeclineRecovery = startup.Decline
		model.OfferRecovery(*startup.Offer)
	}
	program := tea.NewProgram(model, tea.WithAltScreen(), tea.WithContext(ctx))
	_, err = program.Run()
	return err
}

func environment() map[string]string {
	env := make(map[string]string)
	for _, entry := range os.Environ() {
		key, value, found := strings.Cut(entry, "=")
		if found {
			env[key] = value
		}
	}
	return env
}
