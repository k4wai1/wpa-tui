package native

import (
	"context"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

var requiredToolNames = []string{"ip", "rfkill", "wpa_supplicant", "wpa_cli", "dhcpcd", "iw"}

// ToolResolver resolves tools without ever invoking a shell. LookPath and
// RunVersion are injectable so detection tests remain hermetic.
type ToolResolver struct {
	LookPath   func(string) (string, error)
	RunVersion func(context.Context, string) (string, error)
}

func NewToolResolver() *ToolResolver {
	return &ToolResolver{LookPath: exec.LookPath}
}

func (r *ToolResolver) Detect(ctx context.Context, names []string) (map[string]backend.ToolInfo, []string) {
	if r == nil {
		r = NewToolResolver()
	}
	lookPath := r.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	tools := make(map[string]backend.ToolInfo, len(names))
	var missing []string
	for _, name := range names {
		path, err := lookPath(name)
		info := backend.ToolInfo{Path: path, Present: err == nil}
		if err != nil {
			missing = append(missing, name)
		} else if r.RunVersion != nil {
			info.Version, _ = r.RunVersion(ctx, path)
		}
		tools[name] = info
	}
	sort.Strings(missing)
	return tools, missing
}

func detectInitSystem(exists func(string) bool, lookPath func(string) (string, error)) string {
	if exists == nil {
		exists = func(path string) bool {
			_, err := os.Stat(path)
			return err == nil
		}
	}
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	switch {
	case exists("/run/runit"):
		return "runit"
	case exists("/run/systemd/system"):
		return "systemd"
	case exists("/run/openrc"):
		return "openrc"
	}
	// Presence of the controller is a best-effort fallback for chroots and
	// tests; real init directory evidence always has priority.
	if _, err := lookPath("sv"); err == nil {
		return "runit"
	}
	if _, err := lookPath("systemctl"); err == nil {
		return "systemd"
	}
	if _, err := lookPath("rc-service"); err == nil {
		return "openrc"
	}
	return "unknown"
}

func toolVersion(ctx context.Context, runner backend.Runner, path string) (string, error) {
	if runner == nil {
		return "", nil
	}
	result, err := runner.Run(ctx, []string{path, "--version"}, nil, 2*time.Second)
	if err != nil {
		return "", err
	}
	output := strings.TrimSpace(result.Stdout + " " + result.Stderr)
	if index := strings.IndexByte(output, '\n'); index >= 0 {
		output = output[:index]
	}
	if len(output) > 256 {
		output = output[:256]
	}
	return output, nil
}
