package cli

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ernesto27/ai-tools/wget/internal/download"
	"github.com/ernesto27/ai-tools/wget/internal/fetch"
)

func runParsed(t *testing.T, args []string) (int, string, string) {
	t.Helper()
	opts, err := Parse(args)
	if err != nil {
		t.Fatalf("Parse(%v): %v", args, err)
	}
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), opts, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRunDownloadsFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "downloaded content")
	}))
	defer server.Close()

	dir := t.TempDir()
	code, _, stderr := runParsed(t, []string{"-t", "1", "-P", dir, server.URL + "/file.txt"})
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	content, err := os.ReadFile(filepath.Join(dir, "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "downloaded content" {
		t.Fatalf("content = %q", content)
	}
	if !strings.Contains(stderr, "saved") {
		t.Fatalf("stderr = %s", stderr)
	}
}

func TestRunOutputDocumentToStdout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "stream")
	}))
	defer server.Close()

	code, stdout, stderr := runParsed(t, []string{"-q", "-t", "1", "-O", "-", server.URL + "/x"})
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	if stdout != "stream" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestRunRecursiveMirror(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, `<html><body><a href="/page.html">page</a><img src="/logo.png"></body></html>`)
		case "/page.html":
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, `<html><body>page</body></html>`)
		case "/logo.png":
			w.Header().Set("Content-Type", "image/png")
			io.WriteString(w, "png")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	code, _, stderr := runParsed(t, []string{"-r", "-l", "2", "-p", "-t", "1", "-P", dir, server.URL + "/"})
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	for _, rel := range []string{"index.html", "page.html", "logo.png"} {
		if _, err := os.Stat(filepath.Join(dir, "127.0.0.1", rel)); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
	if !strings.Contains(stderr, "FINISHED") {
		t.Fatalf("missing summary: %s", stderr)
	}
}

func TestRunReportsServerErrorExitCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer server.Close()

	code, _, stderr := runParsed(t, []string{"-t", "1", server.URL + "/fail"})
	if code != ExitServerError {
		t.Fatalf("exit = %d, want %d (stderr: %s)", code, ExitServerError, stderr)
	}
}

func TestRunReportsClientErrorExitCode(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	code, _, _ := runParsed(t, []string{"-t", "1", server.URL + "/missing"})
	if code != ExitGeneric {
		t.Fatalf("exit = %d, want %d", code, ExitGeneric)
	}
}

func TestRunDirectoryPrefixFailure(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, _ := runParsed(t, []string{"-P", file, "http://127.0.0.1:1/"})
	if code != ExitFileIO {
		t.Fatalf("exit = %d, want %d", code, ExitFileIO)
	}
}

func TestRunQuietSuppressesOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "x")
	}))
	defer server.Close()

	code, stdout, stderr := runParsed(t, []string{"-q", "-t", "1", "-P", t.TempDir(), server.URL + "/q"})
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	if stdout != "" || stderr != "" {
		t.Fatalf("quiet produced output: stdout=%q stderr=%q", stdout, stderr)
	}
}

func TestRunHelpAndVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run(context.Background(), &Options{Help: true}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("help exit = %d", code)
	}
	if !strings.Contains(stdout.String(), "Usage: wget") || !strings.Contains(stdout.String(), "--page-requisites") {
		t.Fatalf("help = %s", stdout.String())
	}

	stdout.Reset()
	if code := Run(context.Background(), &Options{Version: true}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("version exit = %d", code)
	}
	if !strings.Contains(stdout.String(), Version) {
		t.Fatalf("version = %s", stdout.String())
	}
}

func TestRunNoClobberIntegration(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		io.WriteString(w, "new")
	}))
	defer server.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, _ := runParsed(t, []string{"-nc", "-t", "1", "-P", dir, server.URL + "/keep.txt"})
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	content, _ := os.ReadFile(path)
	if string(content) != "old" {
		t.Fatalf("file overwritten: %q", content)
	}
	if requests != 0 {
		t.Fatalf("server received %d requests", requests)
	}
}

func TestRunTimestamping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-Modified-Since") != "" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		io.WriteString(w, "fresh")
	}))
	defer server.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "cached.txt")
	if err := os.WriteFile(path, []byte("cached"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Ensure the local copy looks old enough to compare.
	old := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := runParsed(t, []string{"-N", "-t", "1", "-P", dir, server.URL + "/cached.txt"})
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	content, _ := os.ReadFile(path)
	if string(content) != "cached" {
		t.Fatalf("file was replaced: %q", content)
	}
}

func TestFailureExitCode(t *testing.T) {
	serverError := &fetch.HTTPError{StatusCode: http.StatusServiceUnavailable, Status: "503 Service Unavailable"}
	if code := failureExitCode([]error{serverError}); code != ExitServerError {
		t.Fatalf("server error code = %d", code)
	}
	if code := failureExitCode([]error{&download.FileError{Path: "x", Err: os.ErrPermission}}); code != ExitFileIO {
		t.Fatalf("file error code = %d", code)
	}
	if code := failureExitCode([]error{&tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}}); code != ExitSSL {
		t.Fatalf("tls error code = %d", code)
	}
	if code := failureExitCode([]error{io.ErrUnexpectedEOF}); code != ExitNetwork {
		t.Fatalf("network error code = %d", code)
	}
	if code := failureExitCode(nil); code != ExitGeneric {
		t.Fatalf("empty code = %d", code)
	}
}
