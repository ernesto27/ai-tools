package trello

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestLoadTask(t *testing.T) {
	const cardURL = "https://trello.com/c/Ab12Cd34"
	const taskPrefix = "## Trello card\n\nSource: " + cardURL +
		"\n\n## Summary\n\nFix login\n\n## Description\n\n"
	const privateBody = "private response details"

	tests := []struct {
		name      string
		url       string
		omitToken bool
		status    int
		body      string
		location  string
		wantTask  string
		wantError string
	}{
		{
			name: "preserves card Markdown",
			url:  cardURL + "/fix-login?source=board#details", status: http.StatusOK,
			body:     `{"name":"Fix login","desc":"- Keep redirects\n- Add a test"}`,
			wantTask: taskPrefix + "- Keep redirects\n- Add a test",
		},
		{
			name: "accepts a short link with no description",
			url:  cardURL, status: http.StatusOK, body: `{"name":"Fix login","desc":""}`,
			wantTask: taskPrefix + "No description provided.",
		},
		{
			name: "rejects another host",
			url:  "https://example.com/c/Ab12Cd34", wantError: "expected an HTTPS Trello card URL",
		},
		{
			name: "rejects a board link",
			url:  "https://trello.com/b/Ab12Cd34", wantError: "expected a Trello card URL with /c/<shortLink>",
		},
		{
			name: "rejects a blank token",
			url:  cardURL, omitToken: true, wantError: "Trello requires an API key and token",
		},
		{
			name: "reports unauthorized without including the response body",
			url:  cardURL, status: http.StatusUnauthorized, body: privateBody, wantError: "HTTP 401",
		},
		{
			name: "does not follow redirects",
			url:  cardURL, status: http.StatusFound, location: "https://example.com/", wantError: "HTTP 302",
		},
		{
			name: "rejects invalid JSON",
			url:  cardURL, status: http.StatusOK, body: "{", wantError: "invalid JSON response",
		},
		{
			name: "rejects a card with no title",
			url:  cardURL, status: http.StatusOK, body: `{"desc":"details"}`, wantError: "has no title",
		},
		{
			name: "rejects an oversized response",
			url:  cardURL, status: http.StatusOK, body: strings.Repeat("x", (2<<20)+1),
			wantError: "response exceeds 2 MiB",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := " fixture-token "
			if tt.omitToken {
				token = " "
			}
			source := NewSource(" fixture-key ", token).(trello)
			requests := 0
			source.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				requests++
				if tt.status == 0 || requests > 1 {
					t.Fatalf("unexpected HTTP request: %s %s", req.Method, req.URL)
				}
				const endpoint = "https://api.trello.com/1/cards/Ab12Cd34?fields=name,desc"
				if req.Method != http.MethodGet || req.URL.String() != endpoint {
					t.Fatalf("request = %s %s, want GET %s", req.Method, req.URL, endpoint)
				}
				const auth = `OAuth oauth_consumer_key="fixture-key", oauth_token="fixture-token"`
				if req.Header.Get("Authorization") != auth {
					t.Fatal("unexpected Authorization header")
				}

				header := make(http.Header)
				if tt.location != "" {
					header.Set("Location", tt.location)
				}
				return &http.Response{
					StatusCode: tt.status,
					Header:     header,
					Body:       io.NopCloser(strings.NewReader(tt.body)),
				}, nil
			})

			task, err := source.LoadTask(t.Context(), tt.url)
			if tt.status != 0 && requests != 1 {
				t.Fatalf("made %d HTTP requests, want 1", requests)
			}
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("LoadTask() error = %v, want %q", err, tt.wantError)
				}
				if task != "" || strings.Contains(err.Error(), privateBody) {
					t.Fatal("LoadTask() returned content from a failed request")
				}
				return
			}
			if err != nil || task != tt.wantTask {
				t.Fatalf("LoadTask() = %q, %v, want %q", task, err, tt.wantTask)
			}
		})
	}
}
