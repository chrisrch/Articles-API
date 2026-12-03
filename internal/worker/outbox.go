package worker

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/gadzz/kumparan-tugas2/internal/model"
	"github.com/gadzz/kumparan-tugas2/internal/postgres"
	"github.com/gadzz/kumparan-tugas2/internal/search"
)

type OutboxWorker struct {
	store    *postgres.Store
	search   *search.Client
	log      *slog.Logger
	batch    int
	lease    time.Duration
	interval time.Duration
}

func NewOutboxWorker(store *postgres.Store, s *search.Client, log *slog.Logger) *OutboxWorker {
	return &OutboxWorker{
		store:    store,
		search:   s,
		log:      log,
		batch:    500,
		lease:    30 * time.Second,
		interval: 250 * time.Millisecond,
	}
}

func (w *OutboxWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := w.drain(ctx); err != nil {
				w.log.Error("outbox drain", "err", err)
			}
		}
	}
}

func (w *OutboxWorker) drain(ctx context.Context) error {
	for {
		rows, err := w.store.ClaimOutbox(ctx, w.batch, w.lease)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}

		latest := make(map[string]postgres.OutboxRow, len(rows))
		rowsByArticle := make(map[string][]postgres.OutboxRow, len(rows))
		order := make([]string, 0, len(rows))
		for _, r := range rows {
			if _, ok := rowsByArticle[r.ArticleID]; !ok {
				order = append(order, r.ArticleID)
			}
			rowsByArticle[r.ArticleID] = append(rowsByArticle[r.ArticleID], r)
			if prev, ok := latest[r.ArticleID]; !ok || r.ID > prev.ID {
				latest[r.ArticleID] = r
			}
		}

		docs := make([]model.Article, 0, len(latest))
		acked := make([]int64, 0, len(rows))
		failed := make(map[string]postgres.OutboxRow)

		for _, aid := range order {
			r := latest[aid]
			var a model.Article
			if err := json.Unmarshal(r.Payload, &a); err != nil {
				failed[aid] = r
				_ = w.store.FailOutbox(ctx, r.ID, r.Attempts, "unmarshal payload: "+err.Error())
				continue
			}
			docs = append(docs, a)
			for _, row := range rowsByArticle[aid] {
				acked = append(acked, row.ID)
			}
		}

		if len(docs) > 0 {
			if err := w.search.BulkIndex(ctx, docs); err != nil {
				for _, aid := range order {
					if _, bad := failed[aid]; bad {
						continue
					}
					r := latest[aid]
					_ = w.store.FailOutbox(ctx, r.ID, r.Attempts, err.Error())
				}
				w.log.Warn("bulk index failed", "docs", len(docs), "err", err)
				continue
			}
		}
		if err := w.store.AckOutbox(ctx, acked); err != nil {
			return err
		}
		w.log.Info("outbox batch indexed", "docs", len(docs), "rows", len(rows))
	}
}
