package search

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gadzz/kumparan-tugas2/internal/model"
	"github.com/gadzz/kumparan-tugas2/internal/test"
)

func TestEnsureIndexIntegration(t *testing.T) {
	baseURL := os.Getenv("OPENSEARCH_URL")
	if baseURL == "" {
		baseURL = "http://localhost:9200"
	}

	index := fmt.Sprintf("articles_it_%d", time.Now().UnixNano())

	client := New(baseURL, index)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	defer func() {
		req, _ := http.NewRequest(
			http.MethodDelete,
			strings.TrimRight(baseURL, "/")+"/"+index,
			nil,
		)

		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			resp.Body.Close()
		}
	}()

	if err := client.EnsureIndex(ctx, false); err != nil {
		t.Fatalf("EnsureIndex failed: %v", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		strings.TrimRight(baseURL, "/")+"/"+index,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("failed to retrieve index: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	var result map[string]struct {
		Mappings struct {
			Dynamic    string                     `json:"dynamic"`
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"mappings"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("failed to decode mapping: %v", err)
	}

	mapping, exists := result[index]
	if !exists {
		t.Fatal("index not found in OpenSearch response")
	}

	if mapping.Mappings.Dynamic != "strict" {
		t.Errorf(
			"expected dynamic mapping to be strict, got %q",
			mapping.Mappings.Dynamic,
		)
	}

	expectedFields := []string{
		"id",
		"author_id",
		"author_name",
		"created_at",
		"title",
		"body",
	}

	for _, field := range expectedFields {
		if _, exists := mapping.Mappings.Properties[field]; !exists {
			t.Errorf("expected mapping to contain field %q", field)
		}
	}
}

func TestBulkIndex(t *testing.T) {
	baseURL := os.Getenv("OPENSEARCH_URL")
	if baseURL == "" {
		baseURL = "http://localhost:9200"
	}

	index := fmt.Sprintf("articles_it_%d", time.Now().UnixNano())

	client := New(baseURL, index)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	defer func() {
		req, _ := http.NewRequest(
			http.MethodDelete,
			strings.TrimRight(baseURL, "/")+"/"+index,
			nil,
		)

		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			resp.Body.Close()
		}
	}()

	docs := test.GenerateArticle(10)
	if err := client.BulkIndex(ctx, docs); err != nil {
		t.Fatalf("BulkIndex failed: %v", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		strings.TrimRight(baseURL, "/")+"/"+index+"/_refresh",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	resp.Body.Close()

	for _, doc := range docs {
		url := fmt.Sprintf(
			"%s/%s/_doc/%s",
			strings.TrimRight(baseURL, "/"),
			index,
			doc.ID,
		)

		req, err := http.NewRequestWithContext(
			ctx,
			http.MethodGet,
			url,
			nil,
		)
		if err != nil {
			t.Fatalf("create request for article %s: %v", doc.ID, err)
		}

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("get article %s: %v", doc.ID, err)
		}

		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			t.Errorf("article %s: expected status 200, got %d", doc.ID, resp.StatusCode)
			continue
		}

		var result struct {
			Found  bool          `json:"found"`
			Source model.Article `json:"_source"`
		}

		err = json.NewDecoder(resp.Body).Decode(&result)
		resp.Body.Close()

		if err != nil {
			t.Errorf("decode article %s: %v", doc.ID, err)
			continue
		}

		if !result.Found {
			t.Errorf("article %s was not found", doc.ID)
			continue
		}

		if result.Source != doc {
			t.Errorf(
				"article %s mismatch:\nexpected: %+v\nactual:   %+v",
				doc.ID,
				doc,
				result.Source,
			)
		}
	}
}

type SearchResponse struct {
	Hits struct {
		Hits []struct {
			ID     string        `json:"_id"`
			Source model.Article `json:"_source"`
		} `json:"hits"`
	} `json:"hits"`
}

func TestSearchIntegration(t *testing.T) {
	baseURL := os.Getenv("OPENSEARCH_URL")
	if baseURL == "" {
		baseURL = "http://localhost:9200"
	}

	index := fmt.Sprintf("articles_it_%d", time.Now().UnixNano())
	client := New(baseURL, index)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	defer func() {
		req, _ := http.NewRequest(
			http.MethodDelete,
			strings.TrimRight(baseURL, "/")+"/"+index,
			nil,
		)

		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			resp.Body.Close()
		}
	}()

	if err := client.EnsureIndex(ctx, false); err != nil {
		t.Fatalf("EnsureIndex failed: %v", err)
	}

	docs := test.GenerateArticle(10)

	if err := client.BulkIndex(ctx, docs); err != nil {
		t.Fatalf("BulkIndex failed: %v", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		strings.TrimRight(baseURL, "/")+"/"+index+"/_refresh",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	resp.Body.Close()

	var result SearchResponse

	err = client.Search(ctx, SearchParams{
		Query: "Artikel 5",
		Limit: 10,
	}, &result)

	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}

	found := false

	for _, hit := range result.Hits.Hits {
		if hit.Source.ID == "5" {
			found = true
			break
		}
	}

	if !found {
		t.Fatal("expected article ID 5 in search results")
	}
}
