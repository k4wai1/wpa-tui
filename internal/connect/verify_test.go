package connect

import (
	"context"
	"errors"
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func TestVerificationClassifications(t *testing.T) {
	tests := []struct {
		name         string
		verification backend.Verification
		wantStatus   backend.ConnectionStatus
		wantCode     string
		wantRollback int
	}{
		{
			name:         "connected",
			verification: backend.Verification{Status: backend.ConnectionConnected, GatewayOK: true, DNSOK: true, HTTPOK: true},
			wantStatus:   backend.ConnectionConnected,
		},
		{
			name:         "no internet",
			verification: backend.Verification{Status: backend.ConnectionNoInternet, GatewayOK: true, DNSOK: true, HTTPOK: false},
			wantStatus:   backend.ConnectionNoInternet, wantCode: "WPA-TUI-E012",
		},
		{
			name:         "no DNS",
			verification: backend.Verification{Status: backend.ConnectionNoDNS, GatewayOK: true, DNSOK: false, HTTPOK: false},
			wantStatus:   backend.ConnectionNoDNS, wantCode: "WPA-TUI-E011",
		},
		{
			name:         "no gateway",
			verification: backend.Verification{Status: backend.ConnectionNoGateway, GatewayOK: false, DNSOK: false, HTTPOK: false},
			wantStatus:   backend.ConnectionNoGateway, wantCode: "WPA-TUI-E010", wantRollback: 1,
		},
		{
			name:         "captive portal",
			verification: backend.Verification{Status: backend.ConnectionCaptivePortal, GatewayOK: true, DNSOK: true, HTTPOK: false, PortalURL: "https://portal.invalid/login"},
			wantStatus:   backend.ConnectionCaptivePortal, wantCode: "WPA-TUI-E013",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fake := newFakeBackend()
			fake.verification = test.verification
			result := New(fake, testOptions()).Run(context.Background(), requestFor(backend.SecurityOpen))
			if result.Status != test.wantStatus {
				t.Fatalf("status = %s, want %s (err %v)", result.Status, test.wantStatus, result.Err)
			}
			if result.Success != (test.wantStatus == backend.ConnectionConnected) {
				t.Fatalf("success = %t", result.Success)
			}
			if test.wantCode == "" && result.Err != nil {
				t.Fatalf("unexpected error: %v", result.Err)
			}
			if test.wantCode != "" && backend.ErrorCode(result.Err) != test.wantCode {
				t.Fatalf("error code = %s, want %s", backend.ErrorCode(result.Err), test.wantCode)
			}
			if test.wantCode != "" {
				var appErr *backend.Error
				if !errors.As(result.Err, &appErr) {
					t.Fatalf("classification is not a backend error: %T", result.Err)
				}
				wantSeverity := map[backend.ConnectionStatus]string{
					backend.ConnectionNoGateway: "error", backend.ConnectionNoDNS: "warning",
					backend.ConnectionNoInternet: "warning", backend.ConnectionCaptivePortal: "info",
				}[test.wantStatus]
				if appErr.Severity != wantSeverity {
					t.Fatalf("severity = %s, want %s", appErr.Severity, wantSeverity)
				}
			}
			if got := restoreCount(fake); got != test.wantRollback {
				t.Fatalf("restores = %d, want %d", got, test.wantRollback)
			}
			verifyStatus := result.Stages[stageIndex(t, result, StageVerify)].Status
			if test.wantRollback == 0 && test.wantStatus != backend.ConnectionConnected && verifyStatus != backend.StageWarn {
				t.Fatalf("warning verification status = %s", verifyStatus)
			}
			if test.wantRollback > 0 && verifyStatus != backend.StageFailed {
				t.Fatalf("fatal verification status = %s", verifyStatus)
			}
		})
	}
}

func TestVerificationInternetChecksCanBeSkipped(t *testing.T) {
	fake := newFakeBackend()
	fake.verification = backend.Verification{
		Status: backend.ConnectionConnected, GatewayOK: true, DNSOK: false, HTTPOK: false,
		ChecksSkipped: true, Message: "Internet checks skipped",
	}
	request := requestFor(backend.SecurityOpen)
	request.VerifyInternet = false
	result := New(fake, testOptions()).Run(context.Background(), request)
	if !result.Success || result.Status != backend.ConnectionConnected || result.Err != nil {
		t.Fatalf("unexpected result: %+v", result)
	}
	if !result.Verification.ChecksSkipped {
		t.Fatal("skipped internet checks were not reported")
	}
}

func TestClassifyVerificationOrder(t *testing.T) {
	verification := backend.Verification{
		Status:    backend.ConnectionCaptivePortal,
		GatewayOK: false, DNSOK: false, HTTPOK: false,
		PortalURL: "https://portal.invalid",
	}
	status, err := ClassifyVerification(verification, true)
	if status != backend.ConnectionNoGateway || backend.ErrorCode(err) != "WPA-TUI-E010" {
		t.Fatalf("gateway did not take precedence: %s %v", status, err)
	}
}
