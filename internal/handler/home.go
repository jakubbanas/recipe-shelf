package handler

import (
	"log"
	"net/http"
)

// List godoc
// @Summary      List all recipes
// @Tags         recipes
// @Produce      json
// @Success      200  {array}   RecipeResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /recipes [get]
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	recipes, err := h.repo.List()
	if err != nil {
		log.Printf("list recipes: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	responses := make([]RecipeResponse, len(recipes))
	for i := range recipes {
		responses[i] = toResponse(&recipes[i])
	}
	writeJSON(w, http.StatusOK, responses)
}
