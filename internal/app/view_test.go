package app

import (
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/app/screens"
	"github.com/k4wai1/wpa-tui/internal/backend"
)

var update = flag.Bool("update", false, "update golden files")

func TestViewGolden(t *testing.T) {
	for _, size := range []struct{ width, height int }{{80, 24}, {60, 18}, {120, 40}} {
		model := NewModel(nil)
		model.Width, model.Height = size.width, size.height
		model.BackendName = "native"
		model.Interface = "wlan0"
		model.Radio = backend.RadioOn
		model.Connection = backend.ConnectionState{Status: backend.ConnectionConnected, SSID: "Example", IPv4: "192.0.2.2", SignalDBM: -55, SignalKnown: true}
		model.State = StateConnected
		networks := model.Screens[SectionNetworks].(*screens.NetworksModel)
		networks.SetScanResult(backend.ScanResult{
			Interface: "wlan0", Timestamp: time.Unix(1700000000, 0).UTC(),
			Networks: []backend.Network{{SSID: "Example", RawSSID: "Example", Security: "WPA2", Band: "5 GHz", InRange: true, SignalKnown: true, SignalDBM: -55}},
		}, map[string]bool{"Example": true}, "Example")
		name := filepath.Join("testdata", "view_"+strconv.Itoa(size.width)+"x"+strconv.Itoa(size.height)+".golden")
		assertGolden(t, name, model.View())
	}
}

func TestSmallAndModalGolden(t *testing.T) {
	model := NewModel(nil)
	model.Width, model.Height = 59, 17
	assertGolden(t, filepath.Join("testdata", "small.golden"), model.View())
	model.Width, model.Height = 80, 24
	model.Modal = Modal{Kind: ModalConfirm, Title: "Forget network?", Body: "This removes the saved profile and its credentials.", Options: []string{"Cancel", "Forget"}, Selected: 0}
	assertGolden(t, filepath.Join("testdata", "confirm.golden"), model.View())
}

func assertGolden(t *testing.T, path, actual string) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(actual), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	expected, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(expected) != actual {
		t.Fatalf("golden mismatch %s\nexpected:\n%s\nactual:\n%s", path, expected, actual)
	}
}
