package connect

import (
	"context"
	"errors"
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestRollbackRestoresPreviousConnection(t *testing.T) {
	fake := newFakeBackend()
	fake.state = backend.ConnectionState{
		Status: backend.ConnectionConnected,
		SSID:   "PreviousNet", IPv4: "198.51.100.20", Gateway: "198.51.100.1",
		DNS: []string{"198.51.100.1"},
	}
	fake.failures[StageAddress] = []error{errors.New("DHCP failed")}
	result := New(fake, testOptions()).Run(context.Background(), requestFor(backend.SecurityWPA2))
	if result.Err == nil {
		t.Fatal("expected operation failure")
	}
	if result.Status != backend.ConnectionConnected {
		t.Fatalf("status = %s, want restored connected status", result.Status)
	}
	if restoreCount(fake) != 1 {
		t.Fatalf("restores = %d", restoreCount(fake))
	}
	fake.mu.Lock()
	restored := fake.restored[0]
	state := fake.state
	fake.mu.Unlock()
	if restored.State.SSID != "PreviousNet" || state.SSID != "PreviousNet" || state.IPv4 != "198.51.100.20" {
		t.Fatalf("previous state was not restored: snapshot=%+v state=%+v", restored.State, state)
	}
}

func TestRollbackUsesIndependentCancelContext(t *testing.T) {
	fake := newFakeBackend()
	ctx, cancel := context.WithCancel(context.Background())
	fake.hooks[StageAddress] = func(context.Context) error {
		cancel()
		return context.Canceled
	}
	result := New(fake, testOptions()).Run(ctx, requestFor(backend.SecurityWPA2))
	if !errors.Is(result.Err, context.Canceled) {
		t.Fatalf("error = %v", result.Err)
	}
	if restoreCount(fake) != 1 {
		t.Fatal("canceled operation did not roll back")
	}
	var rollbackErr *RollbackError
	if errors.As(result.Err, &rollbackErr) {
		t.Fatalf("rollback used canceled context: %v", rollbackErr.Rollback)
	}
}

func TestRollbackVerificationFailureIsReported(t *testing.T) {
	fake := newFakeBackend()
	fake.state = backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "PreviousNet"}
	wrong := backend.ConnectionState{Status: backend.ConnectionDisconnected}
	fake.restoreState = &wrong
	fake.failures[StageResolve] = []error{errors.New("route failed")}
	result := New(fake, testOptions()).Run(context.Background(), requestFor(backend.SecurityWPA2))
	var rollbackErr *RollbackError
	if !errors.As(result.Err, &rollbackErr) {
		t.Fatalf("expected RollbackError, got %T %v", result.Err, result.Err)
	}
	if rollbackErr.Operation == nil || rollbackErr.Rollback == nil {
		t.Fatalf("incomplete rollback error: %+v", rollbackErr)
	}
}

func TestRestoreFailureIsReported(t *testing.T) {
	fake := newFakeBackend()
	fake.restoreErr = errors.New("restore rejected")
	fake.failures[StagePrepare] = []error{errors.New("prepare failed")}
	result := New(fake, testOptions()).Run(context.Background(), requestFor(backend.SecurityWPA2))
	var rollbackErr *RollbackError
	if !errors.As(result.Err, &rollbackErr) {
		t.Fatalf("expected RollbackError, got %v", result.Err)
	}
	if !errors.Is(result.Err, fake.restoreErr) {
		t.Fatalf("restore cause is not unwrappable: %v", result.Err)
	}
}
