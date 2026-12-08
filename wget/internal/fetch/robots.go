package fetch

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// robotsEntry is the parsed robots.txt of one origin.
type robotsEntry struct {
	rules      []robotsRule
	crawlDelay time.Duration
	fetched    bool
}

// robotsRule is one Allow or Disallow line.
type robotsRule struct {
	allow   bool
	pattern string
}

// RobotsCache fetches and caches robots.txt per origin. Fetch failures are
// treated as "no restrictions", matching wget's behavior.
type RobotsCache struct {
	client    *Client
	userAgent string
	mu        sync.Mutex
	entries   map[string]*robotsEntry
}

// NewRobotsCache returns a cache that uses client for robots.txt requests.
func NewRobotsCache(client *Client, userAgent string) *RobotsCache {
	if userAgent == "" {
		userAgent = DefaultUserAgent
	}
	return &RobotsCache{client: client, userAgent: userAgent, entries: map[string]*robotsEntry{}}
}

// Allowed reports whether the URL may be fetched according to the site's
// robots.txt.
func (rc *RobotsCache) Allowed(ctx context.Context, u *url.URL) bool {
	origin := u.Scheme + "://" + u.Host
	rc.mu.Lock()
	entry, ok := rc.entries[origin]
	rc.mu.Unlock()
	if !ok {
		entry = rc.fetch(ctx, u)
		rc.mu.Lock()
		rc.entries[origin] = entry
		rc.mu.Unlock()
	}
	return entry.allowed(u.RequestURI())
}

// fetch downloads and parses robots.txt for the URL's origin.
func (rc *RobotsCache) fetch(ctx context.Context, u *url.URL) *robotsEntry {
	entry := &robotsEntry{fetched: true}
	robotsURL := &url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/robots.txt"}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := rc.client.Do(ctx, Request{URL: robotsURL})
	if err != nil {
		rc.client.log.Debugf("robots.txt: %v (assuming no restrictions)", err)
		return entry
	}
	defer resp.Close()
	if resp.StatusCode != http.StatusOK {
		rc.client.log.Debugf("robots.txt: %s (assuming no restrictions)", resp.Status)
		return entry
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		rc.client.log.Debugf("robots.txt: %v (assuming no restrictions)", err)
		return entry
	}
	entry.rules, entry.crawlDelay = parseRobots(body, rc.userAgent)
	rc.client.log.Debugf("robots.txt: %d rule(s) apply to %q", len(entry.rules), rc.userAgent)
	return entry
}

// allowed applies the rules: the longest matching pattern wins and Allow wins
// ties; with no matching rule the URL is allowed.
func (e *robotsEntry) allowed(requestURI string) bool {
	if requestURI == "" {
		requestURI = "/"
	}
	bestLen := -1
	allowed := true
	for _, rule := range e.rules {
		if !matchRobotsPattern(rule.pattern, requestURI) {
			continue
		}
		length := len(rule.pattern)
		switch {
		case length > bestLen:
			bestLen = length
			allowed = rule.allow
		case length == bestLen && rule.allow:
			allowed = true
		}
	}
	return allowed
}

// robotsGroup is a set of rules that applies to the listed user agents.
type robotsGroup struct {
	agents []string
	rules  []robotsRule
	delay  time.Duration
}

// parseRobots returns the rules that apply to userAgent and the crawl delay
// declared for it.
func parseRobots(body []byte, userAgent string) ([]robotsRule, time.Duration) {
	groups := []*robotsGroup{}
	var current *robotsGroup
	scanner := bufio.NewScanner(strings.NewReader(string(body)))
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		switch key {
		case "user-agent":
			if current == nil || len(current.rules) > 0 {
				current = &robotsGroup{}
				groups = append(groups, current)
			}
			current.agents = append(current.agents, strings.ToLower(value))
		case "allow", "disallow":
			if current == nil {
				continue
			}
			if value == "" {
				continue
			}
			current.rules = append(current.rules, robotsRule{allow: key == "allow", pattern: value})
		case "crawl-delay":
			if current == nil {
				continue
			}
			if seconds, err := strconv.ParseFloat(value, 64); err == nil && seconds >= 0 {
				current.delay = time.Duration(seconds * float64(time.Second))
			}
		}
	}

	agent := strings.ToLower(userAgent)
	bestMatch := ""
	var rules []robotsRule
	var delay time.Duration
	for _, group := range groups {
		for _, candidate := range group.agents {
			switch {
			case candidate == "*":
				if bestMatch == "" {
					// Wildcard rules apply only if nothing more specific does.
					rules = append(rules, group.rules...)
					if delay == 0 {
						delay = group.delay
					}
				}
			case strings.HasPrefix(agent, candidate):
				if len(candidate) > len(bestMatch) {
					bestMatch = candidate
					rules = append([]robotsRule{}, group.rules...)
					delay = group.delay
				} else if candidate == bestMatch {
					rules = append(rules, group.rules...)
				}
			}
		}
	}
	return rules, delay
}

// matchRobotsPattern matches a robots.txt path pattern. '*' matches any
// sequence and a trailing '$' anchors the end of the path.
func matchRobotsPattern(pattern, requestURI string) bool {
	anchored := strings.HasSuffix(pattern, "$")
	if anchored {
		pattern = strings.TrimSuffix(pattern, "$")
	}
	if pattern == "" {
		return false
	}
	if !strings.Contains(pattern, "*") {
		if anchored {
			return requestURI == pattern
		}
		return strings.HasPrefix(requestURI, pattern)
	}
	parts := strings.Split(pattern, "*")
	if !strings.HasPrefix(requestURI, parts[0]) {
		return false
	}
	position := len(parts[0])
	for _, part := range parts[1:] {
		if part == "" {
			continue
		}
		index := strings.Index(requestURI[position:], part)
		if index < 0 {
			return false
		}
		position += index + len(part)
	}
	if anchored {
		return position == len(requestURI)
	}
	return true
}
