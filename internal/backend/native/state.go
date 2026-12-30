package native

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/recovery"
)

// StateStore owns mutable application state. networks.json stays in Dir; the
// recovery manifest (pending-op.json) and snapshots live in PendingDir, which
// defaults to Dir for tests and standalone callers.
type StateStore struct {
	Dir        string
	PendingDir string
	Now        func() time.Time
}

func NewStateStore(dir string) *StateStore {
	if dir == "" {
		dir = "/var/lib/wpa-tui"
	}
	return &StateStore{Dir: dir, Now: time.Now}
}

func (s *StateStore) ensure() error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	return os.Chmod(s.Dir, 0o700)
}

func (s *StateStore) SaveJSON(name string, value any) error {
	if filepath.Base(name) != name {
		return fmt.Errorf("invalid state file name")
	}
	if err := s.ensure(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	data = append(data, '\n')
	return writeFileAtomic(filepath.Join(s.Dir, name), data, 0o600)
}

func (s *StateStore) LoadJSON(name string, value any) error {
	if filepath.Base(name) != name {
		return fmt.Errorf("invalid state file name")
	}
	data, err := os.ReadFile(filepath.Join(s.Dir, name))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, value); err != nil {
		return fmt.Errorf("decode state %s: %w", name, err)
	}
	return nil
}

func (s *StateStore) pendingDir() string {
	if s.PendingDir != "" {
		return s.PendingDir
	}
	return s.Dir
}

// recoveryStore returns the persistent recovery store used for pending-op.json
// and snapshot payloads.
func (s *StateStore) recoveryStore() *recovery.Store {
	store := recovery.NewStore(s.pendingDir())
	store.Now = s.Now
	return store
}

// SaveSnapshot delegates snapshot persistence to the recovery store.
func (s *StateStore) SaveSnapshot(snapshot backend.Snapshot) error {
	return s.recoveryStore().SaveSnapshot(snapshot)
}

// PendingSnapshot delegates pending-snapshot lookup to the recovery store.
func (s *StateStore) PendingSnapshot() (backend.Snapshot, bool, error) {
	return s.recoveryStore().PendingSnapshot()
}

// ClearPending delegates pending-operation cleanup to the recovery store.
func (s *StateStore) ClearPending(id string) error {
	return s.recoveryStore().ClearPending(id)
}

// CompletePending marks a finished operation as completed in the recovery store.
func (s *StateStore) CompletePending(id string) error {
	return s.recoveryStore().CompletePending(id)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	if err := temp.Chmod(perm); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	return syncDirectory(dir)
}

func newSnapshotID() string {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err == nil {
		return hex.EncodeToString(value)
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
