// Package weburl contains the URL helpers shared by the crawler: parsing,
// normalization for de-duplication, local file naming, and scope filters.
package weburl

import (
	"fmt"
	"net"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Parse accepts the loose URL forms wget accepts. A missing scheme defaults to
// http:// and the result is normalized.
func Parse(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty URL")
	}
	if !strings.Contains(raw, "://") {
		if scheme, ok := schemeOf(raw); ok && scheme != "http" && scheme != "https" {
			return nil, fmt.Errorf("unsupported URL scheme %q in %q", scheme, raw)
		}
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid URL %q: %w", raw, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported URL scheme %q in %q", u.Scheme, raw)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("invalid URL %q: missing host", raw)
	}
	return Normalize(u), nil
}

// Normalize lower-cases the scheme and host, drops the fragment and default
// ports, and cleans dot segments so that two spellings of the same resource
// compare equal.
func Normalize(u *url.URL) *url.URL {
	c := *u
	c.Scheme = strings.ToLower(c.Scheme)
	c.Host = canonicalHost(&c)
	c.Fragment = ""
	c.RawFragment = ""
	if c.Path == "" {
		c.Path = "/"
	}
	c.Path = cleanPath(c.Path)
	c.RawPath = ""
	return &c
}

// Key returns the canonical string for a normalized URL, used for de-duplication.
func Key(u *url.URL) string {
	return Normalize(u).String()
}

// Resolve resolves ref against base, rejecting non-HTTP schemes and fragments.
func Resolve(base *url.URL, ref string) (*url.URL, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "#") {
		return nil, false
	}
	parsed, err := url.Parse(ref)
	if err != nil {
		return nil, false
	}
	if parsed.Scheme != "" && parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, false
	}
	resolved := base.ResolveReference(parsed)
	if resolved.Host == "" {
		return nil, false
	}
	return Normalize(resolved), true
}

// Host returns the lower-cased host without a port.
func Host(u *url.URL) string {
	return strings.ToLower(u.Hostname())
}

// HostMatches reports whether host equals name or is a subdomain of it.
func HostMatches(host, name string) bool {
	host = strings.ToLower(host)
	name = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), ".")
	if host == name {
		return true
	}
	return strings.HasSuffix(host, "."+name)
}

// LocalPath maps a URL to the path it is saved under, relative to the download
// directory. When structured is true the host and the URL directory structure
// are preserved, mirroring wget's recursive layout. When noDirectories is true
// only the base name is used.
func LocalPath(u *url.URL, structured, noDirectories bool) string {
	name := fileName(u)
	if noDirectories || !structured {
		return name
	}
	dir := path.Dir(u.Path)
	if dir == "/" || dir == "." {
		dir = ""
	}
	parts := []string{}
	if structured {
		parts = append(parts, sanitizeSegment(strings.ToLower(u.Hostname())))
	}
	for _, segment := range strings.Split(strings.Trim(dir, "/"), "/") {
		if segment == "" || segment == "." {
			continue
		}
		parts = append(parts, sanitizeSegment(segment))
	}
	parts = append(parts, name)
	return filepath.Join(parts...)
}

// fileName derives a safe local file name from the URL path. Directory URLs and
// extension-less paths become index.html, as wget does.
func fileName(u *url.URL) string {
	p := u.Path
	if p == "" || strings.HasSuffix(p, "/") {
		return "index.html"
	}
	base := path.Base(p)
	if decoded, err := url.PathUnescape(base); err == nil {
		base = decoded
	}
	base = sanitizeSegment(base)
	if base == "" || base == "." || base == ".." {
		return "index.html"
	}
	return base
}

var (
	unsafeSegment = regexp.MustCompile(`[<>:"\\|?*\x00-\x1f]`)
	schemePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
)

// schemeOf reports the scheme-like prefix of a URL that has no "://" separator,
// so that "mailto:user@example.com" is rejected instead of being read as a host.
// A numeric suffix such as "example.com:8080" is a port, not a scheme.
func schemeOf(raw string) (string, bool) {
	loc := schemePattern.FindStringIndex(raw)
	if loc == nil {
		return "", false
	}
	rest := raw[loc[1]:]
	if rest != "" && rest[0] >= '0' && rest[0] <= '9' {
		port := rest
		if i := strings.IndexAny(port, "/?#"); i >= 0 {
			port = port[:i]
		}
		if strings.Trim(port, "0123456789") == "" {
			return "", false
		}
	}
	return strings.ToLower(strings.TrimSuffix(raw[:loc[1]], ":")), true
}

// sanitizeSegment removes characters that are illegal in file names on common
// platforms while keeping the name recognizable.
func sanitizeSegment(segment string) string {
	segment = strings.ReplaceAll(segment, "/", "_")
	segment = unsafeSegment.ReplaceAllString(segment, "_")
	segment = strings.TrimSpace(segment)
	return segment
}

// cleanPath collapses duplicate slashes and dot segments but keeps a trailing
// slash, which signals "directory" when deriving file names.
func cleanPath(p string) string {
	trailing := strings.HasSuffix(p, "/")
	cleaned := path.Clean("/" + p)
	if trailing && cleaned != "/" {
		cleaned += "/"
	}
	return cleaned
}

// canonicalHost lower-cases the host and removes the port when it is the
// scheme default. IPv6 literals keep their brackets.
func canonicalHost(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port != "" && !((u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443")) {
		return net.JoinHostPort(host, port)
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

// WithinParent reports whether target stays inside the seed's directory. It is
// the test behind wget's --no-parent.
func WithinParent(target, seed *url.URL) bool {
	if Host(target) != Host(seed) {
		return false
	}
	dir := path.Dir(seed.Path)
	if dir == "/" || dir == "." {
		return true
	}
	prefix := strings.TrimSuffix(dir, "/") + "/"
	return target.Path == dir || strings.HasPrefix(target.Path, prefix)
}

// MatchList reports whether value matches any pattern in list. Patterns that
// contain glob metacharacters are matched with path.Match against both the full
// URL and its path; plain patterns are treated as suffixes, which is how wget's
// --accept/--reject behave.
func MatchList(rawURL string, u *url.URL, patterns []string) bool {
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		if strings.ContainsAny(pattern, "*?[") {
			if ok, _ := path.Match(pattern, u.Path); ok {
				return true
			}
			if ok, _ := path.Match(pattern, rawURL); ok {
				return true
			}
			if ok, _ := path.Match(pattern, path.Base(u.Path)); ok {
				return true
			}
			continue
		}
		if strings.HasSuffix(u.Path, pattern) {
			return true
		}
	}
	return false
}
