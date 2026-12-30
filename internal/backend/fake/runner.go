// Package fake provides deterministic, hermetic implementations of the
// backend runner and Backend contracts.
package fake

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// Response is one scripted command result.
type Response struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Err      error
	Delay    time.Duration
}

// RunnerCall is a recorded invocation. Environment and argv are copied so a
// caller cannot mutate the recording after Run returns.
type RunnerCall struct {
	Argv    []string
	Env     map[string]string
	Timeout time.Duration
	Input   []byte
}

// Runner executes scripts keyed by strings.Join(argv, " "). A script with
// multiple responses returns them in order and repeats the final response;
// this is useful for polling status commands.
type Runner struct {
	mu      sync.Mutex
	Scripts map[string][]Response
	Default Response
	Delays  map[string]time.Duration
	Calls   []RunnerCall
}

func NewRunner() *Runner {
	return &Runner{Scripts: make(map[string][]Response), Delays: make(map[string]time.Duration)}
}

func CommandKey(argv []string) string { return strings.Join(argv, " ") }

// On replaces the script for a command key.
func (r *Runner) On(command string, responses ...Response) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Scripts == nil {
		r.Scripts = make(map[string][]Response)
	}
	r.Scripts[command] = append([]Response(nil), responses...)
}

func (r *Runner) OnArgv(argv []string, responses ...Response) { r.On(CommandKey(argv), responses...) }

// Enqueue appends a response to a command script.
func (r *Runner) Enqueue(command string, response Response) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Scripts == nil {
		r.Scripts = make(map[string][]Response)
	}
	r.Scripts[command] = append(r.Scripts[command], response)
}

func (r *Runner) SetDelay(command string, delay time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Delays == nil {
		r.Delays = make(map[string]time.Duration)
	}
	r.Delays[command] = delay
}

func (r *Runner) Run(ctx context.Context, argv []string, extraEnv map[string]string, timeout time.Duration) (backend.CommandResult, error) {
	return r.run(ctx, argv, nil, extraEnv, timeout)
}

func (r *Runner) RunInput(ctx context.Context, argv []string, input []byte, extraEnv map[string]string, timeout time.Duration) (backend.CommandResult, error) {
	return r.run(ctx, argv, input, extraEnv, timeout)
}

func (r *Runner) run(ctx context.Context, argv []string, input []byte, extraEnv map[string]string, timeout time.Duration) (backend.CommandResult, error) {
	key := CommandKey(argv)
	r.mu.Lock()
	if r.Scripts == nil {
		r.Scripts = make(map[string][]Response)
	}
	call := RunnerCall{Argv: append([]string(nil), argv...), Env: copyEnv(extraEnv), Timeout: timeout, Input: append([]byte(nil), input...)}
	r.Calls = append(r.Calls, call)
	response, ok := r.responseLocked(key, argv)
	defaultResponse := r.Default
	if !ok {
		response = defaultResponse
	}
	delay := response.Delay
	if mapped, ok := r.Delays[key]; ok {
		delay = mapped
	} else if mapped, ok := r.Delays[commandName(argv)]; ok {
		// Command-name delays override the response's own delay just like
		// exact-key delays; an explicit zero is a valid immediate override.
		delay = mapped
	}
	r.mu.Unlock()

	result := backend.CommandResult{Stdout: response.Stdout, Stderr: response.Stderr, ExitCode: response.ExitCode}
	if err := waitDelay(ctx, delay, timeout, &result); err != nil {
		return result, err
	}
	return result, response.Err
}

func (r *Runner) responseLocked(key string, argv []string) (Response, bool) {
	actualKey := key
	script, ok := r.Scripts[actualKey]
	if !ok && len(argv) != 0 {
		actualKey = argv[0]
		script, ok = r.Scripts[actualKey]
	}
	if !ok || len(script) == 0 {
		return Response{}, false
	}
	response := script[0]
	if len(script) > 1 {
		r.Scripts[actualKey] = script[1:]
	}
	return response, true
}

func commandName(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	return argv[0]
}

func copyEnv(input map[string]string) map[string]string {
	if input == nil {
		return nil
	}
	output := make(map[string]string, len(input))
	for key, value := range input {
		output[key] = value
	}
	return output
}

func waitDelay(ctx context.Context, delay, timeout time.Duration, result *backend.CommandResult) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	if timeout > 0 && timeout < delay {
		timeoutTimer := time.NewTimer(timeout)
		defer timeoutTimer.Stop()
		select {
		case <-timeoutTimer.C:
			result.TimedOut = true
			return context.DeadlineExceeded
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return nil
		}
	}
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Runner) RecordedCalls() []RunnerCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	calls := make([]RunnerCall, len(r.Calls))
	for index, call := range r.Calls {
		calls[index] = RunnerCall{Argv: append([]string(nil), call.Argv...), Env: copyEnv(call.Env), Timeout: call.Timeout, Input: append([]byte(nil), call.Input...)}
	}
	return calls
}

var _ backend.Runner = (*Runner)(nil)
var _ nativeInputRunner = (*Runner)(nil)

// nativeInputRunner mirrors the optional native extension without importing
// the native package (and therefore without creating a dependency cycle).
type nativeInputRunner interface {
	RunInput(context.Context, []string, []byte, map[string]string, time.Duration) (backend.CommandResult, error)
}
