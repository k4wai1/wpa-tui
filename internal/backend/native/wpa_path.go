package native

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// detectWPAConfigPath inspects procRoot for a running wpa_supplicant process
// and returns the configuration path passed with -c. It returns an empty
// string when no candidate is found or procRoot cannot be read; callers keep
// the documented global configuration path as the fallback. The function is
// pure with respect to the injected procRoot so tests never inspect /proc.
func detectWPAConfigPath(procRoot string, exists func(string) bool) string {
	if procRoot == "" {
		procRoot = "/proc"
	}
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return ""
	}
	var pids []string
	for _, entry := range entries {
		if entry.IsDir() && isNumeric(entry.Name()) {
			pids = append(pids, entry.Name())
		}
	}
	sort.Strings(pids)
	var candidates []string
	for _, pid := range pids {
		data, err := os.ReadFile(filepath.Join(procRoot, pid, "cmdline"))
		if err != nil || len(data) == 0 {
			continue
		}
		args := strings.Split(strings.TrimRight(string(data), "\x00"), "\x00")
		if len(args) == 0 || filepath.Base(args[0]) != "wpa_supplicant" {
			continue
		}
		if path := wpaConfigArg(args[1:]); path != "" {
			candidates = append(candidates, path)
		}
	}
	if len(candidates) == 0 {
		return ""
	}
	sort.Strings(candidates)
	if exists != nil {
		for _, candidate := range candidates {
			if exists(candidate) {
				return candidate
			}
		}
	}
	return candidates[0]
}

// wpaConfigArg extracts the value of -c / -c<path> from wpa_supplicant argv.
func wpaConfigArg(args []string) string {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-c":
			if i+1 < len(args) && args[i+1] != "" && !strings.HasPrefix(args[i+1], "-") {
				return args[i+1]
			}
		case strings.HasPrefix(arg, "-c") && len(arg) > 2:
			return arg[2:]
		}
	}
	return ""
}

func isNumeric(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
