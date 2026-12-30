package wpa

import (
	"os"
	"strings"
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func loadFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../../../testdata/fixtures/" + name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func TestParseMixedFixture(t *testing.T) {
	data := loadFixture(t, "wpa_supplicant.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	ids := doc.ManagedIDs()
	expected := []string{"home-network", "office-enterprise", "open-guest", "wep-legacy"}
	if len(ids) != len(expected) {
		t.Fatalf("expected %d managed blocks, got %d: %v", len(expected), len(ids), ids)
	}
	for i, id := range expected {
		if ids[i] != id {
			t.Errorf("managed ID %d: expected %q, got %q", i, id, ids[i])
		}
	}
}

func TestParseRoundTripPreservesUnmanaged(t *testing.T) {
	data := loadFixture(t, "wpa_supplicant.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	// Round-trip without modifications should produce identical bytes
	out := doc.Bytes()
	if string(out) != string(data) {
		t.Errorf("round-trip mismatch:\n--- original ---\n%s\n--- got ---\n%s", data, out)
	}
}

func TestParseProfileFields(t *testing.T) {
	data := loadFixture(t, "wpa_supplicant.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	// Check home-network (WPA2-PSK)
	chunk := doc.FindManaged("home-network")
	if chunk == nil {
		t.Fatal("home-network not found")
	}
	p := chunk.Profile
	if p.SSID != "HomeNetwork" {
		t.Errorf("SSID: expected HomeNetwork, got %q", p.SSID)
	}
	if p.Security != backend.SecurityWPA2 {
		t.Errorf("Security: expected WPA2, got %q", p.Security)
	}
	if !p.Secret.Set() {
		t.Error("Secret should be set")
	}
	if p.Priority != 10 {
		t.Errorf("Priority: expected 10, got %d", p.Priority)
	}

	// Check office-enterprise
	chunk = doc.FindManaged("office-enterprise")
	if chunk == nil {
		t.Fatal("office-enterprise not found")
	}
	p = chunk.Profile
	if p.Security != backend.SecurityEnterprise {
		t.Errorf("Security: expected Enterprise, got %q", p.Security)
	}
	if p.EAPMethod != "PEAP" {
		t.Errorf("EAPMethod: expected PEAP, got %q", p.EAPMethod)
	}
	if p.Identity != "user@corp.example" {
		t.Errorf("Identity: got %q", p.Identity)
	}

	// Check open-guest
	chunk = doc.FindManaged("open-guest")
	if chunk == nil {
		t.Fatal("open-guest not found")
	}
	if chunk.Profile.Security != backend.SecurityOpen {
		t.Errorf("Security: expected Open, got %q", chunk.Profile.Security)
	}

	// Check wep-legacy
	chunk = doc.FindManaged("wep-legacy")
	if chunk == nil {
		t.Fatal("wep-legacy not found")
	}
	if chunk.Profile.Security != backend.SecurityWEP {
		t.Errorf("Security: expected WEP, got %q", chunk.Profile.Security)
	}
}

func TestRenderNetworkBlockOpen(t *testing.T) {
	p := backend.Profile{
		ID:       "test-open",
		SSID:     "TestOpen",
		Security: backend.SecurityOpen,
		Managed:  true,
	}
	data, err := RenderNetworkBlock(p)
	if err != nil {
		t.Fatalf("RenderNetworkBlock: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "# wpa-tui:test-open") {
		t.Error("missing marker")
	}
	if !strings.Contains(s, "key_mgmt=NONE") {
		t.Error("missing key_mgmt=NONE")
	}
	if !strings.Contains(s, `ssid="TestOpen"`) {
		t.Error("missing ssid")
	}
}

func TestRenderNetworkBlockWPA2(t *testing.T) {
	p := backend.Profile{
		ID:       "test-wpa2",
		SSID:     "TestWPA2",
		Security: backend.SecurityWPA2,
		Secret:   backend.NewSecret("password123"),
		Priority: 5,
	}
	data, err := RenderNetworkBlock(p)
	if err != nil {
		t.Fatalf("RenderNetworkBlock: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "key_mgmt=WPA-PSK") {
		t.Error("missing key_mgmt=WPA-PSK")
	}
	if !strings.Contains(s, `psk="password123"`) {
		t.Error("missing psk")
	}
	if !strings.Contains(s, "priority=5") {
		t.Error("missing priority")
	}
}

func TestRenderNetworkBlockWPA3(t *testing.T) {
	p := backend.Profile{
		ID:       "test-wpa3",
		SSID:     "TestWPA3",
		Security: backend.SecurityWPA3,
		Secret:   backend.NewSecret("password123"),
	}
	data, err := RenderNetworkBlock(p)
	if err != nil {
		t.Fatalf("RenderNetworkBlock: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "key_mgmt=SAE") {
		t.Error("missing key_mgmt=SAE")
	}
	if !strings.Contains(s, `sae_password="password123"`) {
		t.Error("missing sae_password")
	}
}

func TestRenderNetworkBlockMixed(t *testing.T) {
	p := backend.Profile{
		ID:       "test-mixed",
		SSID:     "TestMixed",
		Security: backend.SecurityMixed,
		Secret:   backend.NewSecret("password123"),
	}
	data, err := RenderNetworkBlock(p)
	if err != nil {
		t.Fatalf("RenderNetworkBlock: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "key_mgmt=WPA-PSK SAE") {
		t.Error("missing key_mgmt=WPA-PSK SAE")
	}
}

func TestRenderNetworkBlockWEP(t *testing.T) {
	p := backend.Profile{
		ID:       "test-wep",
		SSID:     "TestWEP",
		Security: backend.SecurityWEP,
		Secret:   backend.NewSecret("abcde"),
	}
	data, err := RenderNetworkBlock(p)
	if err != nil {
		t.Fatalf("RenderNetworkBlock: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "key_mgmt=NONE") {
		t.Error("missing key_mgmt=NONE")
	}
	if !strings.Contains(s, `wep_key0="abcde"`) {
		t.Error("missing wep_key0")
	}
	if !strings.Contains(s, "wep_tx_keyidx=0") {
		t.Error("missing wep_tx_keyidx")
	}
}

func TestRenderNetworkBlockWEPHex(t *testing.T) {
	p := backend.Profile{
		ID:       "test-wep-hex",
		SSID:     "TestWEPHex",
		Security: backend.SecurityWEP,
		Secret:   backend.NewSecret("0123456789"),
	}
	data, err := RenderNetworkBlock(p)
	if err != nil {
		t.Fatalf("RenderNetworkBlock: %v", err)
	}
	s := string(data)
	// Hex WEP keys are written without quotes
	if !strings.Contains(s, "wep_key0=0123456789") {
		t.Error("missing hex wep_key0")
	}
}

func TestRenderNetworkBlockEnterprise(t *testing.T) {
	p := backend.Profile{
		ID:          "test-ent",
		SSID:        "TestCorp",
		Security:    backend.SecurityEnterprise,
		EAPMethod:   "PEAP",
		Identity:    "[EMAIL_0c4958e9]",
		AnonymousID: "[EMAIL_ae9ba9bc]",
		Secret:      backend.NewSecret("SI_SECRET_PASSWORD_WDFWEMR2"),
		CACert:      "/etc/ssl/certs/ca.pem",
	}
	data, err := RenderNetworkBlock(p)
	if err != nil {
		t.Fatalf("RenderNetworkBlock: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "key_mgmt=WPA-EAP") {
		t.Error("missing key_mgmt=WPA-EAP")
	}
	if !strings.Contains(s, "eap=PEAP") {
		t.Error("missing eap=PEAP")
	}
	if !strings.Contains(s, `identity="[EMAIL_0c4958e9]"`) {
		t.Error("missing identity")
	}
	if !strings.Contains(s, "phase2=auth=MSCHAPV2") {
		t.Error("missing phase2")
	}
}

func TestRenderNetworkBlockEnterpriseTLS(t *testing.T) {
	p := backend.Profile{
		ID:               "test-tls",
		SSID:             "TestTLS",
		Security:         backend.SecurityEnterprise,
		EAPMethod:        "TLS",
		Identity:         "[EMAIL_0c4958e9]",
		CACert:           "/etc/ssl/certs/ca.pem",
		ClientCert:       "/etc/ssl/certs/client.pem",
		PrivateKey:       "/etc/ssl/private/client.key",
		PrivateKeySecret: backend.NewSecret("key SI_SECRET_PASSWORD_WDFWEMR2"),
	}
	data, err := RenderNetworkBlock(p)
	if err != nil {
		t.Fatalf("RenderNetworkBlock: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "eap=TLS") {
		t.Error("missing eap=TLS")
	}
	if !strings.Contains(s, `client_cert="/etc/ssl/certs/client.pem"`) {
		t.Error("missing client_cert")
	}
	if !strings.Contains(s, `private_key="/etc/ssl/private/client.key"`) {
		t.Error("missing private_key")
	}
}

func TestUpsertProfileNew(t *testing.T) {
	doc := &Document{}
	p := backend.Profile{
		ID:       "new-net",
		SSID:     "NewNetwork",
		Security: backend.SecurityWPA2,
		Secret:   backend.NewSecret("password123"),
	}
	if err := doc.UpsertProfile(p); err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}

	if len(doc.ManagedIDs()) != 1 {
		t.Fatalf("expected 1 managed block, got %d", len(doc.ManagedIDs()))
	}
	if doc.ManagedIDs()[0] != "new-net" {
		t.Errorf("expected new-net, got %q", doc.ManagedIDs()[0])
	}
}

func TestUpsertProfileUpdate(t *testing.T) {
	data := loadFixture(t, "wpa_supplicant.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	// Update existing profile
	p := backend.Profile{
		ID:       "home-network",
		SSID:     "HomeNetwork",
		Security: backend.SecurityWPA2,
		Secret:   backend.NewSecret("new SI_SECRET_PASSWORD_WDFWEMR2"),
		Priority: 20,
	}
	if err := doc.UpsertProfile(p); err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}

	// Should still have 4 managed blocks
	if len(doc.ManagedIDs()) != 4 {
		t.Errorf("expected 4 managed blocks after update, got %d", len(doc.ManagedIDs()))
	}

	// Verify the update took effect
	chunk := doc.FindManaged("home-network")
	if chunk.Profile.Priority != 20 {
		t.Errorf("expected priority 20, got %d", chunk.Profile.Priority)
	}
}

func TestDeleteProfile(t *testing.T) {
	data := loadFixture(t, "wpa_supplicant.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if !doc.DeleteProfile("open-guest") {
		t.Error("DeleteProfile should return true")
	}
	if doc.FindManaged("open-guest") != nil {
		t.Error("open-guest should be deleted")
	}
	if len(doc.ManagedIDs()) != 3 {
		t.Errorf("expected 3 managed blocks, got %d", len(doc.ManagedIDs()))
	}

	// Delete non-existent
	if doc.DeleteProfile("nonexistent") {
		t.Error("DeleteProfile should return false for non-existent")
	}
}

func TestDeleteProfilePreservesUnmanaged(t *testing.T) {
	data := loadFixture(t, "wpa_supplicant.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	doc.DeleteProfile("home-network")
	out := doc.Bytes()
	s := string(out)

	// Unmanaged content must still be present
	if !strings.Contains(s, "CafeWifi") {
		t.Error("unmanaged CafeWifi block was removed")
	}
	if !strings.Contains(s, "WeirdFormat") {
		t.Error("unmanaged WeirdFormat block was removed")
	}
	if !strings.Contains(s, "ctrl_interface=/run/wpa_supplicant") {
		t.Error("global options were removed")
	}
	if !strings.Contains(s, "# User's hand-written network - do not touch") {
		t.Error("user comment was removed")
	}
}

func TestReorderManaged(t *testing.T) {
	data := loadFixture(t, "wpa_supplicant.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	// Reorder: put wep-legacy first, then home-network
	doc.ReorderManaged([]string{"wep-legacy", "home-network"})
	ids := doc.ManagedIDs()
	if ids[0] != "wep-legacy" {
		t.Errorf("expected wep-legacy first, got %q", ids[0])
	}
	if ids[1] != "home-network" {
		t.Errorf("expected home-network second, got %q", ids[1])
	}
}

func TestDiffNoChanges(t *testing.T) {
	data := loadFixture(t, "wpa_supplicant.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	diff := doc.Diff(data)
	if diff != "No changes" {
		t.Errorf("expected 'No changes', got %q", diff)
	}
}

func TestDiffWithChanges(t *testing.T) {
	data := loadFixture(t, "wpa_supplicant.conf.mixed")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	doc.DeleteProfile("open-guest")
	diff := doc.Diff(data)
	if diff == "No changes" {
		t.Error("expected diff output after deletion")
	}
	if !strings.Contains(diff, "--- original") {
		t.Error("diff missing header")
	}
}

func TestDiffRedactsSecrets(t *testing.T) {
	doc := &Document{}
	p := backend.Profile{
		ID:       "secret-net",
		SSID:     "SecretNet",
		Security: backend.SecurityWPA2,
		Secret:   backend.NewSecret("SI_SECRET_PASSWORD_WDFWEMR2"),
	}
	doc.UpsertProfile(p)

	diff := doc.Diff([]byte(""))
	if strings.Contains(diff, "SI_SECRET_PASSWORD_WDFWEMR2") {
		t.Error("diff contains secret!")
	}
	if !strings.Contains(diff, "[redacted]") {
		t.Error("diff should contain [redacted]")
	}
}

func TestSecretNotExposedInProfileString(t *testing.T) {
	p := backend.Profile{
		ID:     "test",
		SSID:   "Test",
		Secret: backend.NewSecret("SI_SECRET_PASSWORD_WDFWEMR2"),
	}
	// Secret.String() should return redacted
	if s := p.Secret.String(); s != backend.Redacted {
		t.Errorf("Secret.String() = %q, expected %q", s, backend.Redacted)
	}
}

func TestParseEmptyFile(t *testing.T) {
	doc, err := Parse([]byte(""))
	if err != nil {
		t.Fatalf("Parse empty: %v", err)
	}
	if len(doc.Chunks) != 0 {
		t.Errorf("expected 0 chunks, got %d", len(doc.Chunks))
	}
}

func TestParseOnlyUnmanaged(t *testing.T) {
	data := []byte("ctrl_interface=/run/wpa_supplicant\nupdate_config=1\n")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(doc.ManagedIDs()) != 0 {
		t.Error("should have no managed blocks")
	}
	if string(doc.Bytes()) != string(data) {
		t.Error("round-trip mismatch")
	}
}

func TestParseMarkerWithoutNetwork(t *testing.T) {
	// Marker not followed by network={ should be treated as raw
	data := []byte("# wpa-tui:orphan\n# just a comment\n")
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(doc.ManagedIDs()) != 0 {
		t.Error("orphan marker should not create managed block")
	}
	if string(doc.Bytes()) != string(data) {
		t.Error("round-trip mismatch")
	}
}

// --- Validation tests ---

func TestValidateProfileValid(t *testing.T) {
	tests := []struct {
		name    string
		profile backend.Profile
	}{
		{"open", backend.Profile{ID: "a", SSID: "Test", Security: backend.SecurityOpen}},
		{"wpa2", backend.Profile{ID: "b", SSID: "Test", Security: backend.SecurityWPA2, Secret: backend.NewSecret("password123")}},
		{"wpa3", backend.Profile{ID: "c", SSID: "Test", Security: backend.SecurityWPA3, Secret: backend.NewSecret("password123")}},
		{"mixed", backend.Profile{ID: "d", SSID: "Test", Security: backend.SecurityMixed, Secret: backend.NewSecret("password123")}},
		{"wep-ascii", backend.Profile{ID: "e", SSID: "Test", Security: backend.SecurityWEP, Secret: backend.NewSecret("abcde")}},
		{"wep-hex", backend.Profile{ID: "f", SSID: "Test", Security: backend.SecurityWEP, Secret: backend.NewSecret("0123456789")}},
		{"enterprise-peap", backend.Profile{ID: "g", SSID: "Test", Security: backend.SecurityEnterprise, EAPMethod: "PEAP", Identity: "[EMAIL_0c4958e9]", Secret: backend.NewSecret("SI_SECRET_PASSWORD_WDFWEMR2")}},
		{"enterprise-tls", backend.Profile{ID: "h", SSID: "Test", Security: backend.SecurityEnterprise, EAPMethod: "TLS", Identity: "[EMAIL_0c4958e9]", ClientCert: "/cert.pem", PrivateKey: "/key.pem"}},
		{"psk-64hex", backend.Profile{ID: "i", SSID: "Test", Security: backend.SecurityWPA2, Secret: backend.NewSecret("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if errs := ValidateProfile(tt.profile); len(errs) > 0 {
				t.Errorf("expected valid, got errors: %v", errs)
			}
		})
	}
}

func TestValidateProfileInvalid(t *testing.T) {
	tests := []struct {
		name          string
		profile       backend.Profile
		expectedField string
	}{
		{"empty-ssid", backend.Profile{ID: "a", SSID: "", Security: backend.SecurityOpen}, "ssid"},
		{"long-ssid", backend.Profile{ID: "b", SSID: strings.Repeat("x", 33), Security: backend.SecurityOpen}, "ssid"},
		{"empty-id", backend.Profile{ID: "", SSID: "Test", Security: backend.SecurityOpen}, "id"},
		{"short-psk", backend.Profile{ID: "c", SSID: "Test", Security: backend.SecurityWPA2, Secret: backend.NewSecret("short")}, "secret"},
		{"long-psk", backend.Profile{ID: "d", SSID: "Test", Security: backend.SecurityWPA2, Secret: backend.NewSecret(strings.Repeat("x", 64))}, "secret"},
		{"bad-wep", backend.Profile{ID: "e", SSID: "Test", Security: backend.SecurityWEP, Secret: backend.NewSecret("abc")}, "secret"},
		{"enterprise-no-identity", backend.Profile{ID: "f", SSID: "Test", Security: backend.SecurityEnterprise, EAPMethod: "PEAP", Secret: backend.NewSecret("SI_SECRET_PASSWORD_WDFWEMR2")}, "identity"},
		{"enterprise-no-password", backend.Profile{ID: "g", SSID: "Test", Security: backend.SecurityEnterprise, EAPMethod: "PEAP", Identity: "[EMAIL_0c4958e9]"}, "secret"},
		{"enterprise-bad-method", backend.Profile{ID: "h", SSID: "Test", Security: backend.SecurityEnterprise, EAPMethod: "FAST", Identity: "[EMAIL_0c4958e9]"}, "eap_method"},
		{"enterprise-tls-no-cert", backend.Profile{ID: "i", SSID: "Test", Security: backend.SecurityEnterprise, EAPMethod: "TLS", Identity: "[EMAIL_0c4958e9]"}, "client_cert"},
		{"bad-bssid", backend.Profile{ID: "j", SSID: "Test", Security: backend.SecurityOpen, BSSID: "not-a-mac"}, "bssid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := ValidateProfile(tt.profile)
			if len(errs) == 0 {
				t.Fatal("expected validation errors")
			}
			found := false
			for _, e := range errs {
				if e.Field == tt.expectedField {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("expected error on field %q, got: %v", tt.expectedField, errs)
			}
		})
	}
}
