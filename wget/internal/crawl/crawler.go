// Package crawl walks a site breadth-first, following links and downloading
// page requisites under wget's recursion rules.
package crawl

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ernesto27/ai-tools/wget/internal/download"
	"github.com/ernesto27/ai-tools/wget/internal/fetch"
	"github.com/ernesto27/ai-tools/wget/internal/logging"
	"github.com/ernesto27/ai-tools/wget/internal/webpage"
	"github.com/ernesto27/ai-tools/wget/internal/weburl"
)

// Options controls the traversal.
type Options struct {
	// Recursive follows links found in pages (-r).
	Recursive bool
	// MaxDepth is the recursion limit; -1 means unlimited, 1 means only the seed.
	MaxDepth int
	// PageRequisites downloads images, stylesheets and other embedded resources.
	PageRequisites bool
	// ConvertLinks rewrites saved documents to relative local links.
	ConvertLinks bool
	// NoParent keeps the crawl inside the seed's directory.
	NoParent bool
	// SpanHosts allows following links to other hosts.
	SpanHosts bool
	// Domains restricts the crawl to these host names.
	Domains []string
	// Accept and Reject filter URLs by suffix or glob.
	Accept []string
	Reject []string
	// IgnoreRobots disables robots.txt enforcement.
	IgnoreRobots bool
	// Spider only checks that URLs exist.
	Spider bool
	// Wait pauses between retrievals.
	Wait time.Duration
}

// Stats summarizes a crawl.
type Stats struct {
	Files       int
	Bytes       int64
	NotModified int
	Skipped     int
	Failed      int
}

// Crawler performs the traversal.
type Crawler struct {
	downloader *download.Downloader
	robots     *fetch.RobotsCache
	log        *logging.Logger
	opts       Options

	seen     map[string]bool
	seeds    []*url.URL
	saved    []savedDoc
	lookup   map[string]string
	failures []error
	stats    Stats
}

// savedDoc is a downloaded document that may need link conversion.
type savedDoc struct {
	url         *url.URL
	path        string
	contentType string
}

// item is one queued retrieval.
type item struct {
	url       *url.URL
	depth     int
	seed      *url.URL
	requisite bool
}

// New returns a crawler that uses downloader for retrieval.
func New(downloader *download.Downloader, client *fetch.Client, log *logging.Logger, opts Options) *Crawler {
	if opts.Recursive && opts.MaxDepth == 0 {
		opts.MaxDepth = 1
	}
	userAgent := client.Options().UserAgent
	return &Crawler{
		downloader: downloader,
		robots:     fetch.NewRobotsCache(client, userAgent),
		log:        log,
		opts:       opts,
		seen:       map[string]bool{},
		lookup:     map[string]string{},
	}
}

// Run downloads the seeds and, when recursion is enabled, everything reachable
// within the configured scope.
func (c *Crawler) Run(ctx context.Context, seeds []*url.URL) (Stats, error) {
	c.seeds = seeds
	queue := make([]item, 0, len(seeds))
	for _, seed := range seeds {
		key := weburl.Key(seed)
		if c.seen[key] {
			continue
		}
		c.seen[key] = true
		queue = append(queue, item{url: seed, seed: seed})
	}

	first := true
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			break
		}
		current := queue[0]
		queue = queue[1:]
		if c.opts.Wait > 0 && !first {
			select {
			case <-ctx.Done():
			case <-time.After(c.opts.Wait):
			}
		}
		first = false
		children := c.visit(ctx, current)
		queue = append(queue, children...)
	}

	if c.opts.ConvertLinks {
		c.convertLinks()
	}
	if len(c.failures) > 0 {
		return c.stats, fmt.Errorf("%d URL(s) failed", len(c.failures))
	}
	return c.stats, nil
}

// visit retrieves one item and returns the items discovered in it.
func (c *Crawler) visit(ctx context.Context, it item) []item {
	keep := c.opts.Recursive || c.opts.PageRequisites
	result, err := c.downloader.Fetch(ctx, it.url, download.FetchOptions{
		Head:     c.opts.Spider,
		KeepBody: keep && !c.opts.Spider,
	})
	if err != nil {
		c.stats.Failed++
		c.failures = append(c.failures, err)
		c.log.Errorf("%s: %v", it.url, err)
		return nil
	}
	switch {
	case result.Skipped:
		c.stats.Skipped++
		return nil
	case result.NotModified:
		c.stats.NotModified++
		c.remember(it.url, result)
		return nil
	case c.opts.Spider:
		c.stats.Files++
		return nil
	}
	c.stats.Files++
	c.stats.Bytes += result.Size
	c.remember(it.url, result)
	if !keep {
		return nil
	}

	kind := webpage.KindOf(result.ContentType)
	if kind == webpage.KindOther {
		return nil
	}
	if kind == webpage.KindCSS && !c.opts.PageRequisites {
		return nil
	}
	return c.discover(ctx, it, kind, result)
}

// discover extracts references and filters them into followable items.
func (c *Crawler) discover(ctx context.Context, it item, kind webpage.ContentKind, result *download.Result) []item {
	var refs []webpage.Ref
	base := it.url
	if kind == webpage.KindHTML {
		doc := webpage.Scan(result.Body)
		if doc.Base != "" {
			if resolved, ok := weburl.Resolve(it.url, doc.Base); ok {
				base = resolved
			}
		}
		refs = doc.Refs
	} else {
		for _, ref := range webpage.StylesheetRefs(result.Body) {
			refs = append(refs, webpage.Ref{URL: ref.URL, Attr: "url"})
		}
	}

	var children []item
	for _, ref := range refs {
		target, ok := weburl.Resolve(base, ref.URL)
		if !ok {
			continue
		}
		requisite := !ref.Follow || kind == webpage.KindCSS
		if !requisite {
			// Page links are only followed in recursive mode and within depth.
			if !c.opts.Recursive {
				continue
			}
			if c.opts.MaxDepth >= 0 && it.depth+1 >= c.opts.MaxDepth {
				continue
			}
		} else if !c.opts.PageRequisites {
			continue
		}
		if !c.allowed(ctx, target, it.seed) {
			continue
		}
		key := weburl.Key(target)
		if c.seen[key] {
			continue
		}
		c.seen[key] = true
		child := item{url: target, depth: it.depth, seed: it.seed, requisite: requisite}
		if !requisite {
			child.depth = it.depth + 1
		}
		children = append(children, child)
	}
	return children
}

// allowed applies host, parent, accept/reject, robots and filter rules.
func (c *Crawler) allowed(ctx context.Context, target, seed *url.URL) bool {
	if target.Scheme != "http" && target.Scheme != "https" {
		return false
	}
	if len(c.opts.Domains) > 0 {
		if !matchesDomain(weburl.Host(target), c.opts.Domains) {
			c.log.Debugf("Rejecting %s: host not in --domains", target)
			return false
		}
	} else if !c.opts.SpanHosts && weburl.Host(target) != weburl.Host(seed) {
		c.log.Debugf("Rejecting %s: host differs from %s", target, seed)
		return false
	}
	if c.opts.NoParent && !weburl.WithinParent(target, seed) {
		c.log.Debugf("Rejecting %s: outside the parent directory", target)
		return false
	}
	raw := target.String()
	if len(c.opts.Reject) > 0 && weburl.MatchList(raw, target, c.opts.Reject) {
		c.log.Debugf("Rejecting %s: matches --reject", target)
		return false
	}
	if len(c.opts.Accept) > 0 && !weburl.MatchList(raw, target, c.opts.Accept) {
		c.log.Debugf("Rejecting %s: does not match --accept", target)
		return false
	}
	if !c.opts.IgnoreRobots && !c.robots.Allowed(ctx, target) {
		c.log.Infof("Robots file disallows %s; skipping.", target)
		return false
	}
	return true
}

// remember records a downloaded document for link conversion.
func (c *Crawler) remember(requested *url.URL, result *download.Result) {
	if result.Path == "" || result.Path == "-" {
		return
	}
	kind := webpage.KindOf(result.ContentType)
	if kind == webpage.KindHTML || kind == webpage.KindCSS {
		c.saved = append(c.saved, savedDoc{url: result.URL, path: result.Path, contentType: result.ContentType})
	}
	c.lookup[weburl.Key(requested)] = result.Path
	if result.URL != nil {
		c.lookup[weburl.Key(result.URL)] = result.Path
	}
}

// convertLinks rewrites saved HTML and CSS so links point at local files.
func (c *Crawler) convertLinks() {
	for _, doc := range c.saved {
		data, err := os.ReadFile(doc.path)
		if err != nil {
			c.log.Debugf("convert-links: %v", err)
			continue
		}
		pageURL := doc.url
		if pageURL == nil {
			continue
		}
		rewritten := webpage.Rewrite(data, doc.contentType, doc.path, pageURL, func(raw string) (string, bool) {
			parsed, err := url.Parse(raw)
			if err != nil {
				return "", false
			}
			parsed.Fragment = ""
			path, ok := c.lookup[weburl.Key(parsed)]
			return path, ok
		})
		if bytes.Equal(data, rewritten) {
			continue
		}
		if err := os.WriteFile(doc.path, rewritten, 0o644); err != nil {
			c.log.Debugf("convert-links: %v", err)
		}
	}
}

// matchesDomain reports whether host equals or is a subdomain of any domain.
func matchesDomain(host string, domains []string) bool {
	for _, domain := range domains {
		if weburl.HostMatches(host, domain) {
			return true
		}
	}
	return false
}

// Failures returns the per-URL errors collected during the run. Callers use
// them to pick a process exit code.
func (c *Crawler) Failures() []error { return c.failures }

// Summary renders the final wget-style statistics block.
func (s Stats) Summary() string {
	var parts []string
	parts = append(parts, fmt.Sprintf("%d file(s)", s.Files))
	if s.Bytes > 0 {
		parts = append(parts, fmt.Sprintf("%s downloaded", humanBytes(s.Bytes)))
	}
	if s.NotModified > 0 {
		parts = append(parts, fmt.Sprintf("%d not modified", s.NotModified))
	}
	if s.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped", s.Skipped))
	}
	if s.Failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", s.Failed))
	}
	return strings.Join(parts, ", ")
}

// humanBytes is a small local copy to avoid an import cycle through progress.
func humanBytes(bytes int64) string {
	const unit = int64(1024)
	if bytes < unit {
		return fmt.Sprintf("%dB", bytes)
	}
	value := float64(bytes)
	for _, suffix := range []string{"K", "M", "G", "T"} {
		value /= float64(unit)
		if value < 1024 {
			return fmt.Sprintf("%.1f%s", value, suffix)
		}
	}
	return fmt.Sprintf("%.1fP", value)
}
