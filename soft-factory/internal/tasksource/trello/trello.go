// Package trello reads Trello cards for use as factory tasks.
package trello

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"soft-factory/internal/tasksource"
)

var cardPath = regexp.MustCompile(`^/c/([A-Za-z0-9]{8})(/[^/]+)?/?$`)

type trello struct {
	apiKey string
	token  string
	client *http.Client
}

// NewSource returns a source that loads cards using the supplied Trello credentials.
func NewSource(apiKey, token string) tasksource.Source {
	return trello{
		apiKey: strings.TrimSpace(apiKey),
		token:  strings.TrimSpace(token),
		client: &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (t trello) LoadTask(ctx context.Context, sourceURL string) (string, error) {
	cardURL, err := url.Parse(strings.TrimSpace(sourceURL))
	if err != nil || cardURL.Scheme != "https" || cardURL.User != nil ||
		!strings.EqualFold(cardURL.Host, "trello.com") {
		return "", fmt.Errorf("expected an HTTPS Trello card URL at trello.com")
	}
	match := cardPath.FindStringSubmatch(cardURL.Path)
	if match == nil {
		return "", fmt.Errorf("expected a Trello card URL with /c/<shortLink>")
	}
	shortLink := match[1]

	if t.apiKey == "" || t.token == "" {
		return "", fmt.Errorf("Trello requires an API key and token")
	}

	endpoint := "https://api.trello.com/1/cards/" + shortLink + "?fields=name,desc"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("create Trello request: %w", err)
	}
	req.Header.Set("Authorization",
		fmt.Sprintf(`OAuth oauth_consumer_key="%s", oauth_token="%s"`, t.apiKey, t.token))
	req.Header.Set("Accept", "application/json")

	response, err := t.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch Trello card %s: %w", shortLink, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch Trello card %s: HTTP %d (check the card URL, permissions, and Trello credentials)", shortLink, response.StatusCode)
	}
	const maxResponseSize = 2 << 20
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		return "", fmt.Errorf("read Trello card %s: %w", shortLink, err)
	}
	if len(body) > maxResponseSize {
		return "", fmt.Errorf("Trello card %s response exceeds 2 MiB", shortLink)
	}

	var card struct {
		Name        string `json:"name"`
		Description string `json:"desc"`
	}
	if err := json.Unmarshal(body, &card); err != nil {
		return "", fmt.Errorf("decode Trello card %s: invalid JSON response", shortLink)
	}
	if strings.TrimSpace(card.Name) == "" {
		return "", fmt.Errorf("Trello card %s has no title", shortLink)
	}
	if strings.TrimSpace(card.Description) == "" {
		card.Description = "No description provided."
	}
	return fmt.Sprintf("## Trello card\n\nSource: https://trello.com/c/%s\n\n## Summary\n\n%s\n\n## Description\n\n%s",
		shortLink, card.Name, card.Description), nil
}
