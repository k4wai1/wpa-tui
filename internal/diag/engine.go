package diag

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// DefaultEngineLimits bound parallelism and total diagnostic time.
const (
	DefaultMaxParallel = 4
	DefaultTimeout     = 5 * time.Second
)

// Engine runs independent read-only checks with bounded parallelism, a total
// timeout and context cancellation. It never mutates system state.
type Engine struct {
	Backend     backend.Backend
	MaxParallel int
	Timeout     time.Duration
}

// NewEngine returns an Engine with default limits.
func NewEngine(b backend.Backend) *Engine {
	return &Engine{Backend: b, MaxParallel: DefaultMaxParallel, Timeout: DefaultTimeout}
}

// Quick runs the fast assistant check set.
func (e *Engine) Quick(ctx context.Context) []Result {
	return e.Run(ctx, QuickChecks())
}

// Full runs the complete Diagnostics check set.
func (e *Engine) Full(ctx context.Context) []Result {
	return e.Run(ctx, FullChecks())
}

// Run executes checks with bounded parallelism and returns results sorted by
// check ID for deterministic output. If ctx is canceled or the engine timeout
// expires, checks that did not finish are reported as skipped.
func (e *Engine) Run(ctx context.Context, checks []Check) []Result {
	if len(checks) == 0 {
		return nil
	}
	maxParallel := e.MaxParallel
	if maxParallel < 1 {
		maxParallel = 1
	}
	timeout := e.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	type indexed struct {
		idx    int
		result Result
	}
	results := make(chan indexed, len(checks))
	sem := make(chan struct{}, maxParallel)
	var wg sync.WaitGroup

	for i, c := range checks {
		wg.Add(1)
		go func(idx int, check Check) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-runCtx.Done():
				results <- indexed{idx: idx, result: Skip(check.ID(), check.Title(), check.Layer(), "Check canceled before it could start.")}
				return
			}
			res := check.Run(runCtx, e.Backend)
			if runCtx.Err() != nil && res.Status != StatusSkip {
				res = Skip(check.ID(), check.Title(), check.Layer(), "Check canceled: "+runCtx.Err().Error())
			}
			results <- indexed{idx: idx, result: res}
		}(i, c)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	ordered := make([]Result, len(checks))
	filled := make([]bool, len(checks))
	for item := range results {
		ordered[item.idx] = item.result
		filled[item.idx] = true
	}
	for i, c := range checks {
		if !filled[i] {
			ordered[i] = Skip(c.ID(), c.Title(), c.Layer(), "Check did not return a result.")
		}
	}
	sort.SliceStable(ordered, func(a, b int) bool { return ordered[a].ID < ordered[b].ID })
	return ordered
}
