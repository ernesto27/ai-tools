// Package logging provides the leveled log used by the wget clone.
//
// The zero value of Logger is not usable; create one with New. All writes are
// serialized so that progress bars and status lines cannot interleave.
package logging

import (
	"fmt"
	"io"
	"sync"
)

// Level orders log messages by verbosity. A logger prints messages whose level
// is at or below its configured level.
type Level int

const (
	// Quiet suppresses every message, including errors.
	Quiet Level = iota
	// Error prints failures only.
	Error
	// Info prints the default wget-style status lines.
	Info
	// Verbose adds redirects and request details.
	Verbose
	// Debug adds per-link decisions and headers.
	Debug
)

// String renders the level name, which is handy in tests and error messages.
func (l Level) String() string {
	switch l {
	case Quiet:
		return "quiet"
	case Error:
		return "error"
	case Info:
		return "info"
	case Verbose:
		return "verbose"
	case Debug:
		return "debug"
	default:
		return fmt.Sprintf("Level(%d)", int(l))
	}
}

// Logger is a concurrency-safe leveled writer.
type Logger struct {
	mu    sync.Mutex
	w     io.Writer
	level Level
}

// New returns a logger that writes to w and drops messages above level.
func New(w io.Writer, level Level) *Logger {
	if w == nil {
		w = io.Discard
	}
	return &Logger{w: w, level: level}
}

// Enabled reports whether a message at level would be written.
func (l *Logger) Enabled(level Level) bool {
	return l != nil && level <= l.level && l.w != nil
}

// SetLevel changes the verbosity of the logger.
func (l *Logger) SetLevel(level Level) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level = level
}

// Level reports the current verbosity.
func (l *Logger) Level() Level {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.level
}

// Logf writes one message when level is enabled. Callers pass format strings
// without a trailing newline; one is appended.
func (l *Logger) Logf(level Level, format string, args ...any) {
	if !l.Enabled(level) {
		return
	}
	line := fmt.Sprintf(format, args...)
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(l.w, "%s\n", line)
}

// Errorf logs at Error level.
func (l *Logger) Errorf(format string, args ...any) { l.Logf(Error, format, args...) }

// Infof logs at Info level.
func (l *Logger) Infof(format string, args ...any) { l.Logf(Info, format, args...) }

// Verbosef logs at Verbose level.
func (l *Logger) Verbosef(format string, args ...any) { l.Logf(Verbose, format, args...) }

// Debugf logs at Debug level.
func (l *Logger) Debugf(format string, args ...any) { l.Logf(Debug, format, args...) }

// Writer returns a writer that shares the logger's lock, so progress output
// stays on its own line even when status messages are logged concurrently.
func (l *Logger) Writer() io.Writer {
	if l == nil {
		return io.Discard
	}
	return &syncWriter{logger: l}
}

// syncWriter serializes writes through the owning logger's mutex.
type syncWriter struct {
	logger *Logger
}

func (w *syncWriter) Write(p []byte) (int, error) {
	w.logger.mu.Lock()
	defer w.logger.mu.Unlock()
	if w.logger.w == nil {
		return len(p), nil
	}
	return w.logger.w.Write(p)
}
