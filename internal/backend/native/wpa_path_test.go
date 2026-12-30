package native

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeFakeProcCmdline(t *testing.T, procRoot, pid, cmdline string) {
	t.Helper()
	dir := filepath.Join(procRoot, pid)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmdline"), []byte(cmdline), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDetectWPAConfigPathFromInjectedProc(t *testing.T) {
	proc := t.TempDir()
	writeFakeProcCmdline(t, proc, "1", "systemd\x00--system\x00")
	writeFakeProcCmdline(t, proc, "2", "wpa_supplicant\x00-c\x00/etc/wpa_supplicant/wpa_supplicant-wlan0.conf\x00")
	writeFakeProcCmdline(t, proc, "10", "/usr/sbin/wpa_supplicant\x00-B\x00-c/etc/wpa_supplicant/wpa_supplicant-wlan1.conf\x00")
	writeFakeProcCmdline(t, proc, "11", "wpa_supplicant\x00-Dnl80211\x00")
	if err := os.MkdirAll(filepath.Join(proc, "self"), 0o700); err != nil {
		t.Fatal(err)
	}

	if got := detectWPAConfigPath(proc, func(string) bool { return false }); got != "/etc/wpa_supplicant/wpa_supplicant-wlan0.conf" {
		t.Fatalf("detected = %q", got)
	}
	existing := map[string]bool{"/etc/wpa_supplicant/wpa_supplicant-wlan1.conf": true}
	if got := detectWPAConfigPath(proc, func(path string) bool { return existing[path] }); got != "/etc/wpa_supplicant/wpa_supplicant-wlan1.conf" {
		t.Fatalf("existing candidate not preferred: %q", got)
	}
	if got := detectWPAConfigPath(filepath.Join(proc, "missing"), nil); got != "" {
		t.Fatalf("missing proc root returned %q", got)
	}
	if got := detectWPAConfigPath(t.TempDir(), nil); got != "" {
		t.Fatalf("empty proc root returned %q", got)
	}
}

func TestWPACmdlineArgumentParsing(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"separate", []string{"-B", "-c", "/etc/wpa.conf"}, "/etc/wpa.conf"},
		{"attached", []string{"-c/etc/wpa.conf"}, "/etc/wpa.conf"},
		{"missing value", []string{"-c"}, ""},
		{"next option", []string{"-c", "-B"}, ""},
		{"empty attached", []string{"-c"}, ""},
		{"unrelated", []string{"-Dnl80211", "-iwlan0"}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := wpaConfigArg(test.args); got != test.want {
				t.Fatalf("wpaConfigArg(%v) = %q, want %q", test.args, got, test.want)
			}
		})
	}
}

func TestNewBackendDetectsWPAConfigWithInjectedProcAndFallback(t *testing.T) {
	proc := t.TempDir()
	want := "/etc/wpa_supplicant/wpa_supplicant-wlp2s0.conf"
	writeFakeProcCmdline(t, proc, "42", "wpa_supplicant\x00-c\x00"+want+"\x00")
	options := Options{
		InitSystem: "unknown", ProcDir: proc,
		EffectiveUID: func() int { return 0 },
		LookPath:     func(string) (string, error) { return "", errors.New("not found") },
		PathExists:   func(string) bool { return false },
		Now:          func() time.Time { return time.Unix(1700000000, 0).UTC() },
	}
	b := NewBackend(&nativeTestRunner{}, options)
	if b.options.WPAConfig != want {
		t.Fatalf("detected WPAConfig = %q, want %q", b.options.WPAConfig, want)
	}

	fallbackOptions := options
	fallbackOptions.ProcDir = t.TempDir()
	b = NewBackend(&nativeTestRunner{}, fallbackOptions)
	if b.options.WPAConfig != DefaultOptions().WPAConfig {
		t.Fatalf("fallback WPAConfig = %q, want %q", b.options.WPAConfig, DefaultOptions().WPAConfig)
	}

	explicit := options
	explicit.WPAConfig = "/custom/wpa.conf"
	b = NewBackend(&nativeTestRunner{}, explicit)
	if b.options.WPAConfig != "/custom/wpa.conf" {
		t.Fatalf("explicit WPAConfig was overridden: %q", b.options.WPAConfig)
	}
}
