package crawl

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ernesto27/ai-tools/wget/internal/download"
	"github.com/ernesto27/ai-tools/wget/internal/fetch"
	"github.com/ernesto27/ai-tools/wget/internal/logging"
	"github.com/ernesto27/ai-tools/wget/internal/weburl"
)

// site is a small test website that records every request it serves.
type site struct {
	server   *httptest.Server
	mu       sync.Mutex
	requests map[string]int
	broken   bool
}

func newSite(t *testing.T) *site {
	t.Helper()
	return newSiteWith(t, false)
}

func newSiteWith(t *testing.T, broken bool) *site {
	t.Helper()
	s := &site{requests: map[string]int{}, broken: broken}
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "User-agent: *\nDisallow: /private/\n")
	})
	mux.HandleFunc("/index.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		page := `<html><head>
			<link rel="stylesheet" href="/css/site.css">
			<style>.hero{background:url("/img/hero.png")}</style>
		</head><body>
			<a href="/a.html">a</a>
			<a href="/sub/b.html">b</a>
			<a href="/private/secret.html">private</a>
			<a href="http://elsewhere.invalid/">external</a>
			<img src="/img/logo.png">`
		if s.broken {
			page += `<a href="/broken.html">broken</a>`
		}
		page += `</body></html>`
		io.WriteString(w, page)
	})
	mux.HandleFunc("/a.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html><body><a href="/deep/c.html">deep</a><a href="/index.html">up</a></body></html>`)
	})
	mux.HandleFunc("/deep/c.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html><body>deep</body></html>`)
	})
	mux.HandleFunc("/sub/b.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html><body>page b<a href="/index.html">up</a><a href="/sub/d.html">d</a></body></html>`)
	})
	mux.HandleFunc("/sub/d.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html><body>page d</body></html>`)
	})
	mux.HandleFunc("/css/site.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		io.WriteString(w, `body{background:url("../img/bg.png")}`)
	})
	mux.HandleFunc("/img/logo.png", pngHandler)
	mux.HandleFunc("/img/bg.png", pngHandler)
	mux.HandleFunc("/img/hero.png", pngHandler)
	mux.HandleFunc("/broken.html", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "broken", http.StatusInternalServerError)
	})
	mux.HandleFunc("/private/secret.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html><body>secret</body></html>`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests[r.URL.Path]++
		s.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(s.server.Close)
	return s
}

func pngHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Write([]byte{0x89, 'P', 'N', 'G'})
}

func (s *site) count(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests[path]
}

func (s *site) has(path string) bool { return s.count(path) > 0 }

// crawlerFixture builds a crawler writing into a fresh temporary directory.
func crawlerFixture(t *testing.T, opts Options) (*Crawler, *bytes.Buffer, string) {
	t.Helper()
	dir := t.TempDir()
	logs := &bytes.Buffer{}
	log := logging.New(logs, logging.Debug)
	client := fetch.New(fetch.Options{
		Tries:          1,
		Timeout:        5 * time.Second,
		ConnectTimeout: time.Second,
		Backoff:        time.Millisecond,
		Logger:         log,
	})
	t.Cleanup(client.Close)
	saver := download.NewSaver(download.Setup{DirectoryPrefix: dir, Recursive: true})
	downloader := download.New(client, saver, log, download.Options{})
	return New(downloader, client, log, opts), logs, dir
}

func seedURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := weburl.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestCrawlFollowsLinksUpToDepth(t *testing.T) {
	s := newSite(t)
	crawler, _, dir := crawlerFixture(t, Options{Recursive: true, MaxDepth: 2})
	stats, err := crawler.Run(context.Background(), []*url.URL{seedURL(t, s.server.URL+"/index.html")})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stats.Files < 3 {
		t.Fatalf("stats = %+v", stats)
	}
	for _, rel := range []string{"index.html", "a.html", "sub/b.html"} {
		if _, err := os.Stat(filepath.Join(dir, "127.0.0.1", rel)); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
	if s.has("/deep/c.html") {
		t.Error("depth limit was ignored: /deep/c.html was fetched")
	}
	if s.has("/private/secret.html") {
		t.Error("robots.txt was not honored")
	}
	if s.has("/img/logo.png") {
		t.Error("images should not be downloaded without -p")
	}
}

func TestCrawlDepthOneOnlyFetchesSeed(t *testing.T) {
	s := newSite(t)
	crawler, _, _ := crawlerFixture(t, Options{Recursive: true, MaxDepth: 1})
	if _, err := crawler.Run(context.Background(), []*url.URL{seedURL(t, s.server.URL+"/index.html")}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if s.has("/a.html") || s.has("/sub/b.html") {
		t.Fatal("MaxDepth=1 must fetch only the seed")
	}
}

func TestCrawlDownloadsRequisites(t *testing.T) {
	s := newSite(t)
	crawler, _, dir := crawlerFixture(t, Options{PageRequisites: true, MaxDepth: 1})
	_, err := crawler.Run(context.Background(), []*url.URL{seedURL(t, s.server.URL+"/index.html")})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, rel := range []string{"index.html", "img/logo.png", "img/hero.png", "css/site.css", "img/bg.png"} {
		if _, err := os.Stat(filepath.Join(dir, "127.0.0.1", rel)); err != nil {
			t.Errorf("missing requisite %s: %v", rel, err)
		}
	}
	if s.has("/a.html") {
		t.Error("page links must not be followed with -p alone")
	}
}

func TestCrawlNoParentStaysInDirectory(t *testing.T) {
	s := newSite(t)
	crawler, _, dir := crawlerFixture(t, Options{Recursive: true, MaxDepth: 3, NoParent: true})
	if _, err := crawler.Run(context.Background(), []*url.URL{seedURL(t, s.server.URL+"/sub/b.html")}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "127.0.0.1", "sub", "b.html")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "127.0.0.1", "sub", "d.html")); err != nil {
		t.Fatal("child inside the parent directory was not downloaded")
	}
	if _, err := os.Stat(filepath.Join(dir, "127.0.0.1", "index.html")); err == nil {
		t.Fatal("--no-parent should have prevented the parent page")
	}
}

func TestCrawlRejectsByPattern(t *testing.T) {
	s := newSite(t)
	crawler, _, _ := crawlerFixture(t, Options{
		Recursive:      true,
		MaxDepth:       3,
		PageRequisites: true,
		Reject:         []string{".png", "/private/"},
	})
	if _, err := crawler.Run(context.Background(), []*url.URL{seedURL(t, s.server.URL+"/index.html")}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if s.has("/img/logo.png") || s.has("/img/bg.png") || s.has("/img/hero.png") {
		t.Fatal("rejected .png files were fetched")
	}
	if s.has("/private/secret.html") {
		t.Fatal("rejected path was fetched")
	}
}

func TestCrawlAcceptsOnlyMatchingPatterns(t *testing.T) {
	s := newSite(t)
	crawler, _, _ := crawlerFixture(t, Options{
		Recursive:      true,
		MaxDepth:       3,
		PageRequisites: true,
		Accept:         []string{".html"},
	})
	if _, err := crawler.Run(context.Background(), []*url.URL{seedURL(t, s.server.URL+"/index.html")}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if s.has("/css/site.css") {
		t.Fatal("--accept .html should have skipped the stylesheet")
	}
}

func TestCrawlConvertLinksRewritesSavedDocuments(t *testing.T) {
	s := newSite(t)
	crawler, _, dir := crawlerFixture(t, Options{
		Recursive:      true,
		MaxDepth:       2,
		PageRequisites: true,
		ConvertLinks:   true,
	})
	if _, err := crawler.Run(context.Background(), []*url.URL{seedURL(t, s.server.URL+"/index.html")}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	indexPath := filepath.Join(dir, "127.0.0.1", "index.html")
	content, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	page := string(content)
	if !strings.Contains(page, `href="a.html"`) {
		t.Errorf("page link not converted: %s", page)
	}
	if !strings.Contains(page, `src="img/logo.png"`) {
		t.Errorf("image link not converted: %s", page)
	}
	if !strings.Contains(page, `href="css/site.css"`) {
		t.Errorf("stylesheet link not converted: %s", page)
	}

	cssPath := filepath.Join(dir, "127.0.0.1", "css", "site.css")
	css, err := os.ReadFile(cssPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), `url("../img/bg.png")`) {
		t.Errorf("css reference not converted: %s", css)
	}
}

func TestCrawlSpiderChecksWithoutSaving(t *testing.T) {
	s := newSite(t)
	crawler, _, dir := crawlerFixture(t, Options{Spider: true, Recursive: true, MaxDepth: 2})
	stats, _ := crawler.Run(context.Background(), []*url.URL{seedURL(t, s.server.URL+"/index.html")})
	if stats.Files == 0 {
		t.Fatal("spider checked no files")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("spider saved files: %v", entries)
	}
}

func TestCrawlReportsFailuresAndContinues(t *testing.T) {
	s := newSiteWith(t, true)
	crawler, _, dir := crawlerFixture(t, Options{Recursive: true, MaxDepth: 2})
	_, err := crawler.Run(context.Background(), []*url.URL{seedURL(t, s.server.URL+"/index.html")})
	if err == nil {
		t.Fatal("expected an aggregate error for the failing page")
	}
	if len(crawler.Failures()) != 1 {
		t.Fatalf("failures = %v", crawler.Failures())
	}
	if _, statErr := os.Stat(filepath.Join(dir, "127.0.0.1", "a.html")); statErr != nil {
		t.Fatal("crawl stopped after the failing page")
	}
}

func TestCrawlWithoutRecursionFetchesOnlySeed(t *testing.T) {
	s := newSite(t)
	crawler, _, _ := crawlerFixture(t, Options{})
	if _, err := crawler.Run(context.Background(), []*url.URL{seedURL(t, s.server.URL+"/index.html")}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if s.has("/a.html") {
		t.Fatal("non-recursive crawl followed a link")
	}
	if !s.has("/index.html") {
		t.Fatal("seed was not fetched")
	}
}

func TestCrawlHonorsWaitBetweenRetrievals(t *testing.T) {
	s := newSite(t)
	crawler, _, _ := crawlerFixture(t, Options{Recursive: true, MaxDepth: 2, Wait: 20 * time.Millisecond})
	started := time.Now()
	if _, err := crawler.Run(context.Background(), []*url.URL{seedURL(t, s.server.URL+"/index.html")}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if elapsed := time.Since(started); elapsed < 20*time.Millisecond {
		t.Fatalf("wait was not applied: %s", elapsed)
	}
}

func TestCrawlStopsOnCancellation(t *testing.T) {
	s := newSite(t)
	crawler, _, _ := crawlerFixture(t, Options{Recursive: true, MaxDepth: 5})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := crawler.Run(ctx, []*url.URL{seedURL(t, s.server.URL+"/index.html")}); err != nil {
		t.Fatalf("unexpected failure: %v", err)
	}
	if s.has("/a.html") {
		t.Fatal("crawl continued after cancellation")
	}
}

func TestStatsSummary(t *testing.T) {
	stats := Stats{Files: 3, Bytes: 2048, NotModified: 1, Skipped: 2, Failed: 1}
	summary := stats.Summary()
	for _, want := range []string{"3 file(s)", "2.0K downloaded", "1 not modified", "2 skipped", "1 failed"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary %q missing %q", summary, want)
		}
	}
}
