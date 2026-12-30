package wpa

import (
	"fmt"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// RenderNetworkBlock renders a backend.Profile as a managed network block
// including the "# wpa-tui:<id>" marker comment.
func RenderNetworkBlock(p backend.Profile) ([]byte, error) {
	if p.ID == "" {
		return nil, fmt.Errorf("profile ID is required")
	}
	if p.SSID == "" {
		return nil, fmt.Errorf("SSID is required")
	}

	var b strings.Builder
	b.WriteString(MarkerPrefix)
	b.WriteString(p.ID)
	b.WriteString("\nnetwork={\n")

	// SSID (always quoted)
	b.WriteString("\tssid=")
	b.WriteString(quote(p.SSID))
	b.WriteString("\n")

	if p.Hidden {
		b.WriteString("\tscan_ssid=1\n")
	}

	if p.BSSID != "" {
		b.WriteString("\tbssid=")
		b.WriteString(p.BSSID)
		b.WriteString("\n")
	}

	// Security-specific fields
	switch p.Security {
	case backend.SecurityOpen:
		b.WriteString("\tkey_mgmt=NONE\n")

	case backend.SecurityWEP:
		b.WriteString("\tkey_mgmt=NONE\n")
		b.WriteString("\twep_tx_keyidx=0\n")
		if p.Secret.Set() {
			secret := p.Secret.Reveal()
			if isHexString(secret) && (len(secret) == 10 || len(secret) == 26) {
				b.WriteString("\twep_key0=")
				b.WriteString(secret)
				b.WriteString("\n")
			} else {
				b.WriteString("\twep_key0=")
				b.WriteString(quote(secret))
				b.WriteString("\n")
			}
		}

	case backend.SecurityWPA, backend.SecurityWPA2:
		b.WriteString("\tkey_mgmt=WPA-PSK\n")
		if p.Secret.Set() {
			secret := p.Secret.Reveal()
			if len(secret) == 64 && isHexString(secret) {
				// Raw PSK hex, no quotes
				b.WriteString("\tpsk=")
				b.WriteString(secret)
				b.WriteString("\n")
			} else {
				b.WriteString("\tpsk=")
				b.WriteString(quote(secret))
				b.WriteString("\n")
			}
		}

	case backend.SecurityWPA3:
		b.WriteString("\tkey_mgmt=SAE\n")
		if p.Secret.Set() {
			b.WriteString("\tsae_password=")
			b.WriteString(quote(p.Secret.Reveal()))
			b.WriteString("\n")
		}

	case backend.SecurityMixed:
		b.WriteString("\tkey_mgmt=WPA-PSK SAE\n")
		if p.Secret.Set() {
			secret := p.Secret.Reveal()
			if len(secret) == 64 && isHexString(secret) {
				b.WriteString("\tpsk=")
				b.WriteString(secret)
				b.WriteString("\n")
			} else {
				b.WriteString("\tpsk=")
				b.WriteString(quote(secret))
				b.WriteString("\n")
				b.WriteString("\tsae_password=")
				b.WriteString(quote(secret))
				b.WriteString("\n")
			}
		}

	case backend.SecurityEnterprise:
		b.WriteString("\tkey_mgmt=WPA-EAP\n")
		method := strings.ToUpper(p.EAPMethod)
		if method == "" {
			method = "PEAP"
		}
		b.WriteString("\teap=")
		b.WriteString(method)
		b.WriteString("\n")

		if p.Identity != "" {
			b.WriteString("\tidentity=")
			b.WriteString(quote(p.Identity))
			b.WriteString("\n")
		}
		if p.AnonymousID != "" {
			b.WriteString("\tanonymous_identity=")
			b.WriteString(quote(p.AnonymousID))
			b.WriteString("\n")
		}
		if p.CACert != "" {
			b.WriteString("\tca_cert=")
			b.WriteString(quote(p.CACert))
			b.WriteString("\n")
		}

		switch method {
		case "PEAP", "TTLS":
			if p.Secret.Set() {
				b.WriteString("\tpassword=")
				b.WriteString(quote(p.Secret.Reveal()))
				b.WriteString("\n")
			}
			if method == "PEAP" {
				b.WriteString("\tphase2=auth=MSCHAPV2\n")
			} else {
				b.WriteString("\tphase2=auth=PAP\n")
			}
		case "TLS":
			if p.ClientCert != "" {
				b.WriteString("\tclient_cert=")
				b.WriteString(quote(p.ClientCert))
				b.WriteString("\n")
			}
			if p.PrivateKey != "" {
				b.WriteString("\tprivate_key=")
				b.WriteString(quote(p.PrivateKey))
				b.WriteString("\n")
			}
			if p.PrivateKeySecret.Set() {
				b.WriteString("\tprivate_key_passwd=")
				b.WriteString(quote(p.PrivateKeySecret.Reveal()))
				b.WriteString("\n")
			}
		}
	}

	if p.Priority != 0 {
		fmt.Fprintf(&b, "\tpriority=%d\n", p.Priority)
	}
	if p.Disabled {
		b.WriteString("\tdisabled=1\n")
	}

	b.WriteString("}\n")
	return []byte(b.String()), nil
}

// quote wraps a string in double quotes, escaping inner quotes and backslashes.
func quote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

func isHexString(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}
