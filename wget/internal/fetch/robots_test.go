package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ernesto27/ai-tools/wget/internal/logging"
	"io"
)

func TestParseRobotsSelectsMostSpecificAgent(t *testing.T) {
	body := []byte(`
User-agent: *
Disallow: /private
Allow: /private/ok

User-agent: wget-go
Disallow: /downloads
Crawl-delay: 2
`)
	rules, delay := parseRobots(body, "wget-go/0.1")
	if delay != 2*time.Second {
		t.Fatalf("delay = %s", delay)
	}
	entry := &robotsEntry{rules: rules}
	cases := map[string]bool{
		"/downloads/file.zip": false,
		"/private/secret":     true, // the generic group does not apply
		"/anything":           true,
	}
	for path, want := range cases {
		if got := entry.allowed(path); got != want {
			t.Errorf("allowed(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestParseRobotsWildcardAgent(t *testing.T) {
	body := []byte(`
User-agent: *
Disallow: /private/
Allow: /private/public/
Disallow: /*.cgi$
`)
	rules, delay := parseRobots(body, "wget-go")
	if delay != 0 {
		t.Fatalf("delay = %s", delay)
	}
	entry := &robotsEntry{rules: rules}
	cases := map[string]bool{
		"/private/secret":      false,
		"/private/public/page": true,
		"/cgi-bin/x.cgi":       false,
		"/cgi-bin/x.cgi?query": true,
		"/public":              true,
	}
	for path, want := range cases {
		if got := entry.allowed(path); got != want {
			t.Errorf("allowed(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestParseRobotsIgnoresUnknownLines(t *testing.T) {
	rules, delay := parseRobots([]byte("Sitemap: /sitemap.xml\n# comment\nDisallow: /orphan\n"), "ua")
	if len(rules) != 0 || delay != 0 {
		t.Fatalf("rules = %+v, delay = %s", rules, delay)
	}
}

func TestMatchRobotsPattern(t *testing.T) {
	cases := []struct {
		pattern, path string
		want          bool
	}{
		{"/", "/anything", true},
		{"/foo", "/foobar", true},
		{"/foo$", "/foobar", false},
		{"/foo$", "/foo", true},
		{"/*.php", "/index.php", true},
		{"/*.php", "/index.php?x=1", true},
		{"/*.php$", "/index.php?x=1", false},
		{"", "/anything", false},
	}
	for _, c := range cases {
		if got := matchRobotsPattern(c.pattern, c.path); got != c.want {
			t.Errorf("matchRobotsPattern(%q, %q) = %v", c.pattern, c.path, got)
		}
	}
}

func TestRobotsCacheFetchesRules(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, "User-agent: *\nDisallow: /private\n")
	}))
	defer server.Close()

	opts := fastOptions()
	opts.Logger = logging.New(io.Discard, logging.Quiet)
	client := New(opts)
	defer client.Close()
	cache := NewRobotsCache(client, "wget-go")
	if cache.Allowed(context.Background(), mustURL(t, server.URL+"/private/x")) {
		t.Fatal("/private/x should be disallowed")
	}
	if !cache.Allowed(context.Background(), mustURL(t, server.URL+"/public/x")) {
		t.Fatal("/public/x should be allowed")
	}
	if requests != 1 {
		t.Fatalf("robots.txt fetched %d times, want 1 (cached)", requests)
	}
}

func TestRobotsCacheAllowsWhenUnavailable(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	opts := fastOptions()
	client := New(opts)
	defer client.Close()
	cache := NewRobotsCache(client, "wget-go")
	if !cache.Allowed(context.Background(), mustURL(t, server.URL+"/anything")) {
		t.Fatal("missing robots.txt should allow everything")
	}
}
