// Package github wraps the host GitHub CLI. It has no access to the agent or
// Docker configuration, so GitHub authentication stays on the host.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ernesto27/ai-tools/agent-sandbox/internal/clierror"
)

type Client struct {
	Dir        string
	Repository string
	host       string
	owner      string
	name       string
}

var repositoryPart = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// New resolves origin without consulting gh's configurable default repository.
// Both URL and ordinary git@host:owner/repo spellings address the same target.
func New(dir, remote string) (*Client, error) {
	if !strings.Contains(remote, "://") {
		userHost, path, ok := strings.Cut(remote, ":")
		_, host, hasUser := strings.Cut(userHost, "@")
		if !ok || !hasUser || host == "" {
			return nil, fmt.Errorf("origin must be a GitHub SSH or HTTPS repository URL")
		}
		remote = "ssh://git@" + host + "/" + path
	}
	parsed, err := url.Parse(remote)
	if err != nil || parsed.Hostname() == "" {
		return nil, fmt.Errorf("origin must be a GitHub SSH or HTTPS repository URL")
	}
	switch parsed.Scheme {
	case "ssh", "https", "http", "git":
	default:
		return nil, fmt.Errorf("origin must be a GitHub SSH or HTTPS repository URL")
	}
	path := strings.TrimSuffix(strings.Trim(parsed.Path, "/"), ".git")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || !repositoryPart.MatchString(parts[0]) || !repositoryPart.MatchString(parts[1]) ||
		parts[0] == "." || parts[0] == ".." || parts[1] == "." || parts[1] == ".." ||
		parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("origin must identify a GitHub owner/repository")
	}
	host := strings.ToLower(parsed.Hostname())
	return &Client{Dir: dir, Repository: host + "/" + path, host: host, owner: parts[0], name: parts[1]}, nil
}

func (c *Client) MatchesRemote(remote string) bool {
	other, err := New(c.Dir, remote)
	return err == nil && strings.EqualFold(c.Repository, other.Repository)
}

func (c *Client) Validate(ctx context.Context) error {
	if _, err := exec.LookPath("gh"); err != nil {
		return clierror.MissingDependency("gh", "publish pull requests", err)
	}
	if _, err := c.command(ctx, nil, "auth", "status", "--active", "--hostname", c.host); err != nil {
		return clierror.At(clierror.GitHub, "Could not verify GitHub authentication.",
			fmt.Errorf("checking GitHub authentication; run gh auth login --hostname %s: %w", c.host, err),
			fmt.Sprintf("Check the active account with gh auth status --hostname %s and sign in if needed.", c.host))
	}
	if _, err := c.command(ctx, nil, "repo", "view", c.Repository, "--json", "nameWithOwner"); err != nil {
		return clierror.At(clierror.GitHub, "Could not verify access to the GitHub repository.",
			fmt.Errorf("checking origin GitHub repository: %w", err))
	}
	return nil
}

type PullRequest struct {
	URL            string `json:"url"`
	IsDraft        bool   `json:"isDraft"`
	HeadRefName    string `json:"headRefName"`
	BaseRefName    string `json:"baseRefName"`
	HeadRepository struct {
		Name string `json:"name"`
	} `json:"headRepository"`
	HeadRepositoryOwner struct {
		Login string `json:"login"`
	} `json:"headRepositoryOwner"`
}

// FindOpen verifies the head repository as well as its branch. A PR from a
// fork with the same branch name must not be mistaken for this publication.
func (c *Client) FindOpen(ctx context.Context, head, base string) (*PullRequest, error) {
	output, err := c.command(ctx, nil, "pr", "list", "--repo", c.Repository,
		"--state", "open", "--head", head, "--base", base, "--limit", "1000",
		"--json", "url,isDraft,headRefName,baseRefName,headRepositoryOwner,headRepository")
	if err != nil {
		return nil, err
	}
	var prs []PullRequest
	if err := json.Unmarshal(output, &prs); err != nil {
		return nil, fmt.Errorf("reading open pull requests: %w", err)
	}
	for _, pr := range prs {
		if pr.HeadRefName == head && pr.BaseRefName == base &&
			strings.EqualFold(pr.HeadRepositoryOwner.Login, c.owner) &&
			strings.EqualFold(pr.HeadRepository.Name, c.name) {
			if strings.TrimSpace(pr.URL) == "" {
				return nil, fmt.Errorf("matching open pull request has no URL")
			}
			return &pr, nil
		}
	}
	return nil, nil
}

// Create supplies every interactive input explicitly and omits --draft. The
// description is stdin data, so quotes, newlines and shell syntax stay literal.
func (c *Client) Create(ctx context.Context, head, base, title, body string, reviewers []string, attachments ...string) (string, error) {
	args := []string{"pr", "create",
		"--repo", c.Repository, "--head", head, "--base", base,
		"--title", title, "--body-file", "-"}
	for _, reviewer := range reviewers {
		args = append(args, "--reviewer", reviewer)
	}
	body, attachmentArgs, err := prepareAttachments(body, attachments)
	if err != nil {
		return "", err
	}
	args = append(args, attachmentArgs...)
	output, err := c.command(ctx, strings.NewReader(body), args...)
	if err != nil {
		return "", err
	}
	prURL := strings.TrimSpace(string(output))
	if prURL == "" {
		return "", fmt.Errorf("GitHub CLI returned no pull request URL")
	}
	return prURL, nil
}

func prepareAttachments(body string, paths []string) (string, []string, error) {
	var args []string
	for _, path := range paths {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg",
			".mp4", ".mov", ".webm":
			args = append(args, "--attach", path)
		case ".txt", ".log", ".md", ".json":
			content, err := os.ReadFile(path)
			if err != nil {
				return "", nil, fmt.Errorf("reading attachment %s: %w", path, err)
			}
			// Escape file contents so they render literally inside HTML.
			body += "\n\n<details>\n<summary>" +
				html.EscapeString(filepath.Base(path)) +
				"</summary>\n\n<pre>" +
				html.EscapeString(string(content)) +
				"</pre>\n</details>"
		default:
			// Optional evidence may contain temporary scripts or unsupported reports.
			continue
		}
	}
	return body, args, nil
}

// MissingReviewers checks recovery without mutating a PR that may have been
// created by another publisher. A PR URL alone cannot prove assignment succeeded.
func (c *Client) MissingReviewers(ctx context.Context, prURL string, reviewers []string) ([]string, error) {
	output, err := c.command(ctx, nil, "pr", "view", prURL, "--repo", c.Repository, "--json", "reviewRequests")
	if err != nil {
		return nil, err
	}
	var pr struct {
		ReviewRequests []struct {
			TypeName string `json:"__typename"`
			Login    string `json:"login"`
		} `json:"reviewRequests"`
	}
	if err := json.Unmarshal(output, &pr); err != nil {
		return nil, fmt.Errorf("reading PR review requests: %w", err)
	}
	requested := make(map[string]bool)
	for _, request := range pr.ReviewRequests {
		if request.TypeName == "User" {
			requested[strings.ToLower(request.Login)] = true
		}
	}
	var missing []string
	for _, reviewer := range reviewers {
		if !requested[strings.ToLower(reviewer)] {
			missing = append(missing, reviewer)
		}
	}
	return missing, nil
}

func (c *Client) ReadOpenBody(ctx context.Context, prURL, head, base string) (string, error) {
	output, err := c.command(ctx, nil, "pr", "view", prURL,
		"--repo", c.Repository, "--json",
		"url,state,body,headRefName,baseRefName,headRepositoryOwner,headRepository")
	if err != nil {
		return "", err
	}
	var pr struct {
		PullRequest
		State string `json:"state"`
		Body  string `json:"body"`
	}
	if err := json.Unmarshal(output, &pr); err != nil {
		return "", fmt.Errorf("reading existing PR body: %w", err)
	}
	if pr.URL != prURL || pr.State != "OPEN" ||
		pr.HeadRefName != head || pr.BaseRefName != base ||
		!strings.EqualFold(pr.HeadRepositoryOwner.Login, c.owner) ||
		!strings.EqualFold(pr.HeadRepository.Name, c.name) {
		return "", fmt.Errorf("PR is no longer open with the recorded repository, head and base")
	}
	return pr.Body, nil
}

// UpdateBody supplies body data through stdin so shell syntax stays literal.
func (c *Client) UpdateBody(ctx context.Context, prURL, body string, attachments ...string) error {
	body, attachmentArgs, err := prepareAttachments(body, attachments)
	if err != nil {
		return err
	}
	args := []string{"pr", "edit", prURL,
		"--repo", c.Repository, "--body-file", "-"}
	args = append(args, attachmentArgs...)
	_, err = c.command(ctx, strings.NewReader(body), args...)
	return err
}

func (c *Client) command(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Dir = c.Dir
	cmd.Stdin = stdin
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("gh %s: %w: %s", strings.Join(args[:2], " "), err, strings.TrimSpace(stderr.String()))
	}
	return output, nil
}
