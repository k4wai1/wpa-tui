package diag

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestInspectPendingNone(t *testing.T) {
	b := &fakeBackend{hasPending: false}
	info, err := InspectPending(context.Background(), b)
	if err != nil {
		t.Fatalf("InspectPending: %v", err)
	}
	if info.Pending {
		t.Errorf("expected no pending snapshot")
	}
}

func TestInspectPendingSummarizesWithoutContents(t *testing.T) {
	b := &fakeBackend{
		hasPending: true,
		pendingSnap: backend.Snapshot{
			ID:        "op-123",
			CreatedAt: time.Date(2026, 12, 30, 1, 0, 0, 0, time.UTC),
			Files: map[string][]byte{
				"/etc/wpa_supplicant.conf": []byte("psk=secret"),
				"/etc/dhcpcd.conf":         []byte("interface wlan0"),
			},
			Pending: true,
		},
	}
	info, err := InspectPending(context.Background(), b)
	if err != nil {
		t.Fatalf("InspectPending: %v", err)
	}
	if !info.Pending || info.ID != "op-123" {
		t.Errorf("unexpected info: %+v", info)
	}
	if len(info.Files) != 2 {
		t.Errorf("expected 2 file paths, got %d", len(info.Files))
	}
	// Files are sorted and contain paths only, never contents.
	if info.Files[0] != "/etc/dhcpcd.conf" || info.Files[1] != "/etc/wpa_supplicant.conf" {
		t.Errorf("files not sorted: %v", info.Files)
	}
	for _, f := range info.Files {
		if f == "psk=secret" {
			t.Errorf("file contents leaked into summary")
		}
	}
}

func TestRestorePendingNone(t *testing.T) {
	b := &fakeBackend{hasPending: false}
	restored, err := RestorePending(context.Background(), b)
	if err != nil {
		t.Fatalf("RestorePending: %v", err)
	}
	if restored {
		t.Errorf("nothing pending; restored should be false")
	}
	if len(b.restored) != 0 {
		t.Errorf("RestoreSnapshot should not be called when nothing is pending")
	}
}

func TestRestorePendingRestores(t *testing.T) {
	snap := backend.Snapshot{ID: "op-9", Pending: true, Files: map[string][]byte{"/etc/x": []byte("y")}}
	b := &fakeBackend{hasPending: true, pendingSnap: snap}
	restored, err := RestorePending(context.Background(), b)
	if err != nil {
		t.Fatalf("RestorePending: %v", err)
	}
	if !restored {
		t.Errorf("expected restored=true")
	}
	if len(b.restored) != 1 || b.restored[0].ID != "op-9" {
		t.Errorf("expected the pending snapshot to be restored, got %+v", b.restored)
	}
}

func TestSnapshotErrorsPropagate(t *testing.T) {
	b := &fakeBackend{pendingErr: errors.New("read failed")}
	if _, err := InspectPending(context.Background(), b); err == nil {
		t.Errorf("expected pending error to propagate")
	}
	if _, err := RestorePending(context.Background(), b); err == nil {
		t.Errorf("expected pending error to propagate")
	}

	b2 := &fakeBackend{hasPending: true, pendingSnap: backend.Snapshot{ID: "x"}, restoreErr: errors.New("restore failed")}
	if _, err := RestorePending(context.Background(), b2); err == nil {
		t.Errorf("expected restore error to propagate")
	}
}
