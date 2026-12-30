package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// HeaderData carries the information shown in the persistent status header.
type HeaderData struct {
	Backend     string
	Interface   string
	Radio       string
	ConnStatus  string
	SSID        string
	IPv4        string
	SignalDBM   int
	SignalKnown bool
	ReadOnly    bool
	GlobalState string
	Now         time.Time
}

// Header renders the two-line persistent status header.
func Header(s Styles, data HeaderData, width int) string {
	t := s.Theme

	// Line 1: backend · interface · radio ... [root|read-only] [clock]
	left := fmt.Sprintf("wpa-tui · %s · %s · Wi-Fi: %s",
		data.Backend, data.Interface, t.RadioLabel(data.Radio))

	rightParts := []string{}
	if data.ReadOnly {
		rightParts = append(rightParts, "[read-only]")
	} else {
		rightParts = append(rightParts, "[root]")
	}
	if !data.Now.IsZero() {
		rightParts = append(rightParts, "["+data.Now.Format("15:04")+"]")
	}
	right := strings.Join(rightParts, " ")

	line1 := joinLeftRight(left, right, width, t.ASCII)

	// Line 2: connection status · IP · signal
	connLabel := t.ConnectionLabel(data.ConnStatus, data.SSID)
	var line2Parts []string
	line2Parts = append(line2Parts, connLabel)
	if data.IPv4 != "" {
		line2Parts = append(line2Parts, data.IPv4)
	}
	if data.SignalKnown && data.ConnStatus == "connected" {
		pct := signalPercent(data.SignalDBM)
		line2Parts = append(line2Parts, t.SignalBars(pct, true)+" "+fmt.Sprintf("%d%%", pct))
	}
	line2 := strings.Join(line2Parts, " · ")

	// Global state indicator
	if data.GlobalState != "" && data.GlobalState != "idle" && data.GlobalState != "connected" && data.GlobalState != "disconnected" {
		line2 = Truncate(line2+"  ["+data.GlobalState+"]", width, t.ASCII)
	} else {
		line2 = Truncate(line2, width, t.ASCII)
	}

	header := s.HeaderTitle.Render(line1) + "\n" + s.HeaderStatus.Render(line2)
	return s.Header.Width(width).Render(header)
}

// ReadOnlyBanner returns the persistent read-only mode banner.
func ReadOnlyBanner(s Styles, width int) string {
	msg := "Read-only mode — run with sudo to make changes"
	return s.Banner.Width(width).Render(Truncate(msg, width, s.Theme.ASCII))
}

func joinLeftRight(left, right string, width int, ascii bool) string {
	lw := lipgloss.Width(left)
	rw := lipgloss.Width(right)
	if lw+rw+1 >= width {
		return Truncate(left, width, ascii)
	}
	gap := width - lw - rw
	return left + strings.Repeat(" ", gap) + right
}

func signalPercent(dbm int) int {
	if dbm >= -50 {
		return 100
	}
	if dbm <= -100 {
		return 0
	}
	return (dbm + 100) * 2
}
