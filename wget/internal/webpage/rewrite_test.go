package webpage

import (
	"net/url"
	"testing"
)

func lookupFrom(t *testing.T, mapping map[string]string) Lookup {
	t.Helper()
	return func(raw string) (string, bool) {
		path, ok := mapping[raw]
		return path, ok
	}
}

func TestRewriteHTMLUsesRelativeLocalPaths(t *testing.T) {
	pageURL, err := url.Parse("https://example.com/docs/guide.html")
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`<a href="intro.html">intro</a><img src="/img/logo.png"><a href="untouched.html">x</a>`)
	lookup := lookupFrom(t, map[string]string{
		"https://example.com/docs/intro.html": "mirror/example.com/docs/intro.html",
		"https://example.com/img/logo.png":    "mirror/example.com/img/logo.png",
	})
	got := string(RewriteHTML(body, "mirror/example.com/docs/guide.html", pageURL, lookup))
	want := `<a href="intro.html">intro</a><img src="../img/logo.png"><a href="untouched.html">x</a>`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestRewriteHTMLHonorsBaseTag(t *testing.T) {
	pageURL, _ := url.Parse("https://example.com/pages/index.html")
	body := []byte(`<base href="https://cdn.example.com/assets/"><img src="pic.png">`)
	lookup := lookupFrom(t, map[string]string{
		"https://cdn.example.com/assets/pic.png": "site/cdn.example.com/assets/pic.png",
	})
	got := string(RewriteHTML(body, "site/example.com/pages/index.html", pageURL, lookup))
	if got != `<base href="."><img src="../../cdn.example.com/assets/pic.png">` {
		t.Fatalf("got %s", got)
	}
}

func TestRewriteHTMLRewritesInlineStyles(t *testing.T) {
	pageURL, _ := url.Parse("https://example.com/index.html")
	body := []byte(`<div style="background: url(bg.png)"></div>`)
	lookup := lookupFrom(t, map[string]string{"https://example.com/bg.png": "example.com/bg.png"})
	got := string(RewriteHTML(body, "example.com/index.html", pageURL, lookup))
	if got != `<div style="background: url(bg.png)"></div>` {
		// Same directory, so the relative path is unchanged.
		t.Fatalf("got %s", got)
	}
	lookup = lookupFrom(t, map[string]string{"https://example.com/bg.png": "example.com/images/bg.png"})
	got = string(RewriteHTML(body, "example.com/index.html", pageURL, lookup))
	if got != `<div style="background: url(images/bg.png)"></div>` {
		t.Fatalf("got %s", got)
	}
}

func TestRewriteHTMLRewritesSrcset(t *testing.T) {
	pageURL, _ := url.Parse("https://example.com/a/index.html")
	body := []byte(`<img srcset="one.png 1x, two.png 2x" src="one.png">`)
	lookup := lookupFrom(t, map[string]string{
		"https://example.com/a/one.png": "site/example.com/a/one.png",
		"https://example.com/a/two.png": "site/example.com/a/two.png",
	})
	got := string(RewriteHTML(body, "site/example.com/a/index.html", pageURL, lookup))
	if got != `<img srcset="one.png 1x, two.png 2x" src="one.png">` {
		t.Fatalf("got %s", got)
	}
}

func TestRewriteHTMLKeepsMissingReferences(t *testing.T) {
	pageURL, _ := url.Parse("https://example.com/index.html")
	body := []byte(`<a href="missing.html">x</a>`)
	got := string(RewriteHTML(body, "example.com/index.html", pageURL, lookupFrom(t, nil)))
	if got != string(body) {
		t.Fatalf("got %s", got)
	}
}

func TestRewriteCSS(t *testing.T) {
	cssURL, _ := url.Parse("https://example.com/css/site.css")
	body := []byte(`body{background:url(../img/bg.png)} @import "extra.css";`)
	lookup := lookupFrom(t, map[string]string{
		"https://example.com/img/bg.png":    "site/example.com/img/bg.png",
		"https://example.com/css/extra.css": "site/example.com/css/extra.css",
	})
	got := string(RewriteCSS(body, "site/example.com/css/site.css", cssURL, lookup))
	want := `body{background:url(../img/bg.png)} @import "extra.css";`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestRewriteCSSMovesDirectories(t *testing.T) {
	cssURL, _ := url.Parse("https://example.com/assets/site.css")
	body := []byte(`.a{background:url(logo.png)}`)
	lookup := lookupFrom(t, map[string]string{"https://example.com/assets/logo.png": "site/example.com/images/logo.png"})
	got := string(RewriteCSS(body, "site/example.com/assets/site.css", cssURL, lookup))
	if got != `.a{background:url(../images/logo.png)}` {
		t.Fatalf("got %s", got)
	}
}

func TestRewriteDispatchesByContentType(t *testing.T) {
	pageURL, _ := url.Parse("https://example.com/dir/index.html")
	body := []byte(`<a href="next.html">next</a>`)
	lookup := lookupFrom(t, map[string]string{"https://example.com/dir/next.html": "site/example.com/dir/next.html"})
	if got := string(Rewrite(body, "text/html", "site/example.com/dir/index.html", pageURL, lookup)); got != string(body) {
		t.Fatalf("html got %s", got)
	}
	if got := string(Rewrite(body, "image/png", "site/example.com/dir/index.html", pageURL, lookup)); got != string(body) {
		t.Fatalf("png got %s", got)
	}
}
