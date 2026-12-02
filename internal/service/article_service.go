package service

import (
	"context"

	"github.com/gadzz/kumparan-tugas2/internal/domain"
)

// ArticleService implements domain.ArticleService.
type ArticleService struct {
	repo   domain.ArticleRepository
	search domain.SearchRepository
}

func NewArticleService(repo domain.ArticleRepository, search domain.SearchRepository) *ArticleService {
	return &ArticleService{repo: repo, search: search}
}

var _ domain.ArticleService = (*ArticleService)(nil)

// Create writes to Postgres (with outbox) and optionally warms the cache.
//
// TODO: validate input, generate id, persist, invalidate caches.
func (s *ArticleService) Create(ctx context.Context, a *domain.Article) error {
	return nil
}

// Get reads a single article.
//
// TODO: cache-aside via Redis; fall back to Postgres on miss.
func (s *ArticleService) Get(ctx context.Context, id string) (*domain.Article, error) {
	return nil, nil
}

// List reads the feed.
//
// TODO: choose Postgres (consistent, keyset) vs OpenSearch (search),
// optionally cache page results.
func (s *ArticleService) List(ctx context.Context, f domain.Filter) (domain.Page, error) {
	return domain.Page{}, nil
}
