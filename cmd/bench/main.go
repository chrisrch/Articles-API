package main

import (
	"context"
	"flag"
	"log"

	"github.com/gadzz/kumparan-tugas2/internal/bench"
)

func main() {
	dsn := flag.String("dsn", "", "postgres dsn")
	osurl := flag.String("os", "http://localhost:9200", "opensearch url")
	index := flag.String("index", "articles", "opensearch index")
	out := flag.String("out", "docs/explain", "output directory")
	flag.Parse()
	if *dsn == "" {
		log.Fatal("dsn required")
	}
	if err := bench.Run(context.Background(), *dsn, *osurl, *index, *out); err != nil {
		log.Fatal(err)
	}
}
