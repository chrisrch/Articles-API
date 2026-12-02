package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/gadzz/kumparan-tugas2/internal/domain"
)

// OutboxWorker drains article_outbox into OpenSearch.
type OutboxWorker struct {
	outbox   domain.OutboxRepository
	articles domain.ArticleRepository
	search   domain.SearchRepository

	pollInterval time.Duration
	batchSize    int
	logger       *slog.Logger
}

func NewOutboxWorker(
	outbox domain.OutboxRepository,
	articles domain.ArticleRepository,
	search domain.SearchRepository,
	logger *slog.Logger,
) *OutboxWorker {
	return &OutboxWorker{
		outbox:       outbox,
		articles:     articles,
		search:       search,
		pollInterval: 500 * time.Millisecond,
		batchSize:    500,
		logger:       logger,
	}
}

// Run loops until ctx is cancelled.
//
// TODO: ticker loop -> processBatch; log errors, never exit on transient failure.
func (w *OutboxWorker) Run(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

// processBatch claims and applies one batch.
//
// TODO: ClaimBatch -> for each event: fetch article, Index/Delete in
// OpenSearch -> MarkProcessed. On partial failure, only mark succeeded ids.
func (w *OutboxWorker) processBatch(ctx context.Context) error {
	return nil
}
