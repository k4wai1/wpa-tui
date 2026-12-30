package native

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

const BackupRetention = 5

// ValidateFunc validates a temporary file before it is atomically installed.
type ValidateFunc func(context.Context, string) error

// ConfigStore performs validated atomic writes and retains five backups per
// target file. It deliberately knows nothing about network profile semantics.
type ConfigStore struct {
	Runner    backend.Runner
	BackupDir string
	Now       func() time.Time
	Retention int
}

func NewConfigStore(backupDir string, runners ...backend.Runner) *ConfigStore {
	store := &ConfigStore{BackupDir: backupDir, Now: time.Now, Retention: BackupRetention}
	if len(runners) != 0 {
		store.Runner = runners[0]
	}
	return store
}

func (s *ConfigStore) Read(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return data, nil
}

func (s *ConfigStore) Preview(path string, after []byte) (backend.FileDiff, error) {
	before, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return backend.FileDiff{}, fmt.Errorf("read %s: %w", path, err)
	}
	return backend.FileDiff{
		Path:   path,
		Before: string(before),
		After:  string(after),
		Diff:   UnifiedDiff(path, string(before), string(after)),
	}, nil
}

// ApplyAtomic validates a temporary file in the destination directory,
// backs up the old file, fsyncs and renames the temporary file, then fsyncs
// the directory. Any failure before rename leaves the original untouched.
func (s *ConfigStore) ApplyAtomic(ctx context.Context, path string, data []byte, perm os.FileMode, validate ValidateFunc) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if path == "" || filepath.Base(path) == "." {
		return fmt.Errorf("invalid configuration path")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create configuration directory: %w", err)
	}
	mode, uid, gid, err := destinationMetadata(path, perm)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".wpa-tui-*")
	if err != nil {
		return fmt.Errorf("create temporary configuration: %w", err)
	}
	tempPath := temp.Name()
	installed := false
	defer func() {
		_ = temp.Close()
		if !installed {
			_ = os.Remove(tempPath)
		}
	}()
	if err := temp.Chmod(mode); err != nil {
		return fmt.Errorf("set temporary permissions: %w", err)
	}
	if uid >= 0 && gid >= 0 {
		if err := temp.Chown(uid, gid); err != nil {
			return fmt.Errorf("preserve configuration ownership: %w", err)
		}
	}
	if _, err := temp.Write(data); err != nil {
		return fmt.Errorf("write temporary configuration: %w", err)
	}
	if err := temp.Sync(); err != nil {
		return fmt.Errorf("sync temporary configuration: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary configuration: %w", err)
	}
	if validate != nil {
		if err := validate(ctx, tempPath); err != nil {
			return fmt.Errorf("validate configuration: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		if _, err := s.Backup(path); err != nil {
			return fmt.Errorf("back up configuration: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat configuration: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("install configuration: %w", err)
	}
	installed = true
	if err := syncDirectory(dir); err != nil {
		// The rename has already happened. Report the durability error rather
		// than pretending the write did not occur.
		return fmt.Errorf("sync configuration directory: %w", err)
	}
	return nil
}

func (s *ConfigStore) Write(ctx context.Context, path string, data []byte, perm os.FileMode) error {
	return s.ApplyAtomic(ctx, path, data, perm, nil)
}

func destinationMetadata(path string, requested os.FileMode) (os.FileMode, int, int, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		if requested == 0 {
			requested = 0o600
		}
		return requested.Perm(), -1, -1, nil
	}
	if err != nil {
		return 0, -1, -1, fmt.Errorf("stat configuration: %w", err)
	}
	mode := requested.Perm()
	if requested == 0 {
		mode = info.Mode().Perm()
	}
	uid, gid := -1, -1
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		uid, gid = int(stat.Uid), int(stat.Gid)
	}
	return mode, uid, gid, nil
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func (s *ConfigStore) backupRoot(path string) string {
	root := s.BackupDir
	if root == "" {
		root = "/var/lib/wpa-tui/backups"
	}
	// Include the parent name to reduce collisions while keeping backup paths
	// readable and preventing absolute paths from escaping the backup root.
	parent := filepath.Base(filepath.Dir(path))
	base := filepath.Base(path)
	if parent == "/" || parent == "." || parent == string(filepath.Separator) {
		parent = "root"
	}
	return filepath.Join(root, parent+"-"+base)
}

func (s *ConfigStore) Backup(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read backup source: %w", err)
	}
	root := s.backupRoot(path)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", fmt.Errorf("create backup directory: %w", err)
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	stamp := now().UTC().Format("20060102T150405.000000000Z")
	destination := filepath.Join(root, stamp)
	for sequence := 1; ; sequence++ {
		_, err := os.Stat(destination)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return "", err
		}
		destination = filepath.Join(root, fmt.Sprintf("%s-%d", stamp, sequence))
	}
	if err := writeFileAtomic(destination, data, 0o600); err != nil {
		return "", fmt.Errorf("write backup: %w", err)
	}
	if err := s.pruneBackups(root); err != nil {
		return "", err
	}
	return destination, nil
}

func (s *ConfigStore) pruneBackups(root string) error {
	retention := s.Retention
	if retention <= 0 {
		retention = BackupRetention
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool {
		left, _ := entries[i].Info()
		right, _ := entries[j].Info()
		if left != nil && right != nil && !left.ModTime().Equal(right.ModTime()) {
			return left.ModTime().After(right.ModTime())
		}
		return entries[i].Name() > entries[j].Name()
	})
	for index, entry := range entries {
		if index < retention || entry.IsDir() {
			continue
		}
		if err := os.Remove(filepath.Join(root, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("prune backup: %w", err)
		}
	}
	return nil
}

func (s *ConfigStore) Backups(path string) ([]string, error) {
	root := s.backupRoot(path)
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			paths = append(paths, filepath.Join(root, entry.Name()))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(paths)))
	return paths, nil
}

func (s *ConfigStore) Restore(ctx context.Context, path, backupPath string, perm os.FileMode, validate ValidateFunc) error {
	data, err := os.ReadFile(backupPath)
	if err != nil {
		return fmt.Errorf("read backup: %w", err)
	}
	return s.ApplyAtomic(ctx, path, data, perm, validate)
}

func (s *ConfigStore) ValidateWPA(ctx context.Context, path string) error {
	return s.validateTool(ctx, "wpa_supplicant", []string{"wpa_supplicant", "-t", "-c", path})
}

func (s *ConfigStore) ValidateDHCPCD(ctx context.Context, path string) error {
	return s.validateTool(ctx, "dhcpcd", []string{"dhcpcd", "-t", "-f", path})
}

func (s *ConfigStore) validateTool(ctx context.Context, name string, argv []string) error {
	if s.Runner == nil {
		return missingTool(name)
	}
	result, err := s.Runner.Run(ctx, argv, nil, DefaultCommandTimeout)
	if err != nil {
		return err
	}
	if result.TimedOut {
		return backend.Normalize(context.DeadlineExceeded)
	}
	if result.ExitCode != 0 {
		// Tool output can quote configuration lines containing credentials.
		// Keep the detail bounded and redacted, never the raw configuration.
		detail := sanitizeTechnical(result.Stderr + "\n" + result.Stdout)
		return &backend.Error{Code: "WPA-TUI-E006", Title: "Invalid configuration", Cause: name + " rejected the configuration.", Action: "Correct the configuration or restore a backup.", Technical: detail, Severity: "error"}
	}
	return nil
}

// UnifiedDiff produces a deterministic line diff without external dependencies.
// It uses a longest-common-subsequence table and is intended for configuration
// files, which are small and line oriented.
func UnifiedDiff(path, before, after string) string {
	if before == after {
		return ""
	}
	a := splitLines(before)
	b := splitLines(after)
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", path, path)
	for i, j := 0, 0; i < len(a) || j < len(b); {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			fmt.Fprintf(&out, " %s\n", a[i])
			i++
			j++
		case j < len(b) && (i == len(a) || lcs[i][j+1] > lcs[i+1][j]):
			fmt.Fprintf(&out, "+%s\n", b[j])
			j++
		default:
			fmt.Fprintf(&out, "-%s\n", a[i])
			i++
		}
	}
	return out.String()
}

func splitLines(value string) []string {
	if value == "" {
		return nil
	}
	lines := strings.Split(value, "\n")
	if len(lines) != 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
