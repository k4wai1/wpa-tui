package native

import (
	"context"
	"fmt"
	"os"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func (b *Backend) snapshotPaths() []string {
	return []string{b.options.WPAConfig, b.options.DHCPCDConfig, b.options.HostnameFile, b.options.ResolvConf}
}

func (b *Backend) Snapshot(ctx context.Context) (backend.Snapshot, error) {
	snapshot := backend.Snapshot{ID: newSnapshotID(), CreatedAt: b.now(), Files: make(map[string][]byte), Pending: true, State: backend.ConnectionState{Status: backend.ConnectionDisconnected}}
	for _, path := range b.snapshotPaths() {
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err == nil {
			snapshot.Files[path] = data
		} else if !os.IsNotExist(err) {
			return backend.Snapshot{}, fmt.Errorf("snapshot %s: %w", path, err)
		}
	}
	interfaces, err := b.Interfaces(ctx)
	if err == nil && len(interfaces) != 0 {
		state, statusErr := b.Status(ctx, interfaces[0].Name)
		if statusErr == nil {
			snapshot.State = state
		}
	}
	if err := b.state.SaveSnapshot(snapshot); err != nil {
		return backend.Snapshot{}, fmt.Errorf("save pending snapshot: %w", err)
	}
	return snapshot, nil
}

func (b *Backend) PendingSnapshot(ctx context.Context) (backend.Snapshot, bool, error) {
	return b.state.PendingSnapshot()
}

func (b *Backend) RestoreSnapshot(ctx context.Context, snapshot backend.Snapshot) error {
	return b.mutate(ctx, "snapshot", func() error {
		type originalFile struct {
			data   []byte
			exists bool
		}
		originals := make(map[string]originalFile)
		paths := make(map[string]bool)
		for _, path := range b.snapshotPaths() {
			paths[path] = true
		}
		for path := range snapshot.Files {
			if !paths[path] {
				return fmt.Errorf("snapshot contains unsupported path %q", path)
			}
		}
		for path := range paths {
			if path == "" {
				continue
			}
			data, err := os.ReadFile(path)
			originals[path] = originalFile{data: data, exists: err == nil}
			if err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		rollback := func() {
			for path, original := range originals {
				if original.exists {
					_ = b.config.ApplyAtomic(context.Background(), path, original.data, 0, nil)
				} else {
					_ = os.Remove(path)
				}
			}
		}
		for path := range paths {
			if path == "" {
				continue
			}
			data, exists := snapshot.Files[path]
			if !exists {
				if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
					rollback()
					return err
				}
				continue
			}
			var validate ValidateFunc
			switch path {
			case b.options.WPAConfig:
				validate = b.config.ValidateWPA
			case b.options.DHCPCDConfig:
				validate = b.config.ValidateDHCPCD
			}
			if err := b.config.ApplyAtomic(ctx, path, data, 0, validate); err != nil {
				rollback()
				return err
			}
		}
		if err := b.state.ClearPending(snapshot.ID); err != nil {
			rollback()
			return err
		}
		b.addLog("info", "Restored configuration snapshot "+snapshot.ID)
		return nil
	})
}
