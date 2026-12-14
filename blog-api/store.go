package main

import (
	"errors"
	"sort"
	"sync"
	"time"
)

// ErrNotFound is returned when a post does not exist.
var ErrNotFound = errors.New("post not found")

// Post is a blog post.
type Post struct {
	ID        int       `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// PostInput is the payload used to create or update a post.
type PostInput struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Author  string `json:"author"`
}

// Store is a thread-safe, in-memory post repository.
type Store struct {
	mu     sync.RWMutex
	nextID int
	posts  map[int]Post
}

// NewStore returns an empty Store.
func NewStore() *Store {
	return &Store{nextID: 1, posts: make(map[int]Post)}
}

// List returns all posts ordered by ID.
func (s *Store) List() []Post {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Post, 0, len(s.posts))
	for _, p := range s.posts {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Get returns a post by ID.
func (s *Store) Get(id int) (Post, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.posts[id]
	if !ok {
		return Post{}, ErrNotFound
	}
	return p, nil
}

// Create adds a new post.
func (s *Store) Create(in PostInput) Post {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	p := Post{
		ID:        s.nextID,
		Title:     in.Title,
		Content:   in.Content,
		Author:    in.Author,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.posts[p.ID] = p
	s.nextID++
	return p
}

// Update replaces the fields of an existing post.
func (s *Store) Update(id int, in PostInput) (Post, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.posts[id]
	if !ok {
		return Post{}, ErrNotFound
	}
	p.Title = in.Title
	p.Content = in.Content
	p.Author = in.Author
	p.UpdatedAt = time.Now().UTC()
	s.posts[id] = p
	return p, nil
}

// Delete removes a post by ID.
func (s *Store) Delete(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.posts[id]; !ok {
		return ErrNotFound
	}
	delete(s.posts, id)
	return nil
}
