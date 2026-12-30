// Package native implements the Linux system boundary. All external commands
// go through Runner; this package never invokes a shell.
package native

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

const (
	DefaultCommandTimeout = 10 * time.Second
	DefaultMaxOutputBytes = 1024 * 1024
)

// InputRunner is an optional extension used for tools that accept commands on
// stdin. It allows credentials to be supplied without exposing them in argv.
type InputRunner interface {
	backend.Runner
	RunInput(ctx context.Context, argv []string, input []byte, extraEnv map[string]string, timeout time.Duration) (backend.CommandResult, error)
}

// ExecRunner executes explicit argv values directly. MaxOutputBytes limits
// each captured stream; excess output is drained and discarded so a noisy
// child cannot exhaust memory or block on a full pipe.
type ExecRunner struct {
	MaxOutputBytes int
	DefaultTimeout time.Duration
}

func NewExecRunner(maxOutputBytes ...int) *ExecRunner {
	r := &ExecRunner{MaxOutputBytes: DefaultMaxOutputBytes, DefaultTimeout: DefaultCommandTimeout}
	if len(maxOutputBytes) != 0 && maxOutputBytes[0] > 0 {
		r.MaxOutputBytes = maxOutputBytes[0]
	}
	return r
}

// NewRunner is an alias for NewExecRunner.
func NewRunner(maxOutputBytes ...int) *ExecRunner { return NewExecRunner(maxOutputBytes...) }

func (r *ExecRunner) Run(ctx context.Context, argv []string, extraEnv map[string]string, timeout time.Duration) (backend.CommandResult, error) {
	return r.run(ctx, argv, nil, extraEnv, timeout)
}

func (r *ExecRunner) RunInput(ctx context.Context, argv []string, input []byte, extraEnv map[string]string, timeout time.Duration) (backend.CommandResult, error) {
	return r.run(ctx, argv, input, extraEnv, timeout)
}

func (r *ExecRunner) run(ctx context.Context, argv []string, input []byte, extraEnv map[string]string, timeout time.Duration) (backend.CommandResult, error) {
	started := time.Now()
	result := backend.CommandResult{ExitCode: -1}
	if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
		return result, fmt.Errorf("execute command: empty argv")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if timeout <= 0 {
		timeout = r.DefaultTimeout
		if timeout <= 0 {
			timeout = DefaultCommandTimeout
		}
	}
	limit := r.MaxOutputBytes
	if limit <= 0 {
		limit = DefaultMaxOutputBytes
	}

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = controlledEnv(extraEnv)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	stdout := &boundedBuffer{limit: limit}
	stderr := &boundedBuffer{limit: limit}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		result.Duration = time.Since(started)
		return result, fmt.Errorf("start %s: %w", argv[0], err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	var waitErr error
	var runErr error
	select {
	case waitErr = <-done:
	case <-timer.C:
		result.TimedOut = true
		killProcessGroup(cmd)
		waitErr = <-done
		runErr = context.DeadlineExceeded
	case <-ctx.Done():
		// Prefer a result if the process exited at the same time as cancellation.
		select {
		case waitErr = <-done:
		default:
			killProcessGroup(cmd)
			waitErr = <-done
			runErr = ctx.Err()
		}
	}

	result.Stdout = stdout.String()
	result.Stderr = stderr.String()
	result.Duration = time.Since(started)
	if cmd.ProcessState != nil {
		result.ExitCode = cmd.ProcessState.ExitCode()
	}
	if runErr != nil {
		return result, runErr
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		// A non-zero exit is a valid CommandResult, not a Runner failure.
		return result, nil
	}
	if waitErr != nil {
		return result, fmt.Errorf("wait for %s: %w", argv[0], waitErr)
	}
	return result, nil
}

func killProcessGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		_ = cmd.Process.Kill()
	}
}

func controlledEnv(extra map[string]string) []string {
	values := make(map[string]string)
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			values[key] = value
		}
	}
	for key, value := range extra {
		if key != "" && !strings.Contains(key, "=") && !strings.ContainsRune(key, '\x00') && !strings.ContainsRune(value, '\x00') {
			values[key] = value
		}
	}
	// Locale flags are mandatory and cannot be overridden by callers.
	values["LC_ALL"] = "C"
	values["LANG"] = "C"
	entries := make([]string, 0, len(values))
	for key, value := range values {
		entries = append(entries, key+"="+value)
	}
	return entries
}

type boundedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
	limit  int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	original := len(p)
	remaining := b.limit - b.buffer.Len()
	if remaining > 0 {
		if len(p) > remaining {
			p = p[:remaining]
		}
		_, _ = b.buffer.Write(p)
	}
	return original, nil
}

func (b *boundedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}
