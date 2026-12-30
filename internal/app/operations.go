package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type GlobalState string

const (
	StateIdle         GlobalState = "idle"
	StateScanning     GlobalState = "scanning"
	StateConnecting   GlobalState = "connecting"
	StateOperating    GlobalState = "operating"
	StateConnected    GlobalState = "connected"
	StateDisconnected GlobalState = "disconnected"
	StateError        GlobalState = "error"
	StateReadOnly     GlobalState = "read-only"
)

var ErrOperationActive = errors.New("another operation is already running")

type Operation struct {
	ID        uint64
	Kind      string
	State     GlobalState
	Stage     string
	Substate  string
	Message   string
	Progress  float64
	StartedAt time.Time
	cancel    context.CancelFunc
}

type Coordinator struct {
	mu      sync.Mutex
	nextID  uint64
	current *Operation
}

func (c *Coordinator) Current() (Operation, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current == nil {
		return Operation{}, false
	}
	return *c.current, true
}

func (c *Coordinator) Start(parent context.Context, kind string, state GlobalState) (context.Context, Operation, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current != nil {
		return nil, Operation{}, ErrOperationActive
	}
	ctx, cancel := context.WithCancel(parent)
	c.nextID++
	op := &Operation{ID: c.nextID, Kind: kind, State: state, StartedAt: time.Now(), cancel: cancel}
	c.current = op
	return ctx, *op, nil
}

func (c *Coordinator) Update(id uint64, stage, substate, message string, progress float64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current == nil || c.current.ID != id {
		return false
	}
	c.current.Stage = stage
	c.current.Substate = substate
	c.current.Message = message
	c.current.Progress = progress
	return true
}

func (c *Coordinator) Cancel(id uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current == nil || id != 0 && c.current.ID != id {
		return false
	}
	c.current.cancel()
	return true
}

func (c *Coordinator) Finish(id uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current == nil || c.current.ID != id {
		return false
	}
	c.current.cancel()
	c.current = nil
	return true
}

func (o Operation) Elapsed(now time.Time) time.Duration {
	if o.StartedAt.IsZero() {
		return 0
	}
	return now.Sub(o.StartedAt).Round(100 * time.Millisecond)
}

func (o Operation) String() string {
	return fmt.Sprintf("%s: %s", o.Kind, o.Message)
}
