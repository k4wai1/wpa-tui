// Package parse contains pure parsers for the stable, C-locale output of
// the system tools used by the native backend.
package parse

import (
	"bufio"
	"encoding/hex"
	"io"
	"strconv"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// ParseIW parses `iw dev <interface> scan`. Incomplete BSS blocks are kept:
// a driver can disconnect while iw is printing a scan and partial data is
// still more useful than discarding the whole scan.
func ParseIW(input string) []backend.BSS {
	bsss, _ := ParseIWReader(strings.NewReader(input))
	return bsss
}

// ParseIw is kept as an alias for callers that use Go's usual initialism
// capitalization in function names.
func ParseIw(input string) []backend.BSS { return ParseIW(input) }

func ParseIWReader(r io.Reader) ([]backend.BSS, error) {
	var result []backend.BSS
	var current *backend.BSS
	flush := func() {
		if current == nil {
			return
		}
		if current.Band == "" {
			current.Band = backend.BandForFrequency(current.Frequency)
		}
		if current.Channel == 0 {
			current.Channel = backend.ChannelForFrequency(current.Frequency)
		}
		current.Security = NormalizeSecurity(current.Security, current.Privacy)
		result = append(result, *current)
		current = nil
	}

	scanner := bufio.NewScanner(r)
	// iw can print very large vendor IEs. The parser only needs a bounded
	// amount of each line, but must not fail the complete scan on a long IE.
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if isBSSHeader(trimmed) {
			flush()
			fields := strings.Fields(trimmed)
			current = &backend.BSS{}
			if len(fields) > 1 {
				current.BSSID, _, _ = strings.Cut(fields[1], "(")
			}
			continue
		}
		if current == nil {
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "freq:"):
			fields := strings.Fields(strings.TrimPrefix(trimmed, "freq:"))
			if len(fields) != 0 {
				current.Frequency, _ = strconv.Atoi(fields[0])
			}
		case strings.HasPrefix(trimmed, "signal:"):
			fields := strings.Fields(strings.TrimPrefix(trimmed, "signal:"))
			if len(fields) != 0 {
				value, err := strconv.ParseFloat(fields[0], 64)
				if err == nil {
					current.SignalDBM = int(value)
				}
			}
		case strings.HasPrefix(trimmed, "SSID:"):
			current.SSID = DecodeEscaped(strings.TrimSpace(strings.TrimPrefix(trimmed, "SSID:")))
		case strings.HasPrefix(trimmed, "capability:"):
			current.Privacy = strings.Contains(trimmed, "Privacy")
			current.WPS = current.WPS || strings.Contains(trimmed, "WPS")
		case strings.HasPrefix(trimmed, "RSN"):
			mergeIWRSN(current, trimmed, "RSN")
		case strings.HasPrefix(trimmed, "WPA:"):
			mergeIWRSN(current, trimmed, "WPA")
		case strings.Contains(strings.ToLower(trimmed), "authentication suites"), strings.Contains(strings.ToLower(trimmed), "authentication suite"):
			mergeIWRSN(current, trimmed, "")
		case strings.Contains(trimmed, "WPS"):
			current.WPS = true
		}
	}
	flush()
	return result, scanner.Err()
}

// isBSSHeader distinguishes a real BSS block from informational lines such
// as "BSS Load:" that share the "BSS " prefix but have no BSSID.
func isBSSHeader(trimmed string) bool {
	if !strings.HasPrefix(trimmed, "BSS ") {
		return false
	}
	fields := strings.Fields(trimmed)
	if len(fields) < 2 {
		return false
	}
	bssid, _, _ := strings.Cut(fields[1], "(")
	if len(bssid) != 17 {
		return false
	}
	colons := 0
	for _, r := range bssid {
		switch {
		case r == ':':
			colons++
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f', r >= 'A' && r <= 'F':
		default:
			return false
		}
	}
	return colons == 5
}

func mergeIWRSN(bss *backend.BSS, line, marker string) {
	// Authentication suites normally appear as "PSK", "SAE", or
	// "802.1X" in the lines following the IE header. Looking at the whole
	// block would misclassify pairwise cipher names, so inspect this line and
	// retain the explicit marker in Security for the following lines.
	lower := strings.ToLower(line)
	security := bss.Security
	if marker != "" {
		security = addSecurity(security, marker)
	}
	if strings.Contains(lower, "sae") {
		security = addSecurity(security, "SAE")
	}
	if strings.Contains(lower, "psk") {
		security = addSecurity(security, "PSK")
	}
	if strings.Contains(lower, "802.1x") || strings.Contains(lower, "eap") {
		security = addSecurity(security, "EAP")
	}
	bss.Security = security
}

func addSecurity(existing, value string) string {
	if existing == "" {
		return value
	}
	for _, part := range strings.Split(existing, "+") {
		if part == value {
			return existing
		}
	}
	return existing + "+" + value
}

// NormalizeSecurity converts iw/wpa_cli authentication markers to the stable
// labels exposed by the backend contract.
func NormalizeSecurityMarkers(markers string, privacy bool) string {
	return NormalizeSecurity(markers, privacy)
}

func NormalizeSecurity(markers string, privacy bool) string {
	upper := strings.ToUpper(markers)
	hasSAE := strings.Contains(upper, "SAE")
	hasPSK := strings.Contains(upper, "PSK")
	hasEAP := strings.Contains(upper, "EAP") || strings.Contains(upper, "802.1X")
	hasRSN := strings.Contains(upper, "RSN") || strings.Contains(upper, "WPA2")
	hasWPA := strings.Contains(upper, "WPA") && !hasRSN

	switch {
	case hasSAE && (hasPSK || hasEAP):
		return string(backend.SecurityMixed)
	case hasSAE:
		return string(backend.SecurityWPA3)
	case hasEAP:
		return string(backend.SecurityEnterprise)
	case hasPSK && hasRSN:
		// RSN (WPA2) plus PSK, with or without a legacy WPA IE: report WPA2.
		return string(backend.SecurityWPA2)
	case hasPSK && hasWPA:
		return string(backend.SecurityWPA)
	case hasRSN:
		// RSN without a parsed authentication suite (for example a truncated
		// block or an unusual cipher) is still WPA2, never WEP.
		return string(backend.SecurityWPA2)
	case hasWPA:
		return string(backend.SecurityWPA)
	case hasPSK:
		return string(backend.SecurityWPA)
	case privacy:
		return string(backend.SecurityWEP)
	default:
		return string(backend.SecurityOpen)
	}
}

// DecodeEscaped decodes the \xNN escaping used by iw and wpa_cli. Invalid
// escapes are preserved literally rather than making the rest of a scan
// unavailable. The returned string can contain arbitrary SSID bytes; display
// sanitization is deliberately handled by backend.SanitizeSSID.
func DecodeEscaped(value string) string {
	if !strings.Contains(value, `\x`) {
		return value
	}
	var out strings.Builder
	for i := 0; i < len(value); {
		if i+3 < len(value) && value[i] == '\\' && value[i+1] == 'x' {
			decoded, err := hex.DecodeString(value[i+2 : i+4])
			if err == nil {
				out.WriteByte(decoded[0])
				i += 4
				continue
			}
		}
		out.WriteByte(value[i])
		i++
	}
	return out.String()
}
