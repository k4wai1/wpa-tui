package wpa

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// ValidateProfile validates a backend.Profile for wpa_supplicant rendering.
// Returns a list of field-specific errors (in English) or nil if valid.
func ValidateProfile(p backend.Profile) []FieldError {
	var errs []FieldError

	// SSID: 1-32 bytes
	if p.SSID == "" {
		errs = append(errs, FieldError{Field: "ssid", Message: "SSID is required"})
	} else if len(p.SSID) > 32 {
		errs = append(errs, FieldError{Field: "ssid", Message: "SSID must be at most 32 bytes"})
	} else if !utf8.ValidString(p.SSID) {
		errs = append(errs, FieldError{Field: "ssid", Message: "SSID must be valid UTF-8"})
	}

	// ID must be non-empty and safe for use in a comment marker
	if p.ID == "" {
		errs = append(errs, FieldError{Field: "id", Message: "Profile ID is required"})
	} else if strings.ContainsAny(p.ID, "\n\r") {
		errs = append(errs, FieldError{Field: "id", Message: "Profile ID must not contain newlines"})
	}

	// Security-specific validation
	secret := ""
	if p.Secret.Set() {
		secret = p.Secret.Reveal()
	}

	switch p.Security {
	case backend.SecurityOpen:
		// No secret needed

	case backend.SecurityWEP:
		if !validWEPKey(secret) {
			errs = append(errs, FieldError{
				Field:   "secret",
				Message: "WEP key must be 5 or 13 ASCII characters, or 10 or 26 hexadecimal digits",
			})
		}

	case backend.SecurityWPA, backend.SecurityWPA2, backend.SecurityWPA3, backend.SecurityMixed:
		if !validWPAPassword(secret) {
			errs = append(errs, FieldError{
				Field:   "secret",
				Message: "Password must be 8-63 characters or 64 hexadecimal digits",
			})
		}

	case backend.SecurityEnterprise:
		if p.Identity == "" {
			errs = append(errs, FieldError{Field: "identity", Message: "Identity is required for Enterprise networks"})
		}
		method := strings.ToUpper(p.EAPMethod)
		switch method {
		case "PEAP", "TTLS":
			if secret == "" {
				errs = append(errs, FieldError{Field: "secret", Message: "Password is required for PEAP/TTLS"})
			}
		case "TLS":
			if p.ClientCert == "" {
				errs = append(errs, FieldError{Field: "client_cert", Message: "Client certificate is required for EAP-TLS"})
			}
			if p.PrivateKey == "" {
				errs = append(errs, FieldError{Field: "private_key", Message: "Private key is required for EAP-TLS"})
			}
		case "":
			errs = append(errs, FieldError{Field: "eap_method", Message: "EAP method is required (PEAP, TTLS or TLS)"})
		default:
			errs = append(errs, FieldError{Field: "eap_method", Message: fmt.Sprintf("Unsupported EAP method %q (use PEAP, TTLS or TLS)", p.EAPMethod)})
		}

	default:
		errs = append(errs, FieldError{Field: "security", Message: fmt.Sprintf("Unsupported security type %q", p.Security)})
	}

	// BSSID format if set
	if p.BSSID != "" && !validMAC(p.BSSID) {
		errs = append(errs, FieldError{Field: "bssid", Message: "BSSID must be in format xx:xx:xx:xx:xx:xx"})
	}

	return errs
}

// FieldError represents a validation error for a specific field.
type FieldError struct {
	Field   string
	Message string
}

func (e FieldError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

func validWEPKey(s string) bool {
	if len(s) == 5 || len(s) == 13 {
		return true // ASCII
	}
	if (len(s) == 10 || len(s) == 26) && isHexString(s) {
		return true // Hex
	}
	return false
}

func validWPAPassword(s string) bool {
	if len(s) >= 8 && len(s) <= 63 {
		return true
	}
	if len(s) == 64 && isHexString(s) {
		return true
	}
	return false
}

func validMAC(s string) bool {
	parts := strings.Split(s, ":")
	if len(parts) != 6 {
		return false
	}
	for _, p := range parts {
		if len(p) != 2 || !isHexString(p) {
			return false
		}
	}
	return true
}
