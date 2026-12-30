package backend

import (
	"encoding/json"
	"fmt"
	"strings"
)

const Redacted = "[redacted]"

// Secret keeps sensitive material out of formatted output and JSON.
type Secret struct {
	value string
	set   bool
}

func NewSecret(value string) Secret { return Secret{value: value, set: value != ""} }
func (s Secret) Set() bool          { return s.set }
func (s Secret) Reveal() string     { return s.value }
func (s Secret) String() string     { return Redacted }
func (s Secret) GoString() string   { return Redacted }
func (s Secret) MarshalJSON() ([]byte, error) {
	return json.Marshal(Redacted)
}

type Credentials struct {
	Security         Security
	Secret           Secret
	Identity         string
	AnonymousID      string
	EAPMethod        string
	CACert           string
	ClientCert       string
	PrivateKey       string
	PrivateKeySecret Secret
}

func (c Credentials) String() string {
	return fmt.Sprintf("security=%s secret=%s identity=%q", c.Security, Redacted, c.Identity)
}

func ValidateCredentials(c Credentials) error {
	secret := c.Secret.Reveal()
	switch c.Security {
	case SecurityOpen:
		return nil
	case SecurityWEP:
		if validWEP(secret) {
			return nil
		}
		return NewError("E006", "Invalid WEP key", "Use 5 or 13 ASCII characters, or 10 or 26 hexadecimal digits.", "Check the key and try again.", "")
	case SecurityWPA, SecurityWPA2, SecurityWPA3, SecurityMixed:
		if len(secret) >= 8 && len(secret) <= 63 || len(secret) == 64 && isHex(secret) {
			return nil
		}
		return NewError("E007", "Invalid Wi-Fi password", "WPA passwords must contain 8-63 characters or 64 hexadecimal digits.", "Enter a valid password.", "")
	case SecurityEnterprise:
		if c.Identity == "" {
			return NewError("E006", "Identity required", "Enterprise networks require an identity.", "Enter the 802.1X identity.", "")
		}
		switch strings.ToUpper(c.EAPMethod) {
		case "PEAP", "TTLS":
			if secret == "" {
				return NewError("E006", "Password required", "PEAP and TTLS require a password.", "Enter the 802.1X password.", "")
			}
		case "TLS":
			if c.ClientCert == "" || c.PrivateKey == "" {
				return NewError("E006", "Certificate required", "EAP-TLS requires a client certificate and private key.", "Configure both certificate paths.", "")
			}
		default:
			return NewError("E018", "Unsupported Enterprise method", "Only PEAP, TTLS and TLS are supported.", "Choose PEAP, TTLS or TLS.", "")
		}
		return nil
	default:
		return NewError("E018", "Unsupported security", "The selected security type is not supported.", "Choose a supported security type.", "")
	}
}

func validWEP(s string) bool {
	return len(s) == 5 || len(s) == 13 || len(s) == 10 && isHex(s) || len(s) == 26 && isHex(s)
}

func isHex(s string) bool {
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
