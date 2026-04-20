package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"recipe-shelf/internal/model"
	"recipe-shelf/internal/repository"
	"recipe-shelf/internal/urlutil"
)

// Create godoc
// @Summary      Add a recipe by URL
// @Tags         recipes
// @Accept       json
// @Produce      json
// @Param        request  body      CreateRequest  true  "Recipe URL"
// @Success      201      {object}  RecipeResponse
// @Failure      400      {object}  ErrorResponse
// @Failure      409      {object}  RecipeResponse  "Recipe already exists"
// @Failure      422      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Router       /recipes [post]
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if req.URL == "" {
		writeError(w, http.StatusUnprocessableEntity, "url is required")
		return
	}

	normalized, err := urlutil.Normalize(req.URL)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid URL: must start with http:// or https://")
		return
	}

	// Check for duplicate.
	existing, err := h.repo.FindByNormalizedURL(normalized)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		log.Printf("find by normalized url: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if existing != nil {
		writeJSON(w, http.StatusConflict, toResponse(existing))
		return
	}

	sourceType := urlutil.DetectSource(req.URL)
	recipe := &model.Recipe{
		URL:           req.URL,
		NormalizedURL: normalized,
		SourceType:    sourceType,
		Status:        model.StatusQueued,
	}

	if err := h.repo.Create(recipe); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			// Race condition: another request inserted first.
			if existing, _ := h.repo.FindByNormalizedURL(normalized); existing != nil {
				writeJSON(w, http.StatusConflict, toResponse(existing))
				return
			}
		}
		log.Printf("create recipe: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusCreated, toResponse(recipe))
}
