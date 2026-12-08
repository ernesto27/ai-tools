package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseDefaults(t *testing.T) {
	opts, err := Parse([]string{"example.com/file.txt"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if opts.Tries != 20 || opts.Timeout != 900*time.Second || opts.MaxRedirects != 20 {
		t.Fatalf("unexpected defaults: %+v", opts)
	}
	if len(opts.URLs) != 1 || opts.URLs[0] != "http://example.com/file.txt" {
		t.Fatalf("URLs = %v", opts.URLs)
	}
	if opts.Recursive || opts.PageRequisites {
		t.Fatalf("recursion should be off by default")
	}
}

func TestParseShortFlagsAndBundles(t *testing.T) {
	opts, err := Parse([]string{"-rnpk", "-l", "2", "-P", "out", "-A", "html,css", "-t", "3", "--header", "X-Test: 1", "https://example.com/"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !opts.Recursive || !opts.NoParent || !opts.ConvertLinks {
		t.Fatalf("bundle not applied: %+v", opts)
	}
	if opts.Level != 2 {
		t.Fatalf("Level = %d, want 2", opts.Level)
	}
	if opts.DirectoryPrefix != "out" {
		t.Fatalf("DirectoryPrefix = %q", opts.DirectoryPrefix)
	}
	if got := opts.Accept; len(got) != 2 || got[0] != "html" || got[1] != "css" {
		t.Fatalf("Accept = %v", got)
	}
	if opts.Tries != 3 {
		t.Fatalf("Tries = %d", opts.Tries)
	}
	if opts.Headers.Get("X-Test") != "1" {
		t.Fatalf("Headers = %v", opts.Headers)
	}
}

func TestParseLongValuesAndMirror(t *testing.T) {
	opts, err := Parse([]string{"--mirror", "--limit-rate=100k", "--output-document=-", "example.com"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !opts.Recursive || !opts.Timestamping || opts.Level != -1 {
		t.Fatalf("mirror flags = %+v", opts)
	}
	if opts.LimitRate != 100*1024 {
		t.Fatalf("LimitRate = %d", opts.LimitRate)
	}
	if opts.OutputDocument != "-" {
		t.Fatalf("OutputDocument = %q", opts.OutputDocument)
	}
}

func TestParseLevelZeroIsUnlimited(t *testing.T) {
	opts, err := Parse([]string{"-r", "-l", "0", "example.com"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if opts.Level != -1 {
		t.Fatalf("Level = %d, want -1", opts.Level)
	}
}

func TestParseTriesZeroIsUnlimited(t *testing.T) {
	opts, err := Parse([]string{"-t", "0", "example.com"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if opts.Tries != -1 {
		t.Fatalf("Tries = %d, want -1", opts.Tries)
	}
}

func TestParseTerminator(t *testing.T) {
	opts, err := Parse([]string{"-q", "--", "-not-a-flag"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(opts.URLs) != 1 || opts.URLs[0] != "http://-not-a-flag/" {
		t.Fatalf("URLs = %v", opts.URLs)
	}
}

func TestParseInputFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "urls.txt")
	content := "# comment\n\nexample.com/one\nhttps://example.com/two\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	opts, err := Parse([]string{"-i", path, "-P", dir})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(opts.URLs) != 2 {
		t.Fatalf("URLs = %v", opts.URLs)
	}
	if opts.URLs[0] != "http://example.com/one" || opts.URLs[1] != "https://example.com/two" {
		t.Fatalf("URLs = %v", opts.URLs)
	}
}

func TestParseErrors(t *testing.T) {
	cases := [][]string{
		{"--bogus", "example.com"},
		{"-Z", "example.com"},
		{"--tries", "x", "example.com"},
		{"--limit-rate", "fast", "example.com"},
		{"--header", "invalid", "example.com"},
		{"--quiet=1", "example.com"},
	}
	for _, args := range cases {
		if _, err := Parse(args); err == nil {
			t.Errorf("Parse(%v) succeeded, want error", args)
		}
	}
}

func TestParseMissingURL(t *testing.T) {
	if _, err := Parse(nil); err == nil {
		t.Fatal("expected an error for missing URL")
	}
}

func TestParseHelpAndVersionSkipValidation(t *testing.T) {
	if opts, err := Parse([]string{"--help"}); err != nil || !opts.Help {
		t.Fatalf("help: %v %v", opts, err)
	}
	if opts, err := Parse([]string{"-V"}); err != nil || !opts.Version {
		t.Fatalf("version: %v %v", opts, err)
	}
}

func TestParseOutputDocumentDoesNotConflictWithContinue(t *testing.T) {
	opts, err := Parse([]string{"-c", "-O", "file.bin", "example.com/file.bin"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !opts.Continue || opts.OutputDocument != "file.bin" {
		t.Fatalf("opts = %+v", opts)
	}
}
