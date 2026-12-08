package logging

import (
	"bytes"
	"strings"
	"testing"
)

func TestLevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, Info)
	logger.Debugf("debug %d", 1)
	logger.Verbosef("verbose")
	logger.Infof("info")
	logger.Errorf("error")
	out := buf.String()
	if strings.Contains(out, "debug") || strings.Contains(out, "verbose") {
		t.Fatalf("filtered levels leaked: %q", out)
	}
	if !strings.Contains(out, "info\n") || !strings.Contains(out, "error\n") {
		t.Fatalf("missing messages: %q", out)
	}
}

func TestQuietDropsEverything(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, Quiet)
	logger.Errorf("nope")
	if buf.Len() != 0 {
		t.Fatalf("quiet logger wrote %q", buf.String())
	}
}

func TestSetLevel(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, Error)
	if logger.Enabled(Info) {
		t.Fatal("info should be disabled")
	}
	logger.SetLevel(Debug)
	if !logger.Enabled(Info) || logger.Level() != Debug {
		t.Fatal("level not updated")
	}
	logger.Infof("now visible")
	if !strings.Contains(buf.String(), "now visible") {
		t.Fatalf("output = %q", buf.String())
	}
}

func TestWriterSharesOutput(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, Quiet)
	if _, err := logger.Writer().Write([]byte("raw\n")); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "raw\n" {
		t.Fatalf("output = %q", buf.String())
	}
}

func TestLevelString(t *testing.T) {
	cases := map[Level]string{Quiet: "quiet", Error: "error", Info: "info", Verbose: "verbose", Debug: "debug"}
	for level, want := range cases {
		if got := level.String(); got != want {
			t.Errorf("Level(%d).String() = %q", level, got)
		}
	}
}
