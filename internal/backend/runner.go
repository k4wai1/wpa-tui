package backend

import (
	"context"
	"time"
)

type CommandResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
	TimedOut bool
	Duration time.Duration
}

// Runner executes an explicit argv. Implementations must never invoke a shell.
type Runner interface {
	Run(ctx context.Context, argv []string, extraEnv map[string]string, timeout time.Duration) (CommandResult, error)
}

type RunnerFunc func(context.Context, []string, map[string]string, time.Duration) (CommandResult, error)

func (f RunnerFunc) Run(ctx context.Context, argv []string, env map[string]string, timeout time.Duration) (CommandResult, error) {
	return f(ctx, argv, env, timeout)
}

type ReleaseFunc func() error

type Locker interface {
	Acquire(ctx context.Context, name string) (ReleaseFunc, error)
}
