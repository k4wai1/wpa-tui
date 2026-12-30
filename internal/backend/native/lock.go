package native

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

var ErrLockHeld = errors.New("operation lock is already held")

// FileLocker provides an inter-process exclusive lock using flock(2). The PID
// is informational and lets diagnostics identify stale files after a crash;
// the kernel lock, not PID liveness alone, decides exclusion.
type FileLocker struct {
	Dir          string
	PollInterval time.Duration
	ProcessAlive func(int) bool
}

func NewFileLocker(dir string) *FileLocker {
	return &FileLocker{Dir: dir, PollInterval: 50 * time.Millisecond, ProcessAlive: processAlive}
}

func NewLocker(dir string) *FileLocker { return NewFileLocker(dir) }

func (l *FileLocker) Acquire(ctx context.Context, name string) (backend.ReleaseFunc, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	name = lockName(name)
	dir := l.Dir
	if dir == "" {
		dir = "/run/wpa-tui"
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create lock directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, fmt.Errorf("secure lock directory: %w", err)
	}
	path := filepath.Join(dir, name)
	interval := l.PollInterval
	if interval <= 0 {
		interval = 50 * time.Millisecond
	}
	for {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return nil, fmt.Errorf("open lock: %w", err)
		}
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			_ = file.Truncate(0)
			_, _ = file.Seek(0, 0)
			_, _ = fmt.Fprintf(file, "%d\n", os.Getpid())
			_ = file.Sync()
			_ = os.Chmod(path, 0o600)
			var once = make(chan struct{})
			var release backend.ReleaseFunc = func() error {
				select {
				case <-once:
					return nil
				default:
					close(once)
				}
				unlockErr := syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
				closeErr := file.Close()
				if unlockErr != nil {
					return unlockErr
				}
				return closeErr
			}
			return release, nil
		}
		_ = file.Close()
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
			return nil, fmt.Errorf("acquire lock: %w", err)
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func lockName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "lock"
	}
	if filepath.Base(name) != name || name == "." || name == ".." || name == "lock" {
		return "lock"
	}
	if !strings.HasSuffix(name, ".lock") {
		name += ".lock"
	}
	return name
}

// LockPID reads the owner PID. A stale file can still be locked by a new
// process, so callers must not use this as a substitute for Acquire.
func (l *FileLocker) LockPID(name string) (int, bool, error) {
	dir := l.Dir
	if dir == "" {
		dir = "/run/wpa-tui"
	}
	data, err := os.ReadFile(filepath.Join(dir, lockName(name)))
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0, false, fmt.Errorf("invalid lock PID")
	}
	// The current process is alive by definition; avoid an unnecessary (and
	// potentially injected) liveness probe for our own PID.
	alive := pid == os.Getpid() || l.ProcessAlive == nil || l.ProcessAlive(pid)
	return pid, alive, nil
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
