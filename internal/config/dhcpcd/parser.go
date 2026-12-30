// Package dhcpcd provides pure parsing and rendering of dhcpcd.conf.
// It preserves unmanaged bytes exactly and manages per-interface blocks
// delimited by "# >>> wpa-tui managed: <iface> >>>" / "# <<< wpa-tui managed: <iface> <<<" markers.
package dhcpcd

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

const (
	// MarkerStart is the prefix for the opening marker of a managed block.
	MarkerStart = "# >>> wpa-tui managed: "
	// MarkerStartSuffix is the suffix for the opening marker.
	MarkerStartSuffix = " >>>"
	// MarkerEnd is the prefix for the closing marker of a managed block.
	MarkerEnd = "# <<< wpa-tui managed: "
	// MarkerEndSuffix is the suffix for the closing marker.
	MarkerEndSuffix = " <<<"
)

// Chunk represents a segment of the configuration file.
type Chunk struct {
	Raw      []byte              // exact unmanaged bytes (nil if managed)
	Managed  bool                // true if this is a wpa-tui managed block
	Iface    string              // interface name (managed only)
	Config   *backend.IPv4Config // parsed IPv4 config (managed only)
	IPv6     *backend.IPv6Config // parsed IPv6 config (managed only)
	MTU      int                 // MTU override (managed only, 0 = not set)
	rawBlock []byte              // original bytes for round-trip
}

// Document is a parsed dhcpcd.conf file.
type Document struct {
	Chunks []Chunk
}

// Parse reads dhcpcd.conf content and splits it into chunks.
func Parse(data []byte) (*Document, error) {
	doc := &Document{}
	lines := splitLines(data)

	var rawBuf bytes.Buffer
	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line.text)

		// Check for managed block start marker
		if strings.HasPrefix(trimmed, MarkerStart) && strings.HasSuffix(trimmed, MarkerStartSuffix) {
			iface := strings.TrimSpace(strings.TrimSuffix(
				strings.TrimPrefix(trimmed, MarkerStart),
				MarkerStartSuffix,
			))
			if iface == "" {
				rawBuf.WriteString(line.full)
				i++
				continue
			}

			// Find the matching end marker
			endMarker := MarkerEnd + iface + MarkerEndSuffix
			endIdx := -1
			for j := i + 1; j < len(lines); j++ {
				if strings.TrimSpace(lines[j].text) == endMarker {
					endIdx = j
					break
				}
			}

			if endIdx < 0 {
				// No matching end marker, treat as raw
				rawBuf.WriteString(line.full)
				i++
				continue
			}

			// Flush pending raw (copy to avoid aliasing after Reset)
			if rawBuf.Len() > 0 {
				doc.Chunks = append(doc.Chunks, Chunk{Raw: bytes.Clone(rawBuf.Bytes())})
				rawBuf.Reset()
			}

			// Parse the managed block content (lines between markers)
			var blockBytes bytes.Buffer
			for k := i; k <= endIdx; k++ {
				blockBytes.WriteString(lines[k].full)
			}

			ipv4, ipv6, mtu, err := parseInterfaceBlock(lines[i+1:endIdx], iface)
			if err != nil {
				return nil, fmt.Errorf("parse managed block for %q: %w", iface, err)
			}

			doc.Chunks = append(doc.Chunks, Chunk{
				Managed:  true,
				Iface:    iface,
				Config:   ipv4,
				IPv6:     ipv6,
				MTU:      mtu,
				rawBlock: blockBytes.Bytes(),
			})
			i = endIdx + 1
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

type line struct {
	text string
	full string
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

// parseInterfaceBlock parses the lines inside a managed block.
func parseInterfaceBlock(lines []line, iface string) (*backend.IPv4Config, *backend.IPv6Config, int, error) {
	ipv4 := &backend.IPv4Config{Mode: backend.IPv4DHCP}
	ipv6 := &backend.IPv6Config{Mode: backend.IPv6Auto}
	mtu := 0

	for _, l := range lines {
		trimmed := strings.TrimSpace(l.text)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		key, value, found := strings.Cut(trimmed, "=")
		if !found {
			// Could be "interface <iface>" line
			if strings.HasPrefix(trimmed, "interface ") {
				continue
			}
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

		switch key {
		case "static ip_address":
			addr, prefix, err := parseCIDR(value)
			if err == nil {
				if strings.Contains(addr, ":") {
					ipv6.Mode = backend.IPv6Manual
					ipv6.Address = addr
					ipv6.Prefix = prefix
				} else {
					ipv4.Mode = backend.IPv4Manual
					ipv4.Address = addr
					ipv4.Prefix = prefix
				}
			}
		case "static routers":
			if strings.Contains(value, ":") {
				ipv6.Gateway = value
			} else {
				ipv4.Gateway = value
			}
		case "static domain_name_servers":
			servers := parseServerList(value)
			for _, s := range servers {
				if strings.Contains(s, ":") {
					ipv6.DNS = append(ipv6.DNS, s)
				} else {
					ipv4.DNS = append(ipv4.DNS, s)
				}
			}
		case "static domain_search":
			ipv4.Domains = strings.Fields(value)
		case "mtu":
			fmt.Sscanf(value, "%d", &mtu)
		case "static routes":
			// Format: dest/prefix via gateway (or dhcpcd's classless_static_routes format)
			route := parseRoute(value)
			if route != nil {
				ipv4.Routes = append(ipv4.Routes, *route)
			}
		}
	}

	return ipv4, ipv6, mtu, nil
}

func parseCIDR(s string) (addr string, prefix int, err error) {
	parts := strings.SplitN(s, "/", 2)
	addr = parts[0]
	if len(parts) == 2 {
		_, err = fmt.Sscanf(parts[1], "%d", &prefix)
	} else {
		prefix = 24 // default
	}
	return
}

func parseServerList(s string) []string {
	// dhcpcd format: 1.2.3.4 5.6.7.8 or [IP_xxxxxxxx] [IP_yyyyyyyy]
	// The [IP_xxx] format is an internal dhcpcd encoding; we extract readable form if possible
	var servers []string
	fields := strings.Fields(s)
	for _, f := range fields {
		f = strings.Trim(f, "[]")
		if strings.HasPrefix(f, "IP_") {
			// Skip encoded form, can't reliably decode
			continue
		}
		servers = append(servers, f)
	}
	// If all were encoded, return the raw fields
	if len(servers) == 0 {
		for _, f := range fields {
			servers = append(servers, strings.Trim(f, "[]"))
		}
	}
	return servers
}

func parseRoute(s string) *backend.Route {
	// Format: "dest/prefix via gateway" or "dest/prefix gateway"
	parts := strings.Fields(s)
	if len(parts) < 2 {
		return nil
	}
	dest := parts[0]
	var gw string
	for i, p := range parts {
		if p == "via" && i+1 < len(parts) {
			gw = parts[i+1]
			break
		}
	}
	if gw == "" && len(parts) >= 2 {
		gw = parts[len(parts)-1]
	}
	return &backend.Route{Destination: dest, Gateway: gw}
}

// Bytes renders the document back to bytes.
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

// FindManaged returns the chunk for the given interface, or nil.
func (d *Document) FindManaged(iface string) *Chunk {
	for i := range d.Chunks {
		if d.Chunks[i].Managed && d.Chunks[i].Iface == iface {
			return &d.Chunks[i]
		}
	}
	return nil
}

// UpsertInterface adds or updates a managed block for the given interface.
// If ipv4.Mode is DHCP and ipv6.Mode is Auto, the block is removed (DHCP needs no static config).
func (d *Document) UpsertInterface(iface string, ipv4 backend.IPv4Config, ipv6 backend.IPv6Config, mtu int) error {
	// If both are automatic, remove any existing managed block
	if ipv4.Mode == backend.IPv4DHCP && ipv6.Mode == backend.IPv6Auto && mtu == 0 {
		d.DeleteInterface(iface)
		return nil
	}

	rendered, err := RenderInterfaceBlock(iface, ipv4, ipv6, mtu)
	if err != nil {
		return fmt.Errorf("render interface %q: %w", iface, err)
	}

	for i := range d.Chunks {
		if d.Chunks[i].Managed && d.Chunks[i].Iface == iface {
			d.Chunks[i].Config = &ipv4
			d.Chunks[i].IPv6 = &ipv6
			d.Chunks[i].MTU = mtu
			d.Chunks[i].rawBlock = rendered
			return nil
		}
	}

	// New block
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
		d.Chunks = append(d.Chunks, Chunk{Raw: []byte("\n")})
	}

	d.Chunks = append(d.Chunks, Chunk{
		Managed:  true,
		Iface:    iface,
		Config:   &ipv4,
		IPv6:     &ipv6,
		MTU:      mtu,
		rawBlock: rendered,
	})
	return nil
}

// DeleteInterface removes the managed block for the given interface.
func (d *Document) DeleteInterface(iface string) bool {
	for i := range d.Chunks {
		if d.Chunks[i].Managed && d.Chunks[i].Iface == iface {
			d.Chunks = append(d.Chunks[:i], d.Chunks[i+1:]...)
			return true
		}
	}
	return false
}

// Diff returns a human-readable diff between original and current state.
func (d *Document) Diff(original []byte) string {
	current := d.Bytes()
	if bytes.Equal(original, current) {
		return "No changes"
	}

	var buf bytes.Buffer
	buf.WriteString("--- original\n+++ modified\n")

	origLines := strings.Split(string(original), "\n")
	currLines := strings.Split(string(current), "\n")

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
				buf.WriteString("- " + o + "\n")
			}
			if i < len(currLines) {
				buf.WriteString("+ " + c + "\n")
			}
		}
	}
	return buf.String()
}
