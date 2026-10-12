package handler

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"

	"recipe-shelf/internal/model"
	"recipe-shelf/internal/repository"
)

// Repo is the subset of repository.RecipeRepo used by handlers.
// Defined as an interface to allow mocking in tests.
type Repo interface {
	Create(recipe *model.Recipe) error
	FindByID(id uuid.UUID) (*model.Recipe, error)
	FindByNormalizedURL(normalizedURL string) (*model.Recipe, error)
	List(opt repository.ListOptions) ([]model.Recipe, int, error)
	UpdateStatus(id uuid.UUID, status model.Status, errMsg *string) error
	Delete(id uuid.UUID) error
	TogglePin(id uuid.UUID) (bool, error)
}

// Handler holds shared dependencies for all HTTP handlers.
type Handler struct {
	repo           Repo
	ytdlpVersionFn func() string
	mediaDir       string
}

// New creates a Handler with the given repository.
func New(repo Repo) *Handler {
	return &Handler{repo: repo}
}

// SetMediaDir sets the directory where uploaded photos are stored.
func (h *Handler) SetMediaDir(dir string) {
	h.mediaDir = dir
}

// ListResponse is the JSON envelope for recipe lists.
type ListResponse struct {
	Recipes []RecipeResponse `json:"recipes"`
	Total   int              `json:"total"`
}

// RecipeResponse is the JSON representation of a recipe.
// RecipeResponse is the JSON representation of a recipe.
type RecipeResponse struct {
	ID                 string          `json:"id"`
	URL                string          `json:"url"`
	Status             string          `json:"status"`
	SourceType         string          `json:"source_type"`
	Pinned             bool            `json:"pinned"`
	Title              *string         `json:"title,omitempty"`
	Summary            *string         `json:"summary,omitempty"`
	ImageURL           *string         `json:"image_url,omitempty"`
	SiteName           *string         `json:"site_name,omitempty"`
	Ingredients        []string        `json:"ingredients"`
	Steps              []string        `json:"steps"`
	IngredientSections []model.Section `json:"ingredient_sections,omitempty"`
	StepSections       []model.Section `json:"step_sections,omitempty"`
	ErrorMessage       *string         `json:"error_message,omitempty"`
	ExtractedAt        *time.Time      `json:"extracted_at,omitempty"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

// ErrorResponse is the JSON error envelope.
type ErrorResponse struct {
	Error string `json:"error"`
}

// CreateRequest is the JSON body for POST /api/recipes.
type CreateRequest struct {
	URL string `json:"url"`
}

// toResponse converts a model.Recipe to a RecipeResponse.
func toResponse(r *model.Recipe) RecipeResponse {
	ingSections, ingredients := parseSectionsAndFlat(r.Ingredients)
	stepSections, steps := parseSectionsAndFlat(r.Steps)

	resp := RecipeResponse{
		ID:                 r.ID.String(),
		URL:                r.URL,
		Status:             string(r.Status),
		SourceType:         string(r.SourceType),
		Pinned:             r.Pinned,
		Ingredients:        ingredients,
		Steps:              steps,
		IngredientSections: ingSections,
		StepSections:       stepSections,
		CreatedAt:          parseTime(r.CreatedAt),
		UpdatedAt:          parseTime(r.UpdatedAt),
	}
	if r.Title.Valid {
		resp.Title = &r.Title.String
	}
	if r.Summary.Valid {
		resp.Summary = &r.Summary.String
	}
	if r.ImageURL.Valid {
		resp.ImageURL = &r.ImageURL.String
	}
	if r.SiteName.Valid {
		resp.SiteName = &r.SiteName.String
	}
	if r.ErrorMessage.Valid {
		resp.ErrorMessage = &r.ErrorMessage.String
	}
	if r.ExtractedAt.Valid {
		if t, err := time.Parse(time.RFC3339, r.ExtractedAt.String); err == nil {
			resp.ExtractedAt = &t
		}
	}
	return resp
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("writeJSON: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, ErrorResponse{Error: msg})
}

// parseJSONSlice decodes a JSONB []byte into a []string, returning nil on failure.
func parseJSONSlice(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// parseSectionsAndFlat parses a JSON column which may be either []model.Section or []string.
// It returns both the structured sections and the flattened list of strings.
func parseSectionsAndFlat(raw []byte) ([]model.Section, []string) {
	if len(raw) == 0 {
		return nil, nil
	}

	// 1. Try decoding as []model.Section
	var sections []model.Section
	if err := json.Unmarshal(raw, &sections); err == nil && len(sections) > 0 {
		var flat []string
		for _, s := range sections {
			flat = append(flat, s.Items...)
		}
		if len(flat) > 0 {
			return sections, flat
		}
	}

	// 2. Fallback: decode as legacy []string
	var flat []string
	if err := json.Unmarshal(raw, &flat); err == nil && len(flat) > 0 {
		return []model.Section{{Items: flat}}, flat
	}

	return nil, nil
}
