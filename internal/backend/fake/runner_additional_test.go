package fake

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestFakeRunnerScriptPrecedenceFallbackEnqueueAndDefault(t *testing.T) {
	r := NewRunner()
	r.Default = Response{Stdout: "default", ExitCode: 4}
	r.On("tool", Response{Stdout: "name"})
	r.On("tool exact", Response{Stdout: "first"}, Response{Stdout: "last"})
	r.Enqueue("tool exact", Response{Stdout: "enqueued"})

	for index, want := range []string{"first", "last", "enqueued", "enqueued"} {
		result, err := r.Run(context.Background(), []string{"tool", "exact"}, nil, 0)
		if err != nil || result.Stdout != want {
			t.Fatalf("exact call %d = %+v, %v; want %q", index, result, err, want)
		}
	}
	result, err := r.Run(context.Background(), []string{"tool", "other"}, nil, 0)
	if err != nil || result.Stdout != "name" {
		t.Fatalf("command-name fallback = %+v, %v", result, err)
	}
	result, err = r.Run(context.Background(), []string{"missing"}, nil, 0)
	if err != nil || result.Stdout != "default" || result.ExitCode != 4 {
		t.Fatalf("default = %+v, %v", result, err)
	}
	result, err = r.Run(context.Background(), nil, nil, 0)
	if err != nil || result.Stdout != "default" {
		t.Fatalf("empty argv default = %+v, %v", result, err)
	}
}

func TestFakeRunnerDelayOverridesAndImmediateCompletion(t *testing.T) {
	r := NewRunner()
	r.On("tool exact", Response{Stdout: "exact", Delay: time.Second})
	r.On("tool", Response{Stdout: "name"})
	r.SetDelay("tool exact", 30*time.Millisecond)
	r.SetDelay("tool", 40*time.Millisecond)
	started := time.Now()
	result, err := r.Run(context.Background(), []string{"tool", "exact"}, nil, time.Second)
	if err != nil || result.Stdout != "exact" || time.Since(started) > 500*time.Millisecond {
		t.Fatalf("exact delay override = %+v, %v after %s", result, err, time.Since(started))
	}
	started = time.Now()
	result, err = r.Run(context.Background(), []string{"tool", "other"}, nil, time.Second)
	if err != nil || result.Stdout != "name" || time.Since(started) > 500*time.Millisecond {
		t.Fatalf("name delay override = %+v, %v after %s", result, err, time.Since(started))
	}

	// An immediate scripted response does not spuriously time out merely because
	// the caller supplied a short timeout.
	r.On("immediate", Response{Stdout: "now"})
	result, err = r.Run(context.Background(), []string{"immediate"}, nil, time.Nanosecond)
	if err != nil || result.Stdout != "now" || result.TimedOut {
		t.Fatalf("immediate response = %+v, %v", result, err)
	}
}

func TestFakeRunnerCancellationTimeoutAndNilContext(t *testing.T) {
	r := NewRunner()
	r.On("slow", Response{Stdout: "late", Delay: 200 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(10*time.Millisecond, cancel)
	started := time.Now()
	result, err := r.Run(ctx, []string{"slow"}, nil, time.Second)
	if !errors.Is(err, context.Canceled) || result.TimedOut || time.Since(started) > 150*time.Millisecond {
		t.Fatalf("cancellation = %+v, %v after %s", result, err, time.Since(started))
	}
	result, err = r.Run(context.Background(), []string{"slow"}, nil, 10*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) || !result.TimedOut {
		t.Fatalf("timeout = %+v, %v", result, err)
	}
	canceled, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	r.On("immediate", Response{Stdout: "must not run"})
	if _, err := r.Run(canceled, []string{"immediate"}, nil, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-canceled immediate call = %v", err)
	}
	r.On("nil", Response{Stdout: "ok"})
	if result, err := r.Run(nil, []string{"nil"}, nil, 0); err != nil || result.Stdout != "ok" {
		t.Fatalf("nil context = %+v, %v", result, err)
	}
}

func TestFakeRunnerRecordedCallsAreDeepCopies(t *testing.T) {
	r := NewRunner()
	r.On("tool", Response{Stdout: "OK"})
	argv := []string{"tool", "original"}
	env := map[string]string{"KEY": "original"}
	input := []byte("original input")
	if _, err := r.RunInput(context.Background(), argv, input, env, 23*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	argv[1] = "caller change"
	env["KEY"] = "caller change"
	input[0] = 'X'
	calls := r.RecordedCalls()
	if len(calls) != 1 || calls[0].Argv[1] != "original" || calls[0].Env["KEY"] != "original" || string(calls[0].Input) != "original input" || calls[0].Timeout != 23*time.Millisecond {
		t.Fatalf("call was not copied on input: %+v", calls)
	}
	calls[0].Argv[1] = "recorded change"
	calls[0].Env["KEY"] = "recorded change"
	calls[0].Input[0] = 'Y'
	fresh := r.RecordedCalls()
	if fresh[0].Argv[1] != "original" || fresh[0].Env["KEY"] != "original" || string(fresh[0].Input) != "original input" {
		t.Fatalf("RecordedCalls exposed internals: %+v", fresh)
	}
	if !reflect.DeepEqual(fresh[0].Argv, []string{"tool", "original"}) {
		t.Fatalf("argv = %q", fresh[0].Argv)
	}
}

func TestFakeRunnerConcurrentScriptsAndRecordings(t *testing.T) {
	r := NewRunner()
	r.On("tool", Response{Stdout: "one"}, Response{Stdout: "two"})
	const goroutines = 20
	var wait sync.WaitGroup
	wait.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wait.Done()
			if _, err := r.Run(context.Background(), []string{"tool"}, nil, time.Second); err != nil {
				t.Errorf("Run: %v", err)
			}
		}()
	}
	wait.Wait()
	if calls := r.RecordedCalls(); len(calls) != goroutines {
		t.Fatalf("recorded %d calls, want %d", len(calls), goroutines)
	}
}
