package webpage

import "testing"

func refsByURL(doc Document) map[string]Ref {
	out := map[string]Ref{}
	for _, ref := range doc.Refs {
		out[ref.URL] = ref
	}
	return out
}

func TestScanCollectsPageAndResourceLinks(t *testing.T) {
	body := []byte(`<!doctype html>
<html><head>
	<base href="https://cdn.example.com/root/">
	<link rel="stylesheet" href="site.css">
	<style>body { background: url("bg.png"); }</style>
</head>
<body>
	<a href="page.html">page</a>
	<a href="/absolute.html">absolute</a>
	<a href="#fragment">anchor</a>
	<img src="img/logo.png" srcset="img/logo@2x.png 2x, img/logo@3x.png 3x">
	<video src="clip.mp4" poster="poster.jpg"></video>
	<div style="background-image: url('inline.png')"></div>
	<script>var fake = '<a href="nope.html">';</script>
</body></html>`)
	doc := Scan(body)
	if doc.Base != "https://cdn.example.com/root/" {
		t.Fatalf("Base = %q", doc.Base)
	}
	refs := refsByURL(doc)

	page, ok := refs["page.html"]
	if !ok || !page.Follow || page.Tag != "a" {
		t.Fatalf("page link not found or wrong: %+v", page)
	}
	if _, ok := refs["site.css"]; !ok {
		t.Fatal("stylesheet link missing")
	}
	for _, want := range []string{"bg.png", "img/logo.png", "img/logo@2x.png", "img/logo@3x.png", "clip.mp4", "poster.jpg", "inline.png"} {
		if _, ok := refs[want]; !ok {
			t.Errorf("resource %q missing from %v", want, refs)
		}
	}
	if _, ok := refs["nope.html"]; ok {
		t.Error("script body must not be scanned for links")
	}
	if len(doc.Styles) != 1 {
		t.Fatalf("Styles = %+v", doc.Styles)
	}
}

func TestScanRecordsValueOffsets(t *testing.T) {
	body := []byte(`<a href="hello.html">x</a>`)
	doc := Scan(body)
	if len(doc.Refs) != 1 {
		t.Fatalf("refs = %+v", doc.Refs)
	}
	ref := doc.Refs[0]
	if got := string(body[ref.Start:ref.End]); got != "hello.html" {
		t.Fatalf("offsets select %q", got)
	}
}

func TestScanHandlesQuotedAndUnquotedAttributes(t *testing.T) {
	body := []byte(`<img src=one.png><img src='two.png'><img src="three.png">`)
	refs := refsByURL(Scan(body))
	for _, want := range []string{"one.png", "two.png", "three.png"} {
		if _, ok := refs[want]; !ok {
			t.Errorf("missing %q in %v", want, refs)
		}
	}
}

func TestScanDecodesEntities(t *testing.T) {
	refs := refsByURL(Scan([]byte(`<a href="page.html?a=1&amp;b=2">x</a>`)))
	if _, ok := refs["page.html?a=1&b=2"]; !ok {
		t.Fatalf("entities not decoded: %v", refs)
	}
}

func TestScanIgnoresCommentsAndMalformedTags(t *testing.T) {
	body := []byte(`<!-- <a href="hidden.html"> --><a href="shown.html">x</a>< notatag ><a href=`)
	refs := refsByURL(Scan(body))
	if _, ok := refs["hidden.html"]; ok {
		t.Error("comment content must be ignored")
	}
	if _, ok := refs["shown.html"]; !ok {
		t.Error("visible link missing")
	}
}

func TestScanStopsAtEndOfDocument(t *testing.T) {
	body := []byte(`<html><a href="one.html">x</a><a href="two.html`)
	refs := refsByURL(Scan(body))
	if _, ok := refs["one.html"]; !ok {
		t.Fatal("first link missing")
	}
	if _, ok := refs["two.html"]; ok {
		t.Fatal("unterminated attribute should not produce a link")
	}
}

func TestStylesheetRefs(t *testing.T) {
	css := []byte(`@import "base.css";
body { background: url(../img/bg.png) no-repeat; }
.b { background-image: URL( "quoted.gif" ); }`)
	refs := StylesheetRefs(css)
	got := map[string]bool{}
	for _, ref := range refs {
		got[ref.URL] = true
		if string(css[ref.Start:ref.End]) != ref.URL {
			t.Errorf("offsets for %q select %q", ref.URL, css[ref.Start:ref.End])
		}
	}
	for _, want := range []string{"base.css", "../img/bg.png", "quoted.gif"} {
		if !got[want] {
			t.Errorf("missing %q in %v", want, got)
		}
	}
}

func TestKindOf(t *testing.T) {
	cases := map[string]ContentKind{
		"text/html":                KindHTML,
		"text/html; charset=utf-8": KindHTML,
		"application/xhtml+xml":    KindHTML,
		"text/css":                 KindCSS,
		"image/png":                KindOther,
		"":                         KindOther,
	}
	for contentType, want := range cases {
		if got := KindOf(contentType); got != want {
			t.Errorf("KindOf(%q) = %v, want %v", contentType, got, want)
		}
	}
}
