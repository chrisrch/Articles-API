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

	"github.com/gadzz/kumparan-tugas2/internal/cache"
	"github.com/gadzz/kumparan-tugas2/internal/config"
	"github.com/gadzz/kumparan-tugas2/internal/handler"
	"github.com/gadzz/kumparan-tugas2/internal/postgres"
	"github.com/gadzz/kumparan-tugas2/internal/search"
	"github.com/gadzz/kumparan-tugas2/internal/service"
	"github.com/gadzz/kumparan-tugas2/internal/worker"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	_ "github.com/gadzz/kumparan-tugas2/docs"
)

// @title						Kumparan Article API
// @version					1.0
// @description				Article API backed by Postgres (source of truth), OpenSearch (full-text search), and Redis (short-lived cache). Pagination is keyset-based via opaque cursors.
// @BasePath					/
// @schemes					http
// @accept						json
// @produce					json
func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pg, err := postgres.New(ctx, cfg.DatabaseURL, cfg.MaxConns)
	if err != nil {
		log.Error("postgres", "err", err)
		os.Exit(1)
	}
	defer pg.Close()

	es := search.New(cfg.OpenSearchURL, cfg.OpenSearchIdx)
	if err := es.EnsureIndex(ctx, false); err != nil {
		log.Warn("opensearch index ensure failed; search may be unavailable", "err", err)
	}

	rc := cache.New(cfg.RedisAddr, cfg.CacheTTL)
	if err := rc.Ping(ctx); err != nil {
		log.Warn("redis ping failed; caching degraded", "err", err)
	}

	svc := service.NewArticleService(pg, es, rc)
	h := handler.NewHandler(svc)

	w := worker.NewOutboxWorker(pg, es, log)
	go w.Run(ctx)

	r := gin.New()
	r.Use(gin.Recovery())
	h.Register(r)

	// Swagger UI is served at /swagger/index.html.
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Info("api listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Info("shutdown complete")
}
