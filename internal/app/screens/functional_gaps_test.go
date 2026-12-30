package screens

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/backend"
)

func connectRequestFromCommand(t *testing.T, cmd tea.Cmd) backend.ConnectRequest {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a connect command")
	}
	msg, ok := cmd().(ConnectRequestMsg)
	if !ok {
		t.Fatalf("expected ConnectRequestMsg, got %T", cmd())
	}
	return msg.Request
}

func TestConnectHiddenNetworkUsesEditableSSID(t *testing.T) {
	m := NewConnectModel(backend.Network{}, nil, true)
	m.CredForm.SetValue("ssid", "Hidden Lab")
	m.CredForm.SetValue("security", "WPA2")
	m.CredForm.SetValue("password", "correct-horse")

	request := connectRequestFromCommand(t, m.startConnect())
	if request.Network.SSID != "Hidden Lab" || request.Network.RawSSID != "Hidden Lab" {
		t.Fatalf("hidden SSID not copied to request: %+v", request.Network)
	}
	if request.Network.Security != string(backend.SecurityWPA2) {
		t.Fatalf("security = %q, want WPA2", request.Network.Security)
	}
	if request.Profile == nil || request.Profile.SSID != "Hidden Lab" || !request.Profile.Hidden {
		t.Fatalf("hidden profile was not built from the edited SSID: %+v", request.Profile)
	}
}

func TestConnectHiddenNetworkSecurityRebuildsCredentialFields(t *testing.T) {
	m := NewConnectModel(backend.Network{}, nil, true)
	m.CredForm.SetValue("ssid", "Hidden Enterprise")
	m.CredForm.SetValue("security", "Enterprise")
	m.rebuildCredentialsForm()
	for _, key := range []string{"identity", "eap_method", "password", "client_cert", "private_key", "private_key_password"} {
		if !m.hasCredentialField(key) {
			t.Errorf("Enterprise field %q is missing after security change", key)
		}
	}
}

func TestConnectPasswordRevealTogglesBothDirections(t *testing.T) {
	m := NewConnectModel(backend.Network{SSID: "Test", Security: "WPA2"}, nil, false)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	m = updated.(*ConnectModel)
	if m.CredForm.Fields[0].Input.Masked {
		t.Fatal("Ctrl+R did not reveal the password")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	m = updated.(*ConnectModel)
	if !m.CredForm.Fields[0].Input.Masked {
		t.Fatal("second Ctrl+R did not hide the password again")
	}
}

func TestConnectEnterpriseCredentialsMappingAndRedaction(t *testing.T) {
	const (
		password    = "enterprise-password"
		keyPassword = "private-key-password"
		clientCert  = "/fixtures/client.pem"
		privateKey  = "/fixtures/client-key.pem"
		caCert      = "/fixtures/ca.pem"
		identity    = "user@example.com"
		anonymousID = "anonymous@example.com"
	)
	m := NewConnectModel(backend.Network{SSID: "Corp", RawSSID: "Corp", Security: "Enterprise"}, nil, false)
	m.CredForm.SetValue("identity", identity)
	m.CredForm.SetValue("anonymous_id", anonymousID)
	m.CredForm.SetValue("eap_method", "TLS")
	m.CredForm.SetValue("password", password)
	m.CredForm.SetValue("ca_cert", caCert)
	m.CredForm.SetValue("client_cert", clientCert)
	m.CredForm.SetValue("private_key", privateKey)
	m.CredForm.SetValue("private_key_password", keyPassword)

	request := connectRequestFromCommand(t, m.startConnect())
	credentials := request.Credentials
	if credentials.Identity != identity || credentials.AnonymousID != anonymousID || credentials.EAPMethod != "TLS" {
		t.Fatalf("Enterprise identity fields not mapped: %+v", credentials)
	}
	if credentials.CACert != caCert || credentials.ClientCert != clientCert || credentials.PrivateKey != privateKey {
		t.Fatalf("Enterprise certificate paths not mapped: %+v", credentials)
	}
	if credentials.Secret.Reveal() != password || credentials.PrivateKeySecret.Reveal() != keyPassword {
		t.Fatal("Enterprise secrets were not mapped into dedicated Secret fields")
	}

	formatted := fmt.Sprintf("%v", credentials)
	encoded, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{password, keyPassword} {
		if strings.Contains(formatted, secret) || strings.Contains(string(encoded), secret) {
			t.Fatalf("secret leaked in formatted credentials or JSON request")
		}
	}
}

func TestConnectEnterprisePEAPAndTTLSValidatePassword(t *testing.T) {
	for _, method := range []string{"PEAP", "TTLS"} {
		t.Run(method, func(t *testing.T) {
			m := NewConnectModel(backend.Network{SSID: "Corp", Security: "Enterprise"}, nil, false)
			m.CredForm.SetValue("identity", "user")
			m.CredForm.SetValue("eap_method", method)
			m.CredForm.SetValue("password", "enterprise-password")
			request := connectRequestFromCommand(t, m.startConnect())
			if request.Credentials.EAPMethod != method || request.Credentials.Secret.Reveal() != "enterprise-password" {
				t.Fatalf("unexpected %s credentials: %+v", method, request.Credentials)
			}
		})
	}
}

func TestConnectAdvancedSettingsCarriedInProfile(t *testing.T) {
	m := NewConnectModel(backend.Network{SSID: "Static", RawSSID: "Static", Security: "WPA2"}, nil, false)
	m.CredForm.SetValue("password", "valid-password")
	m.CredForm.SetValue("save_profile", "no")
	values := map[string]string{
		"ipv4_mode":    "manual",
		"ipv4_addr":    "192.168.10.20",
		"ipv4_prefix":  "24",
		"ipv4_gw":      "192.168.10.1",
		"ipv4_dns":     "1.1.1.1, 9.9.9.9",
		"ipv4_domains": "example.com, lab.example.com",
		"ipv4_routes":  "10.0.0.0/8 via 192.168.10.1; 172.16.0.0/12 via 192.168.10.1",
		"ipv6_mode":    "manual",
		"ipv6_addr":    "2001:db8::20",
		"ipv6_prefix":  "64",
		"ipv6_gw":      "2001:db8::1",
		"ipv6_dns":     "2001:4860:4860::8888",
		"mtu":          "1400",
		"mac":          "02:00:00:00:00:20",
	}
	for key, value := range values {
		m.AdvancedForm.SetValue(key, value)
	}
	if !m.validateAdvanced() {
		t.Fatalf("valid advanced settings rejected: %+v", m.AdvancedForm.Fields)
	}

	request := connectRequestFromCommand(t, m.startConnect())
	profile := request.Profile
	if profile == nil {
		t.Fatal("advanced settings require a Profile even when SaveProfile is false")
	}
	if request.SaveProfile {
		t.Fatal("SaveProfile changed unexpectedly")
	}
	if !profile.Managed || !profile.Autoconnect {
		t.Fatal("new advanced profile lost the default managed/autoconnect metadata")
	}
	if profile.IPv4.Mode != backend.IPv4Manual || profile.IPv4.Address != "192.168.10.20" || profile.IPv4.Prefix != 24 || profile.IPv4.Gateway != "192.168.10.1" {
		t.Fatalf("unexpected IPv4 configuration: %+v", profile.IPv4)
	}
	if !reflect.DeepEqual(profile.IPv4.DNS, []string{"1.1.1.1", "9.9.9.9"}) || !reflect.DeepEqual(profile.IPv4.Domains, []string{"example.com", "lab.example.com"}) {
		t.Fatalf("DNS or domains not mapped: %+v", profile.IPv4)
	}
	wantRoutes := []backend.Route{{Destination: "10.0.0.0/8", Gateway: "192.168.10.1"}, {Destination: "172.16.0.0/12", Gateway: "192.168.10.1"}}
	if !reflect.DeepEqual(profile.IPv4.Routes, wantRoutes) {
		t.Fatalf("routes = %+v, want %+v", profile.IPv4.Routes, wantRoutes)
	}
	if profile.IPv6.Mode != backend.IPv6Manual || profile.IPv6.Address != "2001:db8::20" || profile.IPv6.Prefix != 64 || profile.IPv6.Gateway != "2001:db8::1" || !reflect.DeepEqual(profile.IPv6.DNS, []string{"2001:4860:4860::8888"}) {
		t.Fatalf("unexpected IPv6 configuration: %+v", profile.IPv6)
	}
	if profile.MTU != 1400 || profile.MAC != "02:00:00:00:00:20" {
		t.Fatalf("MTU/MAC not mapped: MTU=%d MAC=%q", profile.MTU, profile.MAC)
	}
}

func TestConnectAdvancedSettingsUseConfigValidators(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{"IPv4 gateway outside subnet", "ipv4_gw", "192.168.11.1"},
		{"DNS", "ipv4_dns", "not-an-ip"},
		{"search domain", "ipv4_domains", "bad_domain"},
		{"route", "ipv4_routes", "not-a-route"},
		{"IPv6 address", "ipv6_addr", "192.168.10.20"},
		{"MTU", "mtu", "100"},
		{"MAC", "mac", "not-a-mac"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			m := NewConnectModel(backend.Network{SSID: "Static", Security: "WPA2"}, nil, false)
			m.AdvancedForm.SetValue("ipv4_mode", "manual")
			m.AdvancedForm.SetValue("ipv4_addr", "192.168.10.20")
			m.AdvancedForm.SetValue("ipv4_prefix", "24")
			m.AdvancedForm.SetValue("ipv4_gw", "192.168.10.1")
			m.AdvancedForm.SetValue("ipv6_mode", "manual")
			m.AdvancedForm.SetValue("ipv6_addr", "2001:db8::20")
			m.AdvancedForm.SetValue("ipv6_prefix", "64")
			m.AdvancedForm.SetValue(test.key, test.value)
			if m.validateAdvanced() {
				t.Fatalf("invalid %s=%q passed validation", test.key, test.value)
			}
			if m.AdvancedForm.Value(test.key) == "" && test.key != "ipv4_routes" {
				t.Fatalf("test did not set %s", test.key)
			}
		})
	}
}

func TestSavedActionsEmitTypedMessages(t *testing.T) {
	m := NewSavedModel()
	m.SetProfiles(sampleProfiles())

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	auto, ok := cmd().(SetAutoconnectMsg)
	if !ok || auto.ProfileID != "prof-1" || auto.Autoconnect {
		t.Fatalf("unexpected autoconnect message: %#v", cmd())
	}
	if m.Profiles[0].Autoconnect {
		t.Fatal("local autoconnect value was not updated")
	}

	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	forget, ok := cmd().(ForgetMsg)
	if !ok || forget.ProfileID != "prof-1" {
		t.Fatalf("unexpected forget message: %#v", cmd())
	}

	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	edit, ok := cmd().(EditProfileMsg)
	if !ok || edit.ProfileID != "prof-1" {
		t.Fatalf("unexpected edit message: %#v", cmd())
	}

	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	connect, ok := cmd().(ConnectMsg)
	if !ok || connect.ProfileID != "prof-1" {
		t.Fatalf("unexpected connect message: %#v", cmd())
	}
}

func TestSavedReorderEmitsFullProfileIDOrder(t *testing.T) {
	m := NewSavedModel()
	m.SetProfiles(sampleProfiles())
	m.Cursor = 1
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'K'}})
	msg, ok := cmd().(ReorderProfilesMsg)
	if !ok {
		t.Fatalf("expected ReorderProfilesMsg, got %T", cmd())
	}
	want := []string{"prof-2", "prof-1", "prof-3"}
	if !reflect.DeepEqual(msg.ProfileIDs, want) {
		t.Fatalf("order = %v, want %v", msg.ProfileIDs, want)
	}
}

func TestProfileEditorEmitsCompleteSaveMessageAndRedactedDiff(t *testing.T) {
	original := backend.Profile{
		ID:               "profile-id",
		SSID:             "Corp",
		Security:         backend.SecurityEnterprise,
		Secret:           backend.NewSecret("old-password"),
		Identity:         "old-user",
		AnonymousID:      "old-anonymous",
		EAPMethod:        "TLS",
		CACert:           "/fixtures/old-ca.pem",
		ClientCert:       "/fixtures/old-client.pem",
		PrivateKey:       "/fixtures/old-key.pem",
		PrivateKeySecret: backend.NewSecret("old-key-password"),
		Managed:          true,
		Autoconnect:      false,
		Priority:         5,
		LastConnected:    time.Date(2026, 12, 30, 1, 2, 3, 0, time.UTC),
		BSSID:            "00:11:22:33:44:55",
	}
	editor := NewProfileEditorModel(original)
	values := map[string]string{
		"ssid":                 "Corp New",
		"identity":             "new-user",
		"anonymous_id":         "new-anonymous",
		"eap_method":           "TLS",
		"ca_cert":              "/fixtures/new-ca.pem",
		"client_cert":          "/fixtures/new-client.pem",
		"private_key":          "/fixtures/new-key.pem",
		"private_key_password": "new-key-password",
		"autoconnect":          "yes",
		"priority":             "20",
		"ipv4_mode":            "manual",
		"ipv4_addr":            "10.20.30.40",
		"ipv4_prefix":          "24",
		"ipv4_gw":              "10.20.30.1",
		"ipv4_dns":             "1.1.1.1",
		"ipv4_domains":         "example.com",
		"ipv4_routes":          "10.0.0.0/8 via 10.20.30.1",
		"ipv6_mode":            "manual",
		"ipv6_addr":            "2001:db8::40",
		"ipv6_prefix":          "64",
		"ipv6_gw":              "2001:db8::1",
		"ipv6_dns":             "2001:4860:4860::8888",
		"mtu":                  "1500",
		"mac":                  "02:00:00:00:00:40",
	}
	for key, value := range values {
		editor.Form.SetValue(key, value)
	}

	updated, cmd := editor.Update(tea.KeyMsg{Type: tea.KeyEnter})
	editor = updated
	if cmd != nil || !editor.ShowDiff {
		t.Fatal("first Enter should show a preview without emitting a save")
	}
	for _, secret := range []string{"old-password", "old-key-password", "new-key-password"} {
		if strings.Contains(editor.Diff, secret) {
			t.Fatalf("preview leaked a secret")
		}
	}

	updated, cmd = editor.Update(tea.KeyMsg{Type: tea.KeyEnter})
	editor = updated
	if cmd == nil {
		t.Fatal("second Enter should emit SaveProfileMsg")
	}
	msg, ok := cmd().(SaveProfileMsg)
	if !ok {
		t.Fatalf("expected SaveProfileMsg, got %T", cmd())
	}
	profile := msg.Profile
	if profile.ID != original.ID || profile.SSID != "Corp New" || !profile.Autoconnect || profile.Priority != 20 {
		t.Fatalf("profile identity/metadata incomplete: %+v", profile)
	}
	if profile.Identity != "new-user" || profile.AnonymousID != "new-anonymous" || profile.CACert != "/fixtures/new-ca.pem" || profile.ClientCert != "/fixtures/new-client.pem" || profile.PrivateKey != "/fixtures/new-key.pem" {
		t.Fatalf("Enterprise profile incomplete: %+v", profile)
	}
	if profile.Secret.Reveal() != "old-password" || profile.PrivateKeySecret.Reveal() != "new-key-password" {
		t.Fatal("editor did not preserve/map secrets correctly")
	}
	if profile.IPv4.Address != "10.20.30.40" || len(profile.IPv4.Routes) != 1 || profile.IPv4.Domains[0] != "example.com" || profile.IPv6.Address != "2001:db8::40" || profile.MTU != 1500 || profile.MAC != "02:00:00:00:00:40" {
		t.Fatalf("advanced profile incomplete: %+v", profile)
	}
	if !profile.LastConnected.Equal(original.LastConnected) || profile.BSSID != original.BSSID || !profile.Managed {
		t.Fatal("editor did not preserve fields that are not in the form")
	}
	if msg.Diff != editor.Diff || !strings.Contains(msg.Diff, "IPv4 Routes") || !strings.Contains(msg.Diff, backend.Redacted) {
		t.Fatalf("save message does not contain the reviewed redacted diff: %q", msg.Diff)
	}
}
