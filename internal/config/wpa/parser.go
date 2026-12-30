// Package wpa provides pure parsing and rendering of wpa_supplicant.conf.
// It preserves unmanaged bytes exactly and identifies managed network blocks
// via the "# wpa-tui:<id>" marker comment.
package wpa

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// MarkerPrefix is the comment prefix that identifies a wpa-tui managed block.
const MarkerPrefix = "# wpa-tui:"

// Chunk represents a segment of the configuration file.
// Either Raw is set (unmanaged bytes) or Managed is true with ID and Profile set.
type Chunk struct {
	Raw      []byte           // exact unmanaged bytes (nil if managed)
	Managed  bool             // true if this is a wpa-tui managed block
	ID       string           // wpa-tui identifier (managed only)
	Profile  *backend.Profile // parsed profile (managed only)
	rawBlock []byte           // original bytes of managed block for round-trip
}

// Document is a parsed wpa_supplicant.conf file.
type Document struct {
	Chunks []Chunk
}

// Parse reads wpa_supplicant.conf content and splits it into chunks.
// Unmanaged content is preserved byte-for-byte in Chunk.Raw.
// Managed blocks are identified by the "# wpa-tui:<id>" marker comment
// immediately preceding a network={...} block.
func Parse(data []byte) (*Document, error) {
	doc := &Document{}
	lines := splitLines(data)

	var rawBuf bytes.Buffer
	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line.text)

		// Check for managed block marker
		if strings.HasPrefix(trimmed, MarkerPrefix) {
			id := strings.TrimSpace(strings.TrimPrefix(trimmed, MarkerPrefix))
			if id == "" {
				// Empty ID, treat as raw
				rawBuf.WriteString(line.full)
				i++
				continue
			}

			// Look ahead for network={ on the next non-empty line
			j := i + 1
			for j < len(lines) && strings.TrimSpace(lines[j].text) == "" {
				j++
			}
			if j >= len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[j].text), "network={") {
				// Marker not followed by network block, treat as raw
				rawBuf.WriteString(line.full)
				i++
				continue
			}

			// Flush any pending raw bytes (copy to avoid aliasing after Reset)
			if rawBuf.Len() > 0 {
				doc.Chunks = append(doc.Chunks, Chunk{Raw: bytes.Clone(rawBuf.Bytes())})
				rawBuf.Reset()
			}

			// Parse the managed block: marker line + blank lines + network block
			blockStart := i
			blockEnd, profile, err := parseNetworkBlock(lines, j, id)
			if err != nil {
				return nil, fmt.Errorf("parse managed block %q: %w", id, err)
			}

			var blockBytes bytes.Buffer
			for k := blockStart; k <= blockEnd; k++ {
				blockBytes.WriteString(lines[k].full)
			}

			doc.Chunks = append(doc.Chunks, Chunk{
				Managed:  true,
				ID:       id,
				Profile:  profile,
				rawBlock: blockBytes.Bytes(),
			})
			i = blockEnd + 1
			continue
		}

		rawBuf.WriteString(line.full)
		i++
	}

	if rawBuf.Len() > 0 {
		doc.Chunks = append(doc.Chunks, Chunk{Raw: bytes.Clone(rawBuf.Bytes())})
	}

	return doc, nil
}

// line represents a single line with its content and full bytes (including newline).
type line struct {
	text string // line content without trailing newline
	full string // full line including trailing newline
}

func splitLines(data []byte) []line {
	var lines []line
	start := 0
	for i := 0; i < len(data); i++ {
		if data[i] == '\n' {
			lines = append(lines, line{
				text: string(data[start:i]),
				full: string(data[start : i+1]),
			})
			start = i + 1
		}
	}
	if start < len(data) {
		lines = append(lines, line{
			text: string(data[start:]),
			full: string(data[start:]),
		})
	}
	return lines
}

// parseNetworkBlock parses a network={...} block starting at lines[start].
// Returns the index of the closing brace line and the parsed profile.
func parseNetworkBlock(lines []line, start int, id string) (int, *backend.Profile, error) {
	profile := &backend.Profile{
		ID:       id,
		Managed:  true,
		Security: backend.SecurityOpen,
	}

	depth := 0
	end := -1
	var blockLines []string

	for i := start; i < len(lines); i++ {
		text := lines[i].text
		trimmed := strings.TrimSpace(text)

		// Count braces
		depth += strings.Count(text, "{") - strings.Count(text, "}")
		blockLines = append(blockLines, trimmed)

		if depth == 0 && i > start {
			end = i
			break
		}
		if depth < 0 {
			return -1, nil, fmt.Errorf("unbalanced braces in network block")
		}
	}

	if end < 0 {
		return -1, nil, fmt.Errorf("unterminated network block")
	}

	// Parse key=value pairs from block lines (skip first and last which are braces)
	for _, bl := range blockLines[1 : len(blockLines)-1] {
		if bl == "" || strings.HasPrefix(bl, "#") {
			continue
		}
		key, value, found := strings.Cut(bl, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		// Remove surrounding quotes from value
		value = unquote(value)

		switch key {
		case "ssid":
			profile.SSID = value
		case "psk":
			profile.Secret = backend.NewSecret(value)
		case "key_mgmt":
			profile.Security = parseKeyMgmt(value)
		case "wep_key0":
			profile.Secret = backend.NewSecret(value)
			profile.Security = backend.SecurityWEP
		case "wep_tx_keyidx":
			// WEP key index, already handled by wep_key0
		case "identity":
			profile.Identity = value
		case "anonymous_identity":
			profile.AnonymousID = value
		case "eap":
			profile.EAPMethod = strings.ToUpper(value)
		case "ca_cert":
			profile.CACert = value
		case "client_cert":
			profile.ClientCert = value
		case "private_key":
			profile.PrivateKey = value
		case "private_key_passwd":
			profile.PrivateKeySecret = backend.NewSecret(value)
		case "password":
			profile.Secret = backend.NewSecret(value)
		case "bssid":
			profile.BSSID = value
		case "scan_ssid":
			if value == "1" {
				profile.Hidden = true
			}
		case "priority":
			fmt.Sscanf(value, "%d", &profile.Priority)
		case "disabled":
			if value == "1" {
				profile.Disabled = true
			}
		}
	}

	// Determine security from key_mgmt if not already set by wep_key0
	if profile.Security == backend.SecurityOpen && profile.Secret.Set() {
		profile.Security = backend.SecurityWPA2
	}

	return end, profile, nil
}

func parseKeyMgmt(value string) backend.Security {
	upper := strings.ToUpper(value)
	switch {
	case upper == "NONE":
		return backend.SecurityOpen
	case upper == "WPA-PSK":
		return backend.SecurityWPA2
	case upper == "SAE":
		return backend.SecurityWPA3
	case upper == "WPA-PSK SAE" || upper == "SAE WPA-PSK":
		return backend.SecurityMixed
	case upper == "WPA-EAP":
		return backend.SecurityEnterprise
	case strings.Contains(upper, "WPA-EAP"):
		return backend.SecurityEnterprise
	default:
		return backend.SecurityWPA2
	}
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// Bytes renders the document back to bytes, preserving unmanaged content exactly.
// Managed blocks are re-rendered from their Profile if modified, otherwise
// the original raw bytes are used.
func (d *Document) Bytes() []byte {
	var buf bytes.Buffer
	for _, c := range d.Chunks {
		if c.Managed {
			buf.Write(c.rawBlock)
		} else {
			buf.Write(c.Raw)
		}
	}
	return buf.Bytes()
}

// FindManaged returns the chunk with the given managed ID, or nil if not found.
func (d *Document) FindManaged(id string) *Chunk {
	for i := range d.Chunks {
		if d.Chunks[i].Managed && d.Chunks[i].ID == id {
			return &d.Chunks[i]
		}
	}
	return nil
}

// ManagedIDs returns all managed block IDs in order.
func (d *Document) ManagedIDs() []string {
	var ids []string
	for _, c := range d.Chunks {
		if c.Managed {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

// UpsertProfile adds or updates a managed profile block.
// If the profile ID already exists, the block is replaced in place.
// Otherwise, the new block is appended at the end.
func (d *Document) UpsertProfile(profile backend.Profile) error {
	rendered, err := RenderNetworkBlock(profile)
	if err != nil {
		return fmt.Errorf("render profile %q: %w", profile.ID, err)
	}

	for i := range d.Chunks {
		if d.Chunks[i].Managed && d.Chunks[i].ID == profile.ID {
			d.Chunks[i].Profile = &profile
			d.Chunks[i].rawBlock = rendered
			return nil
		}
	}

	// New block: ensure preceding newline if last chunk doesn't end with one
	if len(d.Chunks) > 0 {
		last := d.Chunks[len(d.Chunks)-1]
		var lastBytes []byte
		if last.Managed {
			lastBytes = last.rawBlock
		} else {
			lastBytes = last.Raw
		}
		if len(lastBytes) > 0 && lastBytes[len(lastBytes)-1] != '\n' {
			d.Chunks = append(d.Chunks, Chunk{Raw: []byte("\n")})
		}
		// Add a blank line separator
		d.Chunks = append(d.Chunks, Chunk{Raw: []byte("\n")})
	}

	p := profile
	d.Chunks = append(d.Chunks, Chunk{
		Managed:  true,
		ID:       profile.ID,
		Profile:  &p,
		rawBlock: rendered,
	})
	return nil
}

// DeleteProfile removes a managed block by ID.
// Returns true if a block was removed.
func (d *Document) DeleteProfile(id string) bool {
	for i := range d.Chunks {
		if d.Chunks[i].Managed && d.Chunks[i].ID == id {
			d.Chunks = append(d.Chunks[:i], d.Chunks[i+1:]...)
			return true
		}
	}
	return false
}

// ReorderManaged reorders managed blocks according to the given ID list.
// Unmanaged chunks stay in place; managed blocks are moved to match the order.
// IDs not in the list are appended at the end in their original order.
func (d *Document) ReorderManaged(order []string) {
	// Collect managed chunks
	managed := make(map[string]Chunk)
	var managedOrder []string
	for _, c := range d.Chunks {
		if c.Managed {
			managed[c.ID] = c
			managedOrder = append(managedOrder, c.ID)
		}
	}

	// Build new order: specified IDs first, then remaining
	newOrder := make([]string, 0, len(managedOrder))
	seen := make(map[string]bool)
	for _, id := range order {
		if _, ok := managed[id]; ok && !seen[id] {
			newOrder = append(newOrder, id)
			seen[id] = true
		}
	}
	for _, id := range managedOrder {
		if !seen[id] {
			newOrder = append(newOrder, id)
		}
	}

	// Rebuild chunks: walk original, replace managed blocks in new order
	var result []Chunk
	managedIdx := 0
	for _, c := range d.Chunks {
		if c.Managed {
			if managedIdx < len(newOrder) {
				result = append(result, managed[newOrder[managedIdx]])
				managedIdx++
			}
		} else {
			result = append(result, c)
		}
	}
	d.Chunks = result
}

// Diff returns a human-readable unified diff between the original and current state.
func (d *Document) Diff(original []byte) string {
	current := d.Bytes()
	if bytes.Equal(original, current) {
		return "No changes"
	}

	var buf bytes.Buffer
	buf.WriteString("--- original\n+++ modified\n")

	origLines := strings.Split(string(original), "\n")
	currLines := strings.Split(string(current), "\n")

	// Simple line-by-line diff (sufficient for config preview)
	maxLen := len(origLines)
	if len(currLines) > maxLen {
		maxLen = len(currLines)
	}

	for i := 0; i < maxLen; i++ {
		var o, c string
		if i < len(origLines) {
			o = origLines[i]
		}
		if i < len(currLines) {
			c = currLines[i]
		}
		if o != c {
			if i < len(origLines) {
				buf.WriteString("- " + redactSecrets(o) + "\n")
			}
			if i < len(currLines) {
				buf.WriteString("+ " + redactSecrets(c) + "\n")
			}
		}
	}
	return buf.String()
}

// redactSecrets replaces potential secret values in diff output.
func redactSecrets(line string) string {
	trimmed := strings.TrimSpace(line)
	for _, prefix := range []string{"psk=", "password=", "wep_key0=", "private_key_passwd="} {
		if strings.HasPrefix(trimmed, prefix) {
			return line[:strings.Index(line, prefix)+len(prefix)] + "\"[redacted]\""
		}
	}
	return line
}
