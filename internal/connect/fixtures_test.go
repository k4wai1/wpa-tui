package connect

import (
	"os"
	"strings"
	"testing"
)

func TestConnectionFixturesArePresentAndSanitized(t *testing.T) {
	files := []string{
		"../../testdata/fixtures/wpa_cli-status.txt",
		"../../testdata/fixtures/dhcpcd-log.txt",
		"../../testdata/fixtures/wpa_supplicant.conf.sample",
	}
	for _, name := range files {
		content, err := os.ReadFile(name)
		if err != nil {
			t.Errorf("read %s: %v", name, err)
			continue
		}
		text := string(content)
		if strings.TrimSpace(text) == "" {
			t.Errorf("%s is empty", name)
		}
		for _, forbidden := range []string{"wpa-test-password", "enterprise-test-password", "replacement-1-password", "initial-password"} {
			if strings.Contains(text, forbidden) {
				t.Errorf("%s contains test credential material", name)
			}
		}
	}
}
