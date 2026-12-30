package diag

import (
	"strings"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

const testSecret = "Sup3rS3cretPassphrase!"

func sampleReport() Report {
	return Report{
		Version:     "dev",
		GeneratedAt: time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC),
		Backend:     "native",
		Detection: backend.Detection{
			Backend:    "native",
			InitSystem: "runit",
			Tools: map[string]backend.ToolInfo{
				"iw": {Path: "/sbin/iw", Version: "6.0", Present: true},
				"ip": {Path: "/sbin/ip", Version: "6.1", Present: true},
				"sv": {Path: "/bin/sv", Version: "", Present: true},
			},
			Missing: []string{"rfkill"},
		},
		Capabilities: backend.Capabilities{Scan: true, WPA3: true, RadioControl: true},
		Checks: []Result{
			{ID: "supplicant", Title: "Supplicant", Layer: "Service", Status: StatusFail, ErrorCode: Code("E005"), Detail: "not running"},
			{ID: "radio", Title: "Radio", Layer: "Radio", Status: StatusPass, Detail: "on"},
		},
		Logs: []backend.LogEntry{
			{Time: time.Date(2026, 12, 30, 0, 0, 2, 0, time.UTC), Level: "error", Message: "auth failed for password=" + testSecret},
			{Time: time.Date(2026, 12, 30, 0, 0, 1, 0, time.UTC), Level: "info", Message: "scan started"},
		},
		Configuration: "network={\n\tssid=\"ExampleCafe\"\n\tpsk=\"" + testSecret + "\"\n}\nprivate_key_password=" + testSecret + "\n",
	}
}

// TestReportRedaction verifies no secret appears in text or JSON output.
func TestReportRedaction(t *testing.T) {
	rep := sampleReport()
	text := rep.Text()
	jsonOut, err := rep.JSON()
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	for _, out := range []struct {
		name string
		data string
	}{{"text", text}, {"json", string(jsonOut)}} {
		if strings.Contains(out.data, testSecret) {
			t.Errorf("%s output leaked the secret", out.name)
		}
		if !strings.Contains(out.data, Redacted) {
			t.Errorf("%s output should contain the redaction placeholder", out.name)
		}
	}
}

// TestRedactPatterns verifies the redactor handles common secret forms.
func TestRedactPatterns(t *testing.T) {
	cases := []struct{ in, want string }{
		{`psk="hunter2"`, `psk=` + Redacted},
		{"password=abc123", "password=" + Redacted},
		{"private_key_password: xyz", "private_key_password: " + Redacted},
		{"-----BEGIN PRIVATE KEY-----\nABC\n-----END PRIVATE KEY-----", Redacted},
		{"psk=" + strings.Repeat("a", 64), "psk=" + Redacted},
	}
	for _, tc := range cases {
		got := Redact(tc.in)
		if strings.Contains(got, "hunter2") || strings.Contains(got, "abc123") || strings.Contains(got, "xyz") || strings.Contains(got, "ABC") || strings.Contains(got, strings.Repeat("a", 64)) {
			t.Errorf("Redact(%q) = %q still contains secret", tc.in, got)
		}
		if !strings.Contains(got, Redacted) {
			t.Errorf("Redact(%q) = %q missing placeholder", tc.in, got)
		}
	}
}

// TestReportDeterministic verifies identical input yields identical output and
// that check/log ordering is stable regardless of input order.
func TestReportDeterministic(t *testing.T) {
	rep := sampleReport()
	text1 := rep.Text()
	text2 := rep.Text()
	if text1 != text2 {
		t.Errorf("Text() is not deterministic")
	}
	j1, _ := rep.JSON()
	j2, _ := rep.JSON()
	if string(j1) != string(j2) {
		t.Errorf("JSON() is not deterministic")
	}

	// Shuffle input order; output must be identical after normalization.
	shuffled := sampleReport()
	shuffled.Checks[0], shuffled.Checks[1] = shuffled.Checks[1], shuffled.Checks[0]
	shuffled.Logs[0], shuffled.Logs[1] = shuffled.Logs[1], shuffled.Logs[0]
	if shuffled.Text() != text1 {
		t.Errorf("Text() depends on input ordering")
	}
}

// TestReportDoesNotMutateReceiver verifies normalization works on a copy.
func TestReportDoesNotMutateReceiver(t *testing.T) {
	rep := sampleReport()
	_ = rep.Text()
	if !strings.Contains(rep.Configuration, testSecret) {
		t.Errorf("Text() mutated the receiver configuration")
	}
}
