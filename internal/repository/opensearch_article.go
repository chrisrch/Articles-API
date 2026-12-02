package repository

import (
	"context"

	"github.com/opensearch-project/opensearch-go/v2"

	"github.com/gadzz/kumparan-tugas2/internal/domain"
)

// OpenSearchArticleRepository implements domain.SearchRepository.
type OpenSearchArticleRepository struct {
	client *opensearch.Client
	index  string
}

func NewOpenSearchArticleRepository(client *opensearch.Client, index string) *OpenSearchArticleRepository {
	return &OpenSearchArticleRepository{client: client, index: index}
}

var _ domain.SearchRepository = (*OpenSearchArticleRepository)(nil)

// Index upserts a single article document.
//
// TODO: client.Index(index, id, bytes.NewReader(payload), WithRefresh("wait_for"))
func (r *OpenSearchArticleRepository) Index(ctx context.Context, a *domain.Article) error {
	return nil
}

// Delete removes a document by id.
//
// TODO: client.Delete(index, id)
func (r *OpenSearchArticleRepository) Delete(ctx context.Context, id string) error {
	return nil
}

// Search runs the feed query against OpenSearch.
//
// TODO: build bool query (optional term on author_id, multi_match on
// title/title.en/title.id/body/body.en/body.id), apply search_after cursor,
// size = limit+1, sort created_at desc + id desc.
func (r *OpenSearchArticleRepository) Search(ctx context.Context, f domain.Filter) (domain.Page, error) {
	return domain.Page{}, nil
}
