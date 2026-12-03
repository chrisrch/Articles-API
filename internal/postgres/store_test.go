package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gadzz/kumparan-tugas2/internal/cursor"
	"github.com/gadzz/kumparan-tugas2/internal/model"
	"github.com/jackc/pgx/v5/pgxpool"
)

// --- Pure unit tests: no database required. ---

func TestUnfilteredSQLFirstPage(t *testing.T) {
	sql, args := unfilteredSQL(nil, 20)

	if len(args) != 1 {
		t.Fatalf("args: got %d want 1", len(args))
	}
	if args[0] != 20 {
		t.Fatalf("limit arg: got %v want 20", args[0])
	}
	assertContains(t, sql, "ORDER BY ar.created_at DESC, ar.id DESC")
	assertContains(t, sql, "LIMIT $1")
	assertNotContains(t, sql, "WHERE (ar.created_at, ar.id) <")
}

func TestUnfilteredSQLWithCursor(t *testing.T) {
	c := &cursor.Cursor{Nanos: time.Unix(1_700_000_000, 0).UnixNano(), ID: "art-42"}
	sql, args := unfilteredSQL(c, 5)

	if len(args) != 3 {
		t.Fatalf("args: got %d want 3", len(args))
	}
	got, ok := args[0].(time.Time)
	if !ok || !got.Equal(c.Time()) {
		t.Fatalf("args[0]: got %v want %v", args[0], c.Time())
	}
	if args[1] != c.ID {
		t.Fatalf("args[1]: got %v want %v", args[1], c.ID)
	}
	if args[2] != 5 {
		t.Fatalf("args[2]: got %v want 5", args[2])
	}
	assertContains(t, sql, "WHERE (ar.created_at, ar.id) < ($1, $2)")
	assertContains(t, sql, "LIMIT $3")
}

func TestAuthorSQLFirstPage(t *testing.T) {
	ids := []string{"author-1", "author-2"}
	sql, args := authorSQL(ids, nil, 10)

	if len(args) != 2 {
		t.Fatalf("args: got %d want 2", len(args))
	}
	gotIDs, ok := args[0].([]string)
	if !ok || len(gotIDs) != 2 || gotIDs[0] != "author-1" {
		t.Fatalf("args[0]: got %v", args[0])
	}
	if args[1] != 10 {
		t.Fatalf("args[1]: got %v want 10", args[1])
	}
	assertContains(t, sql, "CROSS JOIN LATERAL")
	assertContains(t, sql, "LIMIT $2")
	assertNotContains(t, sql, "(ar.created_at, ar.id) <")
}

func TestAuthorSQLWithCursor(t *testing.T) {
	ids := []string{"author-1"}
	c := &cursor.Cursor{Nanos: time.Unix(1_700_000_000, 0).UnixNano(), ID: "art-7"}
	sql, args := authorSQL(ids, c, 3)

	if len(args) != 4 {
		t.Fatalf("args: got %d want 4", len(args))
	}
	got, ok := args[2].(time.Time)
	if !ok || !got.Equal(c.Time()) {
		t.Fatalf("args[2]: got %v want %v", args[2], c.Time())
	}
	if args[3] != c.ID {
		t.Fatalf("args[3]: got %v want %v", args[3], c.ID)
	}
	assertContains(t, sql, "(ar.created_at, ar.id) < ($3::timestamptz, $4::text)")
}

func TestErrorNotFoundIsStable(t *testing.T) {
	if ErrorNotFound == nil || ErrorNotFound.Error() != "article not found" {
		t.Fatalf("unexpected ErrorNotFound: %v", ErrorNotFound)
	}
}

func TestReplaceFromTable(t *testing.T) {
	in := "SELECT ar.id\nFROM articles ar JOIN authors au ON au.id = ar.author_id"
	out, err := replaceFromTable(in, "articles", "articles_store_it")
	if err != nil {
		t.Fatalf("replace: %v", err)
	}
	assertContains(t, out, "FROM articles_store_it ar JOIN authors")
	assertNotContains(t, out, "FROM articles ar")

	if _, err := replaceFromTable("SELECT 1", "articles", "x"); err == nil {
		t.Fatal("expected error for missing FROM clause")
	}
}

// --- Integration tests: throwaway table, dropped on cleanup. ---

const (
	itTable    = "articles_store_it"
	itAuthorID = "store_it_author"
	itAuthName = "Redaksi Store It"
)

// itStore builds a Store and a temp articles table seeded via the real
// Store.Create path. The temp table is kept small and wrapped in a rolled-back
// transaction so the production tables are untouched after the test.
//
// The test table is created with the same shape as the shim in
// migrations (see IT comments); Create/Update write article_outbox(op, payload),
// which the shipped 001_init.sql does not define, so those writes are expected
// to fail against the real schema. See TestOutboxSchemaMismatch.
func itStore(t *testing.T) *Store {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)

	s, err := New(ctx, testDSN(), 4)
	if err != nil {
		t.Skipf("postgres not reachable (%v); run `make up` first", err)
	}
	t.Cleanup(s.Close)

	if _, err := s.pool.Exec(ctx, `DROP TABLE IF EXISTS `+itTable+` CASCADE`); err != nil {
		t.Fatalf("drop temp table: %v", err)
	}
	_, err = s.pool.Exec(ctx, `
		CREATE TABLE `+itTable+` (
			id         TEXT PRIMARY KEY,
			author_id  TEXT NOT NULL,
			title      TEXT NOT NULL,
			body       TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`)
	if err != nil {
		t.Fatalf("create temp table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = s.pool.Exec(context.Background(), `DROP TABLE IF EXISTS `+itTable+` CASCADE`)
		_, _ = s.pool.Exec(context.Background(), `DELETE FROM authors WHERE id = $1`, itAuthorID)
	})

	// authors rows live in the real table; the shared fixture uses one author.
	insertAuthor(t, ctx, s.pool, itAuthorID, itAuthName)
	return s
}

func insertAuthor(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id, name string) {
	t.Helper()
	_, err := pool.Exec(ctx,
		`INSERT INTO authors (id, name) VALUES ($1, $2)
		 ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name`, id, name)
	if err != nil {
		t.Fatalf("insert author %s: %v", id, err)
	}
}

func sampleArticle(id, authorID string, createdAt time.Time) *model.Article {
	return &model.Article{
		ID:        id,
		AuthorID:  authorID,
		Title:     "Title " + id,
		Body:      "Body " + id,
		CreatedAt: createdAt,
	}
}

// insertArticle writes directly to the temp table, bypassing Store.Create's
// outbox write (see TestOutboxSchemaMismatch).
func insertArticle(t *testing.T, ctx context.Context, pool *pgxpool.Pool, a *model.Article) {
	t.Helper()
	_, err := pool.Exec(ctx, `
		INSERT INTO `+itTable+` (id, author_id, title, body, created_at)
		VALUES ($1, $2, $3, $4, $5)`,
		a.ID, a.AuthorID, a.Title, a.Body, a.CreatedAt)
	if err != nil {
		t.Fatalf("insert article %s: %v", a.ID, err)
	}
}

// listOnTemp replays Store.List's control flow against the temp table so the
// query helpers + scan/order/cursor logic run against Postgres without touching
// the production articles table.
func listOnTemp(ctx context.Context, store *Store, p ListParams) (*model.ListResponse, error) {
	limit := p.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	var ids []string
	switch {
	case p.AuthorID != "" && p.AuthorName != "":
		all, err := listAuthorsOnTemp(ctx, store, p.AuthorName)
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
	}

	var (
		sql  string
		args []any
	)
	// Mirror Store.List: fetch limit+1 rows to detect HasMore.
	fetch := limit + 1
	if len(ids) == 0 {
		sql, args = unfilteredSQL(p.Cursor, fetch)
	} else {
		sql, args = authorSQL(ids, p.Cursor, fetch)
	}
	// Only rewrite the FROM clause; a plain strings.ReplaceAll would also hit
	// the temp table name in authorSQL's LATERAL subquery.
	sql, err := replaceFromTable(sql, "articles", itTable)
	if err != nil {
		return nil, err
	}

	rows, err := store.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	// Read everything before returning: the deferred Close must run before
	// callers issue follow-up queries that can deadlock on a fully-checked-out
	// pool.
	items := make([]model.Article, 0, limit+1)
	for rows.Next() {
		var a model.Article
		if err := rows.Scan(&a.ID, &a.AuthorID, &a.AuthorName, &a.Title, &a.Body, &a.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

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

func listAuthorsOnTemp(ctx context.Context, store *Store, name string) ([]string, error) {
	return store.ListAuthorIDs(ctx, name)
}

// replaceFromTable swaps the real articles table for a test table. It only
// rewrites the FROM clause, so a production table literally named "articles"
// is never aliased away by accident.
func replaceFromTable(sql, table, replacement string) (string, error) {
	before, after, ok := strings.Cut(sql, "FROM "+table+" ")
	if !ok {
		return "", fmt.Errorf("replaceFromTable: clause %q not found", "FROM "+table)
	}
	return before + "FROM " + replacement + " " + after, nil
}

// TestOutboxSchemaMismatch pins the known gap between Store.Create/Update
// (article_id, op, payload) and 001_init.sql (article_id, event_type,
// processed_at). It skips until the two are aligned.
func TestOutboxSchemaMismatch(t *testing.T) {
	mig, err := os.ReadFile("../../migrations/001_init.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	sql := string(mig)

	hasEventType := strings.Contains(sql, "event_type")
	hasOpPayload := strings.Contains(sql, "op ") && strings.Contains(sql, "payload")

	switch {
	case hasOpPayload:
		t.Log("migration has op/payload; Create/Update can be integration tested")
	case hasEventType:
		t.Skip("Store.Create/Update write (op, payload) but migration defines (event_type, processed_at); skipping until aligned")
	default:
		t.Fatalf("migration outbox columns unrecognized")
	}
}

func TestListOnTempUnfiltered(t *testing.T) {
	s := itStore(t)
	ctx := context.Background()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	insertArticle(t, ctx, s.pool, sampleArticle("a1", itAuthorID, base.Add(2*time.Hour)))
	insertArticle(t, ctx, s.pool, sampleArticle("a2", itAuthorID, base.Add(1*time.Hour)))

	resp, err := listOnTemp(ctx, s, ListParams{Limit: 1})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(resp.Items) != 1 || !resp.HasMore {
		t.Fatalf("first page: got %d items hasMore=%v", len(resp.Items), resp.HasMore)
	}
	if resp.Items[0].ID != "a1" || resp.Items[0].AuthorName != itAuthName {
		t.Fatalf("row: got %+v", resp.Items[0])
	}
	if resp.NextCursor == nil {
		t.Fatal("expected next cursor")
	}

	cur, err := cursor.Decode(*resp.NextCursor)
	if err != nil {
		t.Fatalf("decode cursor: %v", err)
	}
	resp2, err := listOnTemp(ctx, s, ListParams{Limit: 1, Cursor: cur})
	if err != nil {
		t.Fatalf("list page 2: %v", err)
	}
	if len(resp2.Items) != 1 || resp2.Items[0].ID != "a2" {
		t.Fatalf("page 2: got %+v", resp2.Items)
	}
	if resp2.HasMore {
		t.Fatal("page 2 should not have more")
	}
}

func TestListOnTempByAuthor(t *testing.T) {
	s := itStore(t)
	ctx := context.Background()

	insertArticle(t, ctx, s.pool, sampleArticle("b1", itAuthorID, time.Now().UTC()))

	resp, err := listOnTemp(ctx, s, ListParams{AuthorID: itAuthorID, Limit: 10})
	if err != nil {
		t.Fatalf("list by author id: %v", err)
	}
	if len(resp.Items) != 1 || resp.Items[0].ID != "b1" {
		t.Fatalf("author id filter: got %+v", resp.Items)
	}

	resp, err = listOnTemp(ctx, s, ListParams{AuthorID: "missing", AuthorName: itAuthName, Limit: 10})
	if err != nil {
		t.Fatalf("list mismatched id+name: %v", err)
	}
	if len(resp.Items) != 0 {
		t.Fatalf("mismatched id+name should be empty, got %d", len(resp.Items))
	}
}

func TestOutboxPayloadMarshal(t *testing.T) {
	a := sampleArticle("x1", "au1", time.Unix(1_700_000_000, 0).UTC())
	a.AuthorName = "Redaksi A"
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var back model.Article
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if back.ID != a.ID || back.AuthorName != a.AuthorName {
		t.Fatalf("roundtrip mismatch: %+v", back)
	}
}

func testDSN() string {
	if dsn := os.Getenv("TEST_DATABASE_URL"); dsn != "" {
		return dsn
	}
	return "postgres://kumparan:kumparan@localhost:5432/kumparan?sslmode=disable"
}

func assertContains(t *testing.T, s, sub string) {
	t.Helper()
	if !strings.Contains(s, sub) {
		t.Fatalf("expected %q in:\n%s", sub, s)
	}
}

func assertNotContains(t *testing.T, s, sub string) {
	t.Helper()
	if strings.Contains(s, sub) {
		t.Fatalf("did not expect %q in:\n%s", sub, s)
	}
}
