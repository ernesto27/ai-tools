package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func request(t *testing.T, handler http.Handler, method, path, mediaType, body string, wantStatus int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if mediaType != "" {
		req.Header.Set("Content-Type", mediaType)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != wantStatus {
		t.Fatalf("%s %s returned %d, want %d. Body: %s", method, path, res.Code, wantStatus, res.Body)
	}
	return res
}

func handlerAt(t *testing.T, path string) http.Handler {
	t.Helper()
	store, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	return newHandler(store)
}

func responsePost(t *testing.T, res *httptest.ResponseRecorder) post {
	t.Helper()
	var entry post
	if err := json.Unmarshal(res.Body.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestPostLifecyclePersists(t *testing.T) {
	file := filepath.Join(t.TempDir(), "posts.json")
	handler := handlerAt(t, file)
	res := request(t, handler, "GET", "/posts", "", "", 200)
	if strings.TrimSpace(res.Body.String()) != "[]" {
		t.Fatalf("empty list returned %q", res.Body.String())
	}

	res = request(t, handler, "POST", "/posts", "application/json", `{"title":" First ","content":"First body"}`, 201)
	created := responsePost(t, res)
	location := res.Header().Get("Location")
	if created.ID == "" || created.Title != "First" || created.Content != "First body" ||
		created.CreatedAt.IsZero() || !created.UpdatedAt.Equal(created.CreatedAt) ||
		location != "/posts/"+created.ID {
		t.Fatalf("unexpected create response %s with Location %q", res.Body, location)
	}
	res = request(t, handler, "POST", "/posts", "application/json", `{"title":"Second","content":"Second body"}`, 201)
	second := responsePost(t, res)

	handler = handlerAt(t, file)
	res = request(t, handler, "GET", "/posts", "", "", 200)
	var posts []post
	if err := json.Unmarshal(res.Body.Bytes(), &posts); err != nil {
		t.Fatal(err)
	}
	firstID, secondID := second.ID, created.ID
	if created.CreatedAt.After(second.CreatedAt) || (created.CreatedAt.Equal(second.CreatedAt) && created.ID < second.ID) {
		firstID, secondID = created.ID, second.ID
	}
	if len(posts) != 2 || posts[0].ID != firstID || posts[1].ID != secondID {
		t.Fatalf("unexpected list order or contents: %s", res.Body)
	}
	res = request(t, handler, "GET", location, "", "", 200)
	if got := responsePost(t, res); got != created {
		t.Fatalf("reopened post was %+v, want %+v", got, created)
	}
	res = request(t, handler, "PUT", location, "application/json", `{"title":"Updated","content":"New body"}`, 200)
	updated := responsePost(t, res)
	if updated.ID != created.ID || updated.CreatedAt != created.CreatedAt || updated.UpdatedAt.Before(created.UpdatedAt) ||
		updated.Title != "Updated" || updated.Content != "New body" {
		t.Fatalf("unexpected updated post: %+v", updated)
	}

	handler = handlerAt(t, file)
	res = request(t, handler, "GET", location, "", "", 200)
	if got := responsePost(t, res); got != updated {
		t.Fatalf("reopened post was %+v, want %+v", got, updated)
	}
	res = request(t, handler, "DELETE", location, "", "", 204)
	if res.Body.Len() != 0 {
		t.Fatalf("delete returned a body: %s", res.Body)
	}
	handler = handlerAt(t, file)
	request(t, handler, "GET", location, "", "", 404)
	request(t, handler, "PUT", location, "application/json", `{"title":"Absent","content":"Missing"}`, 404)
	request(t, handler, "DELETE", location, "", "", 404)
	request(t, handler, "GET", "/posts/"+second.ID, "", "", 200)
}

func TestRejectInvalidPosts(t *testing.T) {
	handler := handlerAt(t, filepath.Join(t.TempDir(), "posts.json"))
	cases := []struct {
		name, mediaType, body string
		status                int
	}{
		{"media type", "text/plain", `{}`, 415},
		{"malformed", "application/json", `{"title":`, 400},
		{"missing content", "application/json", `{"title":"hello"}`, 400},
		{"blank content", "application/json", `{"title":"hello","content":" "}`, 400},
		{"unknown field", "application/json", `{"title":"hello","content":"world","id":"custom"}`, 400},
		{"extra value", "application/json", `{"title":"hello","content":"world"} {}`, 400},
		{"oversized", "application/json", `{"title":"hello","content":"` + strings.Repeat("a", maxPostBytes) + `"}`, 413},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := request(t, handler, "POST", "/posts", tc.mediaType, tc.body, tc.status)
			var problem map[string]string
			if err := json.Unmarshal(res.Body.Bytes(), &problem); err != nil || problem["error"] == "" {
				t.Fatalf("expected JSON error, got %q", res.Body)
			}
		})
	}
	res := request(t, handler, "GET", "/posts", "", "", 200)
	if strings.TrimSpace(res.Body.String()) != "[]" {
		t.Fatalf("invalid requests changed the post list: %s", res.Body)
	}
}

func TestFailedWriteKeepsPreviousPost(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "posts.json")
	handler := handlerAt(t, file)
	res := request(t, handler, "POST", "/posts", "application/json", `{"title":"Original","content":"Body"}`, 201)
	created := responsePost(t, res)
	location := res.Header().Get("Location")
	if err := os.Rename(file, filepath.Join(dir, "backup.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0o700); err != nil {
		t.Fatal(err)
	}

	request(t, handler, "PUT", location, "application/json", `{"title":"Updated","content":"New body"}`, 500)
	request(t, handler, "DELETE", location, "", "", 500)
	res = request(t, handler, "GET", location, "", "", 200)
	if got := responsePost(t, res); got != created {
		t.Fatalf("failed writes changed the post: %+v", got)
	}
}
