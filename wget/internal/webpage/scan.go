// Package webpage extracts resource references from HTML and CSS documents and
// rewrites them when a mirror is converted for local browsing.
package webpage

import (
	"bytes"
	"sort"
	"strings"
)

// Ref is one resource reference found in an HTML document. Start and End are
// byte offsets of the URL text inside the document, which lets the rewriter
// replace exactly that value.
type Ref struct {
	Tag    string
	Attr   string
	URL    string
	Follow bool
	Start  int
	End    int
}

// Span is a byte range inside the document, used for <style> blocks.
type Span struct {
	Start int
	End   int
}

// Document is the result of scanning an HTML page.
type Document struct {
	Refs      []Ref
	Base      string
	BaseStart int
	BaseEnd   int
	Styles    []Span
}

// pageAttributes are the attributes whose value is a link to another page.
var pageAttributes = map[string]string{
	"a":    "href",
	"area": "href",
}

// resourceAttributes are attributes pointing at embedded resources.
var resourceAttributes = map[string][]string{
	"img":    {"src", "data-src", "data-original", "data-lazy-src"},
	"script": {"src"},
	"iframe": {"src"},
	"frame":  {"src"},
	"embed":  {"src"},
	"source": {"src"},
	"video":  {"src", "poster"},
	"audio":  {"src"},
	"input":  {"src"},
	"track":  {"src"},
	"object": {"data"},
	"body":   {"background"},
	"table":  {"background"},
	"td":     {"background"},
}

// Scan walks an HTML document without a full parser. It collects page links,
// embedded resources and inline CSS blocks; it is deliberately tolerant of
// malformed markup, which is what real pages contain.
func Scan(body []byte) Document {
	var doc Document
	lower := bytes.ToLower(body)
	i := 0
	for i < len(body) {
		open := bytes.IndexByte(body[i:], '<')
		if open < 0 {
			break
		}
		i += open
		rest := body[i:]
		switch {
		case hasPrefixFold(rest, "<!--"):
			end := bytes.Index(body[i+4:], []byte("-->"))
			if end < 0 {
				return doc
			}
			i += 4 + end + 3
			continue
		case hasPrefixFold(rest, "<![CDATA["):
			end := bytes.Index(body[i+9:], []byte("]]>"))
			if end < 0 {
				return doc
			}
			i += 9 + end + 3
			continue
		case hasPrefixFold(rest, "<!"):
			end := bytes.IndexByte(rest, '>')
			if end < 0 {
				return doc
			}
			i += end + 1
			continue
		case hasPrefixFold(rest, "</"):
			end := bytes.IndexByte(rest, '>')
			if end < 0 {
				return doc
			}
			i += end + 1
			continue
		}

		name, attrs, next, ok := scanTag(body, i)
		if !ok {
			i++
			continue
		}
		i = next
		if name == "base" {
			if value, a, ok := findAttr(attrs, "href"); ok {
				doc.Base = value
				doc.BaseStart = a.Start
				doc.BaseEnd = a.End
			}
			continue
		}
		doc.Refs = append(doc.Refs, tagRefs(name, attrs)...)

		if name == "style" {
			end := indexFold(body[i:], "</style")
			span := Span{Start: i, End: len(body)}
			unterminated := end < 0
			if !unterminated {
				span.End = i + end
			}
			doc.Styles = append(doc.Styles, span)
			for _, ref := range cssRefs(body[span.Start:span.End]) {
				doc.Refs = append(doc.Refs, Ref{
					Tag:   name,
					Attr:  "style",
					URL:   ref.URL,
					Start: span.Start + ref.Start,
					End:   span.Start + ref.End,
				})
			}
			if unterminated {
				break
			}
			i = span.End
		}
		if name == "script" {
			// Script bodies can contain tag-like text; skip them entirely.
			end := indexFold(body[i:], "</script")
			if end < 0 {
				break
			}
			i += end
		}
		_ = lower
	}
	return doc
}

// scanTag parses one tag starting at offset start (which must be '<'). It
// returns the lower-cased tag name, its attributes and the offset just past the
// closing '>'.
func scanTag(body []byte, start int) (string, []attr, int, bool) {
	j := start + 1
	if j >= len(body) || !isNameStart(body[j]) {
		return "", nil, 0, false
	}
	nameStart := j
	for j < len(body) && isNameChar(body[j]) {
		j++
	}
	name := strings.ToLower(string(body[nameStart:j]))
	var attrs []attr
	for j < len(body) {
		for j < len(body) && isSpace(body[j]) {
			j++
		}
		if j >= len(body) {
			return name, attrs, len(body), false
		}
		if body[j] == '>' {
			return name, attrs, j + 1, true
		}
		if body[j] == '/' {
			j++
			continue
		}
		attrStart := j
		for j < len(body) && !isSpace(body[j]) && body[j] != '=' && body[j] != '>' && body[j] != '/' {
			j++
		}
		if attrStart == j {
			j++
			continue
		}
		attrName := strings.ToLower(string(body[attrStart:j]))
		for j < len(body) && isSpace(body[j]) {
			j++
		}
		if j >= len(body) || body[j] != '=' {
			attrs = append(attrs, attr{Name: attrName})
			continue
		}
		j++
		for j < len(body) && isSpace(body[j]) {
			j++
		}
		if j >= len(body) {
			return name, attrs, len(body), false
		}
		var quote byte
		if body[j] == '"' || body[j] == '\'' {
			quote = body[j]
			j++
		}
		valueStart := j
		if quote != 0 {
			for j < len(body) && body[j] != quote {
				j++
			}
			if j >= len(body) {
				// Unterminated quoted value: the tag is truncated.
				return name, attrs, len(body), false
			}
			valueEnd := j
			j++
			attrs = append(attrs, attr{Name: attrName, Value: string(body[valueStart:valueEnd]), Start: valueStart, End: valueEnd})
			continue
		}
		for j < len(body) && !isSpace(body[j]) && body[j] != '>' {
			j++
		}
		attrs = append(attrs, attr{Name: attrName, Value: string(body[valueStart:j]), Start: valueStart, End: j})
	}
	return name, attrs, len(body), true
}

// attr is one parsed attribute with the offsets of its unquoted value.
type attr struct {
	Name  string
	Value string
	Start int
	End   int
}

// tagRefs converts the attributes of a tag into resource references. srcset and
// inline style values can hold several URLs, so they expand into multiple refs.
func tagRefs(tag string, attrs []attr) []Ref {
	var refs []Ref
	pageAttr, isPage := pageAttributes[tag]
	for _, a := range attrs {
		if isPage && a.Name == pageAttr {
			refs = append(refs, Ref{Tag: tag, Attr: a.Name, URL: decodeEntities(a.Value), Follow: true, Start: a.Start, End: a.End})
		}
	}
	for _, name := range resourceAttributes[tag] {
		for _, a := range attrs {
			if a.Name != name {
				continue
			}
			refs = append(refs, Ref{Tag: tag, Attr: a.Name, URL: decodeEntities(a.Value), Start: a.Start, End: a.End})
		}
	}
	// Stylesheet links are resources, not pages to follow.
	for _, a := range attrs {
		switch {
		case a.Name == "srcset":
			for _, c := range splitSrcset(a.Value) {
				refs = append(refs, Ref{
					Tag:   tag,
					Attr:  a.Name,
					URL:   decodeEntities(c.url),
					Start: a.Start + c.start,
					End:   a.Start + c.end,
				})
			}
		case tag == "link" && a.Name == "href":
			refs = append(refs, Ref{Tag: tag, Attr: a.Name, URL: decodeEntities(a.Value), Start: a.Start, End: a.End})
		case a.Name == "style":
			for _, u := range cssRefs([]byte(a.Value)) {
				refs = append(refs, Ref{
					Tag:   tag,
					Attr:  a.Name,
					URL:   decodeEntities(u.URL),
					Start: a.Start + u.Start,
					End:   a.Start + u.End,
				})
			}
		}
	}
	return refs
}

// CSSRef is a URL found in a stylesheet, with offsets relative to the input.
type CSSRef struct {
	URL   string
	Start int
	End   int
}

// cssRefs extracts url() and @import references from CSS text.
func cssRefs(css []byte) []CSSRef {
	var refs []CSSRef
	for _, m := range cssURLRe.FindAllSubmatchIndex(css, -1) {
		start, end := -1, -1
		for group := 2; group+1 < len(m); group += 2 {
			if m[group] >= 0 {
				start, end = m[group], m[group+1]
				break
			}
		}
		if start < 0 {
			continue
		}
		refs = append(refs, CSSRef{URL: string(css[start:end]), Start: start, End: end})
	}
	for _, m := range cssImportRe.FindAllSubmatchIndex(css, -1) {
		start, end := -1, -1
		for group := 2; group+1 < len(m); group += 2 {
			if m[group] >= 0 {
				start, end = m[group], m[group+1]
				break
			}
		}
		if start < 0 {
			continue
		}
		refs = append(refs, CSSRef{URL: string(css[start:end]), Start: start, End: end})
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].Start < refs[j].Start })
	return refs
}

// srcsetRef is one candidate of a srcset attribute, with offsets relative to
// the attribute value.
type srcsetRef struct {
	url   string
	start int
	end   int
}

// splitSrcset splits a srcset value into URLs, skipping descriptors such as
// "2x" or "640w".
func splitSrcset(value string) []srcsetRef {
	var out []srcsetRef
	i := 0
	for i < len(value) {
		for i < len(value) && (isSpace(value[i]) || value[i] == ',') {
			i++
		}
		if i >= len(value) {
			break
		}
		start := i
		for i < len(value) && !isSpace(value[i]) && value[i] != ',' {
			i++
		}
		end := i
		if end > start {
			out = append(out, srcsetRef{url: value[start:end], start: start, end: end})
		}
		for i < len(value) && value[i] != ',' {
			i++
		}
	}
	return out
}

// StylesheetRefs returns the url()/@import references of a CSS file.
func StylesheetRefs(css []byte) []CSSRef {
	return cssRefs(css)
}

func findAttr(attrs []attr, name string) (string, attr, bool) {
	for _, a := range attrs {
		if a.Name == name {
			return a.Value, a, true
		}
	}
	return "", attr{}, false
}

func hasPrefixFold(b []byte, prefix string) bool {
	return len(b) >= len(prefix) && strings.EqualFold(string(b[:len(prefix)]), prefix)
}

func indexFold(b []byte, needle string) int {
	lower := bytes.ToLower(b)
	return bytes.Index(lower, []byte(needle))
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

func isNameStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isNameChar(c byte) bool {
	return isNameStart(c) || c >= '0' && c <= '9' || c == '-' || c == ':' || c == '_'
}
