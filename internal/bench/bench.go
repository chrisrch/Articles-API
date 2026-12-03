package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gadzz/kumparan-tugas2/internal/search"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Run(ctx context.Context, dsn, osURL, index, outDir string) error {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	var sharedName string
	err = pool.QueryRow(ctx, `
		SELECT name FROM authors
		WHERE name <> 'Kabar Kilat'
		GROUP BY name HAVING count(*) > 1
		ORDER BY count(*) DESC LIMIT 1`).Scan(&sharedName)
	if err != nil {
		return fmt.Errorf("pick shared name: %w", err)
	}
	var longTailID string
	if err := pool.QueryRow(ctx,
		`SELECT id FROM authors WHERE name = $1 ORDER BY id LIMIT 1`, sharedName).Scan(&longTailID); err != nil {
		return err
	}

	cases := []struct {
		name string
		sql  string
		args []any
	}{
		{
			name: "01_unfiltered",
			sql: `EXPLAIN (ANALYZE, BUFFERS)
SELECT ar.id, ar.author_id, au.name, ar.title, ar.body, ar.created_at
FROM articles ar JOIN authors au ON au.id = ar.author_id
ORDER BY ar.created_at DESC, ar.id DESC
LIMIT 21`,
		},
		{
			name: "02_syndication_author",
			sql: `EXPLAIN (ANALYZE, BUFFERS)
SELECT a.id, a.author_id, au.name, a.title, a.body, a.created_at
FROM unnest($1::text[]) AS aid
CROSS JOIN LATERAL (
    SELECT ar.id, ar.author_id, ar.title, ar.body, ar.created_at
    FROM articles ar
    WHERE ar.author_id = aid
    ORDER BY ar.created_at DESC, ar.id DESC
    LIMIT 21
) a
JOIN authors au ON au.id = a.author_id
ORDER BY a.created_at DESC, a.id DESC
LIMIT 21`,
			args: []any{[]string{"author-synd"}},
		},
		{
			name: "03_long_tail_author_name",
			sql: `EXPLAIN (ANALYZE, BUFFERS)
SELECT a.id, a.author_id, au.name, a.title, a.body, a.created_at
FROM unnest(
    (SELECT array_agg(id) FROM authors WHERE name = $1)
) AS aid
CROSS JOIN LATERAL (
    SELECT ar.id, ar.author_id, ar.title, ar.body, ar.created_at
    FROM articles ar
    WHERE ar.author_id = aid
    ORDER BY ar.created_at DESC, ar.id DESC
    LIMIT 21
) a
JOIN authors au ON au.id = a.author_id
ORDER BY a.created_at DESC, a.id DESC
LIMIT 21`,
			args: []any{sharedName},
		},
		{
			name: "03b_long_tail_deep_cursor",
			sql: `EXPLAIN (ANALYZE, BUFFERS)
SELECT ar.id, ar.author_id, ar.title, ar.body, ar.created_at
FROM articles ar
WHERE ar.author_id = $1
  AND (ar.created_at, ar.id) < ($2::timestamptz, $3::text)
ORDER BY ar.created_at DESC, ar.id DESC
LIMIT 21`,
			args: []any{longTailID, time.Now().Add(-100 * 24 * time.Hour), "art-999999999"},
		},
	}

	for _, c := range cases {
		rows, err := pool.Query(ctx, c.sql, c.args...)
		if err != nil {
			return fmt.Errorf("%s: %w", c.name, err)
		}
		var b strings.Builder
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				rows.Close()
				return err
			}
			b.WriteString(line)
			b.WriteByte('\n')
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		path := filepath.Join(outDir, c.name+".txt")
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			return err
		}
		fmt.Println("wrote", path)
	}

	es := search.New(osURL, index)
	var prof json.RawMessage
	if err := es.Search(ctx, search.SearchParams{
		Query:   "ekonomi",
		Limit:   21,
		Profile: true,
	}, &prof); err != nil {
		return fmt.Errorf("opensearch profile: %w", err)
	}
	path := filepath.Join(outDir, "04_keyword_query_profile.json")
	if err := os.WriteFile(path, prof, 0o644); err != nil {
		return err
	}
	fmt.Println("wrote", path)
	return nil
}
