package diag

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// Redacted is the placeholder used in place of secret material.
const Redacted = "[redacted]"

var secretPatterns = []*regexp.Regexp{
	// key=value or key: value pairs, including quoted values.
	regexp.MustCompile(`(?i)(psk|password|passwd|passphrase|secret|wep_key[0-9]*|private_key|identity|anonymous_identity)(\s*[:=]\s*)("[^"]*"|'[^']*'|\S+)`),
	// PEM private key blocks.
	regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`),
	// Raw 64-hex PSK hashes.
	regexp.MustCompile(`\b[0-9a-fA-F]{64}\b`),
}

// Redact removes secret material from arbitrary text (configuration, logs,
// details) so reports are safe to share.
func Redact(text string) string {
	out := text
	out = secretPatterns[1].ReplaceAllString(out, Redacted)
	out = secretPatterns[0].ReplaceAllString(out, "${1}${2}"+Redacted)
	out = secretPatterns[2].ReplaceAllString(out, Redacted)
	return out
}

// Report is a deterministic, redacted diagnostics export.
type Report struct {
	Version       string
	GeneratedAt   time.Time
	Backend       string
	Detection     backend.Detection
	Capabilities  backend.Capabilities
	Checks        []Result
	Logs          []backend.LogEntry
	Configuration string
}

// NewReport builds a report from engine results and backend metadata. The
// generated timestamp is injected for deterministic output.
func NewReport(version string, generatedAt time.Time, b backend.Backend, det backend.Detection, checks []Result, logs []backend.LogEntry, configuration string) Report {
	name := ""
	var caps backend.Capabilities
	if b != nil {
		name = b.Name()
		caps = b.Capabilities()
	}
	return Report{
		Version:       version,
		GeneratedAt:   generatedAt,
		Backend:       name,
		Detection:     det,
		Capabilities:  caps,
		Checks:        checks,
		Logs:          logs,
		Configuration: configuration,
	}
}

// normalized returns a deep-enough copy with stable ordering and redaction
// applied, leaving the receiver untouched.
func (r Report) normalized() Report {
	out := r
	out.Configuration = Redact(r.Configuration)
	out.Checks = make([]Result, len(r.Checks))
	for i, c := range r.Checks {
		c.Detail = Redact(c.Detail)
		c.Remediation = Redact(c.Remediation)
		out.Checks[i] = c
	}
	sort.SliceStable(out.Checks, func(a, b int) bool { return out.Checks[a].ID < out.Checks[b].ID })
	out.Logs = make([]backend.LogEntry, len(r.Logs))
	for i, l := range r.Logs {
		l.Message = Redact(l.Message)
		out.Logs[i] = l
	}
	sort.SliceStable(out.Logs, func(a, b int) bool {
		if !out.Logs[a].Time.Equal(out.Logs[b].Time) {
			return out.Logs[a].Time.Before(out.Logs[b].Time)
		}
		return out.Logs[a].Message < out.Logs[b].Message
	})
	// Stable tool ordering.
	if out.Detection.Missing != nil {
		out.Detection.Missing = append([]string(nil), out.Detection.Missing...)
		sort.Strings(out.Detection.Missing)
	}
	return out
}

// JSON returns a deterministic, redacted JSON encoding. Map keys are sorted by
// encoding/json and slices are pre-sorted by normalized.
func (r Report) JSON() ([]byte, error) {
	return json.MarshalIndent(r.normalized(), "", "  ")
}

// Text returns a deterministic, human-readable, redacted report.
func (r Report) Text() string {
	n := r.normalized()
	var b strings.Builder
	b.WriteString("wpa-tui diagnostics report\n")
	fmt.Fprintf(&b, "Version: %s\n", n.Version)
	fmt.Fprintf(&b, "Generated: %s\n", n.GeneratedAt.UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "Backend: %s\n", n.Backend)
	fmt.Fprintf(&b, "Init: %s\n", n.Detection.InitSystem)
	fmt.Fprintf(&b, "Read-only: %t\n", n.Detection.ReadOnly)

	b.WriteString("\n== Capabilities ==\n")
	fmt.Fprintf(&b, "Scan: %t\nWPA3: %t\nEnterprise: %t\nStaticIPv4: %t\nIPv6: %t\nRadioControl: %t\nServiceControl: %t\nBackupRestore: %t\nCaptivePortal: %t\n",
		n.Capabilities.Scan, n.Capabilities.WPA3, n.Capabilities.Enterprise,
		n.Capabilities.StaticIPv4, n.Capabilities.IPv6, n.Capabilities.RadioControl,
		n.Capabilities.ServiceControl, n.Capabilities.BackupRestore, n.Capabilities.CaptivePortal)

	b.WriteString("\n== Tools ==\n")
	tools := make([]string, 0, len(n.Detection.Tools))
	for name := range n.Detection.Tools {
		tools = append(tools, name)
	}
	sort.Strings(tools)
	for _, name := range tools {
		info := n.Detection.Tools[name]
		fmt.Fprintf(&b, "%s: present=%t path=%s version=%s\n", name, info.Present, Redact(info.Path), Redact(info.Version))
	}
	if len(n.Detection.Missing) > 0 {
		fmt.Fprintf(&b, "Missing: %s\n", strings.Join(n.Detection.Missing, ", "))
	}

	b.WriteString("\n== Checks ==\n")
	for _, c := range n.Checks {
		line := fmt.Sprintf("[%s] %s (%s)", c.Status, c.Title, c.Layer)
		if c.ErrorCode != "" {
			line += " " + c.ErrorCode
		}
		b.WriteString(line + "\n")
		if c.Detail != "" {
			fmt.Fprintf(&b, "    %s\n", c.Detail)
		}
		if c.Remediation != "" {
			fmt.Fprintf(&b, "    Remedy: %s (confirmation required: %t)\n", c.Remediation, c.RequiresConfirmation)
		}
	}

	b.WriteString("\n== Logs ==\n")
	for _, l := range n.Logs {
		fmt.Fprintf(&b, "%s %s: %s\n", l.Time.UTC().Format(time.RFC3339), l.Level, l.Message)
	}

	b.WriteString("\n== Configuration (redacted) ==\n")
	if strings.TrimSpace(n.Configuration) == "" {
		b.WriteString("(none)\n")
	} else {
		b.WriteString(n.Configuration)
		if !strings.HasSuffix(n.Configuration, "\n") {
			b.WriteString("\n")
		}
	}
	return b.String()
}
