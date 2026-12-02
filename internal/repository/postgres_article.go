package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gadzz/kumparan-tugas2/internal/domain"
)

// PostgresArticleRepository implements domain.ArticleRepository.
type PostgresArticleRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresArticleRepository(pool *pgxpool.Pool) *PostgresArticleRepository {
	return &PostgresArticleRepository{pool: pool}
}

var _ domain.ArticleRepository = (*PostgresArticleRepository)(nil)

// Create inserts an article and appends an outbox event in the same tx.
//
// TODO: BEGIN; INSERT INTO articles ...; INSERT INTO article_outbox ...
func (r *PostgresArticleRepository) Create(ctx context.Context, a *domain.Article) error {
	return nil
}

// GetByID joins authors to populate AuthorName.
//
// TODO: SELECT ... FROM articles JOIN authors ...
func (r *PostgresArticleRepository) GetByID(ctx context.Context, id string) (*domain.Article, error) {
	return nil, nil
}

// List returns the newest-first global feed with keyset pagination.
//
// TODO: WHERE (created_at, id) < ($cursor_created_at, $cursor_id) ORDER BY created_at DESC, id DESC LIMIT n+1
func (r *PostgresArticleRepository) List(ctx context.Context, f domain.Filter) (domain.Page, error) {
	return domain.Page{}, nil
}

// ListByAuthor returns the newest-first feed scoped to one author.
//
// TODO: same keyset predicate, plus author_id = $1
func (r *PostgresArticleRepository) ListByAuthor(ctx context.Context, authorID string, f domain.Filter) (domain.Page, error) {
	return domain.Page{}, nil
}

// PostgresOutboxRepository implements domain.OutboxRepository.
type PostgresOutboxRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresOutboxRepository(pool *pgxpool.Pool) *PostgresOutboxRepository {
	return &PostgresOutboxRepository{pool: pool}
}

var _ domain.OutboxRepository = (*PostgresOutboxRepository)(nil)

// ClaimBatch claims unprocessed rows.
//
// TODO: SELECT ... FROM article_outbox WHERE processed_at IS NULL ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED
func (r *PostgresOutboxRepository) ClaimBatch(ctx context.Context, limit int) ([]domain.OutboxEvent, error) {
	return nil, nil
}

// MarkProcessed stamps processed_at on the given rows.
//
// TODO: UPDATE article_outbox SET processed_at = NOW() WHERE id = ANY($1)
func (r *PostgresOutboxRepository) MarkProcessed(ctx context.Context, ids []int64) error {
	return nil
}
