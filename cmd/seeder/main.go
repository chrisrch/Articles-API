package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/gadzz/kumparan-tugas2/internal/seed"
)

func main() {
	dsn := flag.String("dsn", "postgres://kumparan:kumparan@localhost:5432/articles?sslmode=disable", "postgres dsn")
	osurl := flag.String("os", "http://localhost:9200", "opensearch url")
	index := flag.String("index", "articles", "opensearch index")
	n := flag.Int("articles", 1_000_000, "number of articles to seed")
	flag.Parse()
	if *dsn == "" {
		log.Fatal("dsn required")
	}

	ctx := context.Background()
	begin := time.Now()
	err := seed.Run(ctx, seed.Config{
		DSN:       *dsn,
		OSURL:     *osurl,
		OSIndex:   *index,
		Articles:  *n,
		StartTime: begin,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("done in", time.Since(begin).Round(time.Second))
}
