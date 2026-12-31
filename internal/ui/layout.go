package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

const (
	// MinWidth is the minimum supported terminal width.
	MinWidth = 60
	// MinHeight is the minimum supported terminal height.
	MinHeight = 18
	// OptimalWidth is the recommended terminal width.
	OptimalWidth = 80
	// OptimalHeight is the recommended terminal height.
	OptimalHeight = 24
)

// Size describes terminal dimensions.
type Size struct {
	Width  int
	Height int
}

// TooSmall reports whether the terminal is below the minimum supported size.
func (s Size) TooSmall() bool {
	return s.Width < MinWidth || s.Height < MinHeight
}

// MinSizeWarning returns the warning message for undersized terminals.
func MinSizeWarning(s Size) string {
	return "Terminal too small (minimum " +
		itoa(MinWidth) + "x" + itoa(MinHeight) + ") — current " +
		itoa(s.Width) + "x" + itoa(s.Height)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// Truncate shortens s to at most width display cells, appending "…" (or "..." in
// ASCII mode) when truncation occurs. It never splits a UTF-8 rune.
func Truncate(s string, width int, ascii bool) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	ellipsis := "…"
	if ascii {
		ellipsis = "..."
	}
	ellWidth := lipgloss.Width(ellipsis)
	if width <= ellWidth {
		return truncateRunes(s, width)
	}
	target := width - ellWidth
	return truncateRunes(s, target) + ellipsis
}

// truncateRunes cuts s to at most width display cells without splitting runes.
func truncateRunes(s string, width int) string {
	if width <= 0 {
		return ""
	}
	var out strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > width {
			break
		}
		out.WriteRune(r)
		w += rw
	}
	return out.String()
}

// Wrap breaks s into lines of at most width display cells, preferring to break
// at spaces. It is safe for UTF-8 input and never emits ANSI escapes.
func Wrap(s string, width int) []string {
	if width <= 0 {
		return []string{""}
	}
	var lines []string
	for _, paragraph := range strings.Split(s, "\n") {
		lines = append(lines, wrapParagraph(paragraph, width)...)
	}
	return lines
}

func wrapParagraph(p string, width int) []string {
	if lipgloss.Width(p) <= width {
		return []string{p}
	}
	var lines []string
	remaining := p
	for lipgloss.Width(remaining) > width {
		// Find the last space within the width budget.
		cut := -1
		w := 0
		for i, r := range remaining {
			rw := lipgloss.Width(string(r))
			if w+rw > width {
				break
			}
			w += rw
			if r == ' ' {
				cut = i
			}
		}
		if cut <= 0 {
			// No space found; hard-break at width.
			cut = byteIndexAtWidth(remaining, width)
			if cut <= 0 {
				break
			}
			lines = append(lines, remaining[:cut])
			remaining = remaining[cut:]
			continue
		}
		lines = append(lines, remaining[:cut])
		remaining = strings.TrimLeft(remaining[cut:], " ")
	}
	if remaining != "" {
		lines = append(lines, remaining)
	}
	return lines
}

// byteIndexAtWidth returns the byte index after consuming width display cells.
func byteIndexAtWidth(s string, width int) int {
	w := 0
	for i, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > width {
			return i
		}
		w += rw
	}
	return len(s)
}

// TruncateANSI truncates text to width display cells while preserving ANSI
// escape sequences. It is used when styled lines must be cut safely.
func TruncateANSI(s string, width int, ascii bool) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	ellipsis := "…"
	if ascii {
		ellipsis = "..."
	}
	target := width - lipgloss.Width(ellipsis)
	if target < 0 {
		target = 0
	}
	var out strings.Builder
	w := 0
	i := 0
	for i < len(s) {
		if s[i] == 0x1b {
			start := i
			i++
			if i < len(s) && s[i] == '[' {
				i++
				for i < len(s) {
					c := s[i]
					i++
					if c >= 0x40 && c <= 0x7e {
						break
					}
				}
			} else if i < len(s) && s[i] == ']' {
				i++
				for i < len(s) {
					if s[i] == 0x07 {
						i++
						break
					}
					if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
						i += 2
						break
					}
					i++
				}
			} else if i < len(s) {
				i++
			}
			out.WriteString(s[start:i])
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		rw := lipgloss.Width(string(r))
		if w+rw > target {
			break
		}
		out.WriteString(s[i : i+size])
		w += rw
		i += size
	}
	out.WriteString(ellipsis)
	if strings.ContainsRune(s, 0x1b) {
		out.WriteString("\x1b[0m")
	}
	return out.String()
}

// PadRight pads s with spaces to exactly width display cells (truncating if longer).
func PadRight(s string, width int, ascii bool) string {
	s = Truncate(s, width, ascii)
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

// PadLeft pads s on the left with spaces to exactly width display cells.
func PadLeft(s string, width int, ascii bool) string {
	s = Truncate(s, width, ascii)
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return strings.Repeat(" ", width-w) + s
}

// FitLines ensures exactly height lines, padding with empty lines or truncating.
func FitLines(lines []string, height int) []string {
	if height <= 0 {
		return nil
	}
	if len(lines) > height {
		return lines[:height]
	}
	out := make([]string, height)
	copy(out, lines)
	return out
}

// SanitizeText removes control characters and ANSI escape sequences from
// user-supplied or system-supplied text so it is safe to render in a terminal.
func SanitizeText(s string) string {
	var out strings.Builder
	runes := []rune(s)
	i := 0
	for i < len(runes) {
		r := runes[i]
		// Handle ANSI escape sequences
		if r == 0x1b && i+1 < len(runes) {
			next := runes[i+1]
			if next == '[' {
				// CSI sequence: ESC [ ... final byte (0x40-0x7E)
				i += 2
				for i < len(runes) {
					if runes[i] >= 0x40 && runes[i] <= 0x7e {
						i++
						break
					}
					i++
				}
				continue
			} else if next == ']' {
				// OSC sequence: ESC ] ... BEL or ESC \
				i += 2
				for i < len(runes) {
					if runes[i] == 0x07 { // BEL
						i++
						break
					}
					if runes[i] == 0x1b && i+1 < len(runes) && runes[i+1] == '\\' {
						i += 2
						break
					}
					i++
				}
				continue
			} else {
				// Other escape sequence, skip ESC and next char
				i += 2
				continue
			}
		}
		if r < 0x20 && r != '\n' && r != '\t' {
			i++
			continue
		}
		if r == 0x7f {
			i++
			continue
		}
		if !utf8.ValidRune(r) {
			i++
			continue
		}
		out.WriteRune(r)
		i++
	}
	return out.String()
}
