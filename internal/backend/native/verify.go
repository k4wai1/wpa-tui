package native

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

const (
	DefaultDNSHost = "example.com"
	DefaultHTTPURL = "http://connectivitycheck.gstatic.com/generate_204"
)

// VerifyFunc permits hermetic verification tests and alternative connectivity
// policies without changing the Backend contract.
type VerifyFunc func(context.Context, backend.VerifyOptions) (backend.Verification, error)

func (b *Backend) Verify(ctx context.Context, options backend.VerifyOptions) (backend.Verification, error) {
	if b.options.Verify != nil {
		return b.options.Verify(ctx, options)
	}
	return b.verifyDefault(ctx, options)
}

func (b *Backend) verifyDefault(ctx context.Context, options backend.VerifyOptions) (backend.Verification, error) {
	timeout := options.Timeout
	if timeout <= 0 {
		timeout = b.options.VerifyTimeout
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	state, err := b.Status(ctx, options.Interface)
	if err != nil {
		return backend.Verification{}, err
	}
	verification := backend.Verification{Status: state.Status}
	if state.Status != backend.ConnectionConnected {
		verification.Message = "Wi-Fi is not associated."
		return verification, nil
	}
	if state.Gateway == "" {
		verification.Status = backend.ConnectionNoGateway
		verification.Message = "No default gateway is configured."
		return verification, nil
	}
	verification.GatewayOK = b.gatewayReachable(ctx, state.Gateway)
	if !verification.GatewayOK {
		verification.Status = backend.ConnectionNoGateway
		verification.Message = "The default gateway is unreachable."
		return verification, nil
	}
	if !options.VerifyInternet {
		verification.Status = backend.ConnectionConnected
		verification.ChecksSkipped = true
		verification.Message = "Gateway reachable; internet checks are disabled."
		return verification, nil
	}
	host := options.DNSHost
	if host == "" {
		host = DefaultDNSHost
	}
	resolver := net.DefaultResolver
	if _, err := resolver.LookupIPAddr(ctx, host); err != nil {
		verification.Status = backend.ConnectionNoDNS
		verification.Message = "DNS resolution failed."
		return verification, nil
	}
	verification.DNSOK = true
	endpoint := options.HTTPURL
	if endpoint == "" {
		endpoint = DefaultHTTPURL
	}
	status, portal, err := b.httpConnectivity(ctx, endpoint)
	if err != nil {
		verification.Status = backend.ConnectionNoInternet
		verification.Message = "The internet connectivity check failed."
		return verification, nil
	}
	verification.HTTPOK = status
	verification.PortalURL = portal
	if !status {
		verification.Status = backend.ConnectionCaptivePortal
		verification.Message = "A captive portal or unexpected HTTP response was detected."
		if portal != "" {
			verification.Message += " Open the portal URL in a browser."
		}
		return verification, nil
	}
	verification.Status = backend.ConnectionConnected
	verification.Message = "Gateway, DNS and HTTP checks passed."
	return verification, nil
}

func (b *Backend) gatewayReachable(ctx context.Context, gateway string) bool {
	if net.ParseIP(gateway) == nil {
		return false
	}
	// A current neighbor entry is evidence of local reachability and avoids
	// requiring ping or raw-socket privileges.
	result, err := b.run(ctx, []string{"ip", "-json", "neigh", "show", gateway}, b.options.CommandTimeout)
	if err == nil && result.ExitCode == 0 {
		lower := strings.ToLower(result.Stdout)
		for _, state := range []string{"reachable", "stale", "delay", "probe", "noarp", "permanent"} {
			if strings.Contains(lower, state) && !strings.Contains(lower, "failed") && !strings.Contains(lower, "incomplete") {
				return true
			}
		}
	}
	// TCP dialing is only a fallback; no application data is sent.
	dialer := net.Dialer{Timeout: b.options.VerifyTimeout}
	for _, port := range []string{"53", "80"} {
		connection, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(gateway, port))
		if err == nil {
			_ = connection.Close()
			return true
		}
	}
	return false
}

func (b *Backend) httpConnectivity(ctx context.Context, endpoint string) (bool, string, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Host == "" {
		return false, "", fmt.Errorf("invalid connectivity URL")
	}
	client := &http.Client{
		Timeout: b.options.VerifyTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false, "", err
	}
	request.Header.Set("User-Agent", "wpa-tui/connectivity-check")
	response, err := client.Do(request)
	if err != nil {
		return false, "", err
	}
	defer response.Body.Close()
	location := response.Header.Get("Location")
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		return false, safePortalURL(parsed, location), nil
	}
	body, readErr := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if readErr != nil {
		return false, "", readErr
	}
	if response.StatusCode == http.StatusNoContent {
		return true, "", nil
	}
	if response.StatusCode == http.StatusOK {
		trimmed := strings.ToLower(strings.TrimSpace(string(body)))
		if trimmed == "" || trimmed == "ok" || trimmed == "success" || trimmed == "connectivity check" {
			return true, "", nil
		}
	}
	return false, safePortalURL(parsed, location), nil
}

func safePortalURL(base *url.URL, location string) string {
	if location == "" {
		location = base.String()
	}
	parsed, err := url.Parse(location)
	if err != nil {
		return ""
	}
	if !parsed.IsAbs() {
		parsed = base.ResolveReference(parsed)
	}
	parsed.User = nil
	parsed.Fragment = ""
	return parsed.String()
}

var _ = time.Second
