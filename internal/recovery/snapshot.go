package recovery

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

// SaveSnapshot persists the snapshot payload under snapshots/<id>/ and writes a
// pending-op.json manifest that references it.
func (s *Store) SaveSnapshot(snapshot backend.Snapshot) error {
	dir, err := s.baseDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	if snapshot.ID == "" {
		snapshot.ID = newSnapshotID()
	}
	if !validStateName(snapshot.ID) {
		return fmt.Errorf("invalid snapshot ID")
	}
	if snapshot.CreatedAt.IsZero() {
		snapshot.CreatedAt = s.now()
	}
	snapshotDir := filepath.Join(dir, SnapshotsDirName, snapshot.ID)
	if err := os.MkdirAll(snapshotDir, 0o700); err != nil {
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
		if err := writeFileAtomic(filepath.Join(snapshotDir, name), snapshot.Files[path], 0o600); err != nil {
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
	if err := writeFileAtomic(filepath.Join(snapshotDir, "snapshot.json"), data, 0o600); err != nil {
		return err
	}
	op := PendingOp{
		ID:         snapshot.ID,
		Status:     StatusInProgress,
		CreatedAt:  snapshot.CreatedAt,
		SnapshotID: snapshot.ID,
		Restorable: true,
		Pending:    true,
	}
	return s.SavePendingOp(op)
}

// PendingSnapshot returns the snapshot referenced by an in-progress pending
// operation. A completed or non-restorable manifest is not pending.
func (s *Store) PendingSnapshot() (backend.Snapshot, bool, error) {
	op, exists, err := s.LoadPendingOp()
	if err != nil {
		return backend.Snapshot{}, false, err
	}
	if !exists || op.Status != StatusInProgress || op.SnapshotID == "" {
		return backend.Snapshot{}, false, nil
	}
	snapshot, err := s.loadSnapshot(op.SnapshotID)
	return snapshot, err == nil, err
}

func (s *Store) loadSnapshot(id string) (backend.Snapshot, error) {
	dir, err := s.baseDir()
	if err != nil {
		return backend.Snapshot{}, err
	}
	if !validStateName(id) {
		return backend.Snapshot{}, fmt.Errorf("invalid snapshot ID")
	}
	snapshotDir := filepath.Join(dir, SnapshotsDirName, id)
	data, err := os.ReadFile(filepath.Join(snapshotDir, "snapshot.json"))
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
		if !validStateName(name) {
			return backend.Snapshot{}, fmt.Errorf("invalid snapshot file name")
		}
		contents, err := os.ReadFile(filepath.Join(snapshotDir, name))
		if err != nil {
			return backend.Snapshot{}, err
		}
		snapshot.Files[path] = contents
	}
	return snapshot, nil
}

// ClearPending removes pending-op.json and, when id is non-empty, the matching
// snapshot directory. Clearing a different operation id is a no-op.
func (s *Store) ClearPending(id string) error {
	dir, err := s.baseDir()
	if err != nil {
		return err
	}
	if id != "" && !validStateName(id) {
		return fmt.Errorf("invalid snapshot ID")
	}
	op, exists, loadErr := s.LoadPendingOp()
	if loadErr != nil {
		return loadErr
	}
	if exists && id != "" && op.ID != id {
		return nil
	}
	if err := os.Remove(filepath.Join(dir, PendingOpFilename)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if id != "" {
		if err := os.RemoveAll(filepath.Join(dir, SnapshotsDirName, id)); err != nil {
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
