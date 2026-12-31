package app

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/app/screens"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/diag"
)

// openConnectOverlay adapts ConnectMsg to the screen's complete wizard. The
// screen owns hidden SSID/security controls, credential validation and the
// advanced profile form; the root owns execution and system-mutation policy.
func (m *Model) openConnectOverlay(msg screens.ConnectMsg, profile *backend.Profile) {
	network := backend.Network{SSID: msg.SSID, RawSSID: msg.SSID, Security: msg.Security, InRange: !msg.Hidden}
	// Hidden-network entry starts with an empty SSID. Never match it against
	// the scan list: a hidden BSS has RawSSID "" and SSID "(hidden)", which
	// would seed the form with the placeholder and produce an SSID like
	// "(hidden)<name>".
	if !msg.Hidden {
		if screen, ok := m.Screens[SectionNetworks].(*screens.NetworksModel); ok {
			for _, candidate := range screen.Networks {
				if candidate.RawSSID == msg.SSID || candidate.SSID == msg.SSID {
					network = candidate
					break
				}
			}
		}
	}
	if profile != nil {
		network.SSID = profile.SSID
		network.RawSSID = profile.SSID
		network.Security = string(profile.Security)
	}
	overlay := screens.NewConnectModel(network, profile, msg.Hidden)
	overlay.ReadOnly = m.ReadOnly
	m.Overlay = overlay
}

// submitConnectOverlay is retained for callers of the original root API. New
// screen code emits ConnectRequestMsg after its own validation, so delegate to
// the wizard instead of maintaining a second credential parser here.
func (m Model) submitConnectOverlay(overlay *screens.ConnectModel) (tea.Model, tea.Cmd) {
	updated, cmd := overlay.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.Overlay = updated
	return m, cmd
}

func (m Model) submitConnectRequest(overlay *screens.ConnectModel, request backend.ConnectRequest) (tea.Model, tea.Cmd) {
	if err := m.mutationAllowed(); err != nil {
		return m, m.Notify(ToastInfo, "Read-only mode: run with sudo to make changes")
	}
	request = m.completeConnectRequest(overlay, request)
	if request.Network.SSID == "" {
		request.Network.SSID = request.Network.RawSSID
	}
	if request.Network.RawSSID == "" {
		request.Network.RawSSID = request.Network.SSID
	}
	if len([]byte(request.Network.RawSSID)) < 1 || len([]byte(request.Network.RawSSID)) > 32 {
		overlay.CredError = "SSID must contain 1-32 bytes"
		overlay.CredForm.SetError("ssid", overlay.CredError)
		overlay.Step = screens.ConnectStepCredentials
		return m, nil
	}
	if err := backend.ValidateCredentials(request.Credentials); err != nil {
		normalized := backend.Normalize(err)
		overlay.CredError = normalized.Presentation(false)
		overlay.CredForm.SetError("password", normalized.Cause)
		overlay.Step = screens.ConnectStepCredentials
		return m, nil
	}
	if request.SaveProfile && request.Profile == nil {
		profile := backend.Profile{
			SSID: request.Network.RawSSID, Security: request.Credentials.Security,
			Managed: true, Autoconnect: true, Hidden: overlay.Hidden,
			Secret: request.Credentials.Secret, Identity: request.Credentials.Identity,
			AnonymousID: request.Credentials.AnonymousID, EAPMethod: request.Credentials.EAPMethod,
			CACert: request.Credentials.CACert, ClientCert: request.Credentials.ClientCert,
			PrivateKey: request.Credentials.PrivateKey, PrivateKeySecret: request.Credentials.PrivateKeySecret,
		}
		request.Profile = &profile
	}
	overlay.Network = request.Network
	overlay.Profile = request.Profile
	overlay.SaveProfile = request.SaveProfile
	if overlay.Step != screens.ConnectStepProgress {
		overlay.Attempt++
	}
	overlay.Step = screens.ConnectStepProgress
	if overlay.StartTime.IsZero() {
		overlay.StartTime = m.now()
	}
	overlay.Elapsed = 0
	overlay.Cancellable = true
	overlay.CancelRequested = false
	overlay.Result = nil
	overlay.ResultError = nil
	overlay.CredError = ""
	cmd, err := m.startConnect(request)
	if err != nil {
		overlay.Step = screens.ConnectStepCredentials
		overlay.Cancellable = false
		overlay.CredError = err.Error()
		return m, m.Notify(ToastWarning, err.Error())
	}
	return m, cmd
}

// completeConnectRequest fills only missing values at the system boundary.
// Typed requests from the current screens remain authoritative, including
// advanced IPv4/IPv6 settings and enterprise credentials.
func (m Model) completeConnectRequest(overlay *screens.ConnectModel, request backend.ConnectRequest) backend.ConnectRequest {
	request.Interface = m.Interface
	if request.Network.SSID == "" && request.Network.RawSSID == "" {
		request.Network = overlay.Network
	}
	if overlay.Hidden {
		if request.Network.RawSSID == "" {
			request.Network.RawSSID = overlay.CredForm.Value("ssid")
			request.Network.SSID = request.Network.RawSSID
		}
		if request.Network.Security == "" {
			request.Network.Security = string(normalizeSecurity(overlay.CredForm.Value("security")))
		}
		request.Network.InRange = false
	}
	if request.Profile == nil {
		request.Profile = overlay.Profile
		if overlay.AdvancedSet && overlay.AdvancedProfile != nil {
			request.Profile = overlay.AdvancedProfile
		}
	}

	credentials := request.Credentials
	if credentials.Security == "" {
		credentials.Security = normalizeSecurity(request.Network.Security)
		if request.Profile != nil && request.Profile.Security != "" {
			credentials.Security = request.Profile.Security
		}
	}
	// These fallbacks keep older ConnectRequestMsg producers working. Current
	// screens already supply every field, so non-empty typed values win.
	for _, field := range overlay.CredForm.Fields {
		value := field.Input.Value
		switch field.Key {
		case "password":
			if !credentials.Secret.Set() && value != "" {
				credentials.Secret = backend.NewSecret(value)
			}
		case "identity":
			if credentials.Identity == "" {
				credentials.Identity = value
			}
		case "anonymous_id":
			if credentials.AnonymousID == "" {
				credentials.AnonymousID = value
			}
		case "eap_method":
			if credentials.EAPMethod == "" {
				credentials.EAPMethod = value
			}
		case "ca_cert":
			if credentials.CACert == "" {
				credentials.CACert = value
			}
		case "client_cert":
			if credentials.ClientCert == "" {
				credentials.ClientCert = value
			}
		case "private_key":
			if credentials.PrivateKey == "" {
				credentials.PrivateKey = value
			}
		case "private_key_password":
			if !credentials.PrivateKeySecret.Set() && value != "" {
				credentials.PrivateKeySecret = backend.NewSecret(value)
			}
		}
	}
	if request.Profile != nil {
		profile := request.Profile
		if !credentials.Secret.Set() {
			credentials.Secret = profile.Secret
		}
		if credentials.Identity == "" {
			credentials.Identity = profile.Identity
		}
		if credentials.AnonymousID == "" {
			credentials.AnonymousID = profile.AnonymousID
		}
		if credentials.EAPMethod == "" {
			credentials.EAPMethod = profile.EAPMethod
		}
		if credentials.CACert == "" {
			credentials.CACert = profile.CACert
		}
		if credentials.ClientCert == "" {
			credentials.ClientCert = profile.ClientCert
		}
		if credentials.PrivateKey == "" {
			credentials.PrivateKey = profile.PrivateKey
		}
		if !credentials.PrivateKeySecret.Set() {
			credentials.PrivateKeySecret = profile.PrivateKeySecret
		}
	}
	if credentials.Security == "" {
		credentials.Security = backend.SecurityOpen
	}
	request.Credentials = credentials
	return request
}

func normalizeSecurity(value string) backend.Security {
	normalized := strings.ToUpper(strings.TrimSpace(value))
	switch {
	case normalized == "", normalized == "OPEN", normalized == "NONE":
		return backend.SecurityOpen
	case strings.Contains(normalized, "ENTERPRISE"), strings.Contains(normalized, "802.1X"), strings.Contains(normalized, "EAP"):
		return backend.SecurityEnterprise
	case strings.Contains(normalized, "WEP"):
		return backend.SecurityWEP
	case strings.Contains(normalized, "SAE") && strings.Contains(normalized, "PSK"), strings.Contains(normalized, "WPA3") && strings.Contains(normalized, "WPA2"), normalized == "MIXED":
		return backend.SecurityMixed
	case strings.Contains(normalized, "SAE"), strings.Contains(normalized, "WPA3"):
		return backend.SecurityWPA3
	case strings.Contains(normalized, "WPA2"), strings.Contains(normalized, "RSN"):
		return backend.SecurityWPA2
	case strings.Contains(normalized, "WPA"):
		return backend.SecurityWPA
	default:
		return backend.Security(strings.TrimSpace(value))
	}
}

func (m Model) findProfile(idOrSSID string) (backend.Profile, bool) {
	if screen, ok := m.Screens[SectionSaved].(*screens.SavedModel); ok {
		for _, profile := range screen.Profiles {
			if profile.ID == idOrSSID || profile.SSID == idOrSSID {
				return profile, true
			}
		}
	}
	for _, profile := range m.Profiles {
		if profile.ID == idOrSSID || profile.SSID == idOrSSID {
			return profile, true
		}
	}
	return backend.Profile{}, false
}

func (m *Model) setProfileSaveConfirmation(profile *backend.Profile, diff string) {
	m.confirmData = confirmationData{profile: profile}
	body := fmt.Sprintf("Apply the reviewed configuration to %q?", profile.SSID)
	if diff != "" {
		body += "\n\n" + diag.Redact(diff)
	}
	m.Modal = Modal{
		Kind: ModalConfirm, Title: "Save profile changes?", Body: body,
		Options: []string{"Cancel", "Save profile"}, Selected: 0,
		Action: "save-profile", Dangerous: true,
	}
}
