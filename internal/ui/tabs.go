package ui

import (
	"strings"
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

// Tabs renders the section tab bar. The active tab is highlighted with
// inverse video/bold in addition to color so focus never depends on color.
func Tabs(s Styles, tabs []Tab, active int, width int) string {
	var parts []string
	for i, tab := range tabs {
		label := "[" + tab.Key + " " + tab.Label + "]"
		if i == active {
			parts = append(parts, s.TabActive.Render(label))
		} else {
			parts = append(parts, s.TabInactive.Render(" "+tab.Key+" "+tab.Label+" "))
		}
	}
	line := strings.Join(parts, " ")
	return Truncate(line, width, s.Theme.ASCII)
}

// HelpEntry describes a single keybinding shown in the help bar.
type HelpEntry struct {
	Key  string
	Desc string
}

// HelpBar renders the contextual bottom help bar.
func HelpBar(s Styles, entries []HelpEntry, width int) string {
	var parts []string
	for _, e := range entries {
		parts = append(parts, s.HelpKey.Render(e.Key)+" "+s.HelpDesc.Render(e.Desc))
	}
	line := strings.Join(parts, "  ")
	return Truncate(line, width, s.Theme.ASCII)
}

// HelpOverlay renders the full help screen toggled by '?'.
func HelpOverlay(s Styles, global []HelpEntry, contextual []HelpEntry, width, height int) string {
	var b strings.Builder
	b.WriteString(s.Title.Render("Help") + "\n\n")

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
