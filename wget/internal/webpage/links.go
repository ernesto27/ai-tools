package webpage

import (
	"html"
	"regexp"
)

var (
	cssURLRe    = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|([^)'"\s]+))\s*\)`)
	cssImportRe = regexp.MustCompile(`(?i)@import\s+(?:"([^"]*)"|'([^']*)')`)
)

// decodeEntities resolves HTML character references such as &amp; so that
// extracted links match the URL the page actually points at.
func decodeEntities(value string) string {
	if !containsEntity(value) {
		return value
	}
	return html.UnescapeString(value)
}

// containsEntity is a fast path so most attribute values are not copied.
func containsEntity(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] == '&' {
			return true
		}
	}
	return false
}
