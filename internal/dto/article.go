package dto

// CreateArticleInput is the request body for creating an article.
type CreateArticleInput struct {
	AuthorID   string `json:"author_id"`
	AuthorName string `json:"author_name"`
	Title      string `json:"title"`
	Body       string `json:"body"`
}
type UpdateArticleInput struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}
