package connect

import (
	"fmt"
	"strings"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

// FormatResult formats a pipeline result for logs without requests,
// credentials, snapshots, configuration contents, or technical error details.
func FormatResult(result backend.ConnectResult) string {
	return formatResult(result, nil)
}

// FormatResultForRequest is FormatResult with a final redaction pass using all
// secrets in request, including replacements supplied by a retry hook when the
// caller supplies the updated request.
func FormatResultForRequest(result backend.ConnectResult, request backend.ConnectRequest) string {
	return formatResult(result, NewRedactor(request))
}

// LogSafeResult is an alias for FormatResultForRequest.
func LogSafeResult(result backend.ConnectResult, request backend.ConnectRequest) string {
	return FormatResultForRequest(result, request)
}

func formatResult(result backend.ConnectResult, redactor *Redactor) string {
	var out strings.Builder
	fmt.Fprintf(&out, "success=%t status=%s\n", result.Success, result.Status)
	for _, stage := range result.Stages {
		fmt.Fprintf(&out, "stage=%s status=%s", stage.Name, stage.Status)
		if !stage.StartedAt.IsZero() {
			fmt.Fprintf(&out, " started=%s", stage.StartedAt.UTC().Format(time.RFC3339Nano))
		}
		if !stage.FinishedAt.IsZero() {
			fmt.Fprintf(&out, " finished=%s", stage.FinishedAt.UTC().Format(time.RFC3339Nano))
		}
		if stage.Message != "" {
			fmt.Fprintf(&out, " message=%q", stage.Message)
		}
		out.WriteByte('\n')
		for _, repair := range stage.Repairs {
			fmt.Fprintf(&out, "  repair=%q\n", repair)
		}
	}
	fmt.Fprintf(&out, "verification=%s gateway=%t dns=%t http=%t skipped=%t\n",
		result.Verification.Status,
		result.Verification.GatewayOK,
		result.Verification.DNSOK,
		result.Verification.HTTPOK,
		result.Verification.ChecksSkipped,
	)
	if result.Verification.Message != "" {
		fmt.Fprintf(&out, "verification-message=%q\n", result.Verification.Message)
	}
	if result.Verification.PortalURL != "" {
		fmt.Fprintf(&out, "portal=%q\n", result.Verification.PortalURL)
	}
	if result.Err != nil {
		fmt.Fprintf(&out, "error=%q\n", result.Err.Error())
	}
	text := out.String()
	if redactor != nil {
		text = redactor.Redact(text)
	}
	return text
}
