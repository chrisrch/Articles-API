package main

import (
	"flag"
	"log/slog"
	"os"
)

// Seeder generates authors and articles, writes them to Postgres, then mirrors
// them into OpenSearch.
//
// TODO: implement the seeding pipeline:
//   - build authors + articles in memory
//   - pgx.CopyFrom for authors and articles (batched)
//   - _bulk requests to OpenSearch, chunked and flushed
type seedConfig struct {
	Authors       int
	Articles      int
	SkewAuthorPct float64
	BatchSize     int
	Seed          int64
	Truncate      bool
}

func main() {
	var cfg seedConfig
	flag.IntVar(&cfg.Authors, "authors", 50, "number of authors to generate")
	flag.IntVar(&cfg.Articles, "articles", 100_000, "number of articles to generate")
	flag.Float64Var(&cfg.SkewAuthorPct, "skew", 0.30, "fraction of articles owned by the hot author")
	flag.IntVar(&cfg.BatchSize, "batch", 5_000, "rows per COPY / bulk batch")
	flag.Int64Var(&cfg.Seed, "seed", 42, "random seed for reproducibility")
	flag.BoolVar(&cfg.Truncate, "truncate", false, "truncate tables before seeding")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	// TODO: connect Postgres + OpenSearch using env config.
	// TODO: run seeding.
	logger.Info("seeder not implemented yet", "authors", cfg.Authors, "articles", cfg.Articles)
}

// IndonesianWordBank feeds generated titles/bodies.
var IndonesianWordBank = []string{
	"ekonomi", "politik", "teknologi", "pendidikan", "kesehatan",
	"olahraga", "budaya", "lingkungan", "infrastruktur", "pariwisata",
	"pemerintah", "masyarakat", "investasi", "industri", "startup",
	"pemilu", "kebijakan", "energi", "transportasi", "pertanian",
	"nelayan", "pasar", "harga", "inflasi", "lapangan kerja",
	"digitalisasi", "keamanan", "hukum", "diplomasi", "krisis iklim",
}

// EnglishWordBank feeds generated titles/bodies.
var EnglishWordBank = []string{
	"economy", "politics", "technology", "education", "health",
	"sports", "culture", "environment", "infrastructure", "tourism",
	"government", "society", "investment", "industry", "startup",
	"election", "policy", "energy", "transportation", "agriculture",
	"fishery", "market", "price", "inflation", "employment",
	"digitalization", "security", "law", "diplomacy", "climate crisis",
}

// TitleTemplates mix Indonesian and English phrasing.
var TitleTemplates = []string{
	"Analisis %s dan %s di Indonesia",
	"Dampak %s terhadap %s",
	"Panduan lengkap tentang %s",
	"Why %s matters for %s",
	"How %s is reshaping %s",
	"Mengenal %s: peluang dan tantangan",
	"A closer look at %s and %s",
	"Catatan lapangan soal %s",
}
