package test

import (
	"fmt"
	"time"

	"github.com/gadzz/kumparan-tugas2/internal/model"
)

// GenerateArticle generates n sample articles for testing purposes.
// Each article receives a unique ID, author, title, and body.
func GenerateArticle(n int) []model.Article {
	articles := make([]model.Article, 0, n)

	for i := range n {
		articles = append(articles, model.Article{
			ID:         fmt.Sprint(i),
			AuthorID:   fmt.Sprint(i + 100),
			AuthorName: fmt.Sprintf("Penulis %d", i),
			Title:      fmt.Sprintf("Test Artikel %d", i),
			Body:       fmt.Sprintf("Test Artikel Body %d", i),
			CreatedAt:  time.Now().UTC(),
		})
	}
	return articles
}
