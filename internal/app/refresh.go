package app

import (
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/backend"
)

// AutoScanMsg is a generation-checked request for the next automatic scan.
// Stale ticks are ignored after focus, radio, modal, or connection changes.
type AutoScanMsg struct {
	Generation uint64
}

// AutoRefreshMsg is kept as a descriptive alias for integrations that use the
// spec 002 terminology.
type AutoRefreshMsg = AutoScanMsg

func (m Model) scanRefreshInterval() time.Duration {
	seconds := m.Config.ScanIntervalSeconds
	if seconds == 0 {
		seconds = 10
	}
	if seconds < 5 {
		seconds = 5
	}
	if seconds > 60 {
		seconds = 60
	}
	return time.Duration(seconds) * time.Second
}

func (m Model) autoScanEligible() bool {
	if m.Section != SectionNetworks || m.Radio != backend.RadioOn || m.Modal.Kind != ModalNone || m.Overlay != nil || m.Interface == "" || m.Backend == nil {
		return false
	}
	if !m.Backend.Capabilities().Scan {
		return false
	}
	if op, active := m.Coordinator.Current(); active && op.Kind != "scan" {
		return false
	}
	return true
}

// resetAutoScan invalidates every outstanding tick. A new tick is created only
// when all spec 002 FR-007 conditions hold, so resuming always waits a full
// configured interval rather than firing immediately.
func (m *Model) resetAutoScan() tea.Cmd {
	m.autoScanGeneration++
	m.autoScanInterval = m.scanRefreshInterval()
	if !m.autoScanEligible() {
		return nil
	}
	generation := m.autoScanGeneration
	interval := m.autoScanInterval
	return m.scheduleTick(interval, func(time.Time) tea.Msg {
		return AutoScanMsg{Generation: generation}
	})
}

func (m Model) scheduleTick(interval time.Duration, callback func(time.Time) tea.Msg) tea.Cmd {
	if m.tick != nil {
		return m.tick(interval, callback)
	}
	return tea.Tick(interval, callback)
}

func (m Model) updateAutoScan(msg AutoScanMsg) (tea.Model, tea.Cmd) {
	if msg.Generation != m.autoScanGeneration || !m.autoScanEligible() {
		return m, nil
	}
	if op, active := m.Coordinator.Current(); active && op.Kind == "scan" {
		// The successor is still scheduled by Update. Never overlap scans or
		// warn merely because a slow scan crossed the refresh interval.
		return m, nil
	}
	cmd, err := m.StartScan()
	if err != nil {
		return m, m.Notify(ToastWarning, "Automatic scan could not start: "+err.Error())
	}
	return m, cmd
}

// Update wraps the root message loop with automatic-refresh lifecycle
// handling. Eligibility transitions invalidate old timers; accepting a tick
// schedules exactly one successor, including while that scan is in flight.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	wasEligible := m.autoScanEligible()
	tick, isTick := msg.(AutoScanMsg)
	currentTick := isTick && tick.Generation == m.autoScanGeneration && wasEligible
	updated, cmd := m.updateMessage(msg)
	next, ok := updated.(Model)
	if !ok {
		return updated, cmd
	}
	eligible := next.autoScanEligible()
	intervalChanged := eligible && next.autoScanInterval != next.scanRefreshInterval()
	if wasEligible != eligible || currentTick || intervalChanged {
		cmd = tea.Batch(cmd, next.resetAutoScan())
	}
	return next, cmd
}
