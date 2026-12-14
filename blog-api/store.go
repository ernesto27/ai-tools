package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

var errPostNotFound = errors.New("post not found")

type postInput struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

type post struct {
	ID string `json:"id"`
	postInput
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type postStore struct {
	path  string
	mu    sync.RWMutex
	posts map[string]post
}

func openStore(path string) (*postStore, error) {
	store := &postStore{path: path, posts: make(map[string]post)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &store.posts); err != nil {
		return nil, err
	}
	if store.posts == nil {
		return nil, errors.New("expected a post data object")
	}
	return store, nil
}

func (s *postStore) list() []post {
	s.mu.RLock()
	posts := make([]post, 0, len(s.posts))
	for _, entry := range s.posts {
		posts = append(posts, entry)
	}
	s.mu.RUnlock()

	slices.SortFunc(posts, func(a, b post) int {
		if order := b.CreatedAt.Compare(a.CreatedAt); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return posts
}

func (s *postStore) get(id string) (post, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, ok := s.posts[id]
	return entry, ok
}

// An empty ID creates a post. A supplied ID replaces an existing post.
func (s *postStore) save(id string, input postInput) (post, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	entry, exists := s.posts[id]
	if id == "" {
		for {
			id = rand.Text()
			if _, taken := s.posts[id]; !taken {
				break
			}
		}
		entry = post{ID: id, CreatedAt: now}
	} else if !exists {
		return post{}, errPostNotFound
	}

	entry.postInput = input
	entry.UpdatedAt = now
	next := maps.Clone(s.posts)
	next[id] = entry
	if err := s.commit(next); err != nil {
		return post{}, err
	}
	return entry, nil
}

func (s *postStore) delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.posts[id]; !exists {
		return errPostNotFound
	}
	next := maps.Clone(s.posts)
	delete(next, id)
	return s.commit(next)
}

// commit is called with the write lock held. Readers see a change after it is stored.
func (s *postStore) commit(next map[string]post) error {
	file, err := os.CreateTemp(filepath.Dir(s.path), ".posts-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()

	if err := json.NewEncoder(file).Encode(next); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), s.path); err != nil {
		return err
	}
	s.posts = next
	return nil
}
