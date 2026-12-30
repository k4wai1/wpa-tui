// Package connect orchestrates verified, reversible Wi-Fi connections.
package connect

import (
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// Stage identifies an explicit connection pipeline stage.
type Stage string

const (
	StagePreflight    Stage = "Preflight"
	StagePrepare      Stage = "Prepare"
	StageAuthenticate Stage = "Authenticate"
	StageAddress      Stage = "Address"
	StageResolve      Stage = "Resolve/Routes"
	StageVerify       Stage = "Verify"
	StageDone         Stage = "Done"

	// StageResolveRoutes is an explicit alias for StageResolve.
	StageResolveRoutes = StageResolve
)

// PipelineStages returns the required execution order. The returned slice is
// independent and may be modified by the caller.
func PipelineStages() []Stage {
	return []Stage{
		StagePreflight,
		StagePrepare,
		StageAuthenticate,
		StageAddress,
		StageResolve,
		StageVerify,
		StageDone,
	}
}

// DefaultStageTimeouts returns the spec 003 timeout budget for each stage.
func DefaultStageTimeouts() map[Stage]time.Duration {
	return map[Stage]time.Duration{
		StagePreflight:    5 * time.Second,
		StagePrepare:      10 * time.Second,
		StageAuthenticate: 20 * time.Second,
		StageAddress:      15 * time.Second,
		StageResolve:      5 * time.Second,
		StageVerify:       5 * time.Second,
		StageDone:         5 * time.Second,
	}
}

func initialStages() []backend.StageState {
	stages := PipelineStages()
	states := make([]backend.StageState, len(stages))
	for i, stage := range stages {
		states[i] = backend.StageState{Name: string(stage), Status: backend.StagePending}
	}
	return states
}
