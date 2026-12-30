package backend

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxNetworks = 200

func SanitizeSSID(ssid string) string {
	ssid = strings.Map(func(r rune) rune {
		if r == utf8.RuneError || r < 0x20 || r == 0x7f || unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, ssid)
	if ssid == "" {
		return "(hidden)"
	}
	return ssid
}

func SignalPercent(dbm int, known bool) int {
	if !known {
		return -1
	}
	if dbm >= -50 {
		return 100
	}
	if dbm <= -100 {
		return 0
	}
	return (dbm + 100) * 2
}

func SignalBars(dbm int, known bool, ascii bool) string {
	percent := SignalPercent(dbm, known)
	if percent < 0 {
		return "?"
	}
	level := percent*4/100 + 1
	if level > 4 {
		level = 4
	}
	if ascii {
		return "|" + strings.Repeat("=", level) + strings.Repeat("-", 4-level)
	}
	bars := []string{"▁", "▂", "▄", "█"}
	var out strings.Builder
	for i := 0; i < 4; i++ {
		if i < level {
			out.WriteString(bars[i])
		} else {
			out.WriteString("_")
		}
	}
	return out.String()
}

func BandForFrequency(mhz int) string {
	switch {
	case mhz >= 5925:
		return "6 GHz"
	case mhz >= 4900:
		return "5 GHz"
	case mhz > 0:
		return "2.4 GHz"
	default:
		return "unknown"
	}
}

func ChannelForFrequency(mhz int) int {
	switch {
	case mhz == 2484:
		return 14
	case mhz >= 2412 && mhz <= 2472:
		return (mhz - 2407) / 5
	case mhz >= 5000 && mhz <= 5895:
		return (mhz - 5000) / 5
	case mhz >= 5955 && mhz <= 7115:
		return (mhz - 5950) / 5
	default:
		return 0
	}
}

// GroupNetworks groups BSSs by their raw SSID and keeps the strongest BSS first.
func GroupNetworks(bsss []BSS) []Network {
	bySSID := make(map[string]*Network)
	order := make([]string, 0, len(bsss))
	for _, bss := range bsss {
		key := bss.SSID
		n, ok := bySSID[key]
		if !ok {
			n = &Network{SSID: SanitizeSSID(key), RawSSID: key, InRange: true, SignalKnown: true}
			bySSID[key] = n
			order = append(order, key)
		}
		n.BSSs = append(n.BSSs, bss)
	}
	result := make([]Network, 0, len(order))
	for _, key := range order {
		n := bySSID[key]
		sort.SliceStable(n.BSSs, func(i, j int) bool { return n.BSSs[i].SignalDBM > n.BSSs[j].SignalDBM })
		best := n.BSSs[0]
		n.Security = best.Security
		n.SignalDBM = best.SignalDBM
		n.Band = best.Band
		if n.Band == "" {
			n.Band = BandForFrequency(best.Frequency)
		}
		n.Channel = best.Channel
		if n.Channel == 0 {
			n.Channel = ChannelForFrequency(best.Frequency)
		}
		result = append(result, *n)
	}
	return result
}

type SortMode int

const (
	SortDefault SortMode = iota
	SortSignal
	SortName
	SortSecurity
)

func (s SortMode) Next() SortMode { return (s + 1) % 4 }

func SortNetworks(networks []Network, mode SortMode) {
	sort.SliceStable(networks, func(i, j int) bool {
		a, b := networks[i], networks[j]
		if mode == SortDefault {
			if a.Connected != b.Connected {
				return a.Connected
			}
			if a.Saved != b.Saved {
				return a.Saved
			}
		}
		switch mode {
		case SortName:
			return strings.ToLower(a.SSID) < strings.ToLower(b.SSID)
		case SortSecurity:
			if a.Security != b.Security {
				return a.Security < b.Security
			}
			return strings.ToLower(a.SSID) < strings.ToLower(b.SSID)
		default:
			return a.SignalDBM > b.SignalDBM
		}
	})
}

func FilterNetworks(networks []Network, filter string) []Network {
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter == "" {
		return append([]Network(nil), networks...)
	}
	out := make([]Network, 0, len(networks))
	for _, n := range networks {
		if strings.Contains(strings.ToLower(n.SSID), filter) {
			out = append(out, n)
		}
	}
	return out
}
