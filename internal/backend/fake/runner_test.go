package fake

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestRunnerScriptsErrorsAndCalls(t *testing.T) {
	r := NewRunner()
	r.On("tool status", Response{Stdout: "starting"}, Response{Stdout: "ready", Stderr: "warning"}, Response{Stdout: "ready"})
	r.On("tool fail", Response{ExitCode: 7, Stderr: "bad"})
	sentinel := errors.New("script error")
	r.On("tool error", Response{Err: sentinel})

	for index, want := range []string{"starting", "ready", "ready", "ready"} {
		result, err := r.Run(context.Background(), []string{"tool", "status"}, map[string]string{"A": "B"}, time.Second)
		if err != nil || result.Stdout != want {
			t.Fatalf("call %d = %q, %v; want %q", index, result.Stdout, err, want)
		}
	}
	result, err := r.Run(context.Background(), []string{"tool", "fail"}, nil, time.Second)
	if err != nil || result.ExitCode != 7 || result.Stderr != "bad" {
		t.Fatalf("failure result = %+v, %v", result, err)
	}
	if _, err := r.Run(context.Background(), []string{"tool", "error"}, nil, time.Second); !errors.Is(err, sentinel) {
		t.Fatalf("script error = %v", err)
	}
	calls := r.RecordedCalls()
	if len(calls) != 6 || !reflect.DeepEqual(calls[0].Argv, []string{"tool", "status"}) || calls[0].Env["A"] != "B" {
		t.Fatalf("recorded calls = %+v", calls)
	}
	calls[0].Argv[0] = "changed"
	if r.RecordedCalls()[0].Argv[0] != "tool" {
		t.Fatal("RecordedCalls exposed internal argv")
	}
}

func TestRunnerDelayTimeoutAndCancellation(t *testing.T) {
	r := NewRunner()
	r.On("slow", Response{Stdout: "late", Delay: 200 * time.Millisecond})
	start := time.Now()
	result, err := r.Run(context.Background(), []string{"slow"}, nil, 10*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) || !result.TimedOut || time.Since(start) > 100*time.Millisecond {
		t.Fatalf("timeout = %+v, %v after %s", result, err, time.Since(start))
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.Run(ctx, []string{"slow"}, nil, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v", err)
	}
}

func TestRunnerInputIsNotAddedToArgv(t *testing.T) {
	r := NewRunner()
	r.On("tool", Response{Stdout: "OK"})
	if _, err := r.RunInput(context.Background(), []string{"tool"}, []byte("input\n"), nil, time.Second); err != nil {
		t.Fatal(err)
	}
	call := r.RecordedCalls()[0]
	if len(call.Argv) != 1 || string(call.Input) != "input\n" {
		t.Fatalf("call = %+v", call)
	}
}
