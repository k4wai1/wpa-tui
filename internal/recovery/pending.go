// Package recovery persists the pending-operation manifest and configuration
// snapshots, and restores or safely reverts an interrupted operation on the
// next startup.
package recovery

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// PendingOpFilename is the manifest stored in the state directory.
	PendingOpFilename = "pending-op.json"
	// SnapshotsDirName holds one directory per snapshot below the state dir.
	SnapshotsDirName = "snapshots"
)

// OpStatus describes how far a persisted operation got.
type OpStatus string

const (
	// StatusInProgress means the operation may have left partial changes.
	StatusInProgress OpStatus = "in_progress"
	// StatusCompleted means the operation finished successfully; nothing to restore.
	StatusCompleted OpStatus = "completed"
	// StatusNonRestorable means recovery could not restore and marked the operation.
	StatusNonRestorable OpStatus = "non_restorable"
)

// PendingOp is the manifest stored in pending-op.json. It only contains
// metadata (identifiers, status and timestamps), never configuration bytes or
// credentials. Pending is a legacy compatibility field kept in sync with
// Status == StatusInProgress.
type PendingOp struct {
	ID         string    `json:"id"`
	Operation  string    `json:"operation,omitempty"`
	Status     OpStatus  `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at,omitempty"`
	SnapshotID string    `json:"snapshot_id,omitempty"`
	Restorable bool      `json:"restorable"`
	Pending    bool      `json:"pending,omitempty"`
}

// Store owns pending-op.json and the snapshots directory below Dir.
type Store struct {
	Dir string
	Now func() time.Time
}

// NewStore returns a Store rooted at dir (the persistent state directory).
func NewStore(dir string) *Store {
	return &Store{Dir: dir, Now: time.Now}
}

func (s *Store) now() time.Time {
	if s != nil && s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Store) baseDir() (string, error) {
	if s == nil || strings.TrimSpace(s.Dir) == "" {
		return "", fmt.Errorf("state directory is not configured")
	}
	return s.Dir, nil
}

// PendingOpPath returns the absolute-ish path of pending-op.json.
func (s *Store) PendingOpPath() string {
	return filepath.Join(s.Dir, PendingOpFilename)
}

// SnapshotsDir returns the directory that contains snapshot payloads.
func (s *Store) SnapshotsDir() string {
	return filepath.Join(s.Dir, SnapshotsDirName)
}

// validStateName rejects empty names and path traversal components.
func validStateName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if filepath.Base(name) != name {
		return false
	}
	return !strings.ContainsAny(name, `/\`)
}

func validStatus(status OpStatus) bool {
	switch status {
	case StatusInProgress, StatusCompleted, StatusNonRestorable:
		return true
	}
	return false
}

func normalizeStatus(op *PendingOp, legacy bool) {
	if op.Status != "" {
		return
	}
	if legacy && !op.Pending {
		op.Status = StatusCompleted
		return
	}
	op.Status = StatusInProgress
}

// LoadPendingOp reads pending-op.json. The boolean is false when the file does
// not exist. Legacy manifests without a status field are normalized; legacy
// pending manifests used the operation id as the snapshot id.
func (s *Store) LoadPendingOp() (PendingOp, bool, error) {
	dir, err := s.baseDir()
	if err != nil {
		return PendingOp{}, false, err
	}
	data, err := os.ReadFile(filepath.Join(dir, PendingOpFilename))
	if errors.Is(err, os.ErrNotExist) {
		return PendingOp{}, false, nil
	}
	if err != nil {
		return PendingOp{}, false, fmt.Errorf("read pending operation: %w", err)
	}
	var op PendingOp
	if err := json.Unmarshal(data, &op); err != nil {
		return PendingOp{}, false, fmt.Errorf("decode pending operation: %w", err)
	}
	legacy := op.Status == ""
	normalizeStatus(&op, legacy)
	if legacy && op.Status == StatusInProgress && op.SnapshotID == "" && op.ID != "" {
		op.SnapshotID = op.ID
	}
	if !validStateName(op.ID) {
		return PendingOp{}, false, fmt.Errorf("pending operation has invalid id %q", op.ID)
	}
	if op.SnapshotID != "" && !validStateName(op.SnapshotID) {
		return PendingOp{}, false, fmt.Errorf("pending operation has invalid snapshot id %q", op.SnapshotID)
	}
	if !validStatus(op.Status) {
		return PendingOp{}, false, fmt.Errorf("pending operation has invalid status %q", op.Status)
	}
	if op.Status == StatusInProgress && op.SnapshotID != "" {
		op.Restorable = true
	}
	if op.CreatedAt.IsZero() {
		op.CreatedAt = s.now()
	}
	op.Pending = op.Status == StatusInProgress
	return op, true, nil
}

// SavePendingOp writes pending-op.json atomically with mode 0600.
func (s *Store) SavePendingOp(op PendingOp) error {
	dir, err := s.baseDir()
	if err != nil {
		return err
	}
	if !validStateName(op.ID) {
		return fmt.Errorf("pending operation requires a valid id")
	}
	if op.Status == "" {
		if op.Pending {
			op.Status = StatusInProgress
		} else {
			op.Status = StatusCompleted
		}
	}
	if !validStatus(op.Status) {
		return fmt.Errorf("invalid pending operation status %q", op.Status)
	}
	if op.SnapshotID != "" && !validStateName(op.SnapshotID) {
		return fmt.Errorf("invalid snapshot id %q", op.SnapshotID)
	}
	if op.CreatedAt.IsZero() {
		op.CreatedAt = s.now()
	}
	op.Pending = op.Status == StatusInProgress
	if op.Status != StatusInProgress {
		op.Restorable = false
	}
	data, err := json.MarshalIndent(op, "", "  ")
	if err != nil {
		return fmt.Errorf("encode pending operation: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("secure state directory: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(dir, PendingOpFilename), data, 0o600); err != nil {
		return fmt.Errorf("write pending operation: %w", err)
	}
	return nil
}

// DeletePendingOp removes pending-op.json. Missing files are ignored.
func (s *Store) DeletePendingOp() error {
	dir, err := s.baseDir()
	if err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, PendingOpFilename)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove pending operation: %w", err)
	}
	return nil
}

// CompletePending marks a matching in-progress operation as completed. It is a
// no-op when the manifest is absent or belongs to another operation.
func (s *Store) CompletePending(id string) error {
	if !validStateName(id) {
		return fmt.Errorf("invalid operation id %q", id)
	}
	op, exists, err := s.LoadPendingOp()
	if err != nil {
		return err
	}
	if !exists || op.ID != id || op.Status != StatusInProgress {
		return nil
	}
	op.Status = StatusCompleted
	op.Restorable = false
	op.Pending = false
	op.UpdatedAt = s.now()
	return s.SavePendingOp(op)
}

// DeleteSnapshot removes one snapshot payload directory. Missing directories
// are ignored.
func (s *Store) DeleteSnapshot(id string) error {
	if !validStateName(id) {
		return fmt.Errorf("invalid snapshot id %q", id)
	}
	dir, err := s.baseDir()
	if err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(dir, SnapshotsDirName, id)); err != nil {
		return fmt.Errorf("remove snapshot: %w", err)
	}
	return nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".recovery-*")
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

func syncDirectory(dir string) error {
	handle, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer handle.Close()
	return handle.Sync()
}
