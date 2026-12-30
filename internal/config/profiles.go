// Package config provides configuration file management for wpa-tui.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// StoreVersion is the current version of the networks.json format.
const StoreVersion = 1

// ProfileMetadata holds wpa-tui-specific metadata for a saved profile.
// Secrets are never stored here.
type ProfileMetadata struct {
	ID            string    `json:"id"`
	SSID          string    `json:"ssid"`
	Autoconnect   bool      `json:"autoconnect"`
	Priority      int       `json:"priority"`
	Managed       bool      `json:"managed"`
	LastConnected time.Time `json:"last_connected,omitempty"`
}

// storeData is the on-disk JSON structure.
type storeData struct {
	Version  int               `json:"version"`
	Profiles []ProfileMetadata `json:"profiles"`
}

// ProfileStore manages profile metadata persisted as JSON.
// It provides atomic writes with 0600 permissions.
// Thread-safe for concurrent access.
type ProfileStore struct {
	mu       sync.RWMutex
	path     string
	profiles map[string]*ProfileMetadata
	order    []string // profile IDs in priority order
}

// NewProfileStore creates a ProfileStore backed by the given JSON file path.
func NewProfileStore(path string) *ProfileStore {
	return &ProfileStore{
		path:     path,
		profiles: make(map[string]*ProfileMetadata),
	}
}

// Load reads the store from disk. If the file does not exist, returns an empty store.
func (s *ProfileStore) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // empty store is fine
		}
		return fmt.Errorf("read profile store: %w", err)
	}

	var sd storeData
	if err := json.Unmarshal(data, &sd); err != nil {
		return fmt.Errorf("parse profile store: %w", err)
	}

	s.profiles = make(map[string]*ProfileMetadata)
	s.order = nil
	for i := range sd.Profiles {
		p := sd.Profiles[i]
		s.profiles[p.ID] = &p
		s.order = append(s.order, p.ID)
	}
	return nil
}

// Save writes the store to disk atomically with 0600 permissions.
func (s *ProfileStore) Save() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.saveLocked()
}

func (s *ProfileStore) saveLocked() error {
	sd := storeData{
		Version:  StoreVersion,
		Profiles: make([]ProfileMetadata, 0, len(s.order)),
	}
	for _, id := range s.order {
		if p, ok := s.profiles[id]; ok {
			sd.Profiles = append(sd.Profiles, *p)
		}
	}

	data, err := json.MarshalIndent(sd, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal profile store: %w", err)
	}
	data = append(data, '\n')

	// Atomic write: temp file in same directory + rename
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create store directory: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".networks-*.json")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // cleanup if rename fails

	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("set temp file permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("fsync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}
	return nil
}

// Get returns metadata for the given profile ID.
func (s *ProfileStore) Get(id string) (ProfileMetadata, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.profiles[id]
	if !ok {
		return ProfileMetadata{}, false
	}
	return *p, true
}

// Set adds or updates metadata for a profile.
func (s *ProfileStore) Set(meta ProfileMetadata) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.profiles[meta.ID]; !exists {
		s.order = append(s.order, meta.ID)
	}
	p := meta
	s.profiles[meta.ID] = &p
}

// Delete removes metadata for a profile.
func (s *ProfileStore) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.profiles[id]; !ok {
		return false
	}
	delete(s.profiles, id)
	for i, oid := range s.order {
		if oid == id {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
	return true
}

// List returns all profile metadata sorted by priority (descending) then by order.
func (s *ProfileStore) List() []ProfileMetadata {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]ProfileMetadata, 0, len(s.profiles))
	for _, id := range s.order {
		if p, ok := s.profiles[id]; ok {
			result = append(result, *p)
		}
	}
	// Stable sort by priority descending
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].Priority > result[j].Priority
	})
	return result
}

// ListByPriority returns profile IDs ordered by priority (descending).
// Profiles with autoconnect=false are included but callers may filter.
func (s *ProfileStore) ListByPriority() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	type item struct {
		id       string
		priority int
		idx      int
	}
	items := make([]item, 0, len(s.order))
	for i, id := range s.order {
		if p, ok := s.profiles[id]; ok {
			items = append(items, item{id: id, priority: p.Priority, idx: i})
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].priority > items[j].priority
	})

	result := make([]string, len(items))
	for i, it := range items {
		result[i] = it.id
	}
	return result
}

// Reorder sets a new ordering of profile IDs.
// IDs not in the list are appended in their current order.
func (s *ProfileStore) Reorder(ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	seen := make(map[string]bool)
	newOrder := make([]string, 0, len(s.order))
	for _, id := range ids {
		if _, ok := s.profiles[id]; ok && !seen[id] {
			newOrder = append(newOrder, id)
			seen[id] = true
		}
	}
	for _, id := range s.order {
		if !seen[id] {
			newOrder = append(newOrder, id)
		}
	}
	s.order = newOrder
}

// MoveUp moves the profile with the given ID one position earlier in the order.
func (s *ProfileStore) MoveUp(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, oid := range s.order {
		if oid == id && i > 0 {
			s.order[i], s.order[i-1] = s.order[i-1], s.order[i]
			return true
		}
	}
	return false
}

// MoveDown moves the profile with the given ID one position later in the order.
func (s *ProfileStore) MoveDown(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, oid := range s.order {
		if oid == id && i < len(s.order)-1 {
			s.order[i], s.order[i+1] = s.order[i+1], s.order[i]
			return true
		}
	}
	return false
}

// SetAutoconnect sets the autoconnect flag for a profile.
func (s *ProfileStore) SetAutoconnect(id string, enabled bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.profiles[id]; ok {
		p.Autoconnect = enabled
		return true
	}
	return false
}

// SetPriority sets the priority for a profile.
func (s *ProfileStore) SetPriority(id string, priority int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.profiles[id]; ok {
		p.Priority = priority
		return true
	}
	return false
}

// TouchLastConnected updates the last-connected timestamp for a profile.
func (s *ProfileStore) TouchLastConnected(id string, t time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.profiles[id]; ok {
		p.LastConnected = t
		return true
	}
	return false
}

// MergeFromProfiles synchronizes the store with a list of backend profiles.
// Existing metadata is preserved; new profiles are added with defaults.
// Profiles no longer present are NOT removed (caller decides).
func (s *ProfileStore) MergeFromProfiles(profiles []backend.Profile) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range profiles {
		if _, exists := s.profiles[p.ID]; !exists {
			meta := ProfileMetadata{
				ID:          p.ID,
				SSID:        p.SSID,
				Autoconnect: p.Autoconnect,
				Priority:    p.Priority,
				Managed:     p.Managed,
			}
			s.profiles[p.ID] = &meta
			s.order = append(s.order, p.ID)
		} else {
			// Update SSID in case it changed
			s.profiles[p.ID].SSID = p.SSID
			s.profiles[p.ID].Managed = p.Managed
		}
	}
}

// Count returns the number of profiles in the store.
func (s *ProfileStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.profiles)
}
