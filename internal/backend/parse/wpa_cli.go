package parse

import (
	"bufio"
	"io"
	"strconv"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// ParseWPAScanResults parses the tab-separated output of wpa_cli
// scan_results. Frequencies are expressed in MHz and signal levels in dBm.
func ParseWPAScanResults(input string) []backend.BSS {
	bsss, _ := ParseWPAScanResultsReader(strings.NewReader(input))
	return bsss
}

func ParseWPAScanResultsReader(r io.Reader) ([]backend.BSS, error) {
	var result []backend.BSS
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	header := true
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || line == "OK" || line == "FAIL" {
			continue
		}
		if header && strings.HasPrefix(line, "bssid / frequency") {
			header = false
			continue
		}
		header = false
		fields := strings.Split(line, "\t")
		if len(fields) < 4 {
			// Some versions separate columns with spaces. SSIDs may contain
			// spaces, so only accept this fallback when the first three fields
			// have the expected numeric shape.
			fields = strings.Fields(line)
			if len(fields) < 4 {
				continue
			}
			fields = []string{fields[0], fields[1], fields[2], strings.Join(fields[3:], "\t")}
		}
		frequency, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		signal, err := strconv.Atoi(fields[2])
		if err != nil {
			continue
		}
		flags := fields[3]
		ssid := ""
		if len(fields) > 4 {
			ssid = DecodeEscaped(strings.Join(fields[4:], "\t"))
		}
		bss := backend.BSS{
			BSSID:     fields[0],
			Frequency: frequency,
			Band:      backend.BandForFrequency(frequency),
			Channel:   backend.ChannelForFrequency(frequency),
			SignalDBM: signal,
			SSID:      ssid,
			Privacy:   flags != "" && !strings.Contains(flags, "[ESS]") || strings.Contains(flags, "WPA") || strings.Contains(flags, "WEP"),
			WPS:       strings.Contains(flags, "[WPS"),
			Security:  NormalizeSecurity(flags, strings.Contains(flags, "WEP") || strings.Contains(flags, "WPA")),
		}
		result = append(result, bss)
	}
	return result, scanner.Err()
}

// ParseWPAStatus parses key=value output from wpa_cli status. Unknown keys
// are ignored and duplicate keys use the last value, matching wpa_cli.
func ParseWPAStatus(input string) map[string]string {
	values := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(input))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || line == "OK" || line == "FAIL" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok {
			values[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	return values
}

// WPAConnectionState converts supplicant states to the public connection
// model without treating SCANNING as a successful association.
func WPAConnectionState(status map[string]string) backend.ConnectionStatus {
	switch strings.ToUpper(status["wpa_state"]) {
	case "COMPLETED":
		return backend.ConnectionConnected
	case "INTERFACE_DISABLED", "DISCONNECTED":
		return backend.ConnectionDisconnected
	case "":
		return backend.ConnectionDisconnected
	default:
		return backend.ConnectionConnecting
	}
}

// ParseWPAListNetworks parses list_networks and returns the supplicant network
// ID for an exact SSID. The boolean is false when the network is not present.
func ParseWPAListNetworks(input, ssid string) (string, bool) {
	scanner := bufio.NewScanner(strings.NewReader(input))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 || fields[0] == "network" || fields[0] == "Selected" {
			continue
		}
		id := fields[0]
		line := scanner.Text()
		// Columns are: id, SSID, BSSID, flags. The SSID is the second
		// tab-separated field and may itself contain spaces.
		parts := strings.Split(line, "\t")
		candidate := ""
		if len(parts) >= 2 {
			candidate = strings.TrimSpace(parts[1])
		} else if len(fields) >= 4 {
			candidate = strings.Join(fields[1:len(fields)-2], " ")
		}
		if candidate == ssid {
			return id, true
		}
	}
	return "", false
}
