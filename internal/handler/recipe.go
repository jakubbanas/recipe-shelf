package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"recipe-shelf/internal/repository"
)

// Get godoc
// @Summary      Get a recipe by ID
// @Tags         recipes
// @Produce      json
// @Param        id   path      string  true  "Recipe UUID"
// @Success      200  {object}  RecipeResponse
// @Failure      404  {object}  ErrorResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /recipes/{id} [get]
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "recipe not found")
		return
	}

	recipe, err := h.repo.FindByID(id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "recipe not found")
			return
		}
		log.Printf("find recipe %s: %v", id, err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, toResponse(recipe))
}
