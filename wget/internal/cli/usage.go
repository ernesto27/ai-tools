package cli

import (
	"fmt"
	"strings"
)

// Usage renders the --help text from the option table so the documentation and
// the parser cannot drift apart.
func Usage() string {
	var b strings.Builder
	fmt.Fprintf(&b, "wget-go %s - a wget clone written in Go\n\n", Version)
	b.WriteString("Usage: wget [OPTION]... [URL]...\n\n")
	b.WriteString("Downloads files from the web using HTTP and HTTPS. With no URL and no\n")
	b.WriteString("-i/--input-file, wget prints this help and exits.\n\n")
	b.WriteString("Options:\n")
	for _, spec := range specs() {
		left := "  "
		if spec.short != "" {
			left += "-" + spec.short
			left += ", "
		} else {
			left += "    "
		}
		left += "--" + spec.long
		if spec.kind == valueFlag {
			left += " " + spec.argName
		}
		fmt.Fprintf(&b, "%-38s%s\n", left, spec.help)
	}
	b.WriteString(`
Recursion:
  -r follows page links. -l limits the depth, where -l 1 retrieves only the
  seeds and -l 0 means unlimited. -p adds images, stylesheets and other
  embedded resources, and -k rewrites the saved pages for offline browsing.
  -np keeps the crawl inside the starting directory, while -H and -D widen or
  narrow the set of hosts. robots.txt is honored unless --ignore-robots is
  given.

Examples:
  wget https://example.com/file.tar.gz
  wget -c -O archive.zip https://example.com/archive.zip
  wget -P downloads -i urls.txt
  wget -r -l 2 -p -k -P mirror https://example.com/docs/
  wget --mirror --convert-links https://example.com/

Exit status:
  0 success, 1 generic error, 2 usage error, 3 file I/O error, 4 network
  failure, 5 TLS failure, 8 server error response.
`)
	return b.String()
}
