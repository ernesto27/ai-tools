package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
)

const maxPostBytes = 1 << 20

type blogAPI struct {
	store *postStore
}

func newHandler(store *postStore) http.Handler {
	api := &blogAPI{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /posts", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, api.store.list())
	})
	mux.HandleFunc("POST /posts", api.savePost)
	mux.HandleFunc("GET /posts/{id}", api.getPost)
	mux.HandleFunc("PUT /posts/{id}", api.savePost)
	mux.HandleFunc("DELETE /posts/{id}", api.deletePost)
	return mux
}

func (api *blogAPI) getPost(w http.ResponseWriter, r *http.Request) {
	entry, ok := api.store.get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, errPostNotFound.Error())
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (api *blogAPI) savePost(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}

	body := http.MaxBytesReader(w, r.Body, maxPostBytes)
	defer body.Close()
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()

	var input postInput
	if err := decoder.Decode(&input); err != nil {
		writeDecodeError(w, err)
		return
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		writeDecodeError(w, err)
		return
	}

	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" || strings.TrimSpace(input.Content) == "" {
		writeError(w, http.StatusBadRequest, "title and content are required")
		return
	}
	entry, err := api.store.save(r.PathValue("id"), input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if r.Method == http.MethodPost {
		w.Header().Set("Location", "/posts/"+entry.ID)
		writeJSON(w, http.StatusCreated, entry)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (api *blogAPI) deletePost(w http.ResponseWriter, r *http.Request) {
	if err := api.store.delete(r.PathValue("id")); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeDecodeError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "request body exceeds 1 MiB")
		return
	}
	writeError(w, http.StatusBadRequest, "expected one JSON object containing title and content")
}

func writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, errPostNotFound) {
		writeError(w, http.StatusNotFound, errPostNotFound.Error())
		return
	}
	log.Printf("save post data: %v", err)
	writeError(w, http.StatusInternalServerError, "could not save post data")
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}
