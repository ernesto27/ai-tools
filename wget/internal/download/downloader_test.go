package download

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ernesto27/ai-tools/wget/internal/fetch"
	"github.com/ernesto27/ai-tools/wget/internal/logging"
	"github.com/ernesto27/ai-tools/wget/internal/weburl"
)

// newTestDownloader wires a downloader around a temporary directory.
func newTestDownloader(t *testing.T, setup Setup) (*Downloader, *bytes.Buffer, string) {
	t.Helper()
	dir := t.TempDir()
	if setup.DirectoryPrefix == "" {
		setup.DirectoryPrefix = dir
	}
	logBuf := &bytes.Buffer{}
	log := logging.New(logBuf, logging.Verbose)
	client := fetch.New(fetch.Options{
		Tries:          1,
		Timeout:        2 * time.Second,
		ConnectTimeout: time.Second,
		Backoff:        time.Millisecond,
		Logger:         log,
	})
	t.Cleanup(client.Close)
	downloader := New(client, NewSaver(setup), log, Options{Stdout: io.Discard})
	return downloader, logBuf, dir
}

func testURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := weburl.Parse(raw)
	if err != nil {
		t.Fatalf("parse %s: %v", raw, err)
	}
	return u
}

func TestFetchWritesFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, "hello world")
	}))
	defer server.Close()

	downloader, logs, dir := newTestDownloader(t, Setup{})
	result, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/greeting.txt"), FetchOptions{})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	wantPath := filepath.Join(dir, "greeting.txt")
	if result.Path != wantPath {
		t.Fatalf("Path = %q, want %q", result.Path, wantPath)
	}
	content, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "hello world" {
		t.Fatalf("content = %q", content)
	}
	if result.Size != 11 || result.ContentType != "text/plain" {
		t.Fatalf("result = %+v", result)
	}
	if !strings.Contains(logs.String(), "saved [11/11]") {
		t.Fatalf("log = %q", logs.String())
	}
}

func TestFetchUsesStructuredLayoutForRecursiveMirrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "page")
	}))
	defer server.Close()

	downloader, _, dir := newTestDownloader(t, Setup{Recursive: true})
	result, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/docs/page.html"), FetchOptions{})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	want := filepath.Join(dir, "127.0.0.1", "docs", "page.html")
	if result.Path != want {
		t.Fatalf("Path = %q, want %q", result.Path, want)
	}
}

func TestFetchResumesPartialFile(t *testing.T) {
	payload := []byte("0123456789abcdef")
	var sawRange string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRange = r.Header.Get("Range")
		if sawRange == "bytes=8-" {
			w.Header().Set("Content-Range", "bytes 8-15/16")
			w.WriteHeader(http.StatusPartialContent)
			w.Write(payload[8:])
			return
		}
		w.Write(payload)
	}))
	defer server.Close()

	downloader, logs, dir := newTestDownloader(t, Setup{Continue: true})
	path := filepath.Join(dir, "data.bin")
	if err := os.WriteFile(path, payload[:8], 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/data.bin"), FetchOptions{})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if sawRange != "bytes=8-" {
		t.Fatalf("Range = %q", sawRange)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(content, payload) {
		t.Fatalf("content = %q", content)
	}
	if result.Size != int64(len(payload)) {
		t.Fatalf("Size = %d", result.Size)
	}
	if !strings.Contains(logs.String(), "Resuming download") {
		t.Fatalf("log = %q", logs.String())
	}
}

func TestFetchRestartsWhenServerIgnoresRange(t *testing.T) {
	payload := []byte("full content")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(payload)
	}))
	defer server.Close()

	downloader, logs, dir := newTestDownloader(t, Setup{Continue: true})
	path := filepath.Join(dir, "data.txt")
	if err := os.WriteFile(path, []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/data.txt"), FetchOptions{}); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	content, _ := os.ReadFile(path)
	if string(content) != string(payload) {
		t.Fatalf("content = %q", content)
	}
	if !strings.Contains(logs.String(), "does not support continued download") {
		t.Fatalf("log = %q", logs.String())
	}
}

func TestFetchTimestampingSkipsUnchangedFile(t *testing.T) {
	var sawModifiedSince atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-Modified-Since") != "" {
			sawModifiedSince.Store(true)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		io.WriteString(w, "fresh")
	}))
	defer server.Close()

	downloader, logs, dir := newTestDownloader(t, Setup{Timestamping: true})
	path := filepath.Join(dir, "cached.txt")
	if err := os.WriteFile(path, []byte("cached"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/cached.txt"), FetchOptions{})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if !sawModifiedSince.Load() {
		t.Fatal("If-Modified-Since was not sent")
	}
	if !result.NotModified {
		t.Fatalf("result = %+v", result)
	}
	content, _ := os.ReadFile(path)
	if string(content) != "cached" {
		t.Fatalf("file was overwritten: %q", content)
	}
	if !strings.Contains(logs.String(), "not retrieving") {
		t.Fatalf("log = %q", logs.String())
	}
}

func TestFetchNoClobberSkipsExistingFile(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		io.WriteString(w, "fresh")
	}))
	defer server.Close()

	downloader, _, dir := newTestDownloader(t, Setup{NoClobber: true})
	path := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(path, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/keep.txt"), FetchOptions{})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if !result.Skipped {
		t.Fatalf("result = %+v", result)
	}
	if requests.Load() != 0 {
		t.Fatalf("server received %d requests", requests.Load())
	}
}

func TestFetchHonorsContentDisposition(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="report.pdf"`)
		io.WriteString(w, "pdf")
	}))
	defer server.Close()

	downloader, _, dir := newTestDownloader(t, Setup{ContentDisposition: true})
	result, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/download?id=7"), FetchOptions{})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if filepath.Base(result.Path) != "report.pdf" {
		t.Fatalf("Path = %q", result.Path)
	}
	if _, err := os.Stat(filepath.Join(dir, "report.pdf")); err != nil {
		t.Fatal(err)
	}
}

func TestFetchSuffixesCollidingNames(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, r.URL.Path)
	}))
	defer server.Close()

	downloader, _, dir := newTestDownloader(t, Setup{})
	first, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/a/report.txt"), FetchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/b/report.txt"), FetchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if first.Path == second.Path {
		t.Fatalf("paths collide: %q", first.Path)
	}
	if filepath.Base(second.Path) != "report.txt.1" {
		t.Fatalf("second path = %q", second.Path)
	}
	if _, err := os.Stat(filepath.Join(dir, "report.txt.1")); err != nil {
		t.Fatal(err)
	}
}

func TestFetchToStdout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "streamed")
	}))
	defer server.Close()

	setup := Setup{OutputDocument: "-"}
	saverLog := &bytes.Buffer{}
	log := logging.New(saverLog, logging.Verbose)
	client := fetch.New(fetch.Options{Tries: 1, Timeout: time.Second, Logger: log})
	defer client.Close()
	var out bytes.Buffer
	downloader := New(client, NewSaver(setup), log, Options{Stdout: &out})

	result, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/stream"), FetchOptions{})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if out.String() != "streamed" {
		t.Fatalf("stdout = %q", out.String())
	}
	if !result.ToStdout || result.Size != 8 {
		t.Fatalf("result = %+v", result)
	}
}

func TestFetchReturnsHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer server.Close()

	downloader, _, _ := newTestDownloader(t, Setup{})
	_, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/broken"), FetchOptions{})
	if err == nil {
		t.Fatal("expected an error")
	}
	var httpErr *fetch.HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("err = %v", err)
	}
}

func TestFetchHeadSpider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Errorf("method = %s, want HEAD", r.Method)
		}
	}))
	defer server.Close()

	downloader, _, dir := newTestDownloader(t, Setup{})
	result, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/exists"), FetchOptions{Head: true})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if result.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", result.StatusCode)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("spider wrote files: %v", entries)
	}
}

func TestFetchKeepsParsedBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "<html>body</html>")
	}))
	defer server.Close()

	downloader, _, _ := newTestDownloader(t, Setup{})
	result, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/index.html"), FetchOptions{KeepBody: true})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if string(result.Body) != "<html>body</html>" {
		t.Fatalf("Body = %q", result.Body)
	}
}

func TestFetchSkipsBodyCaptureForBinary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		io.WriteString(w, "png")
	}))
	defer server.Close()

	downloader, _, _ := newTestDownloader(t, Setup{})
	result, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/logo.png"), FetchOptions{KeepBody: true})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(result.Body) != 0 {
		t.Fatalf("Body should be empty for binaries, got %q", result.Body)
	}
}

func TestSaverCandidateAppliesPrefixAndContentDisposition(t *testing.T) {
	saver := NewSaver(Setup{DirectoryPrefix: "out"})
	if got := saver.Candidate(testURL(t, "https://example.com/dir/file.txt"), ""); got != filepath.Join("out", "file.txt") {
		t.Fatalf("Candidate = %q", got)
	}
	if got := saver.Candidate(testURL(t, "https://example.com/dir/file.txt"), "renamed.bin"); got != filepath.Join("out", "renamed.bin") {
		t.Fatalf("Candidate = %q", got)
	}
	if got := saver.Candidate(testURL(t, "https://example.com/dir/file.txt"), "../../etc/passwd"); got != filepath.Join("out", "passwd") {
		t.Fatalf("path traversal not contained: %q", got)
	}
}

func TestSaverReserveIsUnique(t *testing.T) {
	saver := NewSaver(Setup{})
	first := saver.Reserve("file.txt")
	second := saver.Reserve("file.txt")
	if first != "file.txt" || second != "file.txt.1" {
		t.Fatalf("reserve = %q, %q", first, second)
	}
}

func TestSaverOutputDocument(t *testing.T) {
	saver := NewSaver(Setup{OutputDocument: "-"})
	if got := saver.Candidate(testURL(t, "https://example.com/x"), ""); got != "-" {
		t.Fatalf("Candidate = %q", got)
	}
}

func TestFileErrorWrapping(t *testing.T) {
	err := error(&FileError{Path: "x", Err: os.ErrPermission})
	if !IsFileError(err) {
		t.Fatal("IsFileError should recognize FileError")
	}
	if !errors.Is(err, os.ErrPermission) {
		t.Fatal("Unwrap should expose the cause")
	}
}

func TestFetchAppendsMultipleURLsToOutputDocument(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, strings.TrimPrefix(r.URL.Path, "/"))
	}))
	defer server.Close()

	dir := t.TempDir()
	target := filepath.Join(dir, "combined.txt")
	downloader, _, _ := newTestDownloader(t, Setup{OutputDocument: target})
	for _, name := range []string{"one", "two"} {
		if _, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/"+name), FetchOptions{}); err != nil {
			t.Fatalf("Fetch(%s): %v", name, err)
		}
	}
	content, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "onetwo" {
		t.Fatalf("content = %q", content)
	}
}

func TestFetchSpiderToStdoutWritesNothing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "should not appear")
	}))
	defer server.Close()

	logBuf := &bytes.Buffer{}
	log := logging.New(logBuf, logging.Verbose)
	client := fetch.New(fetch.Options{Tries: 1, Timeout: time.Second, Logger: log})
	defer client.Close()
	var out bytes.Buffer
	downloader := New(client, NewSaver(Setup{OutputDocument: "-"}), log, Options{Stdout: &out})
	if _, err := downloader.Fetch(context.Background(), testURL(t, server.URL+"/x"), FetchOptions{Head: true}); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q", out.String())
	}
}

func TestSaverOutputDocumentIsNotSuffixed(t *testing.T) {
	saver := NewSaver(Setup{OutputDocument: "all.txt"})
	if first := saver.Reserve("all.txt"); first != "all.txt" {
		t.Fatalf("first = %q", first)
	}
	if second := saver.Reserve("all.txt"); second != "all.txt" {
		t.Fatalf("second = %q", second)
	}
}
