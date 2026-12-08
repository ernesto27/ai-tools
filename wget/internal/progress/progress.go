// Package progress renders wget-style transfer progress.
package progress

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// Bar tracks the bytes written through it and renders a progress line on
// terminals. On non-terminal writers it stays silent; the caller prints a
// summary line instead.
type Bar struct {
	mu       sync.Mutex
	w        io.Writer
	total    int64
	current  int64
	start    time.Time
	lastDraw time.Time
	terminal bool
	finished bool
}

// New returns a bar for a transfer of total bytes. A negative total means the
// size is unknown. The bar only paints when terminal is true, so callers decide
// whether the writer is interactive.
func New(w io.Writer, total int64, terminal bool) *Bar {
	return &Bar{w: w, total: total, terminal: terminal}
}

// Write records the transferred bytes and repaints the bar at most ten times a
// second.
func (b *Bar) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.start.IsZero() {
		b.start = time.Now()
	}
	b.current += int64(len(p))
	if b.terminal && !b.finished && time.Since(b.lastDraw) >= 100*time.Millisecond {
		b.lastDraw = time.Now()
		b.render()
	}
	return len(p), nil
}

// Current reports the number of bytes transferred so far.
func (b *Bar) Current() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.current
}

// Elapsed reports the time since the first write.
func (b *Bar) Elapsed() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.start.IsZero() {
		return 0
	}
	return time.Since(b.start)
}

// Finish terminates the progress line. It is safe to call more than once.
func (b *Bar) Finish() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.finished {
		return
	}
	b.finished = true
	if !b.terminal || b.start.IsZero() {
		return
	}
	b.render()
	fmt.Fprint(b.w, "\n")
}

// render draws one progress line; callers hold the lock.
func (b *Bar) render() {
	const barWidth = 20
	percent := 100
	if b.total > 0 {
		percent = int(b.current * 100 / b.total)
		if percent > 100 {
			percent = 100
		}
	} else if b.total < 0 {
		percent = 0
	}
	filled := percent * barWidth / 100
	if filled > barWidth {
		filled = barWidth
	}
	bar := strings.Repeat("=", filled) + strings.Repeat(" ", barWidth-filled)
	if filled < barWidth {
		bar = bar[:filled] + ">" + bar[filled+1:]
	}
	speed := float64(b.current)
	elapsed := time.Since(b.start).Seconds()
	rate := 0.0
	if elapsed > 0 {
		rate = speed / elapsed
	}
	if b.total > 0 {
		fmt.Fprintf(b.w, "\r%3d%% [%s] %s %s/s", percent, bar, HumanSize(b.current), HumanSize(int64(rate)))
	} else {
		fmt.Fprintf(b.w, "\r     [%s] %s %s/s", bar, HumanSize(b.current), HumanSize(int64(rate)))
	}
}

// IsTerminal reports whether w is an interactive character device.
func IsTerminal(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// HumanSize formats a byte count with binary units, as wget does.
func HumanSize(bytes int64) string {
	if bytes < 0 {
		return "?"
	}
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d", bytes)
	}
	value := float64(bytes)
	units := []string{"K", "M", "G", "T"}
	for _, suffix := range units {
		value /= unit
		if value < unit {
			if value < 10 {
				return fmt.Sprintf("%.1f%s", value, suffix)
			}
			return fmt.Sprintf("%.0f%s", value, suffix)
		}
	}
	return fmt.Sprintf("%.0fP", value)
}

// HumanRate formats a transfer rate.
func HumanRate(bytesPerSecond float64) string {
	if bytesPerSecond < 0 {
		return "?/s"
	}
	return HumanSize(int64(bytesPerSecond)) + "/s"
}

// HumanDuration formats a duration the way wget reports transfer times.
func HumanDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%.2fs", d.Seconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	minutes := int(d / time.Minute)
	seconds := d - time.Duration(minutes)*time.Minute
	return fmt.Sprintf("%dm %.1fs", minutes, seconds.Seconds())
}
