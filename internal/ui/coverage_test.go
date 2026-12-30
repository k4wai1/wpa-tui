package ui

import (
	"strings"
	"testing"
	"time"
)

func TestTextInputEditingAndRenderingBranches(t *testing.T) {
	input := NewTextInput("Name", "placeholder", 20)
	input.Insert("hello")
	input.MoveHome()
	input.Insert("X")
	if input.Value != "Xhello" || input.Cursor != 1 {
		t.Fatalf("insert at home = %q cursor %d", input.Value, input.Cursor)
	}
	input.MoveEnd()
	input.Backspace()
	if input.Value != "Xhell" {
		t.Fatalf("backspace = %q", input.Value)
	}
	input.MoveHome()
	input.Backspace()
	if input.Value != "Xhell" || input.Cursor != 0 {
		t.Fatalf("backspace at start changed value: %q", input.Value)
	}
	input.MoveRight()
	input.Delete()
	if input.Value != "Xell" {
		t.Fatalf("delete = %q", input.Value)
	}
	input.MoveLeft()
	input.Insert("é")
	if input.Value != "éXell" {
		t.Fatalf("unicode insert = %q", input.Value)
	}
	input.MoveEnd()
	input.Delete()
	input.MoveLeft()
	input.MoveRight()
	input.MoveLeft()
	input.Backspace()
	input.MoveLeft()
	input.MoveRight()
	input.MoveRight()
	input.MoveRight()
	if input.Value != "éXel" {
		t.Fatalf("unicode edits = %q", input.Value)
	}

	tooLong := NewTextInput("Long", "", 10)
	tooLong.SetValue(strings.Repeat("a", 256))
	tooLong.Insert("b")
	if len(tooLong.Value) != 256 {
		t.Fatal("max length was not enforced")
	}
	tooLong.MoveRight()
	tooLong.Delete()

	styles := NewStyles(testTheme())
	unfocused := NewTextInput("", "", 0)
	if out := unfocused.Render(styles, 0); !strings.Contains(out, "placeholder") && out == "" {
		t.Fatal("empty render unexpectedly empty")
	}
	placeholder := NewTextInput("", "placeholder", 40)
	if out := placeholder.Render(styles, 0); !strings.Contains(out, "placeholder") {
		t.Fatalf("placeholder missing: %q", out)
	}
	masked := NewTextInput("Password", "", 0)
	masked.SetValue("secret")
	masked.Masked = true
	masked.Focused = true
	masked.MoveHome()
	ascii := NewStyles(testThemeASCII())
	if out := masked.Render(ascii, 2); !strings.Contains(out, "_") {
		t.Fatalf("ascii cursor missing: %q", out)
	}
	errorInput := NewTextInput("Field", "", 20)
	errorInput.Error = "bad value"
	if out := errorInput.Render(styles, 20); !strings.Contains(out, "bad value") {
		t.Fatalf("error not rendered: %q", out)
	}
}

func TestFormModelBranches(t *testing.T) {
	form := NewForm("Title", 40)
	if form.FocusedField() != nil {
		t.Fatal("empty form reported a focused field")
	}
	form.NextField()
	form.PrevField()
	form.AddField("ssid", "SSID", "name", false)
	form.AddField("password", "Password", "secret", true)
	form.SetValue("ssid", "Cafe")
	form.SetValue("missing", "ignored")
	if form.Value("ssid") != "Cafe" || form.Value("missing") != "" {
		t.Fatalf("values = %q / %q", form.Value("ssid"), form.Value("missing"))
	}
	if form.FocusedField().Key != "ssid" {
		t.Fatalf("focused = %+v", form.FocusedField())
	}
	form.PrevField()
	if form.Focus != 1 {
		t.Fatalf("prev wrap focus = %d", form.Focus)
	}
	form.NextField()
	if form.Focus != 0 {
		t.Fatalf("next wrap focus = %d", form.Focus)
	}
	form.SetError("missing", "ignored")
	if form.HasErrors() {
		t.Fatal("unknown field error set")
	}
	form.SetError("password", "too short")
	if !form.HasErrors() || form.Value("password") != "" {
		t.Fatal("error not tracked")
	}
	styles := NewStyles(testTheme())
	if out := form.Render(styles, 0); !strings.Contains(out, "Title") || !strings.Contains(out, "too short") {
		t.Fatalf("form render = %q", out)
	}
	form.ClearErrors()
	if form.HasErrors() {
		t.Fatal("errors not cleared")
	}
	if out := (FormModel{Title: "Only"}).Render(styles, 20); !strings.Contains(out, "Only") {
		t.Fatalf("empty form render = %q", out)
	}
}

func TestToastStackLifecycleAndRenderVariants(t *testing.T) {
	stack := NewToastStack()
	if stack.Len() != 0 || len(stack.Items()) != 0 {
		t.Fatal("new stack not empty")
	}
	first := stack.Push(ToastInfo, "hello\x1b[31mred\x1b[0m", false, "")
	second := stack.Push(ToastSuccess, "done", true, "Open")
	third := stack.Push(ToastError, "failed", false, "")
	if first != 1 || second != 2 || third != 3 {
		t.Fatalf("ids = %d %d %d", first, second, third)
	}
	items := stack.Items()
	if items[0].Message != "hellored" || !items[2].Sticky || !items[1].Sticky {
		t.Fatalf("items = %+v", items)
	}
	items[0].Message = "mutated"
	if stack.Items()[0].Message == "mutated" {
		t.Fatal("Items did not return a copy")
	}
	stack.Dismiss(99)
	stack.Dismiss(1)
	if stack.Len() != 2 {
		t.Fatalf("len after dismiss = %d", stack.Len())
	}
	stack.DismissAll()
	if stack.Len() != 2 {
		t.Fatalf("sticky toasts dismissed: %d", stack.Len())
	}
	nonSticky := NewToastStack()
	nonSticky.Push(ToastWarning, "temporary", false, "Action")
	nonSticky.DismissAll()
	if nonSticky.Len() != 0 {
		t.Fatal("non-sticky toast remained")
	}
	styles := NewStyles(testTheme())
	if out := RenderToasts(styles, nil, 80); out != "" {
		t.Fatalf("empty toasts render = %q", out)
	}
	rendered := RenderToasts(styles, []Toast{{Severity: ToastSuccess, Message: "ok", Action: "Close"}}, 80)
	if !strings.Contains(rendered, "(Close)") {
		t.Fatalf("action not rendered: %q", rendered)
	}
}

func TestTabsHelpOverlayAndGlobalHelpEntries(t *testing.T) {
	styles := NewStyles(testTheme())
	global := GlobalHelpEntries()
	if len(global) < 5 {
		t.Fatalf("global help entries = %d", len(global))
	}
	if out := HelpOverlay(styles, global, nil, 80, 24); !strings.Contains(out, "Help") {
		t.Fatalf("overlay missing title: %q", out)
	}
	contextual := []HelpEntry{{Key: "r", Desc: "Rescan"}, {Key: "?", Desc: "Help"}}
	if out := HelpOverlay(styles, global, contextual, 80, 24); !strings.Contains(out, "This screen") {
		t.Fatalf("overlay missing contextual section: %q", out)
	}
	if out := HelpBar(styles, nil, 80); out != "" {
		t.Fatalf("empty help bar = %q", out)
	}
	if out := Tabs(styles, DefaultTabs(), 99, 20); out == "" {
		t.Fatal("tabs render empty")
	}
}

func TestLayoutHelpersBranches(t *testing.T) {
	if PadLeft("abc", 6, false) != "   abc" {
		t.Fatalf("PadLeft = %q", PadLeft("abc", 6, false))
	}
	if PadLeft("abcdef", 4, true) != "a..." {
		t.Fatalf("PadLeft truncation = %q", PadLeft("abcdef", 4, true))
	}
	if PadRight("abc", 2, false) != "a…" {
		t.Fatalf("PadRight short = %q", PadRight("abc", 2, false))
	}
	if got := Truncate("hello", 1, true); got != "h" {
		t.Fatalf("Truncate width<=ellipsis = %q", got)
	}
	if got := Truncate("hello", 2, false); got != "h…" {
		t.Fatalf("Truncate narrow = %q", got)
	}
	if got := Wrap("abc", 0); len(got) != 1 || got[0] != "" {
		t.Fatalf("Wrap zero width = %#v", got)
	}
	if got := FitLines([]string{"a", "b", "c"}, 2); len(got) != 2 || got[1] != "b" {
		t.Fatalf("FitLines truncate = %#v", got)
	}
	if got := FitLines([]string{"a"}, 0); got != nil {
		t.Fatalf("FitLines zero = %#v", got)
	}
	if got := FitLines([]string{"a"}, 3); len(got) != 3 || got[0] != "a" {
		t.Fatalf("FitLines pad = %#v", got)
	}
	if got := SanitizeText("a\x1b]0;title\x07b\x1b\\c\x1bX" + string(rune(0xfffd))); strings.Contains(got, "\x1b") || strings.Contains(got, "\x07") {
		t.Fatalf("sanitize = %q", got)
	}
	if got := SanitizeText("line1\rline2"); got != "line1line2" {
		t.Fatalf("carriage return = %q", got)
	}
	if got := SanitizeText("\x1b]unterminated"); got != "" {
		t.Fatalf("unterminated OSC = %q", got)
	}
}

func TestListModalThemeProgressSpinnerBranches(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	list := NewList("", nil, 2)
	if _, ok := list.Selected(); ok {
		t.Fatal("empty list had selection")
	}
	list.SetRows([]ListRow{{Cells: []string{"a"}}, {Cells: []string{"b"}}, {Cells: []string{"c"}}})
	list.MoveCursor(-5)
	if list.Cursor != 0 {
		t.Fatalf("negative move = %d", list.Cursor)
	}
	list.MoveCursor(10)
	if list.Cursor != 2 || list.Offset != 1 {
		t.Fatalf("cursor=%d offset=%d", list.Cursor, list.Offset)
	}
	if row, ok := list.Selected(); !ok || row.Cells[0] != "c" {
		t.Fatalf("selected = %+v, %v", row, ok)
	}
	list.SetRows(nil)
	if list.Cursor != 0 {
		t.Fatal("empty set rows left cursor")
	}
	styles := NewStyles(testTheme())
	list = NewList("List", []ListColumn{{Title: "Name", Width: 8}}, 1)
	list.SetRows([]ListRow{{Cells: []string{"a"}}, {Cells: []string{"b"}}})
	if out := list.Render(styles, 40); !strings.Contains(out, "[1-1 of 2]") {
		t.Fatalf("scroll indicator missing: %q", out)
	}

	modal := NewInfoModal("Info", "Body")
	if button, ok := modal.FocusedButton(); !ok || button.Value != "close" {
		t.Fatalf("focused button = %+v, %v", button, ok)
	}
	modal.MoveFocus(1)
	modal.MoveFocus(-1)
	empty := Modal{Title: "Empty"}
	empty.MoveFocus(1)
	if _, ok := empty.FocusedButton(); ok {
		t.Fatal("empty modal had focused button")
	}
	if out := empty.Render(styles, 60, 18); !strings.Contains(out, "Empty") {
		t.Fatalf("empty modal render = %q", out)
	}
	danger := NewConfirmModal("Confirm", "Dangerous", "Delete", "delete", true)
	danger.Focus = 1
	if out := danger.Render(styles, 80, 24); !strings.Contains(out, "Delete") {
		t.Fatalf("danger modal render = %q", out)
	}
	_ = Modal{Width: 1000}.Render(styles, 40, 10)

	theme := testTheme()
	for _, status := range []string{"pass", "warn", "fail", "skip", "running", "unknown"} {
		if theme.StatusColor(status) == "" {
			t.Errorf("StatusColor(%q) empty", status)
		}
	}
	mono := ResolveTheme(ThemeOptions{Theme: ThemeDark, Color: ColorNever})
	if mono.StatusColor("pass") != "" {
		t.Fatal("no-color theme returned a color")
	}
	ascii := testThemeASCII()
	if got := ascii.ConnectionLabel("no-dns", ""); got != "Connected (no DNS)" {
		t.Fatalf("no-dns label = %q", got)
	}
	if got := ascii.ConnectionLabel("no-gateway", ""); got != "Connected (no gateway)" {
		t.Fatalf("no-gateway label = %q", got)
	}
	if got := ascii.ConnectionLabel("connecting", ""); got != "Connecting…" {
		t.Fatalf("connecting label = %q", got)
	}
	if got := ascii.StatusIcon("repaired"); got != "[r]" {
		t.Fatalf("repaired icon = %q", got)
	}
	if got := ascii.SignalBars(0, true); !strings.Contains(got, "|") {
		t.Fatalf("zero signal bars = %q", got)
	}

	spinner := Spinner{}
	if spinner.Next(false) != "" || spinner.Frame(false) != "" {
		t.Fatal("empty spinner rendered a frame")
	}
	spinner = NewSpinner()
	spinner.Index = 3
	if got := spinner.Frame(true); got != "\\" {
		t.Fatalf("spinner frame = %q", got)
	}
	if out := ProgressBar(styles, 0.5, 2); out != "" {
		t.Fatalf("narrow progress bar = %q", out)
	}
	if out := ProgressBar(styles, -1, 10); !strings.Contains(out, "░") {
		t.Fatalf("negative progress = %q", out)
	}
	progress := Progress(styles, ProgressData{Title: "T", Message: "done", Cancellable: true, Elapsed: time.Second, Stages: []StageInfo{{Name: "A", Status: "warn"}, {Name: "B", Status: "failed"}, {Name: "C", Status: "pending"}, {Name: "D", Status: "running", Repairs: []string{"retry"}}}}, 60, 18)
	if !strings.Contains(progress, "done") {
		t.Fatalf("progress = %q", progress)
	}
}
