package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// goldenPath returns the path to a golden file.
func goldenPath(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join("testdata", name+".golden")
}

// updateGolden reports whether golden files should be updated.
func updateGolden() bool {
	return os.Getenv("UPDATE_GOLDEN") == "1"
}

// checkGolden compares output against a golden file, updating if requested.
func checkGolden(t *testing.T, name, output string) {
	t.Helper()
	path := goldenPath(t, name)

	if updateGolden() {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(output), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}

	expected, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading golden file %s: %v (run with UPDATE_GOLDEN=1 to create)", path, err)
	}
	if string(expected) != output {
		t.Errorf("golden mismatch for %s\n--- expected ---\n%s\n--- actual ---\n%s", name, expected, output)
	}
}

func testTheme() Theme {
	return ResolveTheme(ThemeOptions{
		Theme:  ThemeDark,
		Color:  ColorAlways,
		ASCII:  ASCIINever,
		DarkBG: true,
	})
}

func testThemeASCII() Theme {
	return ResolveTheme(ThemeOptions{
		Theme: ThemeDark,
		Color: ColorNever,
		ASCII: ASCIIAlways,
	})
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		width  int
		ascii  bool
		expect string
	}{
		{"short string unchanged", "hello", 10, false, "hello"},
		{"exact width", "hello", 5, false, "hello"},
		{"truncate with ellipsis", "hello world", 8, false, "hello w…"},
		{"truncate ASCII", "hello world", 8, true, "hello..."},
		{"zero width", "hello", 0, false, ""},
		{"unicode safe", "héllo wörld", 8, false, "héllo w…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Truncate(tt.input, tt.width, tt.ascii)
			if got != tt.expect {
				t.Errorf("Truncate(%q, %d, %v) = %q, want %q", tt.input, tt.width, tt.ascii, got, tt.expect)
			}
		})
	}
}

func TestWrap(t *testing.T) {
	tests := []struct {
		name  string
		input string
		width int
		lines int
	}{
		{"short text", "hello", 10, 1},
		{"wrap at spaces", "hello world foo bar", 12, 2},
		{"hard break", "abcdefghij", 5, 2},
		{"empty", "", 10, 1},
		{"multiline", "line1\nline2", 20, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Wrap(tt.input, tt.width)
			if len(got) != tt.lines {
				t.Errorf("Wrap(%q, %d) returned %d lines, want %d: %v", tt.input, tt.width, len(got), tt.lines, got)
			}
		})
	}
}

func TestSanitizeText(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		expect string
	}{
		{"clean text", "hello world", "hello world"},
		{"ANSI escape", "hello\x1b[31mred\x1b[0m", "hellored"},
		{"control chars", "hello\x00\x01world", "helloworld"},
		{"keep newline", "line1\nline2", "line1\nline2"},
		{"keep tab", "a\tb", "a\tb"},
		{"delete char", "hello\x7f", "hello"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SanitizeText(tt.input)
			if got != tt.expect {
				t.Errorf("SanitizeText(%q) = %q, want %q", tt.input, got, tt.expect)
			}
		})
	}
}

func TestSizeTooSmall(t *testing.T) {
	tests := []struct {
		name     string
		size     Size
		tooSmall bool
	}{
		{"optimal", Size{80, 24}, false},
		{"minimum", Size{60, 18}, false},
		{"too narrow", Size{59, 24}, true},
		{"too short", Size{80, 17}, true},
		{"both too small", Size{40, 10}, true},
		{"large", Size{120, 40}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.size.TooSmall(); got != tt.tooSmall {
				t.Errorf("Size{%d,%d}.TooSmall() = %v, want %v", tt.size.Width, tt.size.Height, got, tt.tooSmall)
			}
		})
	}
}

func TestMinSizeWarning(t *testing.T) {
	got := MinSizeWarning(Size{40, 10})
	if !strings.Contains(got, "60x18") {
		t.Errorf("MinSizeWarning should mention 60x18, got: %s", got)
	}
	if !strings.Contains(got, "40x10") {
		t.Errorf("MinSizeWarning should mention current size, got: %s", got)
	}
}

func TestThemeStatusIcon(t *testing.T) {
	theme := testTheme()
	tests := []struct {
		status string
		expect string
	}{
		{"pass", "[ok]"},
		{"ok", "[ok]"},
		{"warn", "[!]"},
		{"fail", "[x]"},
		{"skip", "[-]"},
		{"running", "[..]"},
		{"pending", "[ ]"},
		{"unknown", "[?]"},
	}
	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			if got := theme.StatusIcon(tt.status); got != tt.expect {
				t.Errorf("StatusIcon(%q) = %q, want %q", tt.status, got, tt.expect)
			}
		})
	}
}

func TestThemeStatusIconASCII(t *testing.T) {
	theme := testThemeASCII()
	if got := theme.StatusIcon("running"); got != "[...]" {
		t.Errorf("ASCII StatusIcon(running) = %q, want %q", got, "[...]")
	}
}

func TestThemeSignalBars(t *testing.T) {
	theme := testTheme()

	// Unknown signal
	if got := theme.SignalBars(0, false); got != "?" {
		t.Errorf("SignalBars(unknown) = %q, want %q", got, "?")
	}

	// Full signal
	got := theme.SignalBars(100, true)
	if !strings.Contains(got, "█") {
		t.Errorf("SignalBars(100) should contain full bars, got: %q", got)
	}

	// ASCII mode
	asciiTheme := testThemeASCII()
	got = asciiTheme.SignalBars(100, true)
	if !strings.Contains(got, "=") {
		t.Errorf("ASCII SignalBars(100) should contain =, got: %q", got)
	}
}

func TestThemeRadioLabel(t *testing.T) {
	theme := testTheme()
	tests := []struct {
		state  string
		expect string
	}{
		{"on", "on"},
		{"off", "off"},
		{"soft-blocked", "soft-blocked"},
		{"hard-blocked", "hard-blocked"},
		{"unknown", "unknown"},
	}
	for _, tt := range tests {
		if got := theme.RadioLabel(tt.state); got != tt.expect {
			t.Errorf("RadioLabel(%q) = %q, want %q", tt.state, got, tt.expect)
		}
	}
}

func TestThemeConnectionLabel(t *testing.T) {
	theme := testTheme()
	tests := []struct {
		status string
		ssid   string
		expect string
	}{
		{"connected", "MyNet", "Connected: MyNet"},
		{"connected", "", "Connected"},
		{"disconnected", "", "Not connected"},
		{"connecting", "MyNet", "Connecting to MyNet…"},
		{"no-internet", "", "Connected (no internet)"},
		{"captive-portal", "", "Captive portal"},
	}
	for _, tt := range tests {
		if got := theme.ConnectionLabel(tt.status, tt.ssid); got != tt.expect {
			t.Errorf("ConnectionLabel(%q, %q) = %q, want %q", tt.status, tt.ssid, got, tt.expect)
		}
	}
}

func TestResolveThemeNoColor(t *testing.T) {
	os.Setenv("NO_COLOR", "1")
	defer os.Unsetenv("NO_COLOR")

	theme := ResolveTheme(ThemeOptions{Theme: ThemeDark, Color: ColorAuto})
	if !theme.NoColor {
		t.Error("NO_COLOR env should set NoColor")
	}
}

func TestResolveThemeColorNever(t *testing.T) {
	theme := ResolveTheme(ThemeOptions{Theme: ThemeDark, Color: ColorNever})
	if !theme.NoColor {
		t.Error("ColorNever should set NoColor")
	}
}

func TestResolveThemeASCII(t *testing.T) {
	theme := ResolveTheme(ThemeOptions{Theme: ThemeDark, ASCII: ASCIIAlways})
	if !theme.ASCII {
		t.Error("ASCIIAlways should set ASCII")
	}
}

func TestResolveThemeLight(t *testing.T) {
	theme := ResolveTheme(ThemeOptions{Theme: ThemeLight, Color: ColorAlways})
	if theme.Name != ThemeLight {
		t.Errorf("expected light theme, got %s", theme.Name)
	}
}

// --- Golden tests for components ---

func TestGoldenHeader(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	data := HeaderData{
		Backend:     "native",
		Interface:   "wlp2s0",
		Radio:       "on",
		ConnStatus:  "connected",
		SSID:        "TestNetwork",
		IPv4:        "192.168.1.42",
		SignalDBM:   -55,
		SignalKnown: true,
		ReadOnly:    false,
		GlobalState: "connected",
		Now:         time.Date(2026, 12, 30, 11, 42, 0, 0, time.UTC),
	}

	output := Header(styles, data, 80)
	checkGolden(t, "header_connected_80", output)
}

func TestGoldenHeaderReadOnly(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	data := HeaderData{
		Backend:     "native",
		Interface:   "wlp2s0",
		Radio:       "on",
		ConnStatus:  "disconnected",
		ReadOnly:    true,
		GlobalState: "read-only",
		Now:         time.Date(2026, 12, 30, 11, 42, 0, 0, time.UTC),
	}

	output := Header(styles, data, 80)
	checkGolden(t, "header_readonly_80", output)
}

func TestGoldenHeaderSmall(t *testing.T) {
	theme := testThemeASCII()
	styles := NewStyles(theme)

	data := HeaderData{
		Backend:     "native",
		Interface:   "wlp2s0",
		Radio:       "on",
		ConnStatus:  "connected",
		SSID:        "TestNetwork",
		IPv4:        "192.168.1.42",
		SignalDBM:   -55,
		SignalKnown: true,
		Now:         time.Date(2026, 12, 30, 11, 42, 0, 0, time.UTC),
	}

	output := Header(styles, data, 60)
	checkGolden(t, "header_connected_60_ascii", output)
}

func TestGoldenTabs(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	output := Tabs(styles, DefaultTabs(), 0, 80)
	checkGolden(t, "tabs_networks_active_80", output)

	output = Tabs(styles, DefaultTabs(), 3, 80)
	checkGolden(t, "tabs_diagnostics_active_80", output)
}

func TestGoldenHelpBar(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	entries := []HelpEntry{
		{Key: "↑↓", Desc: "move"},
		{Key: "Enter", Desc: "connect"},
		{Key: "/", Desc: "filter"},
		{Key: "r", Desc: "rescan"},
		{Key: "?", Desc: "help"},
		{Key: "q", Desc: "quit"},
	}
	output := HelpBar(styles, entries, 80)
	checkGolden(t, "helpbar_networks_80", output)
}

func TestGoldenModalConfirm(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	modal := NewConfirmModal(
		"Forget \"TestNetwork\"?",
		"This removes the saved profile and its credentials. You can reconnect by entering the password again.",
		"Forget network",
		"forget",
		true,
	)
	output := modal.Render(styles, 80, 24)
	checkGolden(t, "modal_confirm_forget_80x24", output)
}

func TestGoldenModalConfirmFocusAction(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	modal := NewConfirmModal(
		"Disconnect?",
		"This will disconnect from the current network.",
		"Disconnect",
		"disconnect",
		false,
	)
	modal.MoveFocus(1) // Move to the action button
	output := modal.Render(styles, 80, 24)
	checkGolden(t, "modal_confirm_disconnect_focus_action_80x24", output)
}

func TestGoldenProgress(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	data := ProgressData{
		Title: "Connecting to \"TestNetwork\"",
		Stages: []StageInfo{
			{Name: "Preflight", Status: "ok", Message: "root · wlp2s0 · radio on"},
			{Name: "Prepare", Status: "ok", Message: "interface up"},
			{Name: "Authenticate", Status: "ok", Message: "associated (WPA2-PSK)"},
			{Name: "Address", Status: "running", Message: "DHCP requesting…"},
			{Name: "Resolve/Routes", Status: "pending", Message: ""},
			{Name: "Verify", Status: "pending", Message: ""},
		},
		Current:     3,
		Elapsed:     4200 * time.Millisecond,
		Cancellable: true,
	}
	output := Progress(styles, data, 80, 24)
	checkGolden(t, "progress_connecting_80x24", output)
}

func TestGoldenProgressWithRepair(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	data := ProgressData{
		Title: "Connecting to \"TestNetwork\"",
		Stages: []StageInfo{
			{Name: "Preflight", Status: "ok", Message: "root · wlp2s0 · radio on"},
			{Name: "Prepare", Status: "repaired", Message: "interface up", Repairs: []string{"started wpa_supplicant (auto-repair 1/1)"}},
			{Name: "Authenticate", Status: "ok", Message: "associated (WPA2-PSK)"},
			{Name: "Address", Status: "ok", Message: "DHCP 192.168.1.42/24"},
			{Name: "Resolve/Routes", Status: "ok", Message: "gateway and DNS ready"},
			{Name: "Verify", Status: "running", Message: "checking internet access…"},
		},
		Current:     5,
		Elapsed:     4200 * time.Millisecond,
		Cancellable: true,
	}
	output := Progress(styles, data, 80, 24)
	checkGolden(t, "progress_with_repair_80x24", output)
}

func TestGoldenToast(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	toasts := []Toast{
		{ID: 1, Severity: ToastInfo, Message: "Scanning started", Created: time.Now()},
		{ID: 2, Severity: ToastSuccess, Message: "Connected to TestNetwork", Created: time.Now()},
		{ID: 3, Severity: ToastWarning, Message: "Signal is weak", Created: time.Now()},
		{ID: 4, Severity: ToastError, Message: "Connection failed", Sticky: true, Action: "Open Diagnostics", Created: time.Now()},
	}
	output := RenderToasts(styles, toasts, 80)
	checkGolden(t, "toasts_all_severities_80", output)
}

func TestGoldenList(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	columns := []ListColumn{
		{Title: "Name", Width: 20},
		{Title: "Signal", Width: 8},
		{Title: "Security", Width: 12},
	}
	list := NewList("Networks", columns, 10)
	list.SetRows([]ListRow{
		{Cells: []string{"TestNetwork", "▂▄▆█", "WPA2"}},
		{Cells: []string{"Office-5G", "▂▄▆_", "WPA3"}},
		{Cells: []string{"Guest", "▂▄__", "Open"}},
	})
	list.Cursor = 1

	output := list.Render(styles, 80)
	checkGolden(t, "list_networks_80", output)
}

func TestGoldenListEmpty(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	list := NewList("Networks", nil, 10)
	list.Empty = "No networks found"
	output := list.Render(styles, 80)
	checkGolden(t, "list_empty_80", output)
}

func TestGoldenTextInput(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	input := NewTextInput("Password", "Enter password", 40)
	input.SetValue("secret123")
	input.Focused = true
	output := input.Render(styles, 60)
	checkGolden(t, "textinput_focused_60", output)
}

func TestGoldenTextInputMasked(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	input := NewTextInput("Password", "Enter password", 40)
	input.SetValue("secret123")
	input.Masked = true
	input.Focused = true
	output := input.Render(styles, 60)
	checkGolden(t, "textinput_masked_60", output)
}

func TestGoldenTextInputError(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	input := NewTextInput("Password", "Enter password", 40)
	input.SetValue("short")
	input.Error = "Password must be at least 8 characters"
	input.Focused = true
	output := input.Render(styles, 60)
	checkGolden(t, "textinput_error_60", output)
}

func TestGoldenMinSizeWarning(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	output := styles.Warning.Render(MinSizeWarning(Size{40, 10}))
	checkGolden(t, "minsize_warning", output)
}

func TestGoldenReadOnlyBanner(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	output := ReadOnlyBanner(styles, 80)
	checkGolden(t, "readonly_banner_80", output)
}

func TestGoldenSpinner(t *testing.T) {
	spinner := NewSpinner()

	var frames []string
	for i := 0; i < 4; i++ {
		frames = append(frames, spinner.Next(false))
	}
	output := strings.Join(frames, " ")
	checkGolden(t, "spinner_frames_unicode", output)

	asciiSpinner := NewSpinner()
	var asciiFrames []string
	for i := 0; i < 4; i++ {
		asciiFrames = append(asciiFrames, asciiSpinner.Next(true))
	}
	output = strings.Join(asciiFrames, " ")
	checkGolden(t, "spinner_frames_ascii", output)
}

func TestGoldenProgressBar(t *testing.T) {
	theme := testTheme()
	styles := NewStyles(theme)

	output := ProgressBar(styles, 0.5, 40)
	checkGolden(t, "progressbar_50pct", output)

	output = ProgressBar(styles, 1.0, 40)
	checkGolden(t, "progressbar_100pct", output)

	output = ProgressBar(styles, 0.0, 40)
	checkGolden(t, "progressbar_0pct", output)
}
