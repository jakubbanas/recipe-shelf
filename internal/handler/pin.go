package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"recipe-shelf/internal/repository"
)

// TogglePin godoc
// @Summary      Toggle pin status of a recipe
// @Tags         recipes
// @Produce      json
// @Param        id   path      string  true  "Recipe UUID"
// @Success      200  {object}  map[string]bool
// @Failure      404  {object}  ErrorResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /recipes/{id}/pin [patch]
func (h *Handler) TogglePin(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "recipe not found")
		return
	}

	pinned, err := h.repo.TogglePin(id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "recipe not found")
			return
		}
		log.Printf("toggle pin %s: %v", id, err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"pinned": pinned})
}
