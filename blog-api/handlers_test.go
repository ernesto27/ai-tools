package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	return NewServer(NewStore())
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, want, rec.Body.String())
	}
}

func TestHealth(t *testing.T) {
	rec := do(t, newTestServer(t), http.MethodGet, "/health", "")
	expectStatus(t, rec, http.StatusOK)
}

func TestPostLifecycle(t *testing.T) {
	h := newTestServer(t)
	valid := `{"title":"Hello","content":"First post","author":"Ana"}`

	// Create
	rec := do(t, h, http.MethodPost, "/posts", valid)
	expectStatus(t, rec, http.StatusCreated)
	var created Post
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID != 1 || created.Title != "Hello" {
		t.Fatalf("unexpected created post: %+v", created)
	}

	// Get
	rec = do(t, h, http.MethodGet, "/posts/1", "")
	expectStatus(t, rec, http.StatusOK)

	// List
	rec = do(t, h, http.MethodGet, "/posts", "")
	expectStatus(t, rec, http.StatusOK)
	var list []Post
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatalf("list = %s (err=%v), want 1 post", rec.Body.String(), err)
	}

	// Update
	rec = do(t, h, http.MethodPut, "/posts/1", `{"title":"Edited","content":"Body","author":"Ana"}`)
	expectStatus(t, rec, http.StatusOK)
	var updated Post
	_ = json.Unmarshal(rec.Body.Bytes(), &updated)
	if updated.Title != "Edited" {
		t.Fatalf("update title = %q, want Edited", updated.Title)
	}

	// Delete
	rec = do(t, h, http.MethodDelete, "/posts/1", "")
	expectStatus(t, rec, http.StatusNoContent)

	// Gone
	rec = do(t, h, http.MethodGet, "/posts/1", "")
	expectStatus(t, rec, http.StatusNotFound)
}

func TestListEmptyReturnsArray(t *testing.T) {
	rec := do(t, newTestServer(t), http.MethodGet, "/posts", "")
	expectStatus(t, rec, http.StatusOK)
	if got := rec.Body.String(); got != "[]\n" {
		t.Fatalf("body = %q, want []", got)
	}
}

func TestCreateValidation(t *testing.T) {
	h := newTestServer(t)
	cases := map[string]string{
		"missing title":  `{"content":"x","author":"a"}`,
		"blank content":  `{"title":"t","content":"   ","author":"a"}`,
		"missing author": `{"title":"t","content":"x"}`,
		"unknown field":  `{"title":"t","content":"x","author":"a","extra":1}`,
		"malformed JSON": `{"title":`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			expectStatus(t, do(t, h, http.MethodPost, "/posts", body), http.StatusBadRequest)
		})
	}
}

func TestNotFoundAndBadID(t *testing.T) {
	h := newTestServer(t)
	expectStatus(t, do(t, h, http.MethodGet, "/posts/99", ""), http.StatusNotFound)
	expectStatus(t, do(t, h, http.MethodPut, "/posts/99", `{"title":"t","content":"c","author":"a"}`), http.StatusNotFound)
	expectStatus(t, do(t, h, http.MethodDelete, "/posts/99", ""), http.StatusNotFound)
	expectStatus(t, do(t, h, http.MethodGet, "/posts/abc", ""), http.StatusBadRequest)
	expectStatus(t, do(t, h, http.MethodGet, "/posts/0", ""), http.StatusBadRequest)
}
