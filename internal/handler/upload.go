package handler

import (
	"errors"
	"io"
	"log"
	"net/http"

	"recipe-shelf/internal/model"
	"recipe-shelf/internal/repository"
	"recipe-shelf/internal/upload"
)

// Upload godoc
// @Summary      Add a recipe from a photo or screenshot
// @Tags         recipes
// @Accept       multipart/form-data
// @Produce      json
// @Param        image  formData  file  true  "Recipe photo or screenshot (JPEG, PNG, or WebP, max 10 MB)"
// @Success      201    {object}  RecipeResponse
// @Failure      400    {object}  ErrorResponse
// @Failure      409    {object}  RecipeResponse  "Same image already uploaded"
// @Failure      413    {object}  ErrorResponse
// @Failure      422    {object}  ErrorResponse
// @Failure      500    {object}  ErrorResponse
// @Router       /recipes/upload [post]
func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	// Allow some headroom over the file limit for multipart framing.
	r.Body = http.MaxBytesReader(w, r.Body, upload.MaxSize+1<<20)

	file, _, err := r.FormFile("image")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "image is too large (max 10 MB)")
			return
		}
		writeError(w, http.StatusBadRequest, "image file is required")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, upload.MaxSize+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "could not read image")
		return
	}
	if len(data) > upload.MaxSize {
		writeError(w, http.StatusRequestEntityTooLarge, "image is too large (max 10 MB)")
		return
	}

	stored, err := upload.Save(h.mediaDir, data)
	if err != nil {
		if errors.Is(err, upload.ErrUnsupportedType) {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		log.Printf("save upload: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Check for duplicate (same image content).
	existing, err := h.repo.FindByNormalizedURL(stored.Key)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		log.Printf("find by normalized url: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if existing != nil {
		writeJSON(w, http.StatusConflict, toResponse(existing))
		return
	}

	recipe := &model.Recipe{
		URL:           stored.URL,
		NormalizedURL: stored.Key,
		SourceType:    model.SourcePhoto,
		Status:        model.StatusQueued,
	}

	if err := h.repo.Create(recipe); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			// Race condition: another request inserted first.
			if existing, _ := h.repo.FindByNormalizedURL(stored.Key); existing != nil {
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
