// Package logging provides a bounded, concurrency-safe in-memory log buffer
// with mandatory secret redaction and an optional size-bounded file writer.
package logging

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Level represents the severity of a log entry.
type Level string

const (
	LevelDebug Level = "debug"
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
)

// levelRank orders levels from least to most severe for filtering.
var levelRank = map[Level]int{
	LevelDebug: 0,
	LevelInfo:  1,
	LevelWarn:  2,
	LevelError: 3,
}

// Entry is a single log record.
type Entry struct {
	Time    time.Time
	Level   Level
	Message string
}

// String formats the entry as a single line suitable for display or file output.
func (e Entry) String() string {
	return fmt.Sprintf("%s [%s] %s", e.Time.Format("15:04:05.000"), strings.ToUpper(string(e.Level)), e.Message)
}

const (
	// MaxEntries is the hard cap on buffered entries (constitution principle VIII).
	MaxEntries = 500
	// redactedPlaceholder replaces secret material in log output.
	redactedPlaceholder = "[REDACTED]"
	// maxFileSize bounds the optional log file (1 MiB).
	maxFileSize = 1 << 20
)

// Logger is a concurrency-safe bounded log buffer with secret redaction.
type Logger struct {
	mu       sync.RWMutex
	entries  []Entry
	secrets  []string
	minLevel Level
	follow   bool
	file     *os.File
	fileSize int64
}

// New creates a Logger with the given minimum level. The buffer starts empty.
func New(minLevel Level) *Logger {
	if _, ok := levelRank[minLevel]; !ok {
		minLevel = LevelInfo
	}
	return &Logger{
		entries:  make([]Entry, 0, MaxEntries),
		minLevel: minLevel,
	}
}

// SetLevel changes the minimum level required for an entry to be recorded.
func (l *Logger) SetLevel(level Level) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := levelRank[level]; ok {
		l.minLevel = level
	}
}

// Level returns the current minimum level.
func (l *Logger) Level() Level {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.minLevel
}

// RegisterSecrets adds secret strings that must be redacted from all log
// output. Empty strings are ignored. Redaction applies to entries logged
// after registration and to all entries when read via Entries/Redact.
func (l *Logger) RegisterSecrets(secrets ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range secrets {
		if s != "" {
			l.secrets = append(l.secrets, s)
		}
	}
}

// Redact replaces all registered secrets in s with a placeholder.
// It is safe to call concurrently with logging operations.
func (l *Logger) Redact(s string) string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return redactWith(s, l.secrets)
}

func redactWith(s string, secrets []string) string {
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		s = strings.ReplaceAll(s, secret, redactedPlaceholder)
	}
	return s
}

// Log records a message at the given level. The message is redacted before
// storage. Entries below the minimum level are discarded. When the buffer is
// full the oldest entry is evicted (ring behaviour).
func (l *Logger) Log(level Level, format string, args ...any) {
	if _, ok := levelRank[level]; !ok {
		level = LevelInfo
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if levelRank[level] < levelRank[l.minLevel] {
		return
	}

	msg := fmt.Sprintf(format, args...)
	msg = redactWith(msg, l.secrets)

	entry := Entry{Time: time.Now(), Level: level, Message: msg}

	if len(l.entries) >= MaxEntries {
		// Evict oldest: shift left and append.
		copy(l.entries, l.entries[1:])
		l.entries[MaxEntries-1] = entry
	} else {
		l.entries = append(l.entries, entry)
	}

	if l.file != nil {
		l.writeFileLocked(entry)
	}
}

// Debug logs at debug level.
func (l *Logger) Debug(format string, args ...any) { l.Log(LevelDebug, format, args...) }

// Info logs at info level.
func (l *Logger) Info(format string, args ...any) { l.Log(LevelInfo, format, args...) }

// Warn logs at warn level.
func (l *Logger) Warn(format string, args ...any) { l.Log(LevelWarn, format, args...) }

// Error logs at error level.
func (l *Logger) Error(format string, args ...any) { l.Log(LevelError, format, args...) }

// Entries returns a snapshot of all buffered entries, already redacted.
// The returned slice is a copy and safe to iterate without holding locks.
func (l *Logger) Entries() []Entry {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]Entry, len(l.entries))
	copy(out, l.entries)
	// Re-redact in case secrets were registered after these entries were stored.
	for i := range out {
		out[i].Message = redactWith(out[i].Message, l.secrets)
	}
	return out
}

// Filtered returns a snapshot of entries at or above the given level.
func (l *Logger) Filtered(min Level) []Entry {
	all := l.Entries()
	if _, ok := levelRank[min]; !ok {
		min = LevelDebug
	}
	out := make([]Entry, 0, len(all))
	for _, e := range all {
		if levelRank[e.Level] >= levelRank[min] {
			out = append(out, e)
		}
	}
	return out
}

// Len returns the number of buffered entries.
func (l *Logger) Len() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.entries)
}

// Clear removes all buffered entries. It does not affect the file writer.
func (l *Logger) Clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = l.entries[:0]
}

// SetFollow enables or disables follow mode (used by the UI to auto-scroll).
func (l *Logger) SetFollow(follow bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.follow = follow
}

// Follow reports whether follow mode is enabled.
func (l *Logger) Follow() bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.follow
}

// SetFile attaches a size-bounded file writer. When the file exceeds
// maxFileSize it is truncated before further writes. Passing "" or nil
// detaches the current file. The file is opened in append mode with 0600
// permissions because log files may contain sensitive operational detail.
func (l *Logger) SetFile(path string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.file != nil {
		l.file.Close()
		l.file = nil
		l.fileSize = 0
	}

	if path == "" {
		return nil
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("opening log file %s: %w", path, err)
	}

	info, err := f.Stat()
	if err != nil {
		f.Close()
		return fmt.Errorf("stat log file %s: %w", path, err)
	}

	// Truncate if already over the size bound.
	if info.Size() > maxFileSize {
		if err := f.Truncate(0); err != nil {
			f.Close()
			return fmt.Errorf("truncating oversized log file %s: %w", path, err)
		}
		if _, err := f.Seek(0, 0); err != nil {
			f.Close()
			return fmt.Errorf("seeking log file %s: %w", path, err)
		}
		l.fileSize = 0
	} else {
		l.fileSize = info.Size()
	}

	l.file = f
	return nil
}

// writeFileLocked writes an entry to the attached file, rotating (truncating)
// when the size bound would be exceeded. Caller must hold l.mu.
func (l *Logger) writeFileLocked(e Entry) {
	line := e.String() + "\n"
	n := int64(len(line))

	if l.fileSize+n > maxFileSize {
		if err := l.file.Truncate(0); err == nil {
			l.file.Seek(0, 0)
			l.fileSize = 0
		}
	}

	if _, err := l.file.WriteString(line); err == nil {
		l.fileSize += n
	}
}

// Close detaches and closes the file writer, if any.
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		err := l.file.Close()
		l.file = nil
		l.fileSize = 0
		return err
	}
	return nil
}
