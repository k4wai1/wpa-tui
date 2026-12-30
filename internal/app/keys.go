package app

import "github.com/charmbracelet/bubbletea"

type Section int

const (
	SectionNetworks Section = iota
	SectionSaved
	SectionInterface
	SectionDiagnostics
	SectionLogs
	SectionSettings
)

var sectionNames = [...]string{"Networks", "Saved", "Interface", "Diagnostics", "Logs", "Settings"}

func (s Section) String() string {
	if s < 0 || int(s) >= len(sectionNames) {
		return "Unknown"
	}
	return sectionNames[s]
}

func SectionCount() int { return len(sectionNames) }

func NextSection(s Section, delta int) Section {
	count := SectionCount()
	return Section((int(s) + delta%count + count) % count)
}

type KeyHelp struct {
	Key         string
	Description string
}

func GlobalHelp() []KeyHelp {
	return []KeyHelp{
		{Key: "↑/↓ j/k", Description: "move"},
		{Key: "enter", Description: "select"},
		{Key: "tab", Description: "next section"},
		{Key: "1-6", Description: "sections"},
		{Key: "/", Description: "filter"},
		{Key: "r", Description: "refresh"},
		{Key: "?", Description: "help"},
		{Key: "q", Description: "quit"},
	}
}

func HelpFor(section Section, modal bool, operating bool) []KeyHelp {
	if operating {
		return []KeyHelp{{Key: "esc/ctrl+c", Description: "cancel operation"}, {Key: "?", Description: "help"}}
	}
	if modal {
		return []KeyHelp{{Key: "tab/←/→", Description: "choose"}, {Key: "enter", Description: "confirm"}, {Key: "esc", Description: "cancel"}}
	}
	help := []KeyHelp{{Key: "↑/↓ j/k", Description: "move"}, {Key: "enter", Description: "select"}, {Key: "tab", Description: "next section"}, {Key: "?", Description: "help"}, {Key: "q", Description: "quit"}}
	switch section {
	case SectionNetworks:
		help = append(help, KeyHelp{Key: "/", Description: "filter"}, KeyHelp{Key: "s", Description: "sort"}, KeyHelp{Key: "r", Description: "rescan"}, KeyHelp{Key: "h", Description: "hidden network"})
	case SectionSaved:
		help = append(help, KeyHelp{Key: "e", Description: "edit"}, KeyHelp{Key: "a", Description: "autoconnect"}, KeyHelp{Key: "d", Description: "forget"})
	case SectionInterface:
		help = append(help, KeyHelp{Key: "w", Description: "toggle Wi-Fi"}, KeyHelp{Key: "u/d", Description: "link up/down"}, KeyHelp{Key: "e", Description: "hostname"})
	case SectionDiagnostics:
		help = append(help, KeyHelp{Key: "r", Description: "run checks"}, KeyHelp{Key: "x", Description: "export report"})
	case SectionLogs:
		help = append(help, KeyHelp{Key: "l", Description: "level"}, KeyHelp{Key: "f", Description: "follow"}, KeyHelp{Key: "c", Description: "clear"})
	case SectionSettings:
		help = append(help, KeyHelp{Key: "enter/space", Description: "change"}, KeyHelp{Key: "R", Description: "defaults"})
	}
	return help
}

func IsQuitKey(msg tea.KeyMsg) bool {
	return msg.String() == "q" || msg.String() == "ctrl+c"
}
