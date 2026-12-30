package connect

import (
	"context"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

const maxCredentialAttempts = 3

func (e *execution) authenticate(ctx context.Context, remediations *remediationState) (stageRun, error) {
	var total stageRun
	credentials, err := e.credentialsWithSecurity(e.request)
	if err != nil {
		return total, err
	}
	e.updateCredentials(credentials)

	for attempt := 1; attempt <= maxCredentialAttempts; attempt++ {
		validationErr := backend.ValidateCredentials(credentials)
		if validationErr == nil {
			validationErr = e.validateCapabilities(credentials.Security)
		}
		if validationErr != nil {
			if attempt == maxCredentialAttempts || e.options.CredentialRetry == nil || backend.ErrorCode(validationErr) == "WPA-TUI-E018" {
				return total, e.normalizeError(e.request, StageAuthenticate, validationErr)
			}
			credentials, err = e.retryCredentials(ctx, credentials, validationErr, attempt+1)
			if err != nil {
				return total, err
			}
			continue
		}

		attemptRequest := e.request
		attemptRequest.Credentials = credentials
		attemptRequest.Profile = profileWithCredentials(e.request, credentials)
		run, authErr := e.runStageOperation(ctx, attemptRequest, StageAuthenticate, remediations, func(callCtx context.Context) (stageOutcome, error) {
			outcome := stageOutcome{}
			// Authenticate owns the atomic profile write and association as one
			// backend operation; saving separately would duplicate the mutation.
			if err := e.backend.Authenticate(callCtx, attemptRequest); err != nil {
				return outcome, err
			}
			outcome.message = "Authentication completed"
			return outcome, nil
		})
		total.outcome = mergeOutcome(total.outcome, run.outcome)
		total.repairs = append(total.repairs, run.repairs...)
		if authErr == nil {
			e.request.Profile = attemptRequest.Profile
			return total, nil
		}
		if backend.ErrorCode(authErr) != "WPA-TUI-E007" || attempt == maxCredentialAttempts || e.options.CredentialRetry == nil {
			return total, authErr
		}

		credentials, err = e.retryCredentials(ctx, credentials, authErr, attempt+1)
		if err != nil {
			return total, err
		}
	}
	return total, backend.NewError("E007", "Authentication failed", "The credential attempt limit was reached.", "Check the credentials and try the connection again.", "")
}

func (e *execution) retryCredentials(ctx context.Context, current backend.Credentials, cause error, attempt int) (backend.Credentials, error) {
	e.emit(ProgressEvent{
		Type: EventCredentialRetry, Stage: StageAuthenticate, Attempt: attempt,
		Message: "Enter replacement credentials", Detail: normalizedTitle(cause),
	})
	next, err := callWithCancellation(ctx, func(callCtx context.Context) (backend.Credentials, error) {
		return e.options.CredentialRetry(callCtx, current, cause)
	})
	if ctx.Err() != nil {
		return current, ctx.Err()
	}
	if err != nil {
		return current, e.normalizeError(e.request, StageAuthenticate, err)
	}
	if next == current {
		return current, backend.NewError("E007", "Credentials unchanged", "The replacement credentials are identical to the rejected credentials.", "Enter a different password or security configuration.", "")
	}
	e.updateCredentials(next)
	return next, nil
}

func (e *execution) updateCredentials(credentials backend.Credentials) {
	e.request.Credentials = credentials
	e.redact.add(credentials.Secret)
	e.redact.add(credentials.PrivateKeySecret)
}

func (e *execution) credentialsWithSecurity(request backend.ConnectRequest) (backend.Credentials, error) {
	credentials := request.Credentials
	if credentials.Security == "" && request.Profile != nil {
		credentials.Security = request.Profile.Security
	}
	if credentials.Security == "" {
		credentials.Security = securityFromNetwork(request.Network.Security)
	}
	if strings.TrimSpace(request.Network.SSID) == "" && (request.Profile == nil || strings.TrimSpace(request.Profile.SSID) == "") {
		return credentials, backend.NewError("E008", "Network not found", "No SSID was supplied for the connection.", "Select a network or enter a hidden network SSID.", "")
	}
	return credentials, nil
}

func securityFromNetwork(value string) backend.Security {
	normalized := strings.ToUpper(strings.TrimSpace(value))
	switch {
	case normalized == "", normalized == "OPEN", normalized == "NONE":
		return backend.SecurityOpen
	case strings.Contains(normalized, "ENTERPRISE"), strings.Contains(normalized, "802.1X"), strings.Contains(normalized, "EAP"):
		return backend.SecurityEnterprise
	case strings.Contains(normalized, "WEP"):
		return backend.SecurityWEP
	case strings.Contains(normalized, "SAE") && strings.Contains(normalized, "PSK"), strings.Contains(normalized, "WPA3") && strings.Contains(normalized, "WPA2"), strings.Contains(normalized, "MIXED"):
		return backend.SecurityMixed
	case strings.Contains(normalized, "SAE"), strings.Contains(normalized, "WPA3"):
		return backend.SecurityWPA3
	case strings.Contains(normalized, "WPA2"), strings.Contains(normalized, "RSN"):
		return backend.SecurityWPA2
	case strings.Contains(normalized, "WPA"):
		return backend.SecurityWPA
	default:
		return backend.Security(value)
	}
}

func (e *execution) validateCapabilities(security backend.Security) error {
	capabilities := e.backend.Capabilities()
	if (security == backend.SecurityWPA3 || security == backend.SecurityMixed) && !capabilities.WPA3 {
		return backend.NewError("E018", "Unsupported security", "This backend does not support WPA3 or mixed WPA2/WPA3.", "Choose a supported network or update the backend.", "")
	}
	if security == backend.SecurityEnterprise && !capabilities.Enterprise {
		return backend.NewError("E018", "Unsupported security", "This backend does not support Enterprise authentication.", "Choose a supported network or configure it manually.", "")
	}
	return nil
}

func profileWithCredentials(request backend.ConnectRequest, credentials backend.Credentials) *backend.Profile {
	if !request.SaveProfile && request.Profile == nil {
		return nil
	}
	var profile backend.Profile
	if request.Profile != nil {
		profile = *request.Profile
	}
	if profile.SSID == "" {
		profile.SSID = request.Network.SSID
	}
	profile.Security = credentials.Security
	profile.Secret = credentials.Secret
	profile.Identity = credentials.Identity
	profile.AnonymousID = credentials.AnonymousID
	profile.EAPMethod = credentials.EAPMethod
	profile.CACert = credentials.CACert
	profile.ClientCert = credentials.ClientCert
	profile.PrivateKey = credentials.PrivateKey
	profile.PrivateKeySecret = credentials.PrivateKeySecret
	if request.SaveProfile {
		profile.Managed = true
		profile.Autoconnect = true
	}
	return &profile
}
