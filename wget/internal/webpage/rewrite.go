package webpage

import (
	"net/url"
	"path/filepath"
	"sort"
	"strings"
)

// Lookup maps an absolute URL to the local file it was saved as. It reports
// false when the URL was not downloaded, in which case the original reference
// is kept untouched.
type Lookup func(rawURL string) (localPath string, ok bool)

// RewriteHTML replaces every reference that was downloaded with a relative path
// from docPath, so the saved page can be browsed offline.
func RewriteHTML(body []byte, docPath string, pageURL *url.URL, lookup Lookup) []byte {
	if pageURL == nil || lookup == nil || docPath == "" {
		return body
	}
	doc := Scan(body)
	base := pageURL
	if doc.Base != "" {
		if resolved, err := pageURL.Parse(doc.Base); err == nil && resolved != nil && resolved.Host != "" {
			base = resolved
		}
	}
	var edits []edit
	if doc.Base != "" && doc.BaseStart >= 0 && doc.BaseStart < doc.BaseEnd && doc.BaseEnd <= len(body) {
		// Keep relative references local once the page is browsed from disk.
		edits = append(edits, edit{start: doc.BaseStart, end: doc.BaseEnd, text: "."})
	}
	for _, ref := range doc.Refs {
		edits = appendLookupEdit(edits, body, base, docPath, ref.Start, ref.End, ref.URL, lookup)
	}
	return applyEdits(body, edits)
}

// RewriteCSS replaces url() and @import references in a stylesheet.
func RewriteCSS(body []byte, cssPath string, cssURL *url.URL, lookup Lookup) []byte {
	if cssURL == nil || lookup == nil || cssPath == "" {
		return body
	}
	var edits []edit
	for _, ref := range cssRefs(body) {
		edits = appendLookupEdit(edits, body, cssURL, cssPath, ref.Start, ref.End, ref.URL, lookup)
	}
	return applyEdits(body, edits)
}

// Rewrite decides between HTML and CSS based on the media type.
func Rewrite(body []byte, contentType, localPath string, pageURL *url.URL, lookup Lookup) []byte {
	switch KindOf(contentType) {
	case KindHTML:
		return RewriteHTML(body, localPath, pageURL, lookup)
	case KindCSS:
		return RewriteCSS(body, localPath, pageURL, lookup)
	default:
		return body
	}
}

// ContentKind classifies a media type into the document kinds the crawler
// recurses into.
type ContentKind int

const (
	// KindOther is any non-markup document.
	KindOther ContentKind = iota
	// KindHTML is an HTML document.
	KindHTML
	// KindCSS is a stylesheet.
	KindCSS
)

// KindOf classifies a Content-Type header value. The crawler uses it to
// decide whether a response is parsed for more links.
func KindOf(contentType string) ContentKind {
	contentType = strings.ToLower(contentType)
	if i := strings.IndexByte(contentType, ';'); i >= 0 {
		contentType = strings.TrimSpace(contentType[:i])
	}
	switch {
	case contentType == "text/html" || contentType == "application/xhtml+xml" || contentType == "application/xml" || contentType == "text/xml":
		return KindHTML
	case contentType == "text/css":
		return KindCSS
	}
	return KindOther
}

// edit is one replacement in the output document.
type edit struct {
	start int
	end   int
	text  string
}

// appendLookupEdit records a relative-path replacement when the reference was
// downloaded and differs from the original text.
func appendLookupEdit(edits []edit, body []byte, base *url.URL, docPath string, start, end int, raw string, lookup Lookup) []edit {
	if start < 0 || end > len(body) || start >= end {
		return edits
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return edits
	}
	resolved, ok := resolveForRewrite(base, raw)
	if !ok {
		return edits
	}
	local, ok := lookup(resolved.String())
	if !ok || local == "" || local == "-" {
		return edits
	}
	rel, err := filepath.Rel(filepath.Dir(docPath), local)
	if err != nil {
		return edits
	}
	rel = filepath.ToSlash(rel)
	if rel == "" {
		return edits
	}
	if string(body[start:end]) == rel {
		return edits
	}
	return append(edits, edit{start: start, end: end, text: rel})
}

// resolveForRewrite resolves a reference, tolerating protocol-relative URLs.
func resolveForRewrite(base *url.URL, raw string) (*url.URL, bool) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, false
	}
	if parsed.Scheme != "" && parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, false
	}
	resolved := base.ResolveReference(parsed)
	resolved.Fragment = ""
	if resolved.Host == "" {
		return nil, false
	}
	return resolved, true
}

// applyEdits rebuilds body with the replacements applied in document order.
// Overlapping edits are skipped because the first one already rewrote that
// range.
func applyEdits(body []byte, edits []edit) []byte {
	if len(edits) == 0 {
		return body
	}
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	out := make([]byte, 0, len(body))
	last := 0
	for _, e := range edits {
		if e.start < last || e.end > len(body) || e.start > e.end {
			continue
		}
		out = append(out, body[last:e.start]...)
		out = append(out, e.text...)
		last = e.end
	}
	out = append(out, body[last:]...)
	return out
}
