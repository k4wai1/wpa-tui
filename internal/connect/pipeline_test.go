package connect

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func testOptions() Options {
	timeouts := DefaultStageTimeouts()
	for stage := range timeouts {
		timeouts[stage] = 30 * time.Millisecond
	}
	return Options{Timeouts: timeouts, RollbackTimeout: 30 * time.Millisecond, RemediationBackoff: -1}
}

func requestFor(security backend.Security) backend.ConnectRequest {
	request := backend.ConnectRequest{
		Interface:      "wlan0",
		Network:        backend.Network{SSID: "SyntheticNet", Security: string(security)},
		Credentials:    backend.Credentials{Security: security},
		AutoRepair:     string(RepairOff),
		VerifyInternet: true,
		DNSHost:        "example.invalid",
		HTTPURL:        "http://connectivity.invalid/204",
	}
	switch security {
	case backend.SecurityWEP:
		request.Credentials.Secret = backend.NewSecret("abcde")
	case backend.SecurityEnterprise:
		request.Credentials.Identity = "user@example.invalid"
		request.Credentials.EAPMethod = "PEAP"
		request.Credentials.Secret = backend.NewSecret("enterprise-test-password")
	case backend.SecurityOpen:
	default:
		request.Credentials.Secret = backend.NewSecret("wpa-test-password")
	}
	return request
}

func stageIndex(t *testing.T, result backend.ConnectResult, stage Stage) int {
	t.Helper()
	for i, state := range result.Stages {
		if state.Name == string(stage) {
			return i
		}
	}
	t.Fatalf("stage %s missing from %#v", stage, result.Stages)
	return -1
}

func restoreCount(fake *fakeBackend) int {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return len(fake.restored)
}

func TestPipelineSuccessSecurityMatrix(t *testing.T) {
	securities := []backend.Security{
		backend.SecurityOpen,
		backend.SecurityWPA2,
		backend.SecurityWPA3,
		backend.SecurityMixed,
		backend.SecurityWEP,
		backend.SecurityEnterprise,
	}
	for _, security := range securities {
		t.Run(string(security), func(t *testing.T) {
			fake := newFakeBackend()
			var events []ProgressEvent
			options := testOptions()
			options.OnEvent = func(event ProgressEvent) { events = append(events, event) }
			result := New(fake, options).Run(context.Background(), requestFor(security))
			if !result.Success || result.Status != backend.ConnectionConnected || result.Err != nil {
				t.Fatalf("unexpected result: %+v", result)
			}
			if len(result.Stages) != len(PipelineStages()) {
				t.Fatalf("got %d stages", len(result.Stages))
			}
			for _, stage := range result.Stages {
				if stage.Status != backend.StageOK {
					t.Errorf("stage %s status = %s", stage.Name, stage.Status)
				}
				if stage.StartedAt.IsZero() || stage.FinishedAt.IsZero() {
					t.Errorf("stage %s has incomplete timestamps", stage.Name)
				}
			}
			wantCalls := []string{"Preflight", "Snapshot", "Prepare", "Authenticate", "Address", "Resolve/Routes", "Verify", "Done", "CompletePending"}
			if got := fake.callNames(); !reflect.DeepEqual(got, wantCalls) {
				t.Fatalf("calls = %v, want %v", got, wantCalls)
			}
			var started []Stage
			for _, event := range events {
				if event.Type == EventStageStarted {
					started = append(started, event.Stage)
				}
				if strings.Contains(fmt.Sprintf("%+v", event), "wpa-test-password") || strings.Contains(fmt.Sprintf("%+v", event), "enterprise-test-password") {
					t.Fatalf("event leaked a credential: %+v", event)
				}
			}
			if !reflect.DeepEqual(started, PipelineStages()) {
				t.Fatalf("event order = %v", started)
			}
		})
	}
}

func TestPipelineFailureAtEveryStage(t *testing.T) {
	stages := PipelineStages()
	for _, stage := range stages {
		t.Run(string(stage), func(t *testing.T) {
			fake := newFakeBackend()
			fake.failures[stage] = []error{errors.New("injected " + string(stage))}
			result := New(fake, testOptions()).Run(context.Background(), requestFor(backend.SecurityWPA2))
			if result.Success || result.Err == nil {
				t.Fatalf("expected failure, got %+v", result)
			}
			index := stageIndex(t, result, stage)
			if result.Stages[index].Status != backend.StageFailed {
				t.Fatalf("stage status = %s", result.Stages[index].Status)
			}
			for i := index + 1; i < len(result.Stages); i++ {
				if result.Stages[i].Status != backend.StageSkipped {
					t.Errorf("later stage %s = %s", result.Stages[i].Name, result.Stages[i].Status)
				}
			}
			wantRestores := 1
			if stage == StagePreflight {
				wantRestores = 0 // No mutation occurred before the snapshot.
			}
			if got := restoreCount(fake); got != wantRestores {
				t.Fatalf("restores = %d, want %d", got, wantRestores)
			}
		})
	}
}

func TestPipelineTimeoutAtEveryStage(t *testing.T) {
	for _, stage := range PipelineStages() {
		t.Run(string(stage), func(t *testing.T) {
			fake := newFakeBackend()
			fake.blocks[stage] = true
			result := New(fake, testOptions()).Run(context.Background(), requestFor(backend.SecurityWPA2))
			if result.Err == nil || !errors.Is(result.Err, context.DeadlineExceeded) {
				t.Fatalf("expected deadline error, got %v", result.Err)
			}
			if got := result.Stages[stageIndex(t, result, stage)].Status; got != backend.StageFailed {
				t.Fatalf("stage status = %s", got)
			}
		})
	}
}

func TestPipelineCancellationAtEveryStage(t *testing.T) {
	for _, stage := range PipelineStages() {
		t.Run(string(stage), func(t *testing.T) {
			fake := newFakeBackend()
			ctx, cancel := context.WithCancel(context.Background())
			fake.hooks[stage] = func(context.Context) error {
				cancel()
				return context.Canceled
			}
			result := New(fake, testOptions()).Run(ctx, requestFor(backend.SecurityWPA2))
			if result.Err == nil || !errors.Is(result.Err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", result.Err)
			}
			wantRestores := 1
			if stage == StagePreflight {
				wantRestores = 0
			}
			if got := restoreCount(fake); got != wantRestores {
				t.Fatalf("restores = %d, want %d", got, wantRestores)
			}
		})
	}
}

func TestOperationTimeoutBoundsRetries(t *testing.T) {
	fake := newFakeBackend()
	fake.blocks[StagePrepare] = true
	options := testOptions()
	options.OperationTimeout = 20 * time.Millisecond
	for stage := range options.Timeouts {
		options.Timeouts[stage] = time.Second
	}
	options.RollbackTimeout = 30 * time.Millisecond
	started := time.Now()
	result := New(fake, options).Run(context.Background(), requestFor(backend.SecurityWPA2))
	if !errors.Is(result.Err, context.DeadlineExceeded) {
		t.Fatalf("expected operation deadline, got %v", result.Err)
	}
	if elapsed := time.Since(started); elapsed > 500*time.Millisecond {
		t.Fatalf("operation timeout was not enforced: %s", elapsed)
	}
}

func TestDefaultStageTimeouts(t *testing.T) {
	got := DefaultStageTimeouts()
	want := map[Stage]time.Duration{
		StagePreflight: 5 * time.Second, StagePrepare: 10 * time.Second,
		StageAuthenticate: 20 * time.Second, StageAddress: 15 * time.Second,
		StageResolve: 5 * time.Second, StageVerify: 5 * time.Second,
	}
	for stage, timeout := range want {
		if got[stage] != timeout {
			t.Errorf("%s timeout = %s, want %s", stage, got[stage], timeout)
		}
	}
}
