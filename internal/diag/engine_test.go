package diag

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// TestEngineDeterministicOrder verifies results are sorted by check ID.
func TestEngineDeterministicOrder(t *testing.T) {
	b := &fakeBackend{
		ifaces:   []backend.InterfaceInfo{{Name: "wlan0", Driver: "iwlwifi"}},
		radio:    backend.RadioOn,
		services: map[string]backend.ServiceState{"wpa_supplicant": backend.ServiceActive, "dhcpcd": backend.ServiceActive},
		status:   backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "x", IPv4: "1.2.3.4"},
	}
	eng := NewEngine(b)
	results := eng.Full(context.Background())
	if len(results) != len(FullChecks()) {
		t.Fatalf("expected %d results, got %d", len(FullChecks()), len(results))
	}
	for i := 1; i < len(results); i++ {
		if results[i-1].ID > results[i].ID {
			t.Errorf("results not sorted: %q before %q", results[i-1].ID, results[i].ID)
		}
	}
}

// TestEngineQuickSubset verifies quick mode runs fewer checks than full.
func TestEngineQuickSubset(t *testing.T) {
	b := &fakeBackend{ifaces: []backend.InterfaceInfo{{Name: "wlan0", Driver: "iwlwifi"}}}
	eng := NewEngine(b)
	quick := eng.Quick(context.Background())
	full := eng.Full(context.Background())
	if len(quick) >= len(full) {
		t.Errorf("quick (%d) should be a strict subset of full (%d)", len(quick), len(full))
	}
	if len(quick) != len(QuickChecks()) {
		t.Errorf("quick returned %d, want %d", len(quick), len(QuickChecks()))
	}
}

// TestEngineBoundedParallelism verifies no more than MaxParallel checks run at
// once.
func TestEngineBoundedParallelism(t *testing.T) {
	var current int32
	var maxSeen int32
	const maxParallel = 2
	block := CheckFunc{IDValue: "blk", TitleValue: "blk", LayerValue: "test", QuickValue: true,
		RunFunc: func(ctx context.Context, b backend.Backend) Result {
			n := atomic.AddInt32(&current, 1)
			for {
				old := atomic.LoadInt32(&maxSeen)
				if n <= old || atomic.CompareAndSwapInt32(&maxSeen, old, n) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
			atomic.AddInt32(&current, -1)
			return Pass("blk", "blk", "test", "ok")
		}}
	checks := []Check{block, block, block, block, block}
	// Give each check a unique ID so results are distinct.
	for i := range checks {
		c := checks[i].(CheckFunc)
		c.IDValue = string(rune('a' + i))
		checks[i] = c
	}
	eng := &Engine{Backend: &fakeBackend{}, MaxParallel: maxParallel, Timeout: 5 * time.Second}
	_ = eng.Run(context.Background(), checks)
	if maxSeen > maxParallel {
		t.Errorf("max concurrent = %d, want <= %d", maxSeen, maxParallel)
	}
}

// TestEngineCancellation verifies a canceled context stops the engine promptly
// and marks unfinished checks as skipped.
func TestEngineCancellation(t *testing.T) {
	started := make(chan struct{})
	slow := CheckFunc{IDValue: "slow", TitleValue: "slow", LayerValue: "test", QuickValue: true,
		RunFunc: func(ctx context.Context, b backend.Backend) Result {
			close(started)
			<-ctx.Done()
			return Skip("slow", "slow", "test", "canceled")
		}}
	eng := &Engine{Backend: &fakeBackend{}, MaxParallel: 1, Timeout: 30 * time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan []Result, 1)
	go func() { done <- eng.Run(ctx, []Check{slow}) }()
	<-started
	cancel()
	select {
	case results := <-done:
		if len(results) != 1 || results[0].Status != StatusSkip {
			t.Errorf("expected skipped result after cancel, got %+v", results)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("engine did not return promptly after cancellation")
	}
}

// TestEngineTimeout verifies the engine timeout bounds total runtime.
func TestEngineTimeout(t *testing.T) {
	slow := CheckFunc{IDValue: "slow", TitleValue: "slow", LayerValue: "test", QuickValue: true,
		RunFunc: func(ctx context.Context, b backend.Backend) Result {
			<-ctx.Done()
			return Skip("slow", "slow", "test", "timeout")
		}}
	eng := &Engine{Backend: &fakeBackend{}, MaxParallel: 1, Timeout: 50 * time.Millisecond}
	start := time.Now()
	results := eng.Run(context.Background(), []Check{slow})
	if time.Since(start) > 2*time.Second {
		t.Fatal("engine timeout did not bound runtime")
	}
	if len(results) != 1 || results[0].Status != StatusSkip {
		t.Errorf("expected skipped result on timeout, got %+v", results)
	}
}
