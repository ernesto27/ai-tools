package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// isTerminal reports whether w is an interactive character device.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// humanSize formats n bytes using wget-style binary units (K, M, G).
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d", n)
	}
	value := float64(n)
	suffixes := []string{"K", "M", "G", "T", "P"}
	i := -1
	for value >= unit && i < len(suffixes)-1 {
		value /= unit
		i++
	}
	if value >= 10 {
		return fmt.Sprintf("%.0f%s", value, suffixes[i])
	}
	return fmt.Sprintf("%.1f%s", value, suffixes[i])
}

// humanRate formats a transfer rate in bytes per second.
func humanRate(bytes int64, elapsed time.Duration) string {
	secs := elapsed.Seconds()
	if secs <= 0 {
		secs = 0.001
	}
	rate := float64(bytes) / secs
	switch {
	case rate >= 1<<30:
		return fmt.Sprintf("%.2f GB/s", rate/(1<<30))
	case rate >= 1<<20:
		return fmt.Sprintf("%.2f MB/s", rate/(1<<20))
	case rate >= 1<<10:
		return fmt.Sprintf("%.2f KB/s", rate/(1<<10))
	default:
		return fmt.Sprintf("%.0f B/s", rate)
	}
}

// progressWriter counts bytes and redraws a progress bar on a terminal.
type progressWriter struct {
	out      io.Writer
	name     string
	total    int64 // expected final size; -1 when unknown
	current  int64 // bytes of the document on disk, including resumed ones
	session  int64 // bytes transferred in this run
	start    time.Time
	lastDraw time.Time
	enabled  bool
}

func newProgress(out io.Writer, name string, already, total int64, enabled bool) *progressWriter {
	now := time.Now()
	return &progressWriter{out: out, name: name, total: total, current: already, start: now, enabled: enabled}
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.current += int64(len(b))
	p.session += int64(len(b))
	if p.enabled && time.Since(p.lastDraw) >= 200*time.Millisecond {
		p.draw()
	}
	return len(b), nil
}

func (p *progressWriter) draw() {
	p.lastDraw = time.Now()
	name := p.name
	if len(name) > 20 {
		name = name[:17] + "..."
	}
	rate := humanRate(p.session, time.Since(p.start))
	if p.total > 0 {
		pct := min(int(p.current*100/p.total), 100)
		const width = 30
		filled := pct * width / 100
		bar := strings.Repeat("=", filled)
		if filled < width {
			bar += ">" + strings.Repeat(" ", width-filled-1)
		}
		fmt.Fprintf(p.out, "\r%-20s %3d%%[%s] %7s  %-12s", name, pct, bar, humanSize(p.current), rate)
		return
	}
	fmt.Fprintf(p.out, "\r%-20s     [ <=> ] %7s  %-12s", name, humanSize(p.current), rate)
}

// finish draws the final state and ends the progress line.
func (p *progressWriter) finish() {
	if !p.enabled {
		return
	}
	p.draw()
	fmt.Fprintln(p.out)
}
