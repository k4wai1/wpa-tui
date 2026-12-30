package ui

import (
	"strings"
	"time"
)

// SpinnerFrame is one animation frame.
type SpinnerFrame struct {
	Unicode string
	ASCII   string
}

// DefaultSpinnerFrames returns a sober spinner (no decorative animation).
var DefaultSpinnerFrames = []SpinnerFrame{
	{Unicode: "⠋", ASCII: "|"},
	{Unicode: "⠙", ASCII: "/"},
	{Unicode: "⠹", ASCII: "-"},
	{Unicode: "⠸", ASCII: "\\"},
	{Unicode: "⠼", ASCII: "|"},
	{Unicode: "⠴", ASCII: "/"},
	{Unicode: "⠦", ASCII: "-"},
	{Unicode: "⠧", ASCII: "\\"},
	{Unicode: "⠇", ASCII: "|"},
	{Unicode: "⠏", ASCII: "/"},
}

// Spinner renders an activity indicator.
type Spinner struct {
	Frames []SpinnerFrame
	Index  int
}

// NewSpinner creates a spinner with the default frames.
func NewSpinner() Spinner {
	return Spinner{Frames: DefaultSpinnerFrames}
}

// Next advances the spinner and returns the current frame.
func (sp *Spinner) Next(ascii bool) string {
	if len(sp.Frames) == 0 {
		return ""
	}
	sp.Index = (sp.Index + 1) % len(sp.Frames)
	return sp.Frame(ascii)
}

// Frame returns the current frame without advancing.
func (sp *Spinner) Frame(ascii bool) string {
	if len(sp.Frames) == 0 {
		return ""
	}
	f := sp.Frames[sp.Index%len(sp.Frames)]
	if ascii {
		return f.ASCII
	}
	return f.Unicode
}

// TickMsg is sent on each spinner tick.
type TickMsg struct {
	Time time.Time
	ID   int
}

// ListColumn describes a column in a list view.
type ListColumn struct {
	Title string
	Width int // 0 means flexible
	Align int // 0=left, 1=right
}

// ListRow is one row of data in a list.
type ListRow struct {
	Cells  []string
	Status string // optional status for icon coloring
	Data   any    // opaque row data
}

// ListModel is a pure, testable list component with cursor and scroll.
type ListModel struct {
	Columns []ListColumn
	Rows    []ListRow
	Cursor  int
	Offset  int // scroll offset
	Height  int // visible rows
	Title   string
	Empty   string // message when no rows
}

// NewList creates a list model.
func NewList(title string, columns []ListColumn, height int) ListModel {
	return ListModel{
		Columns: columns,
		Title:   title,
		Height:  height,
		Empty:   "No items",
	}
}

// SetRows replaces the row data, clamping the cursor.
func (l *ListModel) SetRows(rows []ListRow) {
	l.Rows = rows
	l.clampCursor()
}

// MoveCursor moves the selection by delta, clamping to bounds.
func (l *ListModel) MoveCursor(delta int) {
	l.Cursor += delta
	l.clampCursor()
}

// Selected returns the currently selected row.
func (l *ListModel) Selected() (ListRow, bool) {
	if l.Cursor < 0 || l.Cursor >= len(l.Rows) {
		return ListRow{}, false
	}
	return l.Rows[l.Cursor], true
}

func (l *ListModel) clampCursor() {
	if l.Cursor < 0 {
		l.Cursor = 0
	}
	if l.Cursor >= len(l.Rows) && len(l.Rows) > 0 {
		l.Cursor = len(l.Rows) - 1
	}
	if len(l.Rows) == 0 {
		l.Cursor = 0
	}
	// Adjust scroll offset to keep cursor visible.
	if l.Height > 0 {
		if l.Cursor < l.Offset {
			l.Offset = l.Cursor
		}
		if l.Cursor >= l.Offset+l.Height {
			l.Offset = l.Cursor - l.Height + 1
		}
		if l.Offset < 0 {
			l.Offset = 0
		}
	}
}

// Render draws the list within the given width.
func (l ListModel) Render(s Styles, width int) string {
	t := s.Theme
	var b strings.Builder

	if l.Title != "" {
		b.WriteString(s.Title.Render(l.Title) + "\n")
	}

	// Column headers
	if len(l.Columns) > 0 {
		var headers []string
		for _, col := range l.Columns {
			h := col.Title
			if col.Width > 0 {
				h = PadRight(h, col.Width, t.ASCII)
			}
			headers = append(headers, h)
		}
		b.WriteString(s.ListHeader.Render(Truncate(strings.Join(headers, "  "), width, t.ASCII)) + "\n")
	}

	if len(l.Rows) == 0 {
		b.WriteString("\n" + s.Muted.Render("  "+l.Empty))
		return b.String()
	}

	end := l.Offset + l.Height
	if l.Height <= 0 || end > len(l.Rows) {
		end = len(l.Rows)
	}

	for i := l.Offset; i < end; i++ {
		row := l.Rows[i]
		var cells []string
		for j, cell := range row.Cells {
			if j < len(l.Columns) && l.Columns[j].Width > 0 {
				cell = PadRight(cell, l.Columns[j].Width, t.ASCII)
			}
			cells = append(cells, cell)
		}
		line := strings.Join(cells, "  ")

		if i == l.Cursor {
			cursor := "> "
			if t.ASCII {
				cursor = "> "
			}
			line = cursor + line
			b.WriteString(s.Selected.Render(Truncate(line, width, t.ASCII)) + "\n")
		} else {
			b.WriteString(s.ListItem.Render(Truncate("  "+line, width, t.ASCII)) + "\n")
		}
	}

	// Scroll indicator
	if len(l.Rows) > l.Height && l.Height > 0 {
		b.WriteString(s.Muted.Render(
			Truncate("  ["+itoa(l.Offset+1)+"-"+itoa(end)+" of "+itoa(len(l.Rows))+"]", width, t.ASCII),
		))
	}

	return b.String()
}
