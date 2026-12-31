package parse

import (
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

type ipLinkJSON struct {
	Interface string   `json:"ifname"`
	MAC       string   `json:"address"`
	State     string   `json:"state"`
	Flags     []string `json:"flags"`
}

type ipAddressJSON struct {
	Interface string   `json:"ifname"`
	MAC       string   `json:"address"`
	State     string   `json:"state"`
	Flags     []string `json:"flags"`
	Addresses []struct {
		Family    string `json:"family"`
		Local     string `json:"local"`
		PrefixLen int    `json:"prefixlen"`
		Scope     string `json:"scope"`
	} `json:"addr_info"`
}

// ParseIPLink parses `ip -json link show` and also accepts the traditional
// text format as a fallback for older iproute2 versions.
func ParseIPLink(input string) ([]backend.InterfaceInfo, error) {
	var rows []ipLinkJSON
	if err := json.Unmarshal([]byte(input), &rows); err == nil {
		result := make([]backend.InterfaceInfo, 0, len(rows))
		for _, row := range rows {
			result = append(result, backend.InterfaceInfo{Name: row.Interface, MAC: row.MAC, LinkUp: ipLinkUp(row.State, row.Flags)})
		}
		return result, nil
	}
	var result []backend.InterfaceInfo
	lines := strings.Split(input, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.HasSuffix(fields[0], ":") {
			continue
		}
		name := strings.TrimSuffix(strings.Split(fields[1], "@")[0], ":")
		info := backend.InterfaceInfo{Name: name}
		for j := 0; j < len(fields)-1; j++ {
			if fields[j] == "state" {
				info.LinkUp = fields[j+1] == "UP" || fields[j+1] == "UNKNOWN"
			}
		}
		if i+1 < len(lines) {
			next := strings.Fields(lines[i+1])
			for j := 0; j < len(next)-1; j++ {
				if next[j] == "link/ether" {
					info.MAC = next[j+1]
				}
			}
		}
		result = append(result, info)
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no interfaces found in ip link output")
	}
	return result, nil
}

// ParseIPAddr parses `ip -json address show` into interface addresses.
func ParseIPAddr(input string) ([]backend.InterfaceInfo, error) {
	var rows []ipAddressJSON
	if err := json.Unmarshal([]byte(input), &rows); err == nil {
		result := make([]backend.InterfaceInfo, 0, len(rows))
		for _, row := range rows {
			info := backend.InterfaceInfo{Name: row.Interface, MAC: row.MAC, LinkUp: ipLinkUp(row.State, row.Flags)}
			for _, address := range row.Addresses {
				if address.Local == "" {
					continue
				}
				value := address.Local
				if address.PrefixLen > 0 {
					value += "/" + strconv.Itoa(address.PrefixLen)
				}
				switch address.Family {
				case "inet":
					info.IPv4 = append(info.IPv4, value)
				case "inet6":
					info.IPv6 = append(info.IPv6, value)
				}
			}
			result = append(result, info)
		}
		return result, nil
	}
	return parseIPAddrText(input)
}

func parseIPAddrText(input string) ([]backend.InterfaceInfo, error) {
	var result []backend.InterfaceInfo
	current := -1
	for _, line := range strings.Split(input, "\n") {
		trimmed := strings.TrimSpace(line)
		fields := strings.Fields(trimmed)
		if len(fields) >= 2 && strings.HasSuffix(fields[0], ":") && (fields[1] == "inet" || fields[1] == "inet6" || strings.Contains(trimmed, "<")) {
			name := strings.TrimSuffix(strings.Split(fields[1], "@")[0], ":")
			if fields[1] == "inet" || fields[1] == "inet6" {
				if current >= 0 && len(fields) >= 3 {
					value := fields[2]
					if fields[1] == "inet" {
						result[current].IPv4 = append(result[current].IPv4, value)
					} else {
						result[current].IPv6 = append(result[current].IPv6, value)
					}
				}
				continue
			}
			result = append(result, backend.InterfaceInfo{Name: name, LinkUp: strings.Contains(trimmed, ",UP,") || strings.HasPrefix(trimmed, "<UP,")})
			current = len(result) - 1
			continue
		}
		if current >= 0 && len(fields) >= 2 {
			switch fields[0] {
			case "inet":
				result[current].IPv4 = append(result[current].IPv4, fields[1])
			case "inet6":
				result[current].IPv6 = append(result[current].IPv6, fields[1])
			case "link/ether":
				result[current].MAC = fields[1]
			}
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no addresses found in ip address output")
	}
	return result, nil
}

func ipLinkUp(state string, flags []string) bool {
	if strings.EqualFold(state, "UP") || strings.EqualFold(state, "UNKNOWN") {
		return true
	}
	for _, flag := range flags {
		if strings.EqualFold(flag, "UP") {
			return true
		}
	}
	return false
}

// ParseIPRoute parses JSON or text route output. Only unicast routes with a
// destination and optional gateway are returned.
func ParseIPRoute(input string) ([]backend.Route, error) {
	var rows []struct {
		Destination string `json:"dst"`
		Gateway     string `json:"gateway"`
		Device      string `json:"dev"`
		Metric      int    `json:"metric"`
	}
	if err := json.Unmarshal([]byte(input), &rows); err == nil {
		result := make([]backend.Route, 0, len(rows))
		for _, row := range rows {
			destination := row.Destination
			if destination == "" {
				destination = "default"
			}
			result = append(result, backend.Route{Destination: destination, Gateway: row.Gateway, Device: row.Device, Metric: row.Metric})
		}
		return result, nil
	}
	var result []backend.Route
	for _, line := range strings.Split(input, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		route := backend.Route{Destination: fields[0]}
		if route.Destination == "default" {
			route.Destination = "default"
		}
		for i := 0; i < len(fields)-1; i++ {
			if fields[i] == "via" {
				route.Gateway = fields[i+1]
				break
			}
		}
		result = append(result, route)
	}
	return result, nil
}

func DefaultGateway(routes []backend.Route) string {
	for _, route := range routes {
		if route.Destination == "default" || route.Destination == "0.0.0.0/0" || route.Destination == "::/0" {
			return route.Gateway
		}
	}
	return ""
}

// DefaultGatewayForInterface returns the lowest-metric default route for the
// given device. Routes for other interfaces (for example a USB-tethered
// phone) are ignored so connectivity checks do not piggyback on a different
// link. Routes without device metadata fall back to matching any default.
func DefaultGatewayForInterface(routes []backend.Route, device string) string {
	best := ""
	bestMetric := 0
	found := false
	for _, route := range routes {
		if route.Destination != "default" && route.Destination != "0.0.0.0/0" && route.Destination != "::/0" {
			continue
		}
		if route.Device != "" && route.Device != device {
			continue
		}
		if !found || route.Metric < bestMetric {
			best, bestMetric, found = route.Gateway, route.Metric, true
		}
	}
	return best
}

// ParseResolvConf returns unique nameserver addresses in file order.
func ParseResolvConf(input string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, line := range strings.Split(input, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "nameserver" && net.ParseIP(fields[1]) != nil && !seen[fields[1]] {
			seen[fields[1]] = true
			result = append(result, fields[1])
		}
	}
	return result
}

// ParseIWDev extracts interface names from `iw dev` output.
func ParseIWDev(input string) []string {
	var result []string
	for _, line := range strings.Split(input, "\n") {
		fields := strings.Fields(line)
		for i := 0; i < len(fields)-1; i++ {
			if fields[i] == "Interface" {
				result = append(result, fields[i+1])
				break
			}
		}
	}
	return result
}

// ParseIWLink extracts SSID and signal from `iw dev <iface> link`.
func ParseIWLink(input string) (ssid string, signal int, known bool, connected bool) {
	for _, line := range strings.Split(input, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "SSID:"):
			ssid = DecodeEscaped(strings.TrimSpace(strings.TrimPrefix(trimmed, "SSID:")))
			connected = true
		case strings.HasPrefix(trimmed, "signal:"):
			fields := strings.Fields(strings.TrimPrefix(trimmed, "signal:"))
			if len(fields) != 0 {
				value, err := strconv.ParseFloat(fields[0], 64)
				if err == nil {
					signal, known = int(value), true
				}
			}
		case strings.HasPrefix(trimmed, "Not connected"):
			return "", 0, false, false
		}
	}
	return ssid, signal, known, connected
}
