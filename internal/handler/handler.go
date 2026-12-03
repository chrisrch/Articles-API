package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/gadzz/kumparan-tugas2/internal/dto"
	_ "github.com/gadzz/kumparan-tugas2/internal/model" // referenced by Swaggo annotations
	"github.com/gadzz/kumparan-tugas2/internal/service"
)

type Handler struct {
	svc *service.ArticleService
}

func NewHandler(svc *service.ArticleService) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(r gin.IRouter) {
	r.POST("/articles", h.create)
	r.GET("/articles", h.list)
	r.GET("/articles/:id", h.get)
	r.PUT("/articles/:id", h.update)
	r.GET("/healthz", h.health)
}

// health godoc
//
//	@Summary		Health check
//	@Description	Liveness probe. Returns ok when the HTTP server is up.
//	@Tags			system
//	@Produce		json
//	@Success		200	{object}	map[string]string	"status ok"
//	@Router			/healthz [get]
func (h *Handler) health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// create godoc
//
//	@Summary		Create an article
//	@Description	Creates a new article, persists it, and enqueues an outbox event for search indexing. Returns the stored article with a generated ULID and server-side timestamp.
//	@Tags			articles
//	@Accept			json
//	@Produce		json
//	@Param			article	body		dto.CreateArticleInput	true	"Article payload"
//	@Success		201		{object}	model.Article
//	@Failure		400		{object}	map[string]string	"invalid json or invalid input"
//	@Failure		500		{object}	map[string]string	"internal error"
//	@Header			201		{string}	Location	"Relative path to the created article"
//	@Router			/articles [post]
func (h *Handler) create(c *gin.Context) {
	var in dto.CreateArticleInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json: " + err.Error()})
		return
	}
	a, err := h.svc.Create(c.Request.Context(), in)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.Header("Location", "/article/"+a.ID)
	c.JSON(http.StatusCreated, a)
}

// get godoc
//
//	@Summary		Get an article
//	@Description	Returns a single article by ID.
//	@Tags			articles
//	@Produce		json
//	@Param			id	path		string	true	"Article ID"
//	@Success		200	{object}	model.Article
//	@Failure		404	{object}	map[string]string	"not found"
//	@Failure		500	{object}	map[string]string	"internal error"
//	@Router			/articles/{id} [get]
func (h *Handler) get(c *gin.Context) {
	a, err := h.svc.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, a)
}

// update godoc
//
//	@Summary		Update an article
//	@Description	Replaces the title and body of an existing article and enqueues an outbox event for search indexing. Returns the updated article.
//	@Tags			articles
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string					true	"Article ID"
//	@Param			article	body		dto.UpdateArticleInput	true	"Fields to update"
//	@Success		200		{object}	model.Article
//	@Failure		400		{object}	map[string]string	"invalid json or invalid input"
//	@Failure		404		{object}	map[string]string	"not found"
//	@Failure		500		{object}	map[string]string	"internal error"
//	@Router			/articles/{id} [put]
func (h *Handler) update(c *gin.Context) {
	var in dto.UpdateArticleInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json: " + err.Error()})
		return
	}
	a, err := h.svc.Update(c.Request.Context(), c.Param("id"), in.Title, in.Body)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, a)
}

// list godoc
//
//	@Summary		List articles
//	@Description	Returns a newest-first page of articles. When query is set the request is served from OpenSearch (full-text search); otherwise it is served from Postgres. Pagination is keyset-based: pass the next_cursor from the previous response as cursor.
//	@Tags			articles
//	@Produce		json
//	@Param			limit		query		int		false	"Page size (default 20, capped at 100)"
//	@Param			query		query		string	false	"Full-text search term (routes to OpenSearch)"
//	@Param			author		query		string	false	"Author name filter"
//	@Param			author_id	query		string	false	"Author ID filter"
//	@Param			cursor		query		string	false	"Opaque pagination cursor (next_cursor from a previous response)"
//	@Success		200			{object}	model.ListResponse
//	@Failure		400			{object}	map[string]string	"invalid cursor"
//	@Failure		500			{object}	map[string]string	"internal error"
//	@Router			/articles [get]
func (h *Handler) list(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	resp, err := h.svc.List(c.Request.Context(), service.ListParams{
		Query:    c.Query("query"),
		Author:   c.Query("author"),
		AuthorID: c.Query("author_id"),
		Cursor:   c.Query("cursor"),
		Limit:    limit,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func writeErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}
