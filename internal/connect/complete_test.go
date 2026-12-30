package connect

import (
	"context"
	"errors"
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestPipelineSuccessCompletesPendingOperation(t *testing.T) {
	fake := newFakeBackend()
	result := New(fake, testOptions()).Run(context.Background(), requestFor(backend.SecurityOpen))
	if !result.Success || result.Err != nil {
		t.Fatalf("result = %+v", result)
	}
	if got := countCall(fake, "CompletePending"); got != 1 {
		t.Fatalf("CompletePending calls = %d, want 1", got)
	}
	if got := countCall(fake, "RestoreSnapshot"); got != 0 {
		t.Fatalf("successful connection rolled back: RestoreSnapshot calls = %d", got)
	}
}

func TestPipelineCompletePendingFailureTriggersRollback(t *testing.T) {
	fake := newFakeBackend()
	fake.completeErr = errors.New("could not persist completion marker")
	result := New(fake, testOptions()).Run(context.Background(), requestFor(backend.SecurityOpen))
	if result.Success || result.Err == nil {
		t.Fatalf("pipeline succeeded despite CompletePending failure: %+v", result)
	}
	if got := countCall(fake, "CompletePending"); got != 1 {
		t.Fatalf("CompletePending calls = %d, want 1", got)
	}
	if got := countCall(fake, "RestoreSnapshot"); got != 1 {
		t.Fatalf("RestoreSnapshot calls = %d, want 1 after completion failure", got)
	}
	// The pre-connection state is restored and no pending operation remains.
	if len(fake.restored) != 1 {
		t.Fatalf("restored snapshots = %d, want 1", len(fake.restored))
	}
}
