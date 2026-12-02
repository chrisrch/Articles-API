package seed

import (
	"context"
	"fmt"
	"math/rand"
	"time"

	"github.com/gadzz/kumparan-tugas2/internal/model"
	"github.com/gadzz/kumparan-tugas2/internal/search"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	DSN       string
	OSURL     string
	OSIndex   string
	Articles  int
	StartTime time.Time
}

const (
	SyndicationAuthorID   = "author-synd"
	SyndicationAuthorName = "Kabar Kilat"

	LongTailAuthors = 150_000
	NamePoolSize    = 20_000
	BatchSize       = 10_000
)

var idWords = []string{
	"ekonomi", "politik", "teknologi", "pendidikan", "kesehatan",
	"olahraga", "budaya", "lingkungan", "infrastruktur", "pariwisata",
	"pemerintah", "masyarakat", "investasi", "industri", "startup",
	"pemilu", "kebijakan", "energi", "transportasi", "pertanian",
	"nelayan", "pasar", "harga", "inflasi", "lapangan kerja",
	"digitalisasi", "keamanan", "hukum", "diplomasi", "krisis iklim",
}

var enWords = []string{
	"economy", "politics", "technology", "education", "health",
	"sports", "culture", "environment", "infrastructure", "tourism",
	"government", "society", "investment", "industry", "startup",
	"election", "policy", "energy", "transportation", "agriculture",
	"fishery", "market", "price", "inflation", "employment",
	"digitalization", "security", "law", "diplomacy", "climate crisis",
}

var titleTemplates = []string{
	"Analisis %s dan %s di Indonesia",
	"Dampak %s terhadap %s",
	"Panduan lengkap tentang %s",
	"Why %s matters for %s",
	"How %s is reshaping %s",
	"Mengenal %s: peluang dan tantangan",
	"A closer look at %s and %s",
	"Catatan lapangan soal %s",
}

var idBody = []string{
	"Pemerintah mengumumkan kebijakan baru untuk mendorong pertumbuhan ekonomi nasional.",
	"Para ahli menyebut teknologi ini akan mengubah cara kerja industri di masa depan.",
	"Tim nasional berhasil memenangkan pertandingan dengan skor meyakinkan.",
	"Penelitian terbaru menunjukkan pentingnya pola makan sehat bagi masyarakat.",
	"Wisatawan diminta mematuhi protokol keselamatan selama liburan panjang.",
}
var enBody = []string{
	"The government announced a new policy to boost national economic growth.",
	"Experts say the technology will reshape how industries operate in the future.",
	"The national team secured a convincing win in the championship match.",
	"Recent research highlights the importance of a healthy diet for the public.",
	"Tourists are asked to follow safety protocols during the long holiday.",
}

func Run(ctx context.Context, cfg Config) error {
	pool, err := pgxpool.New(ctx, cfg.DSN)
	if err != nil {
		return err
	}

	defer pool.Close()
	rng := rand.New(rand.NewSource(42))
	authors := generateAuthors()
	if err := insertAuthors(ctx, pool, authors); err != nil {
		return fmt.Errorf("authors: %w", err)
	}
	fmt.Printf("inserted %d authors\n", len(authors))

	es := search.New(cfg.OSURL, cfg.OSIndex)
	if err := es.EnsureIndex(ctx, true); err != nil {
		return fmt.Errorf("ensure index: %w", err)
	}

	syndicationCount := int(float64(cfg.Articles) * 0.30)
	total := cfg.Articles

	interval := 500 * 24 * time.Hour / time.Duration(total)

	pending := make([]model.Article, 0, BatchSize)
	flush := func() error {
		if len(pending) == 0 {
			return nil
		}
		if err := copyArticles(ctx, pool, pending); err != nil {
			return err
		}
		if err := es.BulkIndex(ctx, pending); err != nil {
			return fmt.Errorf("bulk index: %w", err)
		}
		pending = pending[:0]
		return nil
	}

	start := cfg.StartTime
	for i := range total {
		var authorID, authorName string
		if i < syndicationCount {
			authorID, authorName = SyndicationAuthorID, SyndicationAuthorName
		} else {
			a := authors[1+rng.Intn(len(authors)-1)]
			authorID, authorName = a.ID, a.Name
		}
		ts := start.Add(-time.Duration(i) * interval)
		title, body := generateContent(rng)
		pending = append(pending, model.Article{
			ID:         fmt.Sprintf("art-%09d", i),
			AuthorID:   authorID,
			AuthorName: authorName,
			Title:      title,
			Body:       body,
			CreatedAt:  ts,
		})
		if len(pending) == BatchSize {
			if err := flush(); err != nil {
				return err
			}
			if (i/BatchSize)%20 == 0 {
				fmt.Printf("seeded %d/%d\n", i, total)
			}
		}
	}
	if err := flush(); err != nil {
		return err
	}
	fmt.Println("seed complete")
	return nil
}

type author struct {
	ID   string
	Name string
}

// Creates the author dataset used by the seeder.
//
// It includes one syndication author and multiple long-tail authors
// with generated IDs and names.
func generateAuthors() []author {
	out := make([]author, 0, LongTailAuthors+1)
	out = append(out, author{ID: SyndicationAuthorID, Name: SyndicationAuthorName})
	for i := 0; i < LongTailAuthors; i++ {
		out = append(out, author{
			ID:   fmt.Sprintf("author-%06d", i),
			Name: fmt.Sprintf("Redaski %05d", i%NamePoolSize),
		})
	}

	return out
}

// Bulk-inserts authors into the authors table using PostgreSQL COPY.
//
// It returns an error if the database insertion fails.
func insertAuthors(ctx context.Context, pool *pgxpool.Pool, authors []author) error {
	rows := make([][]any, len(authors))
	for i, a := range authors {
		rows[i] = []any{a.ID, a.Name}
	}
	_, err := pool.CopyFrom(ctx, pgx.Identifier{"authors"}, []string{"id", "name"}, pgx.CopyFromRows(rows))
	return err
}

// Bulk-inserts articles into the articles table using PostgreSQL COPY.
//
// It returns an error if the database insertion fails.
func copyArticles(ctx context.Context, pool *pgxpool.Pool, docs []model.Article) error {
	rows := make([][]any, len(docs))
	for i, d := range docs {
		rows[i] = []any{d.ID, d.AuthorID, d.Title, d.Body, d.CreatedAt}
	}
	_, err := pool.CopyFrom(ctx, pgx.Identifier{"articles"}, []string{"id", "author_id", "title", "body", "created_at"}, pgx.CopyFromRows(rows))
	return err
}

// Generate article title & body with mixed and randomized languange
//
// This function return {title, body}
func generateContent(rng *rand.Rand) (string, string) {
	switch rng.Intn(3) {
	case 0: // Indonesian
		return idWords[rng.Intn(len(idWords))] + " Hari Ini",
			idBody[rng.Intn(len(idBody))]
	case 1: // English
		return enWords[rng.Intn(len(enWords))] + " Today",
			enBody[rng.Intn(len(enBody))]
	default: // Mixed within one article
		return idWords[rng.Intn(len(idWords))] + " & " + enWords[rng.Intn(len(enWords))],
			idBody[rng.Intn(len(idBody))] + " " + enBody[rng.Intn(len(enBody))]
	}
}
