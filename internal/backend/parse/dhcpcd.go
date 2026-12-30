package parse

import (
	"bufio"
	"strings"
)

// ParseDHCPCDStatus parses the key=value lease details printed by
// `dhcpcd -U <interface>`. Comments, blank lines and malformed lines are
// ignored; duplicate keys keep the last value.
func ParseDHCPCDStatus(input string) map[string]string {
	values := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(input))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		values[key] = strings.Trim(strings.TrimSpace(value), "'\"")
	}
	return values
}
