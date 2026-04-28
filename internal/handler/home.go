package handler

import (
	"log"
	"net/http"
	"strconv"

	"recipe-shelf/internal/repository"
)

// List godoc
// @Summary      List recipes with search and pagination
// @Tags         recipes
// @Produce      json
// @Param        q      query     string  false  "Search query"
// @Param        page   query     int     false  "Page number (default 1)"
// @Param        limit  query     int     false  "Results per page (default 10)"
// @Success      200  {object}  ListResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /recipes [get]
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 {
		limit = 10
	}

	opt := repository.ListOptions{
		Search: q,
		Limit:  limit,
		Offset: (page - 1) * limit,
	}

	recipes, total, err := h.repo.List(opt)
	if err != nil {
		log.Printf("list recipes: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	responses := make([]RecipeResponse, len(recipes))
	for i := range recipes {
		responses[i] = toResponse(&recipes[i])
	}

	writeJSON(w, http.StatusOK, ListResponse{
		Recipes: responses,
		Total:   total,
	})
}
