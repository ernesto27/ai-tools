package githubissue

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestIssueEndpoint(t *testing.T) {
	const endpoint = "https://api.github.com/repos/acme/tool/issues/42"
	for _, input := range []string{
		"https://github.com/acme/tool/issues/42",
		" https://GITHUB.COM/acme/tool/issues/42/?foo=bar#issuecomment-1 ",
	} {
		got, err := issueEndpoint(input)
		if err != nil || got != endpoint {
			t.Errorf("issueEndpoint(%q) = %q, %v", input, got, err)
		}
	}
	for _, input := range []string{
		"", "%", "//github.com/acme/tool/issues/42",
		"http://github.com/acme/tool/issues/42",
		"https://github.com.example/acme/tool/issues/42",
		"https://user@github.com/acme/tool/issues/42",
		"https://github.com:443/acme/tool/issues/42",
		"https://github.com/acme/tool/pull/42",
		"https://github.com/acme/tool/issues/0",
		"https://github.com/acme/tool/issues/042",
		"https://github.com/acme/tool/issues/42/extra",
		"https://github.com/acme/tool%2Fother/issues/42",
		"https://github.com/acme/../issues/42",
		"https://github.com/acme/./issues/42",
	} {
		t.Run(input, func(t *testing.T) {
			s := NewSource("").(source)
			s.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				t.Fatal("invalid input made an HTTP request")
				return nil, nil
			})
			if got, err := s.LoadTask(t.Context(), input); err == nil || got != "" {
				t.Errorf("LoadTask(%q) = %q, %v", input, got, err)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestLoadTask(t *testing.T) {
	const issueURL = "https://github.com/acme/tool/issues/42"
	const apiURL = "https://api.github.com/repos/acme/tool/issues/42"
	const secret = "fixture-token"
	const privateBody = "private response details"
	for _, tc := range []struct {
		name, token, body, task, errorText string
		status                             int
	}{
		{name: "public", status: 200, body: `{"title":"Fix login","body":"Use **new** flow.\n","comments":1}`, task: "Fix login\n\nUse **new** flow.\n"},
		{name: "private", token: " " + secret + " ", status: 200, body: `{"title":"Fix login","body":"Private task"}`, task: "Fix login\n\nPrivate task"},
		{name: "blank token", token: " \t", status: 200, body: `{"title":"Fix login"}`, task: "Fix login"},
		{name: "null body", status: 200, body: `{"title":"Fix login","body":null}`, task: "Fix login"},
		{name: "blank body", status: 200, body: `{"title":"Fix login","body":"\n "}`, task: "Fix login"},
		{name: "trim title preserve body", status: 200, body: `{"title":" Fix login ","body":"  indented\n"}`, task: "Fix login\n\n  indented\n"},
		{name: "pull request", status: 200, body: `{"title":"Branch","pull_request":{}}`, errorText: "identifies a pull request"},
		{name: "null pull request field", status: 200, body: `{"title":"Branch","pull_request":null}`, errorText: "identifies a pull request"},
		{name: "missing title", status: 200, body: `{"body":"Task"}`, errorText: "has no title"},
		{name: "blank title", status: 200, body: `{"title":" \n"}`, errorText: "has no title"},
		{name: "invalid JSON", status: 200, body: `{"title":`, errorText: "invalid JSON"},
		{name: "invalid title type", status: 200, body: `{"title":42}`, errorText: "invalid JSON"},
		{name: "invalid body type", status: 200, body: `{"title":"Task","body":[]}`, errorText: "invalid JSON"},
		{name: "trailing JSON", status: 200, body: `{"title":"Task"}{}`, errorText: "invalid JSON"},
		{name: "oversized", status: 200, body: strings.Repeat("x", (2<<20)+1), errorText: "exceeds 2 MiB"},
		{name: "at response limit", status: 200, body: `{"title":"Task"}` + strings.Repeat(" ", (2<<20)-len(`{"title":"Task"}`)), task: "Task"},
		{name: "not found", token: secret, status: 404, body: secret + privateBody, errorText: "HTTP 404"},
		{name: "rate limited", status: 429, errorText: "HTTP 429"},
		{name: "redirect", token: secret, status: 301, errorText: "HTTP 301"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewSource(tc.token).(source)
			if s.client.Timeout != 30*time.Second {
				t.Fatal("expected a 30-second client timeout")
			}
			calls := 0
			s.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				if calls > 1 {
					t.Fatal("unexpected additional HTTP request")
				}
				if req.Method != http.MethodGet || req.URL.String() != apiURL {
					t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
				}
				if req.Header.Get("Accept") != "application/vnd.github+json" ||
					req.Header.Get("X-GitHub-Api-Version") != "2026-03-10" {
					t.Fatal("missing GitHub REST headers")
				}
				var authorization string
				if strings.TrimSpace(tc.token) != "" {
					authorization = "Bearer " + strings.TrimSpace(tc.token)
				}
				if req.Header.Get("Authorization") != authorization {
					t.Fatal("wrong authorization")
				}
				return &http.Response{
					StatusCode: tc.status,
					Header:     http.Header{"Location": {"https://elsewhere.invalid/issue"}},
					Body:       io.NopCloser(strings.NewReader(tc.body)),
				}, nil
			})
			task, err := s.LoadTask(t.Context(), issueURL)
			if calls != 1 {
				t.Fatalf("requests = %d, want 1", calls)
			}
			if tc.errorText != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errorText) ||
					strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), privateBody) || task != "" {
					t.Fatal("expected a sanitized provider error with no task")
				}
				return
			}
			if err != nil || task != tc.task {
				t.Fatalf("LoadTask() = %q, %v", task, err)
			}
		})
	}
}

func TestLoadTaskTransportError(t *testing.T) {
	s := NewSource("").(source)
	cause := errors.New("fixture network failure")
	s.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, cause
	})
	_, err := s.LoadTask(t.Context(), "https://github.com/acme/tool/issues/42")
	if !errors.Is(err, cause) {
		t.Fatalf("LoadTask() error = %v, want wrapped transport error", err)
	}
}

func TestLoadTaskCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	s := NewSource("").(source)
	s.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		cancel()
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	_, err := s.LoadTask(ctx, "https://github.com/acme/tool/issues/42")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("LoadTask() error = %v, want cancellation", err)
	}
}

func TestLoadTaskMalformedRedirect(t *testing.T) {
	const sensitive = "private-redirect-content"
	s := NewSource(sensitive).(source)
	requests := 0
	s.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		requests++
		return &http.Response{
			StatusCode: http.StatusMovedPermanently,
			Header:     http.Header{"Location": {"https://elsewhere.invalid/" + sensitive + "%zz"}},
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	})
	task, err := s.LoadTask(t.Context(), "https://github.com/acme/tool/issues/42")
	if err == nil || task != "" || strings.Contains(err.Error(), sensitive) || requests != 1 {
		t.Fatal("expected a sanitized error without following the malformed redirect")
	}
}

type failingBody struct {
	cause  error
	closed bool
}

func (b *failingBody) Read([]byte) (int, error) { return 0, b.cause }
func (b *failingBody) Close() error             { b.closed = true; return nil }

func TestLoadTaskReadError(t *testing.T) {
	cause := errors.New("private-response-content")
	body := &failingBody{cause: cause}
	s := NewSource("").(source)
	s.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
	})
	task, err := s.LoadTask(t.Context(), "https://github.com/acme/tool/issues/42")
	if !errors.Is(err, cause) || strings.Contains(err.Error(), cause.Error()) || task != "" || !body.closed {
		t.Fatal("expected a sanitized wrapped read error and closed response body")
	}
}
