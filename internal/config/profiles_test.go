package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestProfileStoreLoadNonExistent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "networks.json")
	store := NewProfileStore(path)

	if err := store.Load(); err != nil {
		t.Fatalf("Load non-existent: %v", err)
	}
	if store.Count() != 0 {
		t.Errorf("expected 0 profiles, got %d", store.Count())
	}
}

func TestProfileStoreSaveLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "networks.json")
	store := NewProfileStore(path)

	store.Set(ProfileMetadata{
		ID:          "home",
		SSID:        "HomeNetwork",
		Autoconnect: true,
		Priority:    10,
		Managed:     true,
	})
	store.Set(ProfileMetadata{
		ID:          "office",
		SSID:        "OfficeCorp",
		Autoconnect: true,
		Priority:    5,
		Managed:     true,
	})

	if err := store.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Verify file permissions
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("expected permissions 0600, got %o", perm)
	}

	// Load into a new store
	store2 := NewProfileStore(path)
	if err := store2.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if store2.Count() != 2 {
		t.Errorf("expected 2 profiles, got %d", store2.Count())
	}

	meta, ok := store2.Get("home")
	if !ok {
		t.Fatal("home profile not found")
	}
	if meta.SSID != "HomeNetwork" {
		t.Errorf("expected SSID HomeNetwork, got %q", meta.SSID)
	}
	if meta.Priority != 10 {
		t.Errorf("expected priority 10, got %d", meta.Priority)
	}
	if !meta.Autoconnect {
		t.Error("expected autoconnect=true")
	}
}

func TestProfileStoreLoadSampleFixture(t *testing.T) {
	// Copy fixture to temp dir
	dir := t.TempDir()
	src, err := os.ReadFile("../../testdata/fixtures/networks.json.sample")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	path := filepath.Join(dir, "networks.json")
	if err := os.WriteFile(path, src, 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	store := NewProfileStore(path)
	if err := store.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if store.Count() != 4 {
		t.Errorf("expected 4 profiles, got %d", store.Count())
	}

	meta, ok := store.Get("home-network")
	if !ok {
		t.Fatal("home-network not found")
	}
	if meta.Priority != 10 {
		t.Errorf("expected priority 10, got %d", meta.Priority)
	}
	if meta.LastConnected.IsZero() {
		t.Error("expected LastConnected to be set")
	}
}

func TestProfileStoreDelete(t *testing.T) {
	dir := t.TempDir()
	store := NewProfileStore(filepath.Join(dir, "networks.json"))

	store.Set(ProfileMetadata{ID: "a", SSID: "A"})
	store.Set(ProfileMetadata{ID: "b", SSID: "B"})

	if !store.Delete("a") {
		t.Error("Delete should return true")
	}
	if store.Count() != 1 {
		t.Errorf("expected 1 profile, got %d", store.Count())
	}
	if store.Delete("nonexistent") {
		t.Error("Delete should return false for non-existent")
	}
}

func TestProfileStoreListByPriority(t *testing.T) {
	dir := t.TempDir()
	store := NewProfileStore(filepath.Join(dir, "networks.json"))

	store.Set(ProfileMetadata{ID: "low", Priority: 1})
	store.Set(ProfileMetadata{ID: "high", Priority: 100})
	store.Set(ProfileMetadata{ID: "mid", Priority: 50})

	ids := store.ListByPriority()
	if len(ids) != 3 {
		t.Fatalf("expected 3 IDs, got %d", len(ids))
	}
	if ids[0] != "high" {
		t.Errorf("expected high first, got %q", ids[0])
	}
	if ids[1] != "mid" {
		t.Errorf("expected mid second, got %q", ids[1])
	}
	if ids[2] != "low" {
		t.Errorf("expected low third, got %q", ids[2])
	}
}

func TestProfileStoreReorder(t *testing.T) {
	dir := t.TempDir()
	store := NewProfileStore(filepath.Join(dir, "networks.json"))

	store.Set(ProfileMetadata{ID: "a"})
	store.Set(ProfileMetadata{ID: "b"})
	store.Set(ProfileMetadata{ID: "c"})

	store.Reorder([]string{"c", "a"})
	list := store.List()
	// After reorder, c should be first in insertion order
	// (List sorts by priority, but all have priority 0, so stable sort preserves order)
	if list[0].ID != "c" {
		t.Errorf("expected c first, got %q", list[0].ID)
	}
}

func TestProfileStoreMoveUpDown(t *testing.T) {
	dir := t.TempDir()
	store := NewProfileStore(filepath.Join(dir, "networks.json"))

	store.Set(ProfileMetadata{ID: "a", Priority: 0})
	store.Set(ProfileMetadata{ID: "b", Priority: 0})
	store.Set(ProfileMetadata{ID: "c", Priority: 0})

	// Move c up
	if !store.MoveUp("c") {
		t.Error("MoveUp should return true")
	}
	// Move a down
	if !store.MoveDown("a") {
		t.Error("MoveDown should return true")
	}

	// MoveUp on first element should fail
	store2 := NewProfileStore(filepath.Join(dir, "test2.json"))
	store2.Set(ProfileMetadata{ID: "only"})
	if store2.MoveUp("only") {
		t.Error("MoveUp on single element should return false")
	}
	if store2.MoveDown("only") {
		t.Error("MoveDown on single element should return false")
	}
}

func TestProfileStoreSetAutoconnect(t *testing.T) {
	dir := t.TempDir()
	store := NewProfileStore(filepath.Join(dir, "networks.json"))

	store.Set(ProfileMetadata{ID: "a", Autoconnect: true})
	if !store.SetAutoconnect("a", false) {
		t.Error("SetAutoconnect should return true")
	}
	meta, _ := store.Get("a")
	if meta.Autoconnect {
		t.Error("autoconnect should be false")
	}
	if store.SetAutoconnect("nonexistent", true) {
		t.Error("SetAutoconnect should return false for non-existent")
	}
}

func TestProfileStoreSetPriority(t *testing.T) {
	dir := t.TempDir()
	store := NewProfileStore(filepath.Join(dir, "networks.json"))

	store.Set(ProfileMetadata{ID: "a", Priority: 0})
	if !store.SetPriority("a", 42) {
		t.Error("SetPriority should return true")
	}
	meta, _ := store.Get("a")
	if meta.Priority != 42 {
		t.Errorf("expected priority 42, got %d", meta.Priority)
	}
}

func TestProfileStoreTouchLastConnected(t *testing.T) {
	dir := t.TempDir()
	store := NewProfileStore(filepath.Join(dir, "networks.json"))

	store.Set(ProfileMetadata{ID: "a"})
	now := time.Now().UTC().Truncate(time.Second)
	if !store.TouchLastConnected("a", now) {
		t.Error("TouchLastConnected should return true")
	}
	meta, _ := store.Get("a")
	if !meta.LastConnected.Equal(now) {
		t.Errorf("expected LastConnected %v, got %v", now, meta.LastConnected)
	}
}

func TestProfileStoreMergeFromProfiles(t *testing.T) {
	dir := t.TempDir()
	store := NewProfileStore(filepath.Join(dir, "networks.json"))

	// Existing metadata
	store.Set(ProfileMetadata{ID: "existing", SSID: "OldSSID", Priority: 5})

	profiles := []backend.Profile{
		{ID: "existing", SSID: "NewSSID", Managed: true},
		{ID: "new-one", SSID: "NewNetwork", Managed: true, Priority: 10},
	}
	store.MergeFromProfiles(profiles)

	if store.Count() != 2 {
		t.Errorf("expected 2 profiles, got %d", store.Count())
	}

	// Existing should have updated SSID but preserved priority
	meta, _ := store.Get("existing")
	if meta.SSID != "NewSSID" {
		t.Errorf("expected updated SSID, got %q", meta.SSID)
	}
	if meta.Priority != 5 {
		t.Errorf("expected preserved priority 5, got %d", meta.Priority)
	}

	// New profile should be added
	meta, ok := store.Get("new-one")
	if !ok {
		t.Fatal("new-one not found")
	}
	if meta.Priority != 10 {
		t.Errorf("expected priority 10, got %d", meta.Priority)
	}
}

func TestProfileStoreAtomicWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "subdir", "networks.json")
	store := NewProfileStore(path)

	store.Set(ProfileMetadata{ID: "test", SSID: "Test"})
	if err := store.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Verify the file exists and is valid JSON
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var sd storeData
	if err := json.Unmarshal(data, &sd); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if sd.Version != StoreVersion {
		t.Errorf("expected version %d, got %d", StoreVersion, sd.Version)
	}

	// Verify no temp files left behind
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if len(e.Name()) > 0 && e.Name()[0] == '.' {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}

func TestProfileStoreNoSecretsInJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "networks.json")
	store := NewProfileStore(path)

	// ProfileMetadata should not have any secret fields
	store.Set(ProfileMetadata{
		ID:          "test",
		SSID:        "TestNet",
		Autoconnect: true,
		Priority:    5,
		Managed:     true,
	})
	if err := store.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	jsonStr := string(data)
	// Check that no common secret field names appear
	for _, forbidden := range []string{"password", "psk", "secret", "wep_key", "private_key"} {
		if containsIgnoreCase(jsonStr, forbidden) {
			t.Errorf("JSON contains forbidden field %q: %s", forbidden, jsonStr)
		}
	}
}

func containsIgnoreCase(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) &&
		(s[:len(substr)] == substr || s[len(s)-len(substr):] == substr ||
			containsMiddle(s, substr)))
}

func containsMiddle(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func TestProfileStoreConcurrentAccess(t *testing.T) {
	dir := t.TempDir()
	store := NewProfileStore(filepath.Join(dir, "networks.json"))

	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func(n int) {
			id := string(rune('a' + n))
			store.Set(ProfileMetadata{ID: id, SSID: id})
			store.Get(id)
			store.List()
			done <- true
		}(i)
	}
	for i := 0; i < 10; i++ {
		<-done
	}
	if store.Count() != 10 {
		t.Errorf("expected 10 profiles, got %d", store.Count())
	}
}
