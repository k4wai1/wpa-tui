package config

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// This file implements a minimal, strict TOML subset sufficient for the
// wpa-tui user configuration file. It supports:
//   - plain key = value pairs (strings, booleans, integers)
//   - the [timeouts] table with duration-string values
//   - comments starting with '#'
// Unknown keys are reported as warnings and ignored. Invalid values are
// reported as warnings and the field keeps its default.

// tomlEntry is a single parsed key/value pair within a section.
type tomlEntry struct {
	section string // "" for top-level, "timeouts" for the table
	key     string
	value   string // raw, unquoted value text
	line    int
}

// parseTOML reads the minimal TOML subset and returns entries plus warnings
// for unknown keys or malformed lines. A syntactically unreadable file
// returns an error; semantic issues produce warnings instead.
func parseTOML(data []byte) ([]tomlEntry, []Warning, error) {
	var entries []tomlEntry
	var warnings []Warning

	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	section := ""
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())

		// Skip empty lines and full-line comments.
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Table header.
		if strings.HasPrefix(line, "[") {
			if !strings.HasSuffix(line, "]") {
				warnings = append(warnings, Warning{
					Key:     fmt.Sprintf("line %d", lineNum),
					Message: fmt.Sprintf("malformed table header %q ignored", line),
				})
				continue
			}
			name := strings.TrimSpace(line[1 : len(line)-1])
			if name != "timeouts" {
				warnings = append(warnings, Warning{
					Key:     name,
					Message: fmt.Sprintf("unknown table [%s] ignored", name),
				})
				section = "__unknown__"
				continue
			}
			section = name
			continue
		}

		// Key = value pair.
		eqIdx := strings.Index(line, "=")
		if eqIdx < 0 {
			warnings = append(warnings, Warning{
				Key:     fmt.Sprintf("line %d", lineNum),
				Message: fmt.Sprintf("malformed line %q ignored (expected key = value)", line),
			})
			continue
		}

		key := strings.TrimSpace(line[:eqIdx])
		rawVal := strings.TrimSpace(line[eqIdx+1:])

		// Strip inline comment (naive but adequate for our value types).
		if idx := strings.Index(rawVal, " #"); idx >= 0 {
			rawVal = strings.TrimSpace(rawVal[:idx])
		}

		if key == "" {
			warnings = append(warnings, Warning{
				Key:     fmt.Sprintf("line %d", lineNum),
				Message: "empty key ignored",
			})
			continue
		}

		if section == "__unknown__" {
			// Already warned about the table; skip its keys silently.
			continue
		}

		entries = append(entries, tomlEntry{
			section: section,
			key:     key,
			value:   rawVal,
			line:    lineNum,
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, warnings, fmt.Errorf("reading TOML: %w", err)
	}

	return entries, warnings, nil
}

// unquote strips surrounding double quotes from a TOML string value.
func unquote(s string) (string, error) {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		inner := s[1 : len(s)-1]
		// Handle basic escapes.
		var b strings.Builder
		for i := 0; i < len(inner); i++ {
			if inner[i] == '\\' && i+1 < len(inner) {
				i++
				switch inner[i] {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				case '"':
					b.WriteByte('"')
				case '\\':
					b.WriteByte('\\')
				default:
					b.WriteByte('\\')
					b.WriteByte(inner[i])
				}
				continue
			}
			b.WriteByte(inner[i])
		}
		return b.String(), nil
	}
	// Bare values are accepted for convenience.
	return s, nil
}

// quote produces a TOML basic string.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// parseStringValue extracts a string from a raw TOML value.
func parseStringValue(raw string) (string, error) {
	return unquote(raw)
}

// parseBoolValue extracts a boolean from a raw TOML value.
func parseBoolValue(raw string) (bool, error) {
	switch strings.ToLower(raw) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean %q", raw)
	}
}

// parseIntValue extracts an integer from a raw TOML value.
func parseIntValue(raw string) (int, error) {
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid integer %q", raw)
	}
	return v, nil
}

// parseDurationValue extracts a time.Duration from a TOML string like "10s".
func parseDurationValue(raw string) (time.Duration, error) {
	s, err := unquote(raw)
	if err != nil {
		return 0, err
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q", s)
	}
	return d, nil
}

// marshalTOML serialises a Config into the minimal TOML subset.
func marshalTOML(cfg Config) []byte {
	var b strings.Builder

	b.WriteString("# wpa-tui user configuration\n")
	b.WriteString("# Generated by wpa-tui. Edit carefully; unknown keys are ignored with a warning.\n\n")

	writeString := func(key, val string) {
		b.WriteString(key)
		b.WriteString(" = ")
		b.WriteString(quote(val))
		b.WriteByte('\n')
	}
	writeBool := func(key string, val bool) {
		b.WriteString(key)
		b.WriteString(" = ")
		b.WriteString(strconv.FormatBool(val))
		b.WriteByte('\n')
	}
	writeInt := func(key string, val int) {
		b.WriteString(key)
		b.WriteString(" = ")
		b.WriteString(strconv.Itoa(val))
		b.WriteByte('\n')
	}

	writeString("theme", cfg.Theme)
	writeString("color", cfg.Color)
	writeString("ascii", cfg.ASCII)
	b.WriteByte('\n')

	writeInt("scan_interval_seconds", cfg.ScanIntervalSeconds)
	writeString("auto_repair", cfg.AutoRepair)
	b.WriteByte('\n')

	writeBool("confirm_destructive", cfg.ConfirmDestructive)
	writeBool("show_config_preview", cfg.ShowConfigPreview)
	writeBool("verify_internet", cfg.VerifyInternet)
	b.WriteByte('\n')

	writeString("verify_dns_host", cfg.VerifyDNSHost)
	writeString("verify_http_url", cfg.VerifyHTTPURL)
	b.WriteByte('\n')

	writeString("log_level", cfg.LogLevel)
	writeString("log_file", cfg.LogFile)
	writeString("backend", cfg.Backend)
	writeString("interface", cfg.Interface)
	writeBool("debug", cfg.Debug)
	b.WriteByte('\n')

	b.WriteString("[timeouts]\n")
	writeDuration := func(key string, d time.Duration) {
		b.WriteString(key)
		b.WriteString(" = ")
		b.WriteString(quote(d.String()))
		b.WriteByte('\n')
	}
	writeDuration("preflight", cfg.Timeouts.Preflight)
	writeDuration("prepare", cfg.Timeouts.Prepare)
	writeDuration("authenticate", cfg.Timeouts.Authenticate)
	writeDuration("address", cfg.Timeouts.Address)
	writeDuration("resolve", cfg.Timeouts.Resolve)
	writeDuration("verify", cfg.Timeouts.Verify)
	writeDuration("command", cfg.Timeouts.Command)

	return []byte(b.String())
}
