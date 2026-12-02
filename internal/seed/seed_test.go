package seed

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const testDatabaseName = "articles_test"

// CreateTestDatabase creates the throwaway database used by TestSeed.
func CreateTestDatabase(ctx context.Context, dsn string) error {
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		return err
	}

	config.Database = "postgres"

	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	_, err = conn.Exec(ctx, "CREATE DATABASE "+testDatabaseName)
	return err
}

// TestSeed creates a temp database, runs Run with a 10-article config, then
// asserts the Postgres tables grew.
//
// OpenSearch is stubbed with httptest, so this test only needs Postgres.
func TestSeed(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://kumparan:kumparan@localhost:5432/kumparan?sslmode=disable"
	}

	// Fresh temp database.
	dropTestDatabase(ctx, dsn)
	if err := CreateTestDatabase(ctx, dsn); err != nil {
		t.Skipf("postgres not reachable (%v); run `make up` first", err)
	}
	t.Cleanup(func() { dropTestDatabase(context.Background(), dsn) })

	testDSN, err := withDatabase(dsn, testDatabaseName)
	if err != nil {
		t.Fatalf("build test dsn: %v", err)
	}

	pool, err := pgxpool.New(ctx, testDSN)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := applyMigration(ctx, pool); err != nil {
		t.Fatalf("apply migration: %v", err)
	}

	beforeArticles, err := countRows(ctx, pool, "articles")
	if err != nil {
		t.Fatalf("count articles before: %v", err)
	}
	beforeAuthors, err := countRows(ctx, pool, "authors")
	if err != nil {
		t.Fatalf("count authors before: %v", err)
	}
	if beforeArticles != 0 || beforeAuthors != 0 {
		t.Fatalf("expected empty tables, got articles=%d authors=%d", beforeArticles, beforeAuthors)
	}

	// Stub OpenSearch: Run only needs index create + bulk to succeed.
	osStub := newOpenSearchStub()
	defer osStub.Close()

	const wantArticles = 10
	err = Run(ctx, Config{
		DSN:       testDSN,
		OSURL:     osStub.URL,
		OSIndex:   "articles_seed_test",
		Articles:  wantArticles,
		StartTime: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("seed run: %v", err)
	}

	afterArticles, err := countRows(ctx, pool, "articles")
	if err != nil {
		t.Fatalf("count articles after: %v", err)
	}
	afterAuthors, err := countRows(ctx, pool, "authors")
	if err != nil {
		t.Fatalf("count authors after: %v", err)
	}

	if got := afterArticles - beforeArticles; got != wantArticles {
		t.Fatalf("articles table should grow by %d, got %d (before=%d after=%d)",
			wantArticles, got, beforeArticles, afterArticles)
	}
	if afterAuthors <= beforeAuthors {
		t.Fatalf("authors table should grow, before=%d after=%d", beforeAuthors, afterAuthors)
	}

	// Light validation of the seeded rows.
	var emptyTitle, emptyBody, orphan int
	err = pool.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE a.title = ''),
			count(*) FILTER (WHERE a.body = ''),
			count(*) FILTER (WHERE au.id IS NULL)
		FROM articles a
		LEFT JOIN authors au ON au.id = a.author_id
	`).Scan(&emptyTitle, &emptyBody, &orphan)
	if err != nil {
		t.Fatalf("validate seeded rows: %v", err)
	}
	if emptyTitle != 0 || emptyBody != 0 || orphan != 0 {
		t.Fatalf("invalid rows: empty_title=%d empty_body=%d orphan_author=%d",
			emptyTitle, emptyBody, orphan)
	}
}

// newOpenSearchStub accepts the index-management and bulk calls Run makes.
func newOpenSearchStub() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)

		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/_bulk" {
			_, _ = w.Write([]byte(`{"took":1,"errors":false,"items":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"acknowledged":true}`))
	}))
}

// withDatabase rewrites the database name in a URL-style DSN.
//
// pgx.Config.ConnString() keeps the original DSN string, so overriding
// Config.Database alone would still connect to the original database.
func withDatabase(dsn, db string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return "", fmt.Errorf("DSN must be a postgres:// URL: %q", dsn)
	}
	u.Path = "/" + db
	return u.String(), nil
}

func dropTestDatabase(ctx context.Context, dsn string) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return
	}
	cfg.Database = "postgres"

	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return
	}
	defer conn.Close(ctx)

	_, _ = conn.Exec(ctx, "DROP DATABASE IF EXISTS "+testDatabaseName+" WITH (FORCE)")
}

func applyMigration(ctx context.Context, pool *pgxpool.Pool) error {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return fmt.Errorf("resolve caller path")
	}
	path := filepath.Join(filepath.Dir(file), "..", "..", "migrations", "001_init.sql")

	sqlBytes, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, string(sqlBytes))
	return err
}

func countRows(ctx context.Context, pool *pgxpool.Pool, table string) (int, error) {
	var n int
	err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n)
	return n, err
}
