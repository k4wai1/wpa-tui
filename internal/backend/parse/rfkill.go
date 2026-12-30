package parse

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

type rfkillJSONEntry struct {
	Type      string `json:"type"`
	Soft      string `json:"soft"`
	Hard      string `json:"hard"`
	SoftBlock bool   `json:"soft_block"`
	HardBlock bool   `json:"hard_block"`
}

// ParseRFKill parses `rfkill list` and aggregates only Wi-Fi radios. Hard
// blocks take precedence over soft blocks, which take precedence over on.
func ParseRFKill(input string) backend.RadioState {
	state := backend.RadioOn
	found := false
	for _, record := range splitRFKillRecords(input) {
		lower := strings.ToLower(record)
		if !strings.Contains(lower, "wireless lan") && !strings.Contains(lower, "wlan") && !strings.Contains(lower, "wifi") {
			continue
		}
		found = true
		soft, hard := rfkillBlocked(record)
		state = aggregateRadio(state, soft, hard)
	}
	if !found {
		return backend.RadioOff
	}
	return state
}

func splitRFKillRecords(input string) []string {
	var records []string
	var current strings.Builder
	for _, line := range strings.Split(input, "\n") {
		trimmed := strings.TrimSpace(line)
		fields := strings.Fields(trimmed)
		newRecord := false
		if len(fields) > 1 && strings.HasSuffix(fields[0], ":") {
			_, err := strconv.Atoi(strings.TrimSuffix(fields[0], ":"))
			newRecord = err == nil
		}
		if newRecord && current.Len() != 0 {
			records = append(records, current.String())
			current.Reset()
		}
		current.WriteString(line)
		current.WriteByte('\n')
	}
	if current.Len() != 0 {
		records = append(records, current.String())
	}
	return records
}

func rfkillBlocked(record string) (bool, bool) {
	var soft, hard bool
	for _, line := range strings.Split(record, "\n") {
		lower := strings.ToLower(line)
		_, value, hasValue := strings.Cut(lower, ":")
		value = strings.TrimSpace(value)
		blocked := hasValue && (value == "yes" || value == "blocked" || value == "true" || value == "1")
		switch {
		case strings.Contains(lower, "soft blocked"):
			soft = blocked
		case strings.Contains(lower, "hard blocked"):
			hard = blocked
		}
	}
	return soft, hard
}

func aggregateRadio(current backend.RadioState, soft, hard bool) backend.RadioState {
	if hard {
		return backend.RadioHardBlocked
	}
	if current == backend.RadioHardBlocked {
		return current
	}
	if soft {
		return backend.RadioSoftBlocked
	}
	if current == backend.RadioSoftBlocked {
		return current
	}
	return backend.RadioOn
}

// ParseRFKillJSON parses `rfkill -J` output.
func ParseRFKillJSON(input string) (backend.RadioState, error) {
	var entries []rfkillJSONEntry
	if err := json.Unmarshal([]byte(input), &entries); err != nil {
		return backend.RadioOff, err
	}
	state := backend.RadioOn
	found := false
	for _, entry := range entries {
		typeName := strings.ToLower(entry.Type)
		if typeName != "wlan" && typeName != "wireless lan" && typeName != "wifi" {
			continue
		}
		found = true
		soft := entry.SoftBlock || strings.EqualFold(entry.Soft, "blocked") || strings.EqualFold(entry.Soft, "yes")
		hard := entry.HardBlock || strings.EqualFold(entry.Hard, "blocked") || strings.EqualFold(entry.Hard, "yes")
		state = aggregateRadio(state, soft, hard)
	}
	if !found {
		return backend.RadioOff, nil
	}
	return state, nil
}
