// Package download turns HTTP responses into files on disk, implementing the
// wget behaviors for naming, resuming, timestamping and no-clobber.
package download

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ernesto27/ai-tools/wget/internal/weburl"
)

// Setup controls where and how files are saved.
type Setup struct {
	// DirectoryPrefix is the -P directory; empty means the current directory.
	DirectoryPrefix string
	// Recursive selects the mirror layout (host/path) used by -r.
	Recursive bool
	// NoDirectories flattens the layout to base names, like -nd.
	NoDirectories bool
	// NoClobber skips files that already exist.
	NoClobber bool
	// Continue resumes partial files with a Range request.
	Continue bool
	// Timestamping skips files that are not newer than the local copy.
	Timestamping bool
	// ContentDisposition honors the server-provided file name.
	ContentDisposition bool
	// OutputDocument is the -O target; "-" means standard output.
	OutputDocument string
}

// Saver maps URLs to local files and keeps track of names already used during
// the run, so two URLs that map to the same file do not overwrite each other.
type Saver struct {
	mu    sync.Mutex
	setup Setup
	used  map[string]bool
}

// NewSaver returns a saver for the given setup.
func NewSaver(setup Setup) *Saver {
	return &Saver{setup: setup, used: map[string]bool{}}
}

// Setup exposes the immutable configuration of the saver.
func (s *Saver) Setup() Setup { return s.setup }

// Candidate computes the destination path for u without reserving it. A
// non-empty base (typically from Content-Disposition) overrides the URL name.
func (s *Saver) Candidate(u *url.URL, base string) string {
	if s.setup.OutputDocument != "" {
		return s.setup.OutputDocument
	}
	rel := weburl.LocalPath(u, s.setup.Recursive && !s.setup.NoDirectories, s.setup.NoDirectories)
	if name := localName(base); name != "" {
		dir := filepath.Dir(rel)
		if dir == "." {
			rel = name
		} else {
			rel = filepath.Join(dir, name)
		}
	}
	if s.setup.DirectoryPrefix == "" {
		return rel
	}
	return filepath.Join(s.setup.DirectoryPrefix, rel)
}

// Reserve marks path as used and returns it with a numeric suffix when another
// download already claimed it.
func (s *Saver) Reserve(path string) string {
	if path == "" || path == "-" || s.setup.OutputDocument != "" {
		return path
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	unique := path
	for i := 1; s.used[unique]; i++ {
		unique = fmt.Sprintf("%s.%d", path, i)
	}
	s.used[unique] = true
	return unique
}

// localName sanitizes a server-provided file name, discarding any directory
// components so a hostile response cannot escape the download directory.
func localName(base string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		return ""
	}
	base = strings.ReplaceAll(base, "\\", "/")
	base = filepath.Base(base)
	base = strings.Trim(base, ".")
	if base == "" {
		return ""
	}
	return base
}
