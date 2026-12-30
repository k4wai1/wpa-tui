package native

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// StateStore owns mutable application state. Snapshot payloads are separate
// 0600 files; pending-op.json contains metadata only and never configuration
// bytes or credentials.
type StateStore struct {
	Dir string
	Now func() time.Time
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

type pendingManifest struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Pending   bool      `json:"pending"`
}

func (s *StateStore) SaveSnapshot(snapshot backend.Snapshot) error {
	if err := s.ensure(); err != nil {
		return err
	}
	if snapshot.ID == "" {
		snapshot.ID = newSnapshotID()
	}
	if filepath.Base(snapshot.ID) != snapshot.ID || snapshot.ID == "." || snapshot.ID == ".." {
		return fmt.Errorf("invalid snapshot ID")
	}
	if snapshot.CreatedAt.IsZero() {
		now := time.Now
		if s.Now != nil {
			now = s.Now
		}
		snapshot.CreatedAt = now()
	}
	dir := filepath.Join(s.Dir, "snapshots", snapshot.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// Manifest order is sorted to make state reproducible.
	paths := make([]string, 0, len(snapshot.Files))
	for path := range snapshot.Files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	manifestFiles := make(map[string]string, len(paths))
	for index, path := range paths {
		name := fmt.Sprintf("%04d", index)
		if err := writeFileAtomic(filepath.Join(dir, name), snapshot.Files[path], 0o600); err != nil {
			return fmt.Errorf("write snapshot: %w", err)
		}
		manifestFiles[name] = path
	}
	payload := struct {
		backend.Snapshot
		FileNames map[string]string `json:"file_names"`
	}{Snapshot: snapshot, FileNames: manifestFiles}
	payload.Files = nil
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(dir, "snapshot.json"), data, 0o600); err != nil {
		return err
	}
	manifest := pendingManifest{ID: snapshot.ID, CreatedAt: snapshot.CreatedAt, Pending: true}
	return s.SaveJSON("pending-op.json", manifest)
}

func (s *StateStore) PendingSnapshot() (backend.Snapshot, bool, error) {
	var manifest pendingManifest
	if err := s.LoadJSON("pending-op.json", &manifest); errors.Is(err, os.ErrNotExist) {
		return backend.Snapshot{}, false, nil
	} else if err != nil {
		return backend.Snapshot{}, false, err
	}
	if !manifest.Pending {
		return backend.Snapshot{}, false, nil
	}
	snapshot, err := s.loadSnapshot(manifest.ID)
	return snapshot, err == nil, err
}

func (s *StateStore) loadSnapshot(id string) (backend.Snapshot, error) {
	if id == "" || filepath.Base(id) != id {
		return backend.Snapshot{}, fmt.Errorf("invalid snapshot ID")
	}
	dir := filepath.Join(s.Dir, "snapshots", id)
	data, err := os.ReadFile(filepath.Join(dir, "snapshot.json"))
	if err != nil {
		return backend.Snapshot{}, err
	}
	var payload struct {
		backend.Snapshot
		FileNames map[string]string `json:"file_names"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return backend.Snapshot{}, err
	}
	snapshot := payload.Snapshot
	snapshot.Files = make(map[string][]byte, len(payload.FileNames))
	for name, path := range payload.FileNames {
		if filepath.Base(name) != name {
			return backend.Snapshot{}, fmt.Errorf("invalid snapshot file name")
		}
		contents, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return backend.Snapshot{}, err
		}
		snapshot.Files[path] = contents
	}
	return snapshot, nil
}

func (s *StateStore) ClearPending(id string) error {
	if id != "" && (filepath.Base(id) != id || id == "." || id == "..") {
		return fmt.Errorf("invalid snapshot ID")
	}
	var manifest pendingManifest
	if err := s.LoadJSON("pending-op.json", &manifest); err == nil && id != "" && manifest.ID != id {
		return nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Remove(filepath.Join(s.Dir, "pending-op.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if id != "" {
		if err := os.RemoveAll(filepath.Join(s.Dir, "snapshots", id)); err != nil {
			return err
		}
	}
	return nil
}

func newSnapshotID() string {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err == nil {
		return hex.EncodeToString(value)
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
