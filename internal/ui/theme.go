package ui

import (
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// ThemeName identifies a color theme.
type ThemeName string

const (
	ThemeAuto  ThemeName = "auto"
	ThemeDark  ThemeName = "dark"
	ThemeLight ThemeName = "light"
)

// ColorMode controls whether color output is used.
type ColorMode string

const (
	ColorAuto   ColorMode = "auto"
	ColorAlways ColorMode = "always"
	ColorNever  ColorMode = "never"
)

// ASCIIMode controls whether Unicode glyphs are replaced by ASCII equivalents.
type ASCIIMode string

const (
	ASCIIAuto   ASCIIMode = "auto"
	ASCIIAlways ASCIIMode = "always"
	ASCIINever  ASCIIMode = "never"
)

// Palette defines the semantic colors used across the UI.
// Every semantic role has a text/icon fallback so meaning never
// depends on color alone (constitution principle VII).
type Palette struct {
	Background lipgloss.Color
	Foreground lipgloss.Color
	Muted      lipgloss.Color
	Accent     lipgloss.Color
	Success    lipgloss.Color
	Warning    lipgloss.Color
	Error      lipgloss.Color
	Info       lipgloss.Color
	Highlight  lipgloss.Color
	Border     lipgloss.Color
	SelectedBg lipgloss.Color
	SelectedFg lipgloss.Color
}

// DarkPalette is the default dark theme (Slate/Tokyo-inspired palette).
var DarkPalette = Palette{
	Background: lipgloss.Color("#0B1020"),
	Foreground: lipgloss.Color("#E5E7EB"),
	Muted:      lipgloss.Color("#94A3B8"),
	Accent:     lipgloss.Color("#7C9EF5"),
	Success:    lipgloss.Color("#34D399"),
	Warning:    lipgloss.Color("#FBBF24"),
	Error:      lipgloss.Color("#F87171"),
	Info:       lipgloss.Color("#67E8F9"),
	Highlight:  lipgloss.Color("#A78BFA"),
	Border:     lipgloss.Color("#3A3F4B"),
	SelectedBg: lipgloss.Color("#1E293B"),
	SelectedFg: lipgloss.Color("#E5E7EB"),
}

// LightPalette is the light theme.
var LightPalette = Palette{
	Background: lipgloss.Color("#FFFFFF"),
	Foreground: lipgloss.Color("#1F2937"),
	Muted:      lipgloss.Color("#6B7280"),
	Accent:     lipgloss.Color("#2563EB"),
	Success:    lipgloss.Color("#059669"),
	Warning:    lipgloss.Color("#D97706"),
	Error:      lipgloss.Color("#DC2626"),
	Info:       lipgloss.Color("#0284C7"),
	Highlight:  lipgloss.Color("#7C3AED"),
	Border:     lipgloss.Color("#CBD5E1"),
	SelectedBg: lipgloss.Color("#DBEAFE"),
	SelectedFg: lipgloss.Color("#1E3A8A"),
}

// Theme bundles a palette with rendering mode flags.
type Theme struct {
	Name     ThemeName
	Palette  Palette
	NoColor  bool
	ASCII    bool
	ReadOnly bool
}

// ThemeOptions configures theme resolution.
type ThemeOptions struct {
	Theme    ThemeName
	Color    ColorMode
	ASCII    ASCIIMode
	DarkBG   bool // detected terminal background (OSC 11); false means dark fallback
	ReadOnly bool
}

// ResolveTheme builds a Theme from options, honoring NO_COLOR and mode flags.
func ResolveTheme(opts ThemeOptions) Theme {
	noColor := opts.Color == ColorNever || os.Getenv("NO_COLOR") != ""
	ascii := opts.ASCII == ASCIIAlways

	name := opts.Theme
	if name == "" || name == ThemeAuto {
		if opts.DarkBG {
			name = ThemeDark
		} else {
			name = ThemeDark // fallback to dark per spec 001 open question
		}
	}

	pal := DarkPalette
	if name == ThemeLight {
		pal = LightPalette
	}
	if noColor {
		pal = monoPalette()
	}

	return Theme{
		Name:     name,
		Palette:  pal,
		NoColor:  noColor,
		ASCII:    ascii,
		ReadOnly: opts.ReadOnly,
	}
}

// monoPalette returns a palette that uses no color (all default terminal colors).
func monoPalette() Palette {
	c := lipgloss.Color("")
	return Palette{
		Background: c,
		Foreground: c,
		Muted:      c,
		Accent:     c,
		Success:    c,
		Warning:    c,
		Error:      c,
		Info:       c,
		Highlight:  c,
		Border:     c,
		SelectedBg: c,
		SelectedFg: c,
	}
}

// StatusIcon returns the icon/label for a health-check or stage status.
// Meaning is carried by the text, never by color alone.
func (t Theme) StatusIcon(status string) string {
	switch strings.ToLower(status) {
	case "pass", "ok", "success", "connected":
		if t.ASCII {
			return "[ok]"
		}
		return "[ok]"
	case "warn", "warning":
		return "[!]"
	case "fail", "failed", "error":
		return "[x]"
	case "skip", "skipped":
		return "[-]"
	case "running", "connecting", "scanning":
		if t.ASCII {
			return "[...]"
		}
		return "[..]"
	case "repaired":
		return "[r]"
	case "pending":
		return "[ ]"
	default:
		return "[?]"
	}
}

// StatusColor returns the semantic color for a status string.
func (t Theme) StatusColor(status string) lipgloss.Color {
	if t.NoColor {
		return lipgloss.Color("")
	}
	switch strings.ToLower(status) {
	case "pass", "ok", "success", "connected", "repaired":
		return t.Palette.Success
	case "warn", "warning", "no-internet", "no-dns", "no-gateway", "captive-portal":
		return t.Palette.Warning
	case "fail", "failed", "error":
		return t.Palette.Error
	case "skip", "skipped", "pending":
		return t.Palette.Muted
	case "running", "connecting", "scanning":
		return t.Palette.Info
	default:
		return t.Palette.Foreground
	}
}

// SignalBars returns a signal strength indicator (4 levels).
// Falls back to ASCII when the theme requires it.
func (t Theme) SignalBars(percent int, known bool) string {
	if !known || percent < 0 {
		return "?"
	}
	level := percent*4/100 + 1
	if level > 4 {
		level = 4
	}
	if level < 1 {
		level = 1
	}
	if t.ASCII {
		return "|" + strings.Repeat("=", level) + strings.Repeat("-", 4-level)
	}
	bars := []string{"▁", "▂", "▄", "█"}
	var out strings.Builder
	for i := 0; i < 4; i++ {
		if i < level {
			out.WriteString(bars[i])
		} else {
			out.WriteString("_")
		}
	}
	return out.String()
}

// RadioLabel returns a human-readable label for a radio state.
func (t Theme) RadioLabel(state string) string {
	switch state {
	case "on":
		return "on"
	case "off":
		return "off"
	case "soft-blocked":
		return "soft-blocked"
	case "hard-blocked":
		return "hard-blocked"
	default:
		return "unknown"
	}
}

// ConnectionLabel returns a human-readable label for a connection status.
func (t Theme) ConnectionLabel(status string, ssid string) string {
	switch status {
	case "connected":
		if ssid != "" {
			return "Connected: " + ssid
		}
		return "Connected"
	case "connecting":
		if ssid != "" {
			return "Connecting to " + ssid + "…"
		}
		return "Connecting…"
	case "no-internet":
		return "Connected (no internet)"
	case "no-dns":
		return "Connected (no DNS)"
	case "no-gateway":
		return "Connected (no gateway)"
	case "captive-portal":
		return "Captive portal"
	default:
		return "Not connected"
	}
}
