package handler

import (
	"errors"
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"recipe-shelf/internal/model"
	"recipe-shelf/internal/repository"
	"recipe-shelf/internal/upload"
)

// Delete godoc
// @Summary      Delete a recipe
// @Tags         recipes
// @Param        id  path  string  true  "Recipe UUID"
// @Success      204
// @Failure      404  {object}  ErrorResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /recipes/{id} [delete]
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "recipe not found")
		return
	}

	// Look up the recipe first so an uploaded photo can be removed with it.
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

	if err := h.repo.Delete(id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "recipe not found")
			return
		}
		log.Printf("delete recipe %s: %v", id, err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if recipe.SourceType == model.SourcePhoto {
		if path, err := upload.Path(h.mediaDir, recipe.URL); err == nil {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				log.Printf("remove uploaded photo for %s: %v", id, err)
			}
		}
	}

	w.WriteHeader(http.StatusNoContent)
}
