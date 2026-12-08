package weburl

import (
	"net/url"
	"testing"
)

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse(%q): %v", raw, err)
	}
	return u
}

func TestParseAddsSchemeAndNormalizes(t *testing.T) {
	u := mustParse(t, "Example.COM:80/a/../b/./c?x=1#frag")
	if got := u.String(); got != "http://example.com/b/c?x=1" {
		t.Fatalf("got %q", got)
	}
}

func TestParseKeepsNonDefaultPort(t *testing.T) {
	u := mustParse(t, "https://example.com:8443/x")
	if u.Port() != "8443" {
		t.Fatalf("port = %q", u.Port())
	}
}

func TestParseRejectsUnsupportedSchemes(t *testing.T) {
	for _, raw := range []string{"ftp://example.com/file", "mailto:a@b.c", ""} {
		if _, err := Parse(raw); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", raw)
		}
	}
}

func TestLocalPathPlainDownload(t *testing.T) {
	u := mustParse(t, "https://example.com/dir/archive.tar.gz?token=1")
	if got := LocalPath(u, false, false); got != "archive.tar.gz" {
		t.Fatalf("got %q", got)
	}
}

func TestLocalPathStructured(t *testing.T) {
	u := mustParse(t, "https://example.com/docs/guide/intro.html")
	if got := LocalPath(u, true, false); got != "example.com/docs/guide/intro.html" {
		t.Fatalf("got %q", got)
	}
}

func TestLocalPathDirectoryBecomesIndex(t *testing.T) {
	u := mustParse(t, "https://example.com/docs/")
	if got := LocalPath(u, true, false); got != "example.com/docs/index.html" {
		t.Fatalf("got %q", got)
	}
}

func TestLocalPathNoDirectories(t *testing.T) {
	u := mustParse(t, "https://example.com/a/b/c.txt")
	if got := LocalPath(u, true, true); got != "c.txt" {
		t.Fatalf("got %q", got)
	}
}

func TestLocalPathPercentDecodes(t *testing.T) {
	u := mustParse(t, "https://example.com/a%20b.txt")
	if got := LocalPath(u, false, false); got != "a b.txt" {
		t.Fatalf("got %q", got)
	}
}

func TestWithinParent(t *testing.T) {
	seed := mustParse(t, "https://example.com/docs/index.html")
	cases := map[string]bool{
		"https://example.com/docs/page.html":  true,
		"https://example.com/docs/sub/x.html": true,
		"https://example.com/other/page.html": false,
		"https://example.org/docs/page.html":  false,
		"https://example.com/docs":            true,
	}
	for raw, want := range cases {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := WithinParent(u, seed); got != want {
			t.Errorf("WithinParent(%s) = %v, want %v", raw, got, want)
		}
	}
}

func TestWithinParentAtRootAllowsEverything(t *testing.T) {
	seed := mustParse(t, "https://example.com/")
	u := mustParse(t, "https://example.com/any/deep/path")
	if !WithinParent(u, seed) {
		t.Fatal("root seed should allow all paths")
	}
}

func TestMatchList(t *testing.T) {
	u := mustParse(t, "https://example.com/files/report.pdf")
	raw := u.String()
	if !MatchList(raw, u, []string{".pdf"}) {
		t.Fatal("suffix should match")
	}
	if MatchList(raw, u, []string{".html"}) {
		t.Fatal("non-matching suffix matched")
	}
	if !MatchList(raw, u, []string{"*.pdf"}) {
		t.Fatal("glob should match")
	}
	if !MatchList(raw, u, []string{"report.*"}) {
		t.Fatal("glob on base name should match")
	}
}

func TestResolve(t *testing.T) {
	base := mustParse(t, "https://example.com/docs/page.html")
	target, ok := Resolve(base, "../img/logo.png")
	if !ok {
		t.Fatal("resolve failed")
	}
	if got := target.String(); got != "https://example.com/img/logo.png" {
		t.Fatalf("got %q", got)
	}
	for _, ref := range []string{"mailto:x@y.z", "javascript:void(0)", "#anchor", ""} {
		if _, ok := Resolve(base, ref); ok {
			t.Errorf("Resolve(%q) should be rejected", ref)
		}
	}
}

func TestHostMatches(t *testing.T) {
	cases := []struct {
		host, domain string
		want         bool
	}{
		{"example.com", "example.com", true},
		{"www.example.com", "example.com", true},
		{"badexample.com", "example.com", false},
		{"example.com", ".example.com", true},
	}
	for _, c := range cases {
		if got := HostMatches(c.host, c.domain); got != c.want {
			t.Errorf("HostMatches(%q, %q) = %v", c.host, c.domain, got)
		}
	}
}
