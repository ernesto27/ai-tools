package fetch

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ernesto27/ai-tools/wget/internal/logging"
)

func fastOptions() Options {
	return Options{Tries: 3, Backoff: time.Millisecond, Timeout: 2 * time.Second, ConnectTimeout: time.Second}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestDoRetriesServerErrors(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) < 3 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		io.WriteString(w, "recovered")
	}))
	defer server.Close()

	client := New(fastOptions())
	defer client.Close()
	resp, err := client.Do(context.Background(), Request{URL: mustURL(t, server.URL)})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "recovered" {
		t.Fatalf("body = %q", body)
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("attempts = %d, want 3", got)
	}
}

func TestDoDoesNotRetryClientErrors(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		http.NotFound(w, r)
	}))
	defer server.Close()

	client := New(fastOptions())
	defer client.Close()
	resp, err := client.Do(context.Background(), Request{URL: mustURL(t, server.URL)})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("attempts = %d, want 1", got)
	}
}

func TestDoReturnsLastResponseWhenRetriesRunOut(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		http.Error(w, "still broken", http.StatusBadGateway)
	}))
	defer server.Close()

	opts := fastOptions()
	opts.Tries = 2
	client := New(opts)
	defer client.Close()
	resp, err := client.Do(context.Background(), Request{URL: mustURL(t, server.URL)})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("attempts = %d, want 2", got)
	}
}

func TestDoFollowsRedirectsAndReportsFinalURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "/final", http.StatusFound)
		case "/final":
			io.WriteString(w, "done")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := New(fastOptions())
	defer client.Close()
	resp, err := client.Do(context.Background(), Request{URL: mustURL(t, server.URL+"/start")})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Close()
	if !strings.HasSuffix(resp.URL.Path, "/final") {
		t.Fatalf("final URL = %s", resp.URL)
	}
}

func TestDoStopsAfterMaxRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	}))
	defer server.Close()

	opts := fastOptions()
	opts.MaxRedirects = 2
	opts.Tries = 1
	client := New(opts)
	defer client.Close()
	if resp, err := client.Do(context.Background(), Request{URL: mustURL(t, server.URL)}); err == nil {
		resp.Close()
		t.Fatal("expected a redirect error")
	}
}

func TestDoSendsUserAgentAndHeaders(t *testing.T) {
	var gotUA, gotHeader string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotHeader = r.Header.Get("X-Custom")
	}))
	defer server.Close()

	opts := fastOptions()
	opts.UserAgent = "wget-test/1.0"
	opts.Headers = http.Header{"X-Custom": []string{"yes"}}
	client := New(opts)
	defer client.Close()
	resp, err := client.Do(context.Background(), Request{URL: mustURL(t, server.URL)})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	resp.Close()
	if gotUA != "wget-test/1.0" {
		t.Fatalf("User-Agent = %q", gotUA)
	}
	if gotHeader != "yes" {
		t.Fatalf("X-Custom = %q", gotHeader)
	}
}

func TestDoSendsRequestSpecificHeaders(t *testing.T) {
	var rangeHeader string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rangeHeader = r.Header.Get("Range")
	}))
	defer server.Close()

	client := New(fastOptions())
	defer client.Close()
	header := http.Header{"Range": []string{"bytes=10-"}}
	resp, err := client.Do(context.Background(), Request{URL: mustURL(t, server.URL), Headers: header})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	resp.Close()
	if rangeHeader != "bytes=10-" {
		t.Fatalf("Range = %q", rangeHeader)
	}
}

func TestServerResponseIsLogged(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Server", "test")
		io.WriteString(w, "ok")
	}))
	defer server.Close()

	var buf bytes.Buffer
	opts := fastOptions()
	opts.ServerResponse = true
	opts.Logger = logging.New(&buf, logging.Info)
	client := New(opts)
	defer client.Close()
	resp, err := client.Do(context.Background(), Request{URL: mustURL(t, server.URL)})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	resp.Close()
	out := buf.String()
	if !strings.Contains(out, "200 OK") || !strings.Contains(out, "X-Server: test") {
		t.Fatalf("log = %q", out)
	}
}

func TestRetryableStatus(t *testing.T) {
	cases := map[int]bool{
		200: false,
		404: false,
		408: true,
		429: true,
		500: true,
		503: true,
	}
	for status, want := range cases {
		if got := retryableStatus(status); got != want {
			t.Errorf("retryableStatus(%d) = %v", status, got)
		}
	}
}

func TestContentDispositionFilename(t *testing.T) {
	cases := map[string]string{
		`attachment; filename="report.pdf"`:           "report.pdf",
		`inline; filename=plain.txt`:                  "plain.txt",
		`attachment; filename*=UTF-8''na%C3%AFve.txt`: "naïve.txt",
		``:                                      "",
		`attachment`:                            "",
		`attachment; filename="with;semis.txt"`: "with;semis.txt",
	}
	for header, want := range cases {
		if got := ContentDispositionFilename(header); got != want {
			t.Errorf("ContentDispositionFilename(%q) = %q, want %q", header, got, want)
		}
	}
}
