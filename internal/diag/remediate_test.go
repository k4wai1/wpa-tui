package diag

import (
	"context"
	"errors"
	"testing"
	"time"
)

func confirmAlways(context.Context, string, int, Remedy) bool { return true }
func confirmNever(context.Context, string, int, Remedy) bool  { return false }

func noSleep(context.Context, time.Duration) error { return nil }

// TestPolicyOff applies nothing.
func TestPolicyOff(t *testing.T) {
	b := &fakeBackend{}
	r := NewRemediator(b, PolicyOff)
	r.Confirm = confirmAlways
	r.Sleep = noSleep
	res := r.Remediate(context.Background(), "E001")
	if res.Applied {
		t.Errorf("policy off must not apply remedies")
	}
	if b.remedyCallCount() != 0 {
		t.Errorf("policy off made %d ApplyRemedy calls", b.remedyCallCount())
	}
	if len(res.Attempts) == 0 {
		t.Errorf("policy off should still record skipped remedies")
	}
}

// TestPolicySafeAutoAppliesSafe verifies safe remedies auto-apply without
// confirmation under safe-auto.
func TestPolicySafeAutoAppliesSafe(t *testing.T) {
	b := &fakeBackend{}
	r := NewRemediator(b, PolicySafeAuto)
	r.Confirm = confirmNever // must not be consulted for safe remedies
	r.Sleep = noSleep
	res := r.Remediate(context.Background(), "E001") // single safe remedy
	if !res.Applied {
		t.Errorf("safe-auto should auto-apply safe remedy E001")
	}
	if b.remedyCallCount() != 1 {
		t.Errorf("expected 1 ApplyRemedy call, got %d", b.remedyCallCount())
	}
}

// TestPolicySafeAutoNeverAutoAppliesDisruptive verifies disruptive remedies are
// never auto-applied under safe-auto; they require explicit confirmation.
func TestPolicySafeAutoNeverAutoAppliesDisruptive(t *testing.T) {
	// Declined: no confirmation -> not applied.
	b := &fakeBackend{}
	r := NewRemediator(b, PolicySafeAuto)
	r.Confirm = confirmNever
	r.Sleep = noSleep
	res := r.Remediate(context.Background(), "E014") // single disruptive remedy
	if res.Applied {
		t.Errorf("disruptive remedy must not apply without confirmation under safe-auto")
	}
	if b.remedyCallCount() != 0 {
		t.Errorf("disruptive remedy applied without confirmation")
	}

	// Confirmed: explicit confirmation allows it even under safe-auto.
	b2 := &fakeBackend{}
	r2 := NewRemediator(b2, PolicySafeAuto)
	r2.Confirm = confirmAlways
	r2.Sleep = noSleep
	res2 := r2.Remediate(context.Background(), "E014")
	if !res2.Applied {
		t.Errorf("explicitly confirmed disruptive remedy should apply")
	}
	if b2.remedyCallCount() != 1 {
		t.Errorf("expected 1 ApplyRemedy call after confirmation, got %d", b2.remedyCallCount())
	}
}

// TestPolicyAskRequiresConfirmation verifies ask mode confirms even safe
// remedies.
func TestPolicyAskRequiresConfirmation(t *testing.T) {
	b := &fakeBackend{}
	r := NewRemediator(b, PolicyAsk)
	r.Confirm = confirmNever
	r.Sleep = noSleep
	res := r.Remediate(context.Background(), "E001") // safe remedy
	if res.Applied || b.remedyCallCount() != 0 {
		t.Errorf("ask mode with declined confirmation must not apply safe remedy")
	}

	b2 := &fakeBackend{}
	r2 := NewRemediator(b2, PolicyAsk)
	r2.Confirm = confirmAlways
	r2.Sleep = noSleep
	if res2 := r2.Remediate(context.Background(), "E001"); !res2.Applied {
		t.Errorf("ask mode with confirmation should apply safe remedy")
	}
}

// syntheticSpec builds a spec exercising all three remedy classes. The shipped
// catalog intentionally has no destructive remedy, so the destructive gate is
// tested here directly.
func syntheticSpec() ErrorSpec {
	return ErrorSpec{
		Code: "WPA-TUI-E999", Title: "Synthetic", Layer: "Test", Severity: SeverityError,
		Cause: "test", Action: "test",
		Remedies: []Remedy{
			{Kind: RemedySafe, Description: "safe action", MaxAttempts: 1},
			{Kind: RemedyDisruptive, Description: "disruptive action", MaxAttempts: 1},
			{Kind: RemedyDestructive, Description: "destructive action", MaxAttempts: 1},
		},
	}
}

// TestDestructiveNeverAutoApplies verifies destructive (and disruptive)
// remedies are never auto-applied under safe-auto, while safe ones are.
func TestDestructiveNeverAutoApplies(t *testing.T) {
	// Only a destructive remedy: under safe-auto with no confirmation it must
	// not run.
	spec := syntheticSpec()
	spec.Remedies = []Remedy{{Kind: RemedyDestructive, Description: "wipe config", MaxAttempts: 1}}

	b := &fakeBackend{}
	r := NewRemediator(b, PolicySafeAuto)
	r.Confirm = confirmNever
	r.Sleep = noSleep
	res := r.remediateSpec(context.Background(), spec)
	if res.Applied || b.remedyCallCount() != 0 {
		t.Errorf("destructive remedy auto-applied under safe-auto without confirmation")
	}

	// With explicit confirmation it may run.
	b2 := &fakeBackend{}
	r2 := NewRemediator(b2, PolicySafeAuto)
	r2.Confirm = confirmAlways
	r2.Sleep = noSleep
	if res2 := r2.remediateSpec(context.Background(), spec); !res2.Applied {
		t.Errorf("confirmed destructive remedy should apply")
	}
}

// TestSafeAutoVsAskConfirmationMatrix verifies exactly which remedy classes
// consult the confirmation callback under each policy.
func TestSafeAutoVsAskConfirmationMatrix(t *testing.T) {
	for _, policy := range []Policy{PolicySafeAuto, PolicyAsk} {
		for _, kind := range []RemedyKind{RemedySafe, RemedyDisruptive, RemedyDestructive} {
			spec := syntheticSpec()
			spec.Remedies = []Remedy{{Kind: kind, Description: string(kind), MaxAttempts: 1}}
			consulted := false
			b := &fakeBackend{}
			r := NewRemediator(b, policy)
			r.Confirm = func(context.Context, string, int, Remedy) bool { consulted = true; return false }
			r.Sleep = noSleep
			_ = r.remediateSpec(context.Background(), spec)

			wantConsult := policy == PolicyAsk || kind != RemedySafe
			if consulted != wantConsult {
				t.Errorf("policy=%s kind=%s: consulted=%t, want %t", policy, kind, consulted, wantConsult)
			}
			// Declined confirmation must never apply.
			if b.remedyCallCount() != 0 && wantConsult {
				t.Errorf("policy=%s kind=%s: applied despite declined confirmation", policy, kind)
			}
		}
	}
}

// TestMaxAttemptsAndBackoff verifies retry limits and backoff between retries
// of the same remedy.
func TestMaxAttemptsAndBackoff(t *testing.T) {
	b := &fakeBackend{remedyErrs: map[int]error{0: errors.New("still failing")}}
	r := NewRemediator(b, PolicySafeAuto)
	r.Sleep = noSleep
	r.Backoff = time.Millisecond
	r.MaxPerRemedy = 2
	r.MaxPerOperation = 4
	res := r.Remediate(context.Background(), "E001") // safe remedy, MaxAttempts 2
	if res.Applied {
		t.Errorf("remedy that always fails should not be marked applied")
	}
	// E001 remedy 0 allows 2 attempts; both fail.
	if b.remedyCallCount() != 2 {
		t.Errorf("expected 2 attempts for E001, got %d", b.remedyCallCount())
	}
}

// TestBackoffInjected verifies backoff durations are passed to Sleep between
// retries.
func TestBackoffInjected(t *testing.T) {
	b := &fakeBackend{remedyErrs: map[int]error{0: errors.New("fail")}}
	var sleeps []time.Duration
	r := NewRemediator(b, PolicySafeAuto)
	r.Backoff = 100 * time.Millisecond
	r.MaxPerRemedy = 3
	r.MaxPerOperation = 10
	r.Sleep = func(ctx context.Context, d time.Duration) error {
		sleeps = append(sleeps, d)
		return nil
	}
	// Force remedy MaxAttempts up via catalog: E001 has MaxAttempts 2, so at
	// most one backoff between the two attempts.
	_ = r.Remediate(context.Background(), "E001")
	if len(sleeps) != 1 {
		t.Fatalf("expected 1 backoff between 2 attempts, got %d", len(sleeps))
	}
	if sleeps[0] != 100*time.Millisecond {
		t.Errorf("backoff = %s, want 100ms", sleeps[0])
	}
}

// TestOperationBudget verifies the per-operation attempt cap across the ladder.
func TestOperationBudget(t *testing.T) {
	// E009 has three remedies (2+1+1 max attempts = 4). Make all fail and set a
	// budget of 3 to confirm the cap stops escalation.
	b := &fakeBackend{remedyErrs: map[int]error{0: errors.New("f"), 1: errors.New("f"), 2: errors.New("f")}}
	r := NewRemediator(b, PolicySafeAuto)
	r.Confirm = confirmAlways
	r.Sleep = noSleep
	r.MaxPerRemedy = 2
	r.MaxPerOperation = 3
	res := r.Remediate(context.Background(), "E009")
	if res.Applied {
		t.Errorf("all-failing remedies should not apply")
	}
	if b.remedyCallCount() > 3 {
		t.Errorf("operation budget exceeded: %d calls > 3", b.remedyCallCount())
	}
}

// TestEscalationStopsAtFirstSuccess verifies the ladder stops after the first
// successfully applied remedy.
func TestEscalationStopsAtFirstSuccess(t *testing.T) {
	// E005: remedy 0 safe (start), remedy 1 disruptive (restart). If remedy 0
	// succeeds, remedy 1 must not be attempted.
	b := &fakeBackend{}
	r := NewRemediator(b, PolicySafeAuto)
	r.Confirm = confirmAlways
	r.Sleep = noSleep
	res := r.Remediate(context.Background(), "E005")
	if !res.Applied {
		t.Errorf("E005 remedy 0 should succeed")
	}
	if b.remedyCallCount() != 1 {
		t.Errorf("ladder should stop after first success; got %d calls", b.remedyCallCount())
	}
}

// TestEscalationOnFailure verifies a failing safe remedy escalates to the next
// (disruptive) one when confirmed.
func TestEscalationOnFailure(t *testing.T) {
	b := &fakeBackend{remedyErrs: map[int]error{0: errors.New("start failed")}}
	r := NewRemediator(b, PolicySafeAuto)
	r.Confirm = confirmAlways
	r.Sleep = noSleep
	r.MaxPerRemedy = 1 // one attempt for remedy 0, then escalate
	res := r.Remediate(context.Background(), "E005")
	if !res.Applied {
		t.Errorf("escalation to remedy 1 should succeed")
	}
	if b.remedyCallCount() != 2 {
		t.Errorf("expected escalation to second remedy (2 calls), got %d", b.remedyCallCount())
	}
	last := b.remedyCalls[len(b.remedyCalls)-1]
	if last.index != 1 {
		t.Errorf("expected escalation to remedy index 1, got %d", last.index)
	}
}

// TestUnknownCodeIsNoOp verifies unknown codes and codes without remedies are
// safe no-ops.
func TestUnknownCodeIsNoOp(t *testing.T) {
	b := &fakeBackend{}
	r := NewRemediator(b, PolicySafeAuto)
	r.Sleep = noSleep
	for _, code := range []string{"E999", "E002", "E018"} {
		res := r.Remediate(context.Background(), code)
		if res.Applied || b.remedyCallCount() != 0 {
			t.Errorf("%s should be a no-op", code)
		}
	}
}
