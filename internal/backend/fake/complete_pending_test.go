package fake

import (
	"context"
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestFakeCompletePendingClearsPendingSnapshot(t *testing.T) {
	b := New()
	snapshot := backend.Snapshot{ID: "op-1", Pending: true, Files: map[string][]byte{"/fake/config": []byte("original")}}
	b.PendingValue = &snapshot
	if _, ok, _ := b.PendingSnapshot(context.Background()); !ok {
		t.Fatal("pending snapshot was not set")
	}
	if err := b.CompletePending(context.Background(), "op-1"); err != nil {
		t.Fatalf("CompletePending: %v", err)
	}
	if _, ok, err := b.PendingSnapshot(context.Background()); err != nil || ok {
		t.Fatalf("pending snapshot after completion: ok=%v err=%v", ok, err)
	}
	if err := b.CompletePending(context.Background(), "op-1"); err != nil {
		t.Fatalf("idempotent CompletePending: %v", err)
	}
}
