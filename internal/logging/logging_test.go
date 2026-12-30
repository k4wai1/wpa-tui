package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestNew_Defaults(t *testing.T) {
	l := New(LevelInfo)
	if l.Len() != 0 {
		t.Errorf("Len() = %d, want 0", l.Len())
	}
	if l.Level() != LevelInfo {
		t.Errorf("Level() = %q, want %q", l.Level(), LevelInfo)
	}
	if l.Follow() {
		t.Error("Follow() = true, want false by default")
	}
}

func TestNew_InvalidLevelFallsBackToInfo(t *testing.T) {
	l := New(Level("bogus"))
	if l.Level() != LevelInfo {
		t.Errorf("Level() = %q, want %q", l.Level(), LevelInfo)
	}
}

func TestLog_BasicLevels(t *testing.T) {
	l := New(LevelDebug)

	l.Debug("debug message")
	l.Info("info message")
	l.Warn("warn message")
	l.Error("error message")

	if l.Len() != 4 {
		t.Fatalf("Len() = %d, want 4", l.Len())
	}

	entries := l.Entries()
	levels := []Level{LevelDebug, LevelInfo, LevelWarn, LevelError}
	for i, want := range levels {
		if entries[i].Level != want {
			t.Errorf("entries[%d].Level = %q, want %q", i, entries[i].Level, want)
		}
	}
}

func TestLog_LevelFiltering(t *testing.T) {
	l := New(LevelWarn)

	l.Debug("should be filtered")
	l.Info("should be filtered")
	l.Warn("should appear")
	l.Error("should appear")

	if l.Len() != 2 {
		t.Fatalf("Len() = %d, want 2 (debug and info filtered)", l.Len())
	}

	entries := l.Entries()
	if entries[0].Level != LevelWarn || entries[1].Level != LevelError {
		t.Errorf("unexpected levels: %v, %v", entries[0].Level, entries[1].Level)
	}
}

func TestLog_SetLevel(t *testing.T) {
	l := New(LevelError)
	l.Info("filtered")
	if l.Len() != 0 {
		t.Fatal("info should be filtered at error level")
	}

	l.SetLevel(LevelDebug)
	l.Debug("now visible")
	if l.Len() != 1 {
		t.Errorf("Len() = %d, want 1 after lowering level", l.Len())
	}
}

func TestLog_BoundedBuffer(t *testing.T) {
	l := New(LevelDebug)

	// Log more than MaxEntries.
	total := MaxEntries + 100
	for i := 0; i < total; i++ {
		l.Info("message %d", i)
	}

	if l.Len() != MaxEntries {
		t.Fatalf("Len() = %d, want %d (bounded)", l.Len(), MaxEntries)
	}

	// The oldest entries should have been evicted. The first entry should be
	// message #100 (0-indexed: we logged 0..199, kept last 500 = 100..199
	// wait, total=600, MaxEntries=500, so we keep messages 100..599).
	entries := l.Entries()
	first := entries[0].Message
	if !strings.Contains(first, "100") {
		t.Errorf("oldest retained message = %q, want it to contain '100'", first)
	}
	last := entries[len(entries)-1].Message
	if !strings.Contains(last, "599") {
		t.Errorf("newest message = %q, want it to contain '599'", last)
	}
}

func TestLog_SecretRedaction(t *testing.T) {
	l := New(LevelDebug)
	l.RegisterSecrets("supersecretpassword", "tok_12345")

	l.Info("connecting with password supersecretpassword and token tok_12345")
	l.Debug("another supersecretpassword here")

	entries := l.Entries()
	for _, e := range entries {
		if strings.Contains(e.Message, "supersecretpassword") {
			t.Errorf("secret leaked in entry: %q", e.Message)
		}
		if strings.Contains(e.Message, "tok_12345") {
			t.Errorf("token leaked in entry: %q", e.Message)
		}
		if !strings.Contains(e.Message, redactedPlaceholder) {
			t.Errorf("expected redaction placeholder in %q", e.Message)
		}
	}
}

func TestLog_RedactMethod(t *testing.T) {
	l := New(LevelInfo)
	l.RegisterSecrets("mysecret", "hunter2")

	got := l.Redact("user mysecret logged in with hunter2")
	if strings.Contains(got, "mysecret") || strings.Contains(got, "hunter2") {
		t.Errorf("Redact() = %q, secrets not removed", got)
	}
	if strings.Count(got, redactedPlaceholder) != 2 {
		t.Errorf("Redact() = %q, want 2 placeholders", got)
	}
}

func TestLog_RedactEmptySecretsIgnored(t *testing.T) {
	l := New(LevelInfo)
	l.RegisterSecrets("", "real-secret", "")

	got := l.Redact("contains real-secret here")
	if strings.Contains(got, "real-secret") {
		t.Error("secret not redacted")
	}
}

func TestLog_SecretsRegisteredAfterLogAreRedactedOnRead(t *testing.T) {
	l := New(LevelInfo)
	l.Info("password is latesecret")

	// Register the secret after the entry was logged.
	l.RegisterSecrets("latesecret")

	entries := l.Entries()
	if strings.Contains(entries[0].Message, "latesecret") {
		t.Errorf("late-registered secret leaked on read: %q", entries[0].Message)
	}
}

func TestLog_Clear(t *testing.T) {
	l := New(LevelDebug)
	l.Info("one")
	l.Info("two")
	if l.Len() != 2 {
		t.Fatal("expected 2 entries")
	}

	l.Clear()
	if l.Len() != 0 {
		t.Errorf("Len() after Clear() = %d, want 0", l.Len())
	}
}

func TestLog_Filtered(t *testing.T) {
	l := New(LevelDebug)
	l.Debug("d")
	l.Info("i")
	l.Warn("w")
	l.Error("e")

	warnAndAbove := l.Filtered(LevelWarn)
	if len(warnAndAbove) != 2 {
		t.Fatalf("Filtered(Warn) returned %d entries, want 2", len(warnAndAbove))
	}
	if warnAndAbove[0].Level != LevelWarn || warnAndAbove[1].Level != LevelError {
		t.Error("Filtered(Warn) returned wrong levels")
	}

	errOnly := l.Filtered(LevelError)
	if len(errOnly) != 1 {
		t.Fatalf("Filtered(Error) returned %d entries, want 1", len(errOnly))
	}

	all := l.Filtered(LevelDebug)
	if len(all) != 4 {
		t.Fatalf("Filtered(Debug) returned %d entries, want 4", len(all))
	}
}

func TestLog_Follow(t *testing.T) {
	l := New(LevelInfo)
	if l.Follow() {
		t.Fatal("Follow() should default to false")
	}
	l.SetFollow(true)
	if !l.Follow() {
		t.Error("Follow() = false after SetFollow(true)")
	}
	l.SetFollow(false)
	if l.Follow() {
		t.Error("Follow() = true after SetFollow(false)")
	}
}

func TestLog_ConcurrencySafe(t *testing.T) {
	l := New(LevelDebug)
	l.RegisterSecrets("concurrent-secret")

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				l.Info("goroutine %d message %d with concurrent-secret", n, j)
				l.Entries()
				l.Len()
			}
		}(i)
	}
	wg.Wait()

	if l.Len() > MaxEntries {
		t.Errorf("Len() = %d, exceeds MaxEntries %d", l.Len(), MaxEntries)
	}

	// No secret should have leaked.
	for _, e := range l.Entries() {
		if strings.Contains(e.Message, "concurrent-secret") {
			t.Fatal("secret leaked under concurrency")
		}
	}
}

func TestEntry_String(t *testing.T) {
	l := New(LevelInfo)
	l.Warn("test message")
	entries := l.Entries()
	s := entries[0].String()
	if !strings.Contains(s, "WARN") {
		t.Errorf("Entry.String() = %q, want it to contain WARN", s)
	}
	if !strings.Contains(s, "test message") {
		t.Errorf("Entry.String() = %q, want it to contain message", s)
	}
}

func TestLog_FileWriter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.log")

	l := New(LevelDebug)
	l.RegisterSecrets("filesecret")

	if err := l.SetFile(path); err != nil {
		t.Fatalf("SetFile() error = %v", err)
	}
	defer l.Close()

	l.Info("hello filesecret world")
	l.Error("second line")

	if err := l.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading log file: %v", err)
	}
	content := string(data)

	if !strings.Contains(content, "hello") {
		t.Error("log file missing first message")
	}
	if !strings.Contains(content, "second line") {
		t.Error("log file missing second message")
	}
	if strings.Contains(content, "filesecret") {
		t.Error("secret leaked into log file")
	}
	if !strings.Contains(content, redactedPlaceholder) {
		t.Error("log file missing redaction placeholder")
	}

	// Check file permissions (should be 0600).
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("log file permissions = %o, want 600", perm)
	}
}

func TestLog_FileWriter_SizeBound(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bounded.log")

	l := New(LevelInfo)
	if err := l.SetFile(path); err != nil {
		t.Fatalf("SetFile() error = %v", err)
	}
	defer l.Close()

	// Write enough to exceed maxFileSize.
	bigLine := strings.Repeat("x", 10000)
	for i := 0; i < 200; i++ {
		l.Info("line %d: %s", i, bigLine)
	}

	l.Close()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	if info.Size() > maxFileSize+int64(len(bigLine))+100 {
		t.Errorf("log file size = %d, exceeds bound ~%d", info.Size(), maxFileSize)
	}
}

func TestLog_FileWriter_Detach(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "detach.log")

	l := New(LevelInfo)
	if err := l.SetFile(path); err != nil {
		t.Fatalf("SetFile() error = %v", err)
	}
	l.Info("written to file")

	// Detach by setting empty path.
	if err := l.SetFile(""); err != nil {
		t.Fatalf("SetFile(\"\") error = %v", err)
	}
	l.Info("not written to file")
	l.Close()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading log file: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "written to file") {
		t.Error("first message missing")
	}
	if strings.Contains(content, "not written to file") {
		t.Error("second message should not be in file after detach")
	}
}

func TestLog_FileWriter_InvalidPath(t *testing.T) {
	l := New(LevelInfo)
	err := l.SetFile("/nonexistent-dir-xyz/sub/log.txt")
	if err == nil {
		t.Error("SetFile() with invalid path = nil, want error")
	}
}

func TestLog_FormattedMessages(t *testing.T) {
	l := New(LevelDebug)
	l.Info("formatted %s number %d", "string", 42)

	entries := l.Entries()
	want := fmt.Sprintf("formatted %s number %d", "string", 42)
	if entries[0].Message != want {
		t.Errorf("Message = %q, want %q", entries[0].Message, want)
	}
}
