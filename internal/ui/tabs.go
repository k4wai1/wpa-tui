package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Tab describes a navigable section tab.
type Tab struct {
	Key   string // shortcut key, e.g. "1"
	Label string // e.g. "Networks"
}

// DefaultTabs returns the standard section tabs.
func DefaultTabs() []Tab {
	return []Tab{
		{Key: "1", Label: "Networks"},
		{Key: "2", Label: "Saved"},
		{Key: "3", Label: "Interface"},
		{Key: "4", Label: "Diagnostics"},
		{Key: "5", Label: "Logs"},
		{Key: "6", Label: "Settings"},
	}
}

// Tabs renders the section tab bar. The active tab gets the accent bar and
// bold text, so focus never depends on color alone.
func Tabs(s Styles, tabs []Tab, active int, width int) string {
	var out strings.Builder
	used := 0
	for i, tab := range tabs {
		prefix := "  "
		if i == active {
			prefix = "▌ "
			if s.Theme.ASCII {
				prefix = "> "
			}
		}
		plain := prefix + tab.Key + " " + tab.Label
		sep := ""
		if i > 0 {
			sep = "  "
		}
		remaining := width - used - lipgloss.Width(sep)
		if remaining <= 0 {
			break
		}
		if lipgloss.Width(plain) > remaining {
			plain = Truncate(plain, remaining, s.Theme.ASCII)
		}
		style := s.TabInactive
		if i == active {
			style = s.TabActive
		}
		out.WriteString(s.HelpDesc.Render(sep))
		out.WriteString(style.Render(plain))
		used += lipgloss.Width(sep) + lipgloss.Width(plain)
		if used >= width {
			break
		}
	}
	return out.String()
}

// HelpEntry describes a single keybinding shown in the help bar.
type HelpEntry struct {
	Key  string
	Desc string
}

// HelpBar renders the contextual bottom help bar with colored key/description
// pairs, truncating at entry boundaries when the terminal is narrow.
func HelpBar(s Styles, entries []HelpEntry, width int) string {
	var out strings.Builder
	used := 0
	for i, e := range entries {
		sep := ""
		if i > 0 {
			sep = " · "
		}
		key := e.Key
		desc := e.Desc
		remaining := width - used - lipgloss.Width(sep)
		if remaining <= 0 {
			break
		}
		// Truncate inside the entry before styling so no ANSI sequence is cut.
		if i > 0 && remaining <= 1 {
			break
		}
		if lipgloss.Width(key)+1 > remaining && i > 0 {
			break
		}
		budget := remaining - lipgloss.Width(key) - 1
		if desc != "" {
			if budget <= 0 {
				if i == 0 {
					key = Truncate(key, remaining, s.Theme.ASCII)
					desc = ""
				} else {
					break
				}
			} else if lipgloss.Width(desc) > budget {
				if budget < 2 && i > 0 {
					break
				}
				desc = Truncate(desc, budget, s.Theme.ASCII)
			}
		}
		part := s.HelpKey.Render(key)
		if desc != "" {
			part += " " + s.HelpDesc.Render(desc)
		}
		out.WriteString(s.HelpDesc.Render(sep))
		out.WriteString(part)
		used += lipgloss.Width(sep) + lipgloss.Width(key) + 1 + lipgloss.Width(desc)
		if used >= width {
			break
		}
	}
	return out.String()
}

// HelpOverlay renders the full help screen toggled by '?'.
func HelpOverlay(s Styles, global []HelpEntry, contextual []HelpEntry, width, height int) string {
	var b strings.Builder
	b.WriteString(Heading(s, "Help") + "\n\n")

	b.WriteString(s.Subtitle.Render("Global keys") + "\n")
	for _, e := range global {
		b.WriteString("  " + s.HelpKey.Render(PadRight(e.Key, 12, s.Theme.ASCII)) + " " + e.Desc + "\n")
	}
	if len(contextual) > 0 {
		b.WriteString("\n" + s.Subtitle.Render("This screen") + "\n")
		for _, e := range contextual {
			b.WriteString("  " + s.HelpKey.Render(PadRight(e.Key, 12, s.Theme.ASCII)) + " " + e.Desc + "\n")
		}
	}
	b.WriteString("\n" + s.Muted.Render("Press Esc or ? to close"))

	content := b.String()
	lines := Wrap(content, width-4)
	lines = FitLines(lines, height-2)
	boxed := s.ModalBox.Width(width - 4).Render(strings.Join(lines, "\n"))
	return boxed
}

// GlobalHelpEntries returns the standard global keybinding help.
func GlobalHelpEntries() []HelpEntry {
	return []HelpEntry{
		{Key: "↑/↓,j/k", Desc: "Move selection"},
		{Key: "Enter", Desc: "Select / confirm"},
		{Key: "Esc", Desc: "Back / cancel / clear filter"},
		{Key: "Tab", Desc: "Next panel / field"},
		{Key: "1-6", Desc: "Switch section"},
		{Key: "/", Desc: "Filter list"},
		{Key: "r", Desc: "Refresh"},
		{Key: "?", Desc: "Toggle help"},
		{Key: "q", Desc: "Quit"},
		{Key: "Ctrl+C", Desc: "Cancel operation / quit"},
	}
}

var _ = fmt.Sprintf
