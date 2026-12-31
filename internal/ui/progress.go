package ui

import (
	"fmt"
	"strings"
	"time"
)

// StageInfo describes one stage in a progress view.
type StageInfo struct {
	Name    string
	Status  string // pending, running, ok, warn, failed, skipped, repaired
	Message string
	Repairs []string
}

// ProgressData carries the state of a long-running operation.
type ProgressData struct {
	Title       string
	Stages      []StageInfo
	Current     int // index of the active stage
	Elapsed     time.Duration
	Cancellable bool
	Message     string
}

// Progress renders a multi-stage operation progress view.
func Progress(s Styles, data ProgressData, width, height int) string {
	t := s.Theme
	var b strings.Builder

	b.WriteString(Heading(s, data.Title) + "\n")
	b.WriteString(DividerLine(s, min(width-2, 60)) + "\n")

	for i, stage := range data.Stages {
		icon := t.StatusIcon(stage.Status)
		style := s.Body
		switch stage.Status {
		case "ok", "repaired":
			style = s.Success
		case "warn":
			style = s.Warning
		case "failed":
			style = s.Error
		case "running":
			style = s.Info
		case "pending", "skipped":
			style = s.Muted
		}

		marker := "  "
		if i == data.Current && stage.Status == "running" {
			marker = "▌ "
			if t.ASCII {
				marker = "> "
			}
		}

		name := PadRight(stage.Name, 16, t.ASCII)
		line := s.Cursor.Render(marker) + style.Render(icon+"  "+name) + " " + s.Body.Render(stage.Message)
		b.WriteString(TruncateANSI(line, width-2, t.ASCII) + "\n")

		for _, repair := range stage.Repairs {
			repairLine := "    [repaired] " + repair
			b.WriteString(s.Warning.Render(Truncate(repairLine, width-2, t.ASCII)) + "\n")
		}
	}

	b.WriteString(DividerLine(s, min(width-2, 60)) + "\n")
	elapsed := fmt.Sprintf("Elapsed %.1fs", data.Elapsed.Seconds())
	if data.Cancellable {
		elapsed += " · Esc cancel"
	}
	if data.Message != "" {
		elapsed += " · " + data.Message
	}
	b.WriteString(s.Muted.Render(Truncate(elapsed, width-2, t.ASCII)))

	lines := strings.Split(b.String(), "\n")
	lines = FitLines(lines, height)
	return strings.Join(lines, "\n")
}

// ProgressBar renders a simple horizontal progress bar.
func ProgressBar(s Styles, fraction float64, width int) string {
	if width <= 2 {
		return ""
	}
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	barWidth := width - 2 // account for brackets
	filled := int(fraction * float64(barWidth))
	if filled > barWidth {
		filled = barWidth
	}
	var b strings.Builder
	b.WriteString("[")
	b.WriteString(s.ProgressFill.Render(strings.Repeat("█", filled)))
	b.WriteString(s.ProgressBar.Render(strings.Repeat("░", barWidth-filled)))
	b.WriteString("]")
	return b.String()
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
