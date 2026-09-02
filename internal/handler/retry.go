package handler

import (
	"database/sql"
	"errors"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"recipe-shelf/internal/model"
	"recipe-shelf/internal/repository"
)

// Retry godoc
// @Summary      Retry or re-process recipe extraction
// @Tags         recipes
// @Produce      json
// @Param        id   path      string  true  "Recipe UUID"
// @Success      200  {object}  RecipeResponse
// @Failure      404  {object}  ErrorResponse
// @Failure      409  {object}  ErrorResponse  "Recipe is already queued or processing"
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

	if recipe.Status == model.StatusQueued || recipe.Status == model.StatusProcessing {
		writeError(w, http.StatusConflict, "recipe is already being processed")
		return
	}

	if err := h.repo.UpdateStatus(id, model.StatusQueued, nil); err != nil {
		log.Printf("update recipe status %s: %v", id, err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	recipe.Status = model.StatusQueued
	recipe.ErrorMessage = sql.NullString{}
	writeJSON(w, http.StatusOK, toResponse(recipe))
}
