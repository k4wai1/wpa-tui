package backend

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestSecretNeverFormatsOrMarshalsValue(t *testing.T) {
	const secret = "correct-horse-battery-staple"
	s := NewSecret(secret)
	for name, value := range map[string]string{"string": s.String(), "go-string": s.GoString(), "credentials": (Credentials{Secret: s}).String()} {
		if strings.Contains(value, secret) {
			t.Fatalf("%s leaked secret: %q", name, value)
		}
	}
	encoded, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), secret) {
		t.Fatalf("JSON leaked secret: %s", encoded)
	}
	if s.Reveal() != secret {
		t.Fatal("secret did not round-trip")
	}
}

func TestValidateCredentials(t *testing.T) {
	valid := []Credentials{
		{Security: SecurityOpen},
		{Security: SecurityWEP, Secret: NewSecret("abcde")},
		{Security: SecurityWEP, Secret: NewSecret("0123456789")},
		{Security: SecurityWPA2, Secret: NewSecret("password")},
		{Security: SecurityWPA3, Secret: NewSecret(strings.Repeat("a", 64))},
		{Security: SecurityEnterprise, Identity: "user", EAPMethod: "PEAP", Secret: NewSecret("password")},
		{Security: SecurityEnterprise, Identity: "user", EAPMethod: "TLS", ClientCert: "client", PrivateKey: "key"},
	}
	for _, credential := range valid {
		if err := ValidateCredentials(credential); err != nil {
			t.Errorf("valid %s rejected: %v", credential.Security, err)
		}
	}
	invalid := []Credentials{{Security: SecurityWPA2, Secret: NewSecret("short")}, {Security: SecurityWEP, Secret: NewSecret("bad")}, {Security: SecurityEnterprise, EAPMethod: "PEAP"}, {Security: "unknown"}}
	for _, credential := range invalid {
		if err := ValidateCredentials(credential); err == nil {
			t.Errorf("invalid %s accepted", credential.Security)
		}
	}
}

func TestNormalizeErrors(t *testing.T) {
	if got := Normalize(context.DeadlineExceeded).Code; got != "WPA-TUI-E017" {
		t.Fatalf("deadline: %s", got)
	}
	if got := Normalize(context.Canceled).Code; got != "WPA-TUI-E017" {
		t.Fatalf("cancel: %s", got)
	}
	if got := Normalize(errors.New("permission denied")).Code; got != "WPA-TUI-E015" {
		t.Fatalf("permission: %s", got)
	}
	original := NewError("E009", "DHCP timeout", "No lease", "Retry", "detail")
	if Normalize(original) != original {
		t.Fatal("application error not preserved")
	}
	if !strings.Contains(original.Presentation(true), "detail") || strings.Contains(original.Presentation(false), "detail") {
		t.Fatal("debug detail visibility incorrect")
	}
}

func TestGroupSortFilterAndSanitize(t *testing.T) {
	bsss := []BSS{{SSID: "Cafe", SignalDBM: -80, Security: "WPA2", Frequency: 2412}, {SSID: "Cafe", SignalDBM: -40, Security: "WPA2", Frequency: 5180}, {SSID: "Bad\x1b[31m", SignalDBM: -60, Security: "Open", Frequency: 2437}}
	networks := GroupNetworks(bsss)
	if len(networks) != 2 {
		t.Fatalf("got %d networks", len(networks))
	}
	if networks[0].SignalDBM != -40 || networks[0].Band != "5 GHz" || networks[0].Channel != 36 {
		t.Fatalf("best BSS not selected: %+v", networks[0])
	}
	if strings.Contains(networks[1].SSID, "\x1b") {
		t.Fatalf("unsafe SSID: %q", networks[1].SSID)
	}
	networks[0].Connected = true
	SortNetworks(networks, SortDefault)
	if !networks[0].Connected {
		t.Fatal("connected network not first")
	}
	if got := len(FilterNetworks(networks, "cafe")); got != 1 {
		t.Fatalf("filter got %d", got)
	}
	if SignalPercent(-75, true) != 50 || SignalPercent(0, false) != -1 {
		t.Fatal("signal mapping incorrect")
	}
}
