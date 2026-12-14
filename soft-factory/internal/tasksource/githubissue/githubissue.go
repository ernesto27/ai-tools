// Package githubissue reads GitHub issues for use as Factory tasks.
package githubissue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"soft-factory/internal/tasksource"
)

var issuePath = regexp.MustCompile(`^/([A-Za-z0-9_-]+)/([A-Za-z0-9_.-]+)/issues/([1-9][0-9]*)/?$`)

type source struct {
	token  string
	client *http.Client
}

// NewSource returns a source that uses the supplied token when it is non-empty.
func NewSource(token string) tasksource.Source {
	return source{
		token: strings.TrimSpace(token),
		client: &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func issueEndpoint(sourceURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(sourceURL))
	if err != nil || parsed.Scheme != "https" || parsed.User != nil ||
		!strings.EqualFold(parsed.Host, "github.com") {
		return "", fmt.Errorf("expected an HTTPS GitHub issue URL at github.com")
	}
	match := issuePath.FindStringSubmatch(parsed.EscapedPath())
	if match == nil || match[2] == "." || match[2] == ".." {
		return "", fmt.Errorf("expected a GitHub issue URL with /OWNER/REPO/issues/NUMBER")
	}
	return fmt.Sprintf("https://api.github.com/repos/%s/%s/issues/%s", match[1], match[2], match[3]), nil
}

func (s source) LoadTask(ctx context.Context, sourceURL string) (string, error) {
	endpoint, err := issueEndpoint(sourceURL)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("create GitHub issue request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return "", loadError{operation: "fetch GitHub issue", cause: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch GitHub issue: HTTP %d (check the issue URL and access)", resp.StatusCode)
	}

	const maxResponseSize = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return "", loadError{operation: "read GitHub issue response", cause: err}
	}
	if len(data) > maxResponseSize {
		return "", fmt.Errorf("GitHub issue response exceeds 2 MiB")
	}
	var issue struct {
		Title       string          `json:"title"`
		Body        string          `json:"body"`
		PullRequest json.RawMessage `json:"pull_request"`
	}
	if err := json.Unmarshal(data, &issue); err != nil {
		return "", fmt.Errorf("decode GitHub issue: invalid JSON response")
	}
	if len(issue.PullRequest) != 0 {
		return "", fmt.Errorf("GitHub issue URL identifies a pull request")
	}
	title := strings.TrimSpace(issue.Title)
	if title == "" {
		return "", fmt.Errorf("GitHub issue has no title")
	}
	if strings.TrimSpace(issue.Body) == "" {
		return title, nil
	}
	return title + "\n\n" + issue.Body, nil
}

// loadError preserves the cause for callers without exposing server-controlled
// text from malformed HTTP headers or transport errors in CLI diagnostics.
type loadError struct {
	operation string
	cause     error
}

func (e loadError) Error() string {
	reason := "request failed (check network connectivity and access)"
	var networkError net.Error
	switch {
	case errors.Is(e.cause, context.Canceled):
		reason = "context canceled"
	case errors.As(e.cause, &networkError) && networkError.Timeout():
		reason = "request timed out"
	}
	return e.operation + ": " + reason
}

func (e loadError) Unwrap() error {
	return e.cause
}
