package connect

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func countCall(fake *fakeBackend, name string) int {
	count := 0
	for _, call := range fake.callNames() {
		if call == name {
			count++
		}
	}
	return count
}

func TestAuthenticationRetriesWithReplacementCredentials(t *testing.T) {
	fake := newFakeBackend()
	fake.failures[StageAuthenticate] = []error{
		backend.NewError("E007", "Authentication failed", "Rejected", "Retry", ""),
		backend.NewError("E007", "Authentication failed", "Rejected", "Retry", ""),
	}
	options := testOptions()
	hookCalls := 0
	options.CredentialRetry = func(_ context.Context, _ backend.Credentials, _ error) (backend.Credentials, error) {
		hookCalls++
		credentials := requestFor(backend.SecurityWPA2).Credentials
		credentials.Secret = backend.NewSecret(fmt.Sprintf("replacement-%d-password", hookCalls))
		return credentials, nil
	}
	var observable strings.Builder
	options.OnEvent = func(event ProgressEvent) {
		fmt.Fprintf(&observable, "%+v\n", event)
	}
	result := New(fake, options).Run(context.Background(), requestFor(backend.SecurityWPA2))
	if !result.Success {
		t.Fatalf("retry did not succeed: %v", result.Err)
	}
	if hookCalls != 2 || countCall(fake, "Authenticate") != 3 {
		t.Fatalf("hook calls = %d, auth calls = %d", hookCalls, countCall(fake, "Authenticate"))
	}
	for _, secret := range []string{"wpa-test-password", "replacement-1-password", "replacement-2-password"} {
		if strings.Contains(observable.String(), secret) || strings.Contains(FormatResult(result), secret) {
			t.Fatalf("observable output contains a credential")
		}
	}
}

func TestAuthenticationStopsAfterThreeTotalAttempts(t *testing.T) {
	fake := newFakeBackend()
	fake.authError = func(request backend.ConnectRequest) error {
		return backend.NewError("E007", "Authentication failed", "Rejected", "Retry", request.Credentials.Secret.Reveal())
	}
	options := testOptions()
	hookCalls := 0
	options.CredentialRetry = func(_ context.Context, current backend.Credentials, _ error) (backend.Credentials, error) {
		hookCalls++
		current.Secret = backend.NewSecret(fmt.Sprintf("replacement-%d-password", hookCalls))
		return current, nil
	}
	var events []ProgressEvent
	options.OnEvent = func(event ProgressEvent) { events = append(events, event) }
	request := requestFor(backend.SecurityWPA2)
	request.Credentials.Secret = backend.NewSecret("initial-password")
	result := New(fake, options).Run(context.Background(), request)
	if result.Success || backend.ErrorCode(result.Err) != "WPA-TUI-E007" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if hookCalls != 2 || countCall(fake, "Authenticate") != 3 {
		t.Fatalf("hook calls = %d, auth calls = %d; want 2 and 3", hookCalls, countCall(fake, "Authenticate"))
	}
	observable := FormatResult(result) + fmt.Sprintf("%+v", result) + fmt.Sprintf("%+v", events)
	for err := result.Err; err != nil; err = errors.Unwrap(err) {
		observable += fmt.Sprintf("%+v", err)
	}
	for _, secret := range []string{"initial-password", "replacement-1-password", "replacement-2-password"} {
		if strings.Contains(observable, secret) {
			t.Fatalf("observable failure output contains a credential")
		}
	}
}

func TestInvalidCredentialsUseRetryHookBeforeAuthentication(t *testing.T) {
	fake := newFakeBackend()
	options := testOptions()
	hookCalls := 0
	options.CredentialRetry = func(_ context.Context, current backend.Credentials, _ error) (backend.Credentials, error) {
		hookCalls++
		current.Secret = backend.NewSecret("valid-replacement-password")
		return current, nil
	}
	request := requestFor(backend.SecurityWPA2)
	request.Credentials.Secret = backend.NewSecret("short")
	result := New(fake, options).Run(context.Background(), request)
	if !result.Success || hookCalls != 1 || countCall(fake, "Authenticate") != 1 {
		t.Fatalf("result=%+v hook=%d auth=%d", result, hookCalls, countCall(fake, "Authenticate"))
	}
}

func TestAuthenticationDoesNotRetryUnchangedCredentials(t *testing.T) {
	fake := newFakeBackend()
	fake.failures[StageAuthenticate] = []error{backend.NewError("E007", "Authentication failed", "Rejected", "Retry", "")}
	options := testOptions()
	options.CredentialRetry = func(_ context.Context, current backend.Credentials, _ error) (backend.Credentials, error) {
		return current, nil
	}
	result := New(fake, options).Run(context.Background(), requestFor(backend.SecurityWPA2))
	if result.Success || countCall(fake, "Authenticate") != 1 {
		t.Fatalf("unchanged credentials were retried: %+v", result)
	}
}

func TestCredentialHookCancellationRollsBack(t *testing.T) {
	fake := newFakeBackend()
	fake.failures[StageAuthenticate] = []error{backend.NewError("E007", "Authentication failed", "Rejected", "Retry", "")}
	ctx, cancel := context.WithCancel(context.Background())
	options := testOptions()
	options.CredentialRetry = func(context.Context, backend.Credentials, error) (backend.Credentials, error) {
		cancel()
		return backend.Credentials{}, context.Canceled
	}
	result := New(fake, options).Run(ctx, requestFor(backend.SecurityWPA2))
	if !errors.Is(result.Err, context.Canceled) || restoreCount(fake) != 1 {
		t.Fatalf("result=%v restores=%d", result.Err, restoreCount(fake))
	}
}

func TestCredentialHookCannotBlockCancellation(t *testing.T) {
	fake := newFakeBackend()
	fake.failures[StageAuthenticate] = []error{backend.NewError("E007", "Authentication failed", "Rejected", "Retry", "")}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	timer := time.AfterFunc(20*time.Millisecond, cancel)
	defer timer.Stop()
	release := make(chan struct{})
	defer close(release)
	options := testOptions()
	options.CredentialRetry = func(_ context.Context, current backend.Credentials, _ error) (backend.Credentials, error) {
		<-release
		return current, nil
	}
	result := New(fake, options).Run(ctx, requestFor(backend.SecurityWPA2))
	if !errors.Is(result.Err, context.Canceled) || restoreCount(fake) != 1 {
		t.Fatalf("blocked hook prevented cancellation: %v", result.Err)
	}
}

func TestSavedProfileUsesValidatedReplacementCredentials(t *testing.T) {
	fake := newFakeBackend()
	fake.failures[StageAuthenticate] = []error{backend.NewError("E007", "Authentication failed", "Rejected", "Retry", "")}
	options := testOptions()
	options.CredentialRetry = func(_ context.Context, current backend.Credentials, _ error) (backend.Credentials, error) {
		current.Secret = backend.NewSecret("replacement-profile-password")
		return current, nil
	}
	request := requestFor(backend.SecurityWPA2)
	request.SaveProfile = true
	result := New(fake, options).Run(context.Background(), request)
	if !result.Success {
		t.Fatalf("connection failed: %v", result.Err)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.saved) != 2 {
		t.Fatalf("saved profiles = %d, want 2", len(fake.saved))
	}
	latest := fake.saved[len(fake.saved)-1]
	if latest.Secret.Reveal() != "replacement-profile-password" || !latest.Autoconnect || !latest.Managed {
		t.Fatal("saved profile did not contain the validated replacement and defaults")
	}
}

func TestRedactorHandlesOverlappingSecrets(t *testing.T) {
	request := requestFor(backend.SecurityWPA2)
	request.Credentials.Secret = backend.NewSecret("abc")
	request.Profile = &backend.Profile{Secret: backend.NewSecret("abcdef")}
	text := NewRedactor(request).Redact("abc abcdef")
	if strings.Contains(text, "abcdef") || strings.Contains(text, "[redacted]def") {
		t.Fatalf("overlapping secret was only partially redacted: %q", text)
	}
}

func TestRedactorCoversProfileAndPrivateKeySecrets(t *testing.T) {
	request := requestFor(backend.SecurityEnterprise)
	request.Credentials.PrivateKeySecret = backend.NewSecret("private-key-test-secret")
	profile := backend.Profile{Secret: backend.NewSecret("profile-test-secret"), PrivateKeySecret: backend.NewSecret("profile-key-test-secret")}
	request.Profile = &profile
	redactor := NewRedactor(request)
	text := redactor.Redact("enterprise-test-password private-key-test-secret profile-test-secret profile-key-test-secret")
	for _, secret := range []string{"enterprise-test-password", "private-key-test-secret", "profile-test-secret", "profile-key-test-secret"} {
		if strings.Contains(text, secret) {
			t.Fatalf("redactor left a secret in %q", text)
		}
	}
	if strings.Count(text, backend.Redacted) != 4 {
		t.Fatalf("unexpected redaction count in %q", text)
	}
	err := backend.NewError("enterprise-test-password", "enterprise-test-password", "enterprise-test-password", "enterprise-test-password", "enterprise-test-password")
	if observable := fmt.Sprintf("%+v", redactor.error(err)); strings.Contains(observable, "enterprise-test-password") {
		t.Fatalf("error field was not redacted: %q", observable)
	}
}
