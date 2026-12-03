package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gadzz/kumparan-tugas2/internal/cursor"
	"github.com/gadzz/kumparan-tugas2/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrorNotFound = errors.New("article not found")

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, dsn string, maxConns int32) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}
	cfg.MaxConns = maxConns
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "5000"
	cfg.ConnConfig.RuntimeParams["application_name"] = "article-service"

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

const (
	insertAuthorSQL = `INSERT INTO authors (id, name) VALUES ($1, $2)
		 ON CONFLICT (id) DO NOTHING`
	insertArticleSQL = `INSERT INTO articles (id, author_id, title, body, created_at)
		 VALUES ($1, $2, $3, $4, $5)`
	insertOutboxSQL  = `INSERT INTO article_outbox (article_id, op, payload) VALUES ($1, 'upsert', $2)`
	selectArticleSQL = `SELECT ar.id, ar.author_id, au.name, ar.title, ar.body, ar.created_at
		 FROM articles ar JOIN authors au ON au.id = ar.author_id
		 WHERE ar.id = $1`
	updateArticleSQL = `UPDATE articles SET title = $2, body = $3
		 WHERE id = $1
		 RETURNING id, author_id, title, body, created_at`
	selectAuthorNameSQL = `SELECT name FROM authors WHERE id = $1`
	// listAuthorsQuery joins authors so author_name is resolved the same way as
	// the other queries; filtering on ar.author_name would fail because
	// article rows do not carry that column.
	listAuthorsQuery = `SELECT DISTINCT ar.author_id FROM articles ar
		 JOIN authors au ON au.id = ar.author_id
		 WHERE au.name = $1
		 ORDER BY ar.author_id`
)

func (s *Store) Create(ctx context.Context, a *model.Article) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, insertAuthorSQL, a.AuthorID, a.AuthorName); err != nil {
		return fmt.Errorf("upsert author: %w", err)
	}

	if _, err := tx.Exec(ctx, insertArticleSQL,
		a.ID, a.AuthorID, a.Title, a.Body, a.CreatedAt); err != nil {
		return fmt.Errorf("insert article: %w", err)
	}

	payload, err := json.Marshal(a)
	if err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, insertOutboxSQL,
		a.ID, payload); err != nil {
		return fmt.Errorf("insert outbox: %w", err)
	}

	return tx.Commit(ctx)
}

func (s *Store) Get(ctx context.Context, id string) (*model.Article, error) {
	var a model.Article
	err := s.pool.QueryRow(ctx, selectArticleSQL, id).
		Scan(&a.ID, &a.AuthorID, &a.AuthorName, &a.Title, &a.Body, &a.CreatedAt)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrorNotFound
	}

	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) Update(ctx context.Context, id, title, body string) (*model.Article, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var a model.Article
	err = tx.QueryRow(ctx, updateArticleSQL, id, title, body).
		Scan(&a.ID, &a.AuthorID, &a.Title, &a.Body, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrorNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update article: %w", err)
	}

	if err := tx.QueryRow(ctx, selectAuthorNameSQL, a.AuthorID).Scan(&a.AuthorName); err != nil {
		return nil, fmt.Errorf("load author: %w", err)
	}

	payload, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, insertOutboxSQL, a.ID, payload); err != nil {
		return nil, fmt.Errorf("insert outbox: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &a, nil
}

type ListParams struct {
	AuthorID   string
	AuthorName string
	Cursor     *cursor.Cursor
	Limit      int
}

func (s *Store) ListAuthorIDs(ctx context.Context, name string) ([]string, error) {
	rows, err := s.pool.Query(ctx, listAuthorsQuery, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) List(ctx context.Context, p ListParams) (*model.ListResponse, error) {
	limit := p.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	var ids []string
	switch {
	case p.AuthorID != "" && p.AuthorName != "":
		all, err := s.ListAuthorIDs(ctx, p.AuthorName)
		if err != nil {
			return nil, err
		}
		for _, id := range all {
			if id == p.AuthorID {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return &model.ListResponse{Items: []model.Article{}}, nil
		}
	case p.AuthorID != "":
		ids = []string{p.AuthorID}
	case p.AuthorName != "":
		all, err := s.ListAuthorIDs(ctx, p.AuthorName)
		if err != nil {
			return nil, err
		}
		ids = all
		if len(ids) == 0 {
			return &model.ListResponse{Items: []model.Article{}}, nil
		}
	}

	var (
		sql  string
		args []any
	)

	fetch := limit + 1
	if len(ids) == 0 {
		sql, args = unfilteredSQL(p.Cursor, fetch)
	} else {
		sql, args = authorSQL(ids, p.Cursor, fetch)
	}

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]model.Article, 0, limit+1)
	for rows.Next() {
		var a model.Article
		if err := rows.Scan(&a.ID, &a.AuthorID, &a.AuthorName, &a.Title, &a.Body, &a.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	resp := &model.ListResponse{Items: items}
	if len(items) > limit {
		resp.Items = items[:limit]
		resp.HasMore = true
		last := resp.Items[limit-1]
		next := cursor.Encode(last.CreatedAt.UnixNano(), last.ID)
		resp.NextCursor = &next
	}
	return resp, nil
}

func unfilteredSQL(c *cursor.Cursor, limit int) (string, []any) {
	const cols = `SELECT ar.id, ar.author_id, au.name, ar.title, ar.body, ar.created_at
FROM articles ar JOIN authors au ON au.id = ar.author_id`
	if c == nil {
		return cols + `
ORDER BY ar.created_at DESC, ar.id DESC
LIMIT $1`, []any{limit}
	}
	return cols + `
WHERE (ar.created_at, ar.id) < ($1, $2)
ORDER BY ar.created_at DESC, ar.id DESC
LIMIT $3`, []any{c.Time(), c.ID, limit}
}

// Uses one bounded LATERAL index scan per author id, then merges and
// sorts at most len(ids)*limit rows. This keeps the 30% syndication author from
// forcing a global sort.
func authorSQL(ids []string, c *cursor.Cursor, limit int) (string, []any) {
	if c == nil {
		sql := `SELECT a.id, a.author_id, au.name, a.title, a.body, a.created_at
FROM unnest($1::text[]) AS aid
CROSS JOIN LATERAL (
    SELECT ar.id, ar.author_id, ar.title, ar.body, ar.created_at
    FROM articles ar
    WHERE ar.author_id = aid
    ORDER BY ar.created_at DESC, ar.id DESC
    LIMIT $2
) a
JOIN authors au ON au.id = a.author_id
ORDER BY a.created_at DESC, a.id DESC
LIMIT $2`
		return sql, []any{ids, limit}
	}
	sql := `SELECT a.id, a.author_id, au.name, a.title, a.body, a.created_at
FROM unnest($1::text[]) AS aid
CROSS JOIN LATERAL (
    SELECT ar.id, ar.author_id, ar.title, ar.body, ar.created_at
    FROM articles ar
    WHERE ar.author_id = aid
      AND (ar.created_at, ar.id) < ($3::timestamptz, $4::text)
    ORDER BY ar.created_at DESC, ar.id DESC
    LIMIT $2
) a
JOIN authors au ON au.id = a.author_id
ORDER BY a.created_at DESC, a.id DESC
LIMIT $2`
	return sql, []any{ids, limit, c.Time(), c.ID}
}

func (s *Store) ClaimOutbox(ctx context.Context, batch int, lease time.Duration) ([]OutboxRow, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx,
		`SELECT id, article_id, payload, attempts
		 FROM article_outbox
		 WHERE processed_at IS NULL AND available_at <= now()
		 ORDER BY id
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`, batch)
	if err != nil {
		return nil, err
	}
	var out []OutboxRow
	var ids []int64
	for rows.Next() {
		var r OutboxRow
		var raw []byte
		if err := rows.Scan(&r.ID, &r.ArticleID, &raw, &r.Attempts); err != nil {
			rows.Close()
			return nil, err
		}
		r.Payload = raw
		out = append(out, r)
		ids = append(ids, r.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if _, err := tx.Exec(ctx,
		`UPDATE article_outbox SET attempts = attempts + 1, available_at = now() + $2::interval
		 WHERE id = ANY($1)`, ids, lease.String()); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

// AckOutbox deletes delivered rows. Table would otherwise grow unbounded at
// ~200k rows/day.
func (s *Store) AckOutbox(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM article_outbox WHERE id = ANY($1)`, ids)
	return err
}

func (s *Store) FailOutbox(ctx context.Context, id int64, attempt int, msg string) error {
	if attempt >= 10 {
		_, err := s.pool.Exec(ctx,
			`UPDATE article_outbox SET processed_at = now(), last_error = $2 WHERE id = $1`,
			id, strings.TrimSpace(msg))
		return err
	}
	backoff := time.Duration(1<<uint(attempt)) * time.Second
	if backoff > 5*time.Minute {
		backoff = 5 * time.Minute
	}
	_, err := s.pool.Exec(ctx,
		`UPDATE article_outbox SET available_at = now() + $2::interval, last_error = $3 WHERE id = $1`,
		id, backoff.String(), strings.TrimSpace(msg))
	return err
}

type OutboxRow struct {
	ID        int64
	ArticleID string
	Payload   []byte
	Attempts  int
}
