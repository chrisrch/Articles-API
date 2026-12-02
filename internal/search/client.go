package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gadzz/kumparan-tugas2/internal/cursor"
	"github.com/gadzz/kumparan-tugas2/internal/model"
)

type Client struct {
	base  string
	index string
	http  *http.Client
}

func New(baseURL, index string) *Client {
	return &Client{
		base:  strings.TrimRight(baseURL, "/"),
		index: index,
		http: &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 100,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

type SearchParams struct {
	Query    string
	Author   string
	AuthorID string
	Cursor   *cursor.Cursor
	Limit    int
	Profile  bool
}

// Executes a search request against the configured OpenSearch index.
//
// It supports full-text queries, author filters, cursor-based pagination,
// and optional query profiling.
//
// If Limit is less than or equal to zero, it defaults to 20.
// Limits greater than 1000 are capped at 1000.
//
// The response is decoded into out.
func (c *Client) Search(ctx context.Context, p SearchParams, out any) error {
	limit := p.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 1000 {
		limit = 1000
	}

	must := []any{}
	should := []any{}
	if p.Query != "" {
		should = append(should, map[string]any{
			"multi_match": map[string]any{
				"query": p.Query,
				"fields": []string{
					"title^2", "title.en^1.5", "title.id^1.5",
					"body", "body.en", "body.id",
				},
				"type":                 "best_fields",
				"minimum_should_match": "70%",
				"fuzziness":            "AUTO",
			},
		})
	}
	if p.Author != "" {
		must = append(must, map[string]any{"term": map[string]any{"author_name": p.Author}})
	}
	if p.AuthorID != "" {
		must = append(must, map[string]any{"term": map[string]any{"author_id": p.AuthorID}})
	}

	boolQ := map[string]any{"must": must}
	if len(should) > 0 {
		boolQ["should"] = should
		boolQ["minimum_should_match"] = 1
	}

	body := map[string]any{
		"size":             limit,
		"track_total_hits": false,
		"sort": []any{
			map[string]any{"created_at": map[string]any{"order": "desc"}},
			map[string]any{"id": map[string]any{"order": "desc"}},
		},
		"query": map[string]any{"bool": boolQ},
	}
	if p.Profile {
		body["profile"] = true
	}
	if p.Cursor != nil {
		body["search_after"] = []any{
			p.Cursor.Time().Format(time.RFC3339Nano),
			p.Cursor.ID,
		}
	}
	return c.do(ctx, http.MethodPost, "/"+c.index+"/_search", body, out)
}

// Sends an HTTP request to the configured OpenSearch server.
//
// If body is not nil, it is JSON-encoded and included in the request.
// If out is not nil, the successful response body is decoded into out.
//
// Returns an error if the request fails, OpenSearch returns an HTTP error,
// or the response cannot be decoded.
func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("opensearch %s %s: %s: %s", method, path, resp.Status, truncate(respBody, 500))
	}
	if out != nil {
		if err := json.Unmarshal(respBody, out); err != nil {
			return fmt.Errorf("decode opensearch response: %w", err)
		}
	}
	return nil
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "..."
}

// Creates the configured index if it does not exist.
//
// If recreate is true and the index already exists, it is deleted and recreated.
// This operation removes all existing documents in that index.
func (c *Client) EnsureIndex(ctx context.Context, recreate bool) error {
	err := c.do(ctx, http.MethodHead, "/"+c.index, nil, nil)
	if err == nil {
		if !recreate {
			return nil
		}
		if err := c.do(ctx, http.MethodDelete, "/"+c.index, nil, nil); err != nil {
			return fmt.Errorf("delete index: %w", err)
		}
	}

	mapping := map[string]any{
		"settings": map[string]any{
			"number_of_shards":   1,
			"number_of_replicas": 0,
			"refresh_interval":   "5s",
			"index.sort.field":   []string{"created_at", "id"},
			"index.sort.order":   []string{"desc", "desc"},
		},
		"mappings": map[string]any{
			"dynamic": "strict",
			"properties": map[string]any{
				"id":          map[string]any{"type": "keyword"},
				"author_id":   map[string]any{"type": "keyword"},
				"author_name": map[string]any{"type": "keyword"},
				"created_at":  map[string]any{"type": "date", "format": "strict_date_optional_time_nanos"},
				"title":       multiLangText(),
				"body":        multiLangText(),
			},
		},
	}
	return c.do(ctx, http.MethodPut, "/"+c.index, mapping, nil)
}

func multiLangText() map[string]any {
	return map[string]any{
		"type": "text",
		"fields": map[string]any{
			"en": map[string]any{"type": "text", "analyzer": "english"},
			"id": map[string]any{"type": "text", "analyzer": "indonesian"},
		},
	}
}

// Indexes multiple articles into the configured OpenSearch index
// using the Bulk API.
//
// Each article's ID is used as its OpenSearch document ID.
// Existing documents with the same ID are replaced.
//
// Returns an error if the request fails or any individual indexing operation fails.
func (c *Client) BulkIndex(ctx context.Context, docs []model.Article) error {
	if len(docs) == 0 {
		return nil
	}
	var buf bytes.Buffer
	for _, d := range docs {
		meta, _ := json.Marshal(map[string]any{
			"index": map[string]any{"_index": c.index, "_id": d.ID},
		})
		doc, _ := json.Marshal(d)
		buf.Write(meta)
		buf.WriteByte('\n')
		buf.Write(doc)
		buf.WriteByte('\n')
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.base+"/_bulk", bytes.NewReader(buf.Bytes()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-ndjson")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("bulk: %s: %s", resp.Status, truncate(raw, 500))
	}
	var br struct {
		Errors bool `json:"errors"`
		Items  []map[string]struct {
			Status int `json:"status"`
			Error  any `json:"error"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &br); err != nil {
		return fmt.Errorf("bulk decode: %w", err)
	}
	if br.Errors {
		for _, item := range br.Items {
			for _, v := range item {
				if v.Status >= 300 {
					e, _ := json.Marshal(v.Error)
					return fmt.Errorf("bulk item failed status=%d: %s", v.Status, truncate(e, 500))
				}
			}
		}
	}
	return nil
}
