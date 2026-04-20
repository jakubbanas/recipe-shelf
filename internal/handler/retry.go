package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"recipe-shelf/internal/model"
	"recipe-shelf/internal/repository"
)

// Retry godoc
// @Summary      Retry failed recipe extraction
// @Tags         recipes
// @Produce      json
// @Param        id   path      string  true  "Recipe UUID"
// @Success      200  {object}  RecipeResponse
// @Failure      404  {object}  ErrorResponse
// @Failure      422  {object}  ErrorResponse  "Recipe is not in failed state"
// @Failure      500  {object}  ErrorResponse
// @Router       /recipes/{id}/retry [post]
func (h *Handler) Retry(w http.ResponseWriter, r *http.Request) {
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

	if !recipe.IsFailed() {
		writeError(w, http.StatusUnprocessableEntity, "only failed recipes can be retried")
		return
	}

	if err := h.repo.UpdateStatus(id, model.StatusQueued, nil); err != nil {
		log.Printf("update recipe status %s: %v", id, err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	recipe.Status = model.StatusQueued
	writeJSON(w, http.StatusOK, toResponse(recipe))
}
