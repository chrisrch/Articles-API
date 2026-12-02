package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/opensearch-project/opensearch-go/v2"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/errgroup"
)

// Config holds runtime configuration, sourced from environment variables.
type Config struct {
	Addr            string
	DatabaseURL     string
	OpenSearchURL   string
	OpenSearchIndex string
	RedisURL        string
}

// LoadConfig reads configuration from the environment.
//
// TODO: add validation and sensible defaults.
func LoadConfig() Config {
	return Config{
		Addr:            envOr("ADDR", ":8080"),
		DatabaseURL:     envOr("DATABASE_URL", "postgres://kumparan:kumparan@localhost:5432/kumparan?sslmode=disable"),
		OpenSearchURL:   envOr("OPENSEARCH_URL", "http://localhost:9200"),
		OpenSearchIndex: envOr("OPENSEARCH_INDEX", "articles"),
		RedisURL:        envOr("REDIS_URL", "redis://localhost:6379/0"),
	}
}

func envOr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func main() {
	cfg := LoadConfig()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// --- Postgres ---
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("connect postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	// --- OpenSearch ---
	// TODO: configure client transport (timeouts, retries, auth).
	osClient, err := opensearch.NewClient(opensearch.Config{
		Addresses: []string{cfg.OpenSearchURL},
	})
	if err != nil {
		logger.Error("connect opensearch", "err", err)
		os.Exit(1)
	}

	// --- Redis ---
	// TODO: parse REDIS_URL into redis.Options.
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	defer rdb.Close()

	// TODO: wire repository -> service -> handler, start outbox worker.
	_ = osClient
	_ = rdb

	// TODO: replace with handler.NewRouter(articleService).
	router := gin.New()
	router.Use(gin.Recovery())

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	g, gctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})

	// TODO: g.Go(func() error { return outboxWorker.Run(gctx) })

	g.Go(func() error {
		<-gctx.Done()
		logger.Info("shutting down")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	})

	if err := g.Wait(); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("server exited", "err", err)
	}
}
