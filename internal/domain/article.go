package domain

import (
	"context"
	"time"
)

// Author is an article writer.
type Author struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Article is the canonical read model.
type Article struct {
	ID         string    `json:"id"`
	AuthorID   string    `json:"author_id"`
	AuthorName string    `json:"author_name"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}

// OutboxEvent is a pending write to be replicated into OpenSearch.
type OutboxEvent struct {
	ID          int64
	ArticleID   string
	EventType   string
	CreatedAt   time.Time
	ProcessedAt *time.Time
}

const (
	EventArticleCreated = "article.created"
	EventArticleUpdated = "article.updated"
	EventArticleDeleted = "article.deleted"
)

// Cursor is the keyset pagination token. It mirrors the OpenSearch
// index sort of ["created_at", "id"] with ["desc", "desc"].
type Cursor struct {
	CreatedAt time.Time
	ID        string
}

// Filter holds feed query parameters.
type Filter struct {
	AuthorID string
	Query    string // full-text search term, optional
	Limit    int
	Cursor   *Cursor
	SortAsc  bool
}

// Page is a single page of results plus the cursor for the next page.
type Page struct {
	Items      []Article
	NextCursor *Cursor
}

// ArticleRepository is the Postgres-backed source of truth.
type ArticleRepository interface {
	Create(ctx context.Context, a *Article) error
	GetByID(ctx context.Context, id string) (*Article, error)
	List(ctx context.Context, f Filter) (Page, error)
	ListByAuthor(ctx context.Context, authorID string, f Filter) (Page, error)
}

// OutboxRepository manages the transactional outbox.
type OutboxRepository interface {
	// ClaimBatch atomically claims up to limit unprocessed rows.
	ClaimBatch(ctx context.Context, limit int) ([]OutboxEvent, error)
	// MarkProcessed clears processed_at for the given ids.
	MarkProcessed(ctx context.Context, ids []int64) error
}

// SearchRepository is the OpenSearch-backed read path.
type SearchRepository interface {
	Index(ctx context.Context, a *Article) error
	Delete(ctx context.Context, id string) error
	Search(ctx context.Context, f Filter) (Page, error)
}

// ArticleService exposes application use cases.
type ArticleService interface {
	Create(ctx context.Context, a *Article) error
	Get(ctx context.Context, id string) (*Article, error)
	List(ctx context.Context, f Filter) (Page, error)
}
