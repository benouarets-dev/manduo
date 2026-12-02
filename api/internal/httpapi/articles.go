package httpapi

import (
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/sales"
)

func (s *server) articleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/article-categories", s.staff(nil, func(c call) (result, error) {
		items, err := sales.ListArticleCategories(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("POST /v1/article-categories", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		var in sales.ArticleCategoryInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		cat, err := sales.CreateArticleCategory(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: cat}, err
	}))
	mux.HandleFunc("PUT /v1/article-categories/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in sales.ArticleCategoryInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		cat, err := sales.UpdateArticleCategory(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: cat}, err
	}))
	mux.HandleFunc("DELETE /v1/article-categories/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, sales.DeleteArticleCategory(c.ctx, c.tx, c.actor, id)
	}))

	mux.HandleFunc("GET /v1/articles", s.staff(nil, list(sales.ListArticles)))
	mux.HandleFunc("POST /v1/articles", s.staff(identity.Role.CanWriteSales, createArticle))
	mux.HandleFunc("PUT /v1/articles/{id}", s.staff(identity.Role.CanWriteSales, changeArticle(nil)))
	mux.HandleFunc("POST /v1/articles/{id}/archive", s.staff(identity.Role.CanWriteSales, changeArticle(new(true))))
	mux.HandleFunc("POST /v1/articles/{id}/restore", s.staff(identity.Role.CanWriteSales, changeArticle(new(false))))

	// Lager-Standorte & Warenein-/Warenausgang
	mux.HandleFunc("GET /v1/warehouses", s.staff(nil, func(c call) (result, error) {
		items, err := sales.ListWarehouses(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("POST /v1/warehouses", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		var in sales.WarehouseInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		w, err := sales.CreateWarehouse(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: w}, err
	}))
	mux.HandleFunc("PUT /v1/warehouses/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in sales.WarehouseInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		w, err := sales.UpdateWarehouse(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: w}, err
	}))
	mux.HandleFunc("DELETE /v1/warehouses/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, sales.DeleteWarehouse(c.ctx, c.tx, c.actor, id)
	}))
	mux.HandleFunc("GET /v1/inventory/stock", s.staff(nil, func(c call) (result, error) {
		var warehouseID, articleID *uuid.UUID
		if raw := c.req.URL.Query().Get("warehouseId"); raw != "" {
			parsed, err := uuid.Parse(raw)
			if err != nil {
				return result{}, fail(http.StatusBadRequest, "invalid_id")
			}
			warehouseID = &parsed
		}
		if raw := c.req.URL.Query().Get("articleId"); raw != "" {
			parsed, err := uuid.Parse(raw)
			if err != nil {
				return result{}, fail(http.StatusBadRequest, "invalid_id")
			}
			articleID = &parsed
		}
		search, err := parseListSearch(c.req.URL.Query().Get("search"))
		if err != nil {
			return result{}, err
		}
		items, err := sales.ListStock(c.ctx, c.tx, c.actor, warehouseID, articleID, search)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("GET /v1/inventory/movements", s.staff(nil, func(c call) (result, error) {
		var warehouseID, articleID *uuid.UUID
		if raw := c.req.URL.Query().Get("warehouseId"); raw != "" {
			parsed, err := uuid.Parse(raw)
			if err != nil {
				return result{}, fail(http.StatusBadRequest, "invalid_id")
			}
			warehouseID = &parsed
		}
		if raw := c.req.URL.Query().Get("articleId"); raw != "" {
			parsed, err := uuid.Parse(raw)
			if err != nil {
				return result{}, fail(http.StatusBadRequest, "invalid_id")
			}
			articleID = &parsed
		}
		kind := c.req.URL.Query().Get("kind")
		limit, _ := strconv.Atoi(c.req.URL.Query().Get("limit"))
		search, err := parseListSearch(c.req.URL.Query().Get("search"))
		if err != nil {
			return result{}, err
		}
		items, err := sales.ListMovements(c.ctx, c.tx, c.actor, warehouseID, articleID, kind, search, limit)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("POST /v1/inventory/movements", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		var in sales.MovementInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		m, err := sales.RecordMovement(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: m}, err
	}))
}

func createArticle(c call) (result, error) {
	var in sales.ArticleInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	article, err := sales.CreateArticle(c.ctx, c.tx, c.actor, in)
	return result{status: http.StatusCreated, etag: etag(article.Version), body: article}, err
}

func changeArticle(archived *bool) func(call) (result, error) {
	return func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		version, err := ifMatch(c)
		if err != nil {
			return result{}, err
		}
		var article sales.Article
		if archived != nil {
			article, err = sales.SetArticleArchived(c.ctx, c.tx, c.actor, id, version, *archived)
		} else {
			var in sales.ArticleInput
			if err := decode(c, &in); err != nil {
				return result{}, err
			}
			article, err = sales.UpdateArticle(c.ctx, c.tx, c.actor, id, version, in)
		}
		return result{status: http.StatusOK, etag: etag(article.Version), body: article}, err
	}
}
