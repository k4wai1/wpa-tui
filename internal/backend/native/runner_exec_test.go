package native

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const nativeHelperEnvironment = "WPA_TUI_NATIVE_TEST_HELPER"

// TestExecRunnerHelperProcess is executed only as a child of ExecRunner tests.
// It re-executes the Go test binary; no system or network command is used.
func TestExecRunnerHelperProcess(t *testing.T) {
	if os.Getenv(nativeHelperEnvironment) != "1" {
		return
	}
	separator := -1
	for i, arg := range os.Args {
		if arg == "--" {
			separator = i
			break
		}
	}
	if separator < 0 || separator+1 >= len(os.Args) {
		os.Exit(90)
	}
	args := os.Args[separator+1:]
	switch args[0] {
	case "inspect":
		input, _ := io.ReadAll(os.Stdin)
		encoded, _ := json.Marshal(map[string]any{
			"args": args[1:], "lcAll": os.Getenv("LC_ALL"), "lang": os.Getenv("LANG"),
			"custom": os.Getenv("WPA_TUI_TEST_CUSTOM"), "stdin": string(input),
		})
		_, _ = os.Stdout.Write(encoded)
		os.Exit(0)
	case "output":
		_, _ = os.Stdout.WriteString(strings.Repeat("o", 128*1024))
		_, _ = os.Stderr.WriteString(strings.Repeat("e", 128*1024))
		os.Exit(0)
	case "exit":
		_, _ = os.Stdout.WriteString("partial stdout")
		_, _ = os.Stderr.WriteString("expected failure")
		os.Exit(7)
	case "wait":
		_, _ = os.Stdout.WriteString("ready\n")
		time.Sleep(10 * time.Second)
		os.Exit(0)
	case "tree":
		marker := args[1]
		child := exec.Command(os.Args[0], "-test.run=^TestExecRunnerHelperProcess$", "--", "survivor", marker)
		child.Env = append(os.Environ(), nativeHelperEnvironment+"=1")
		if err := child.Start(); err != nil {
			os.Exit(91)
		}
		if err := os.WriteFile(marker+".parent-ready", []byte("ready"), 0o600); err != nil {
			os.Exit(94)
		}
		_ = child.Wait()
		os.Exit(0)
	case "survivor":
		time.Sleep(400 * time.Millisecond)
		if err := os.WriteFile(args[1], []byte("descendant survived"), 0o600); err != nil {
			os.Exit(92)
		}
		os.Exit(0)
	default:
		os.Exit(93)
	}
}

func nativeHelperCommand(t *testing.T, args ...string) []string {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	argv := []string{executable, "-test.run=^TestExecRunnerHelperProcess$", "--"}
	return append(argv, args...)
}

func nativeHelperEnv(extra map[string]string) map[string]string {
	env := map[string]string{nativeHelperEnvironment: "1"}
	for key, value := range extra {
		env[key] = value
	}
	return env
}

func TestExecRunnerUsesExplicitArgvControlledLocaleAndInput(t *testing.T) {
	runner := NewExecRunner()
	marker := filepath.Join(t.TempDir(), "shell-was-used")
	arguments := []string{"plain", "two words", ";touch " + marker, "$(touch " + marker + ")", "`touch " + marker + "`", "*"}
	argv := nativeHelperCommand(t, append([]string{"inspect"}, arguments...)...)
	result, err := runner.RunInput(context.Background(), argv, []byte("stdin payload"), nativeHelperEnv(map[string]string{
		"WPA_TUI_TEST_CUSTOM": "custom-value", "LC_ALL": "tr_TR.UTF-8", "LANG": "tr_TR.UTF-8",
	}), time.Second)
	if err != nil {
		t.Fatalf("RunInput: %v", err)
	}
	var inspected struct {
		Args   []string `json:"args"`
		LCAll  string   `json:"lcAll"`
		LANG   string   `json:"lang"`
		Custom string   `json:"custom"`
		Stdin  string   `json:"stdin"`
	}
	if err := json.Unmarshal([]byte(result.Stdout), &inspected); err != nil {
		t.Fatalf("decode helper output %q: %v", result.Stdout, err)
	}
	if fmt.Sprint(inspected.Args) != fmt.Sprint(arguments) {
		t.Fatalf("argv changed: got %#v want %#v", inspected.Args, arguments)
	}
	if inspected.LCAll != "C" || inspected.LANG != "C" || inspected.Custom != "custom-value" {
		t.Fatalf("uncontrolled environment: %+v", inspected)
	}
	if inspected.Stdin != "stdin payload" {
		t.Fatalf("stdin = %q", inspected.Stdin)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("shell metacharacters were executed; stat error = %v", err)
	}
	for _, arg := range argv {
		if strings.Contains(arg, "stdin payload") {
			t.Fatal("stdin payload leaked into argv")
		}
	}
}

func TestExecRunnerCapturesExitAndBoundsBothStreams(t *testing.T) {
	t.Run("non-zero exit is a result", func(t *testing.T) {
		result, err := NewExecRunner().Run(context.Background(), nativeHelperCommand(t, "exit"), nativeHelperEnv(nil), time.Second)
		if err != nil {
			t.Fatalf("non-zero exit returned runner error: %v", err)
		}
		if result.ExitCode != 7 || result.Stdout != "partial stdout" || result.Stderr != "expected failure" || result.TimedOut {
			t.Fatalf("unexpected result: %+v", result)
		}
		if result.Duration <= 0 {
			t.Fatal("duration was not recorded")
		}
	})

	t.Run("large output is drained and truncated independently", func(t *testing.T) {
		result, err := NewExecRunner(37).Run(context.Background(), nativeHelperCommand(t, "output"), nativeHelperEnv(nil), 2*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Stdout) != 37 || len(result.Stderr) != 37 {
			t.Fatalf("output lengths = %d/%d, want 37/37", len(result.Stdout), len(result.Stderr))
		}
		if result.Stdout != strings.Repeat("o", 37) || result.Stderr != strings.Repeat("e", 37) {
			t.Fatal("bounded output did not retain the prefix")
		}
	})
}

func TestExecRunnerTimeoutAndCancellationKillProcessGroup(t *testing.T) {
	t.Run("timeout", func(t *testing.T) {
		started := time.Now()
		result, err := NewExecRunner().Run(context.Background(), nativeHelperCommand(t, "wait"), nativeHelperEnv(nil), 40*time.Millisecond)
		if !errors.Is(err, context.DeadlineExceeded) || !result.TimedOut {
			t.Fatalf("result=%+v err=%v", result, err)
		}
		if elapsed := time.Since(started); elapsed > 2*time.Second {
			t.Fatalf("timeout took too long: %s", elapsed)
		}
	})

	t.Run("cancellation kills descendants", func(t *testing.T) {
		marker := filepath.Join(t.TempDir(), "survived")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		cancelWhenReady := make(chan struct{})
		go func() {
			defer close(cancelWhenReady)
			deadline := time.Now().Add(2 * time.Second)
			for {
				if _, err := os.Stat(marker + ".parent-ready"); err == nil {
					cancel()
					return
				}
				if time.Now().After(deadline) {
					return
				}
				time.Sleep(5 * time.Millisecond)
			}
		}()
		_, err := NewExecRunner().Run(ctx, nativeHelperCommand(t, "tree", marker), nativeHelperEnv(nil), 5*time.Second)
		<-cancelWhenReady
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
		if _, err := os.Stat(marker + ".parent-ready"); err != nil {
			t.Fatalf("descendant was not started before cancellation: %v", err)
		}
		time.Sleep(550 * time.Millisecond)
		if _, statErr := os.Stat(marker); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("descendant survived process-group cancellation; stat error = %v", statErr)
		}
	})
}

func TestExecRunnerRejectsInvalidInvocation(t *testing.T) {
	runner := NewExecRunner()
	for _, argv := range [][]string{nil, {}, {""}, {"  "}} {
		if _, err := runner.Run(context.Background(), argv, nil, time.Second); err == nil {
			t.Fatalf("Run(%q) unexpectedly succeeded", argv)
		}
	}
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	result, err := runner.Run(context.Background(), []string{missing}, nil, time.Second)
	if err == nil || result.ExitCode != -1 {
		t.Fatalf("missing executable result=%+v err=%v", result, err)
	}
}

func TestControlledEnvRejectsInvalidOverridesAndFixesLocale(t *testing.T) {
	t.Setenv("LC_ALL", "parent-locale")
	t.Setenv("LANG", "parent-locale")
	env := controlledEnv(map[string]string{
		"VALID": "yes", "": "ignored", "BAD=KEY": "ignored", "BAD\x00KEY": "ignored",
		"BAD_VALUE": "ignored\x00value", "LC_ALL": "invalid", "LANG": "invalid",
	})
	joined := strings.Join(env, "\n")
	for _, wanted := range []string{"VALID=yes", "LC_ALL=C", "LANG=C"} {
		if !strings.Contains(joined, wanted) {
			t.Errorf("environment missing %q: %q", wanted, joined)
		}
	}
	for _, unwanted := range []string{"BAD=KEY", "BAD\x00KEY", "ignored\x00value", "LC_ALL=invalid", "LANG=invalid", "parent-locale"} {
		if strings.Contains(joined, unwanted) {
			t.Errorf("environment contains %q: %q", unwanted, joined)
		}
	}
}
