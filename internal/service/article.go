package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/gadzz/kumparan-tugas2/internal/cache"
	"github.com/gadzz/kumparan-tugas2/internal/cursor"
	"github.com/gadzz/kumparan-tugas2/internal/dto"
	"github.com/gadzz/kumparan-tugas2/internal/model"
	"github.com/gadzz/kumparan-tugas2/internal/postgres"
	"github.com/gadzz/kumparan-tugas2/internal/search"
	"github.com/oklog/ulid/v2"
)

var (
	ErrInvalidInput = errors.New("invalid input")
	ErrNotFound     = postgres.ErrorNotFound
)

type ArticleService struct {
	pg     *postgres.Store
	search *search.Client
	cache  *cache.Cache
}

func NewArticleService(pg *postgres.Store, s *search.Client, c *cache.Cache) *ArticleService {
	return &ArticleService{pg: pg, search: s, cache: c}
}

func (s *ArticleService) Create(ctx context.Context, in dto.CreateArticleInput) (*model.Article, error) {
	if in.AuthorID == "" || in.AuthorName == "" || in.Title == "" {
		return nil, fmt.Errorf("%w: author_id, author_name and title are required", ErrInvalidInput)
	}
	id, err := ulid.New(ulid.Timestamp(time.Now()), rand.Reader)
	if err != nil {
		return nil, err
	}
	a := &model.Article{
		ID:         id.String(),
		AuthorID:   in.AuthorID,
		AuthorName: in.AuthorName,
		Title:      in.Title,
		Body:       in.Body,
		CreatedAt:  time.Now().UTC(),
	}
	if err := s.pg.Create(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

func (s *ArticleService) Get(ctx context.Context, id string) (*model.Article, error) {
	return s.pg.Get(ctx, id)
}

func (s *ArticleService) Update(ctx context.Context, id, title, body string) (*model.Article, error) {
	if title == "" {
		return nil, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}
	return s.pg.Update(ctx, id, title, body)
}

type ListParams struct {
	Query    string
	Author   string
	AuthorID string
	Cursor   string
	Limit    int
}

func (s *ArticleService) List(ctx context.Context, p ListParams) (*model.ListResponse, error) {
	cur, err := cursor.Decode(p.Cursor)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidInput, err)
	}
	if p.Query != "" {
		return s.searchList(ctx, p, cur)
	}
	return s.pg.List(ctx, postgres.ListParams{
		AuthorID:   p.AuthorID,
		AuthorName: p.Author,
		Cursor:     cur,
		Limit:      p.Limit,
	})

}

func (s *ArticleService) searchList(ctx context.Context, p ListParams, cur *cursor.Cursor) (*model.ListResponse, error) {
	limit := normalizedLimit(p.Limit)
	key := cacheKey("search", p.Query, p.Author, p.AuthorID, p.Cursor, limit)
	raw, err := s.cache.GetOrLoad(ctx, key, func(ctx context.Context) ([]byte, error) {
		var es struct {
			Hits struct {
				Hits []struct {
					Source model.Article `json:"_source"`
				} `json:"hits"`
			} `json:"hits"`
		}
		if err := s.search.Search(ctx, search.SearchParams{
			Query:    p.Query,
			Author:   p.Author,
			AuthorID: p.AuthorID,
			Cursor:   cur,
			Limit:    limit + 1,
		}, &es); err != nil {
			return nil, err
		}
		items := make([]model.Article, 0, len(es.Hits.Hits))
		for _, h := range es.Hits.Hits {
			items = append(items, h.Source)
		}
		resp := &model.ListResponse{Items: items}
		if len(items) > limit {
			resp.Items = items[:limit]
			resp.HasMore = true
			last := resp.Items[limit-1]
			next := cursor.Encode(last.CreatedAt.UnixNano(), last.ID)
			resp.NextCursor = &next
		}
		return json.Marshal(resp)
	})
	if err != nil {
		return nil, err
	}
	var resp model.ListResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func normalizedLimit(l int) int {
	if l <= 0 || l > 100 {
		return 20
	}
	return l
}

func cacheKey(kind, query, author, authorID, cur string, limit int) string {
	return fmt.Sprintf("%s:q=%s:a=%s:aid=%s:c=%s:l=%s",
		kind, query, author, authorID, cur, strconv.Itoa(limit))
}
