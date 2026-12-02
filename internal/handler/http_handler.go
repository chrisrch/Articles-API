package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/gadzz/kumparan-tugas2/internal/domain"
)

// HTTPHandler wires Gin routes to the service layer.
type HTTPHandler struct {
	svc domain.ArticleService
}

func NewHTTPHandler(svc domain.ArticleService) *HTTPHandler {
	return &HTTPHandler{svc: svc}
}

// NewRouter builds the Gin engine.
func NewRouter(svc domain.ArticleService) *gin.Engine {
	h := NewHTTPHandler(svc)
	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	api := r.Group("/api/v1")
	{
		api.GET("/articles", h.ListArticles)
		api.GET("/articles/:id", h.GetArticle)
		api.POST("/articles", h.CreateArticle)
	}

	return r
}

// ListArticles handles GET /api/v1/articles.
//
// TODO: parse author_id, q, limit, cursor (created_at + id), asc; call svc.List.
func (h *HTTPHandler) ListArticles(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "not implemented"})
}

// GetArticle handles GET /api/v1/articles/:id.
//
// TODO: call svc.Get; 404 when nil.
func (h *HTTPHandler) GetArticle(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "not implemented"})
}

// CreateArticle handles POST /api/v1/articles.
//
// TODO: bind JSON body, validate, call svc.Create, return 201.
func (h *HTTPHandler) CreateArticle(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "not implemented"})
}
