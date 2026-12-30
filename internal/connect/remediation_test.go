package connect

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/diag"
)

type fakeRemediator struct {
	remedies []Remedy
	calls    []int
	err      error
}

func (f *fakeRemediator) Remedies(string) []Remedy {
	return append([]Remedy(nil), f.remedies...)
}
func (f *fakeRemediator) Apply(_ context.Context, _ string, index int) error {
	f.calls = append(f.calls, index)
	return f.err
}

func TestDefaultRemediesMirrorDiagnosticCatalog(t *testing.T) {
	remediator := backendRemediator{backend: newFakeBackend()}
	for i := 1; i <= 18; i++ {
		code := fmt.Sprintf("E%03d", i)
		spec, ok := diag.Lookup(code)
		if !ok {
			t.Fatalf("missing catalog entry %s", code)
		}
		got := remediator.Remedies(code)
		if len(got) != len(spec.Remedies) {
			t.Errorf("%s has %d remedies, want %d", code, len(got), len(spec.Remedies))
			continue
		}
		for index, remedy := range got {
			want := spec.Remedies[index]
			if remedy.Index != index || remedy.Description != want.Description || remedy.MaxAttempts != want.MaxAttempts || string(remedy.Class) != string(want.Kind) {
				t.Errorf("%s remedy %d = %+v, want %+v", code, index, remedy, want)
			}
		}
	}
}

func TestConflictRemedyRunsOnlyAfterSnapshot(t *testing.T) {
	fake := newFakeBackend()
	fake.preflight.Conflicts = []string{"NetworkManager"}
	fake.onRemedy = func() {
		fake.mu.Lock()
		fake.preflight.Conflicts = nil
		fake.mu.Unlock()
	}
	options := testOptions()
	options.Confirm = func(context.Context, Stage, string, Remedy) (bool, error) { return true, nil }
	request := requestFor(backend.SecurityWPA2)
	request.AutoRepair = string(RepairSafeAuto)
	result := New(fake, options).Run(context.Background(), request)
	if !result.Success {
		t.Fatalf("confirmed conflict remedy failed: %v", result.Err)
	}
	calls := fake.callNames()
	snapshot, remedy := -1, -1
	for i, call := range calls {
		if call == "Snapshot" {
			snapshot = i
		}
		if call == "ApplyRemedy" {
			remedy = i
		}
	}
	if snapshot < 0 || remedy < 0 || snapshot > remedy {
		t.Fatalf("snapshot did not precede conflict mutation: %v", calls)
	}
}

func TestDeclinedConflictRemedyRollsBackSnapshot(t *testing.T) {
	fake := newFakeBackend()
	fake.preflight.Conflicts = []string{"NetworkManager"}
	options := testOptions()
	options.Confirm = func(context.Context, Stage, string, Remedy) (bool, error) { return false, nil }
	request := requestFor(backend.SecurityWPA2)
	request.AutoRepair = string(RepairSafeAuto)
	result := New(fake, options).Run(context.Background(), request)
	if result.Success || restoreCount(fake) != 1 || countCall(fake, "ApplyRemedy") != 0 {
		t.Fatalf("declined conflict was not safely rolled back: %+v calls=%v", result, fake.callNames())
	}
}

func TestSoftBlockedRadioHonorsPolicyAndPreparesOnlyOnce(t *testing.T) {
	fake := newFakeBackend()
	fake.preflight.Radio = backend.RadioSoftBlocked
	fake.failures[StagePrepare] = []error{errors.New("supplicant start failed")}
	request := requestFor(backend.SecurityWPA2)
	request.AutoRepair = string(RepairSafeAuto)
	result := New(fake, testOptions()).Run(context.Background(), request)
	if !result.Success {
		t.Fatalf("radio preparation did not recover: %v", result.Err)
	}
	if countCall(fake, "SetRadio") != 1 || countCall(fake, "Prepare") != 2 {
		t.Fatalf("calls = %v", fake.callNames())
	}
	if got := result.Stages[stageIndex(t, result, StagePrepare)].Status; got != backend.StageRepaired {
		t.Fatalf("prepare status = %s", got)
	}
}

func TestSoftBlockedRadioOffDoesNotMutate(t *testing.T) {
	fake := newFakeBackend()
	fake.preflight.Radio = backend.RadioSoftBlocked
	request := requestFor(backend.SecurityWPA2)
	request.AutoRepair = string(RepairOff)
	result := New(fake, testOptions()).Run(context.Background(), request)
	if result.Success || countCall(fake, "SetRadio") != 0 || countCall(fake, "Prepare") != 0 {
		t.Fatalf("radio off policy mutated the system: %+v calls=%v", result, fake.callNames())
	}
}

func TestSafeAutoAppliesSafeRemedyAndMarksStageRepaired(t *testing.T) {
	fake := newFakeBackend()
	fake.failures[StageAddress] = []error{errors.New("DHCP timed out")}
	request := requestFor(backend.SecurityWPA2)
	request.AutoRepair = string(RepairSafeAuto)
	result := New(fake, testOptions()).Run(context.Background(), request)
	if !result.Success {
		t.Fatalf("safe remediation did not recover: %v", result.Err)
	}
	address := result.Stages[stageIndex(t, result, StageAddress)]
	if address.Status != backend.StageRepaired || len(address.Repairs) != 1 {
		t.Fatalf("address stage = %+v", address)
	}
	if countCall(fake, "ApplyRemedy") != 1 || countCall(fake, "Address") != 2 {
		t.Fatalf("calls = %v", fake.callNames())
	}
}

func TestRemediationBackoffIsConfigurableAndCancellable(t *testing.T) {
	t.Run("configured", func(t *testing.T) {
		fake := newFakeBackend()
		fake.failures[StageAddress] = []error{errors.New("DHCP failed")}
		options := testOptions()
		options.RemediationBackoff = 2 * time.Millisecond
		var delays []time.Duration
		options.Sleep = func(_ context.Context, delay time.Duration) error {
			delays = append(delays, delay)
			return nil
		}
		request := requestFor(backend.SecurityWPA2)
		request.AutoRepair = string(RepairSafeAuto)
		result := New(fake, options).Run(context.Background(), request)
		if !result.Success || len(delays) != 1 || delays[0] != 2*time.Millisecond {
			t.Fatalf("result=%v delays=%v", result.Err, delays)
		}
	})

	t.Run("canceled", func(t *testing.T) {
		fake := newFakeBackend()
		fake.persistent[StagePrepare] = backend.NewError("E005", "Supplicant unavailable", "Stopped", "Retry", "")
		ctx, cancel := context.WithCancel(context.Background())
		options := testOptions()
		options.RemediationBackoff = time.Second
		options.Sleep = func(context.Context, time.Duration) error {
			cancel()
			return context.Canceled
		}
		request := requestFor(backend.SecurityWPA2)
		request.AutoRepair = string(RepairSafeAuto)
		result := New(fake, options).Run(ctx, request)
		if !errors.Is(result.Err, context.Canceled) || restoreCount(fake) != 1 {
			t.Fatalf("backoff cancellation failed: %v", result.Err)
		}
	})
}

func TestAskPolicyRequiresConfirmation(t *testing.T) {
	fake := newFakeBackend()
	fake.failures[StagePrepare] = []error{errors.New("supplicant unavailable")}
	request := requestFor(backend.SecurityWPA2)
	request.AutoRepair = string(RepairAsk)
	result := New(fake, testOptions()).Run(context.Background(), request)
	if result.Success || countCall(fake, "ApplyRemedy") != 0 {
		t.Fatalf("remedy ran without confirmation: %+v", result)
	}
}

func TestDisruptiveRemedyAlwaysRequiresConfirmation(t *testing.T) {
	for _, confirmed := range []bool{false, true} {
		t.Run(fmt.Sprintf("confirmed-%t", confirmed), func(t *testing.T) {
			fake := newFakeBackend()
			fake.failures[StagePrepare] = []error{backend.NewError("E005", "Supplicant unavailable", "Stopped", "Restart", "")}
			remediator := &fakeRemediator{remedies: []Remedy{{Index: 1, Class: RemedyDisruptive, Description: "Restart supplicant"}}}
			options := testOptions()
			options.Remediator = remediator
			options.Confirm = func(context.Context, Stage, string, Remedy) (bool, error) { return confirmed, nil }
			request := requestFor(backend.SecurityWPA2)
			request.AutoRepair = string(RepairSafeAuto)
			result := New(fake, options).Run(context.Background(), request)
			if confirmed && (!result.Success || len(remediator.calls) != 1) {
				t.Fatalf("confirmed remedy was not applied: %+v calls=%v", result, remediator.calls)
			}
			if !confirmed && (result.Success || len(remediator.calls) != 0) {
				t.Fatalf("disruptive remedy ran without confirmation: %+v", result)
			}
		})
	}
}

func TestDestructiveRemedyIsNeverAutomatic(t *testing.T) {
	fake := newFakeBackend()
	fake.failures[StagePrepare] = []error{backend.NewError("E005", "Supplicant unavailable", "Stopped", "Restart", "")}
	remediator := &fakeRemediator{remedies: []Remedy{{Index: 0, Class: RemedyDestructive, Description: "Delete configuration"}}}
	options := testOptions()
	options.Remediator = remediator
	request := requestFor(backend.SecurityWPA2)
	request.AutoRepair = string(RepairSafeAuto)
	result := New(fake, options).Run(context.Background(), request)
	if result.Success || len(remediator.calls) != 0 {
		t.Fatalf("destructive remedy was automatic: %+v", result)
	}
}

func TestRemediationOperationLimitIsFour(t *testing.T) {
	fake := newFakeBackend()
	fake.persistent[StagePrepare] = backend.NewError("E005", "Supplicant unavailable", "Stopped", "Restart", "")
	remediator := &fakeRemediator{remedies: []Remedy{{Index: 0, Class: RemedySafe, Description: "Retry", MaxAttempts: 10}}}
	options := testOptions()
	options.Remediator = remediator
	request := requestFor(backend.SecurityWPA2)
	request.AutoRepair = string(RepairSafeAuto)
	result := New(fake, options).Run(context.Background(), request)
	if result.Success {
		t.Fatal("persistent failure unexpectedly succeeded")
	}
	if len(remediator.calls) != 4 || countCall(fake, "Prepare") != 5 {
		t.Fatalf("remedies=%d prepare calls=%d; want 4 and 5", len(remediator.calls), countCall(fake, "Prepare"))
	}
}

func TestRemediationPerRemedyLimitIsTwo(t *testing.T) {
	fake := newFakeBackend()
	fake.persistent[StagePrepare] = backend.NewError("E005", "Supplicant unavailable", "Stopped", "Restart", "")
	remediator := &fakeRemediator{remedies: []Remedy{
		{Index: 0, Class: RemedySafe, Description: "First"},
		{Index: 1, Class: RemedySafe, Description: "Second"},
	}}
	options := testOptions()
	options.Remediator = remediator
	request := requestFor(backend.SecurityWPA2)
	request.AutoRepair = string(RepairSafeAuto)
	_ = New(fake, options).Run(context.Background(), request)
	counts := map[int]int{}
	for _, index := range remediator.calls {
		counts[index]++
	}
	if counts[0] != 2 || counts[1] != 2 || len(remediator.calls) != 4 {
		t.Fatalf("remedy calls = %v", remediator.calls)
	}
}

func TestAddressHasAtMostThreeAttempts(t *testing.T) {
	fake := newFakeBackend()
	fake.persistent[StageAddress] = backend.NewError("E009", "DHCP timeout", "No lease", "Retry", "")
	request := requestFor(backend.SecurityWPA2)
	request.AutoRepair = string(RepairSafeAuto)
	result := New(fake, testOptions()).Run(context.Background(), request)
	if result.Success || countCall(fake, "Address") != 3 {
		t.Fatalf("address attempts = %d, result=%v", countCall(fake, "Address"), result.Err)
	}
}
