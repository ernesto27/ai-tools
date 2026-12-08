package progress

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestHumanSize(t *testing.T) {
	cases := map[int64]string{
		-1:                     "?",
		0:                      "0",
		532:                    "532",
		1024:                   "1.0K",
		1536:                   "1.5K",
		1024 * 1024:            "1.0M",
		5 * 1024 * 1024 * 1024: "5.0G",
	}
	for bytes, want := range cases {
		if got := HumanSize(bytes); got != want {
			t.Errorf("HumanSize(%d) = %q, want %q", bytes, got, want)
		}
	}
}

func TestHumanRate(t *testing.T) {
	if got := HumanRate(1024); got != "1.0K/s" {
		t.Fatalf("HumanRate = %q", got)
	}
	if got := HumanRate(-1); got != "?/s" {
		t.Fatalf("HumanRate(-1) = %q", got)
	}
}

func TestHumanDuration(t *testing.T) {
	if got := HumanDuration(500 * time.Millisecond); got != "0.50s" {
		t.Fatalf("HumanDuration = %q", got)
	}
	if got := HumanDuration(90 * time.Second); got != "1m 30.0s" {
		t.Fatalf("HumanDuration = %q", got)
	}
}

func TestBarCountsBytes(t *testing.T) {
	var out bytes.Buffer
	bar := New(&out, 100, false)
	for i := 0; i < 4; i++ {
		if _, err := bar.Write([]byte("12345")); err != nil {
			t.Fatal(err)
		}
	}
	if bar.Current() != 20 {
		t.Fatalf("Current = %d", bar.Current())
	}
	bar.Finish()
	bar.Finish() // second finish must not panic or duplicate output
	if out.Len() != 0 {
		t.Fatalf("non-terminal bar wrote %q", out.String())
	}
}

func TestBarRendersOnTerminal(t *testing.T) {
	var out bytes.Buffer
	bar := New(&out, 1000, true)
	bar.Write(make([]byte, 500))
	bar.Finish()
	rendered := out.String()
	if !strings.Contains(rendered, "%") || !strings.HasSuffix(rendered, "\n") {
		t.Fatalf("rendered = %q", rendered)
	}
	if !strings.Contains(rendered, "500") {
		t.Fatalf("rendered = %q", rendered)
	}
}

func TestBarUnknownTotal(t *testing.T) {
	var out bytes.Buffer
	bar := New(&out, -1, true)
	bar.Write([]byte("abc"))
	bar.Finish()
	if !strings.Contains(out.String(), "3") {
		t.Fatalf("rendered = %q", out.String())
	}
}

func TestIsTerminalOnBuffer(t *testing.T) {
	var out bytes.Buffer
	if IsTerminal(&out) {
		t.Fatal("bytes.Buffer must not be a terminal")
	}
}
