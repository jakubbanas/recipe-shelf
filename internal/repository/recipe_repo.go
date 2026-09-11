package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"recipe-shelf/internal/model"
)

// ErrDuplicate is returned when a recipe with the same normalized URL already exists.
var ErrDuplicate = errors.New("recipe already exists")

// ErrNotFound is returned when a recipe is not found by its ID.
var ErrNotFound = errors.New("recipe not found")

// ExtractionResult holds the data returned by the extraction pipeline.
type ExtractionResult struct {
	Title              *string
	Summary            *string
	ImageURL           *string
	SiteName           *string
	Ingredients        []string
	Steps              []string
	IngredientSections []model.Section
	StepSections       []model.Section
}

type RecipeRepo struct {
	db *sqlx.DB
}

func New(db *sqlx.DB) *RecipeRepo {
	return &RecipeRepo{db: db}
}

// Create inserts a new recipe. Returns ErrDuplicate if normalized_url already exists.
func (r *RecipeRepo) Create(recipe *model.Recipe) error {
	recipe.ID = uuid.New()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.Exec(`
		INSERT INTO recipes (id, url, normalized_url, status, source_type, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, recipe.ID, recipe.URL, recipe.NormalizedURL, model.StatusQueued, recipe.SourceType, now, now)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return ErrDuplicate
		}
		return fmt.Errorf("insert recipe: %w", err)
	}
	return nil
}

// FindByID returns a recipe by its UUID. Returns ErrNotFound if it doesn't exist.
func (r *RecipeRepo) FindByID(id uuid.UUID) (*model.Recipe, error) {
	var recipe model.Recipe
	err := r.db.Get(&recipe, `
		SELECT id, url, normalized_url, status, source_type,
		       title, summary, image_url, ingredients, steps,
		       site_name, extracted_at, error_message, pinned, created_at, updated_at
		FROM recipes WHERE id = ?
	`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find recipe by id: %w", err)
	}
	return &recipe, nil
}

// FindByNormalizedURL returns a recipe by its normalized URL, or ErrNotFound.
func (r *RecipeRepo) FindByNormalizedURL(normalizedURL string) (*model.Recipe, error) {
	var recipe model.Recipe
	err := r.db.Get(&recipe, `
		SELECT id, url, normalized_url, status, source_type,
		       title, summary, image_url, ingredients, steps,
		       site_name, extracted_at, error_message, pinned, created_at, updated_at
		FROM recipes WHERE normalized_url = ?
	`, normalizedURL)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find recipe by normalized url: %w", err)
	}
	return &recipe, nil
}

// ListOptions contains filters and pagination for List.
type ListOptions struct {
	Search string
	Offset int
	Limit  int
}

// List returns recipes matching options and the total count (ignoring pagination).
func (r *RecipeRepo) List(opt ListOptions) ([]model.Recipe, int, error) {
	var recipes []model.Recipe
	var total int

	where := "1=1"
	var args []any
	if opt.Search != "" {
		where = "(title LIKE ? OR summary LIKE ? OR site_name LIKE ?)"
		pattern := "%" + opt.Search + "%"
		args = append(args, pattern, pattern, pattern)
	}

	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM recipes WHERE %s", where)
	err := r.db.Get(&total, countQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("count recipes: %w", err)
	}

	query := fmt.Sprintf(`
		SELECT id, url, normalized_url, status, source_type,
		       title, summary, image_url, ingredients, steps,
		       site_name, extracted_at, error_message, pinned, created_at, updated_at
		FROM recipes
		WHERE %s
		ORDER BY pinned DESC, created_at DESC
	`, where)

	if opt.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, opt.Limit)
		if opt.Offset > 0 {
			query += " OFFSET ?"
			args = append(args, opt.Offset)
		}
	}

	err = r.db.Select(&recipes, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list recipes: %w", err)
	}
	return recipes, total, nil
}

// ClaimQueued atomically claims one queued recipe for processing.
// Returns ErrNotFound if no queued recipes are available.
func (r *RecipeRepo) ClaimQueued() (*model.Recipe, error) {
	var recipe model.Recipe
	err := r.db.Get(&recipe, `
		UPDATE recipes
		SET status = 'processing',
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = (
			SELECT id FROM recipes
			WHERE status = 'queued'
			ORDER BY created_at ASC
			LIMIT 1
		)
		RETURNING id, url, normalized_url, status, source_type,
		          title, summary, image_url, ingredients, steps,
		          site_name, extracted_at, error_message, pinned, created_at, updated_at
	`)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("claim queued recipe: %w", err)
	}
	return &recipe, nil
}

// UpdateExtracted writes extraction results and sets status to 'ready'.
func (r *RecipeRepo) UpdateExtracted(id uuid.UUID, result ExtractionResult) error {
	var ingData any
	if len(result.IngredientSections) > 0 {
		ingData = result.IngredientSections
	} else {
		ingData = result.Ingredients
	}
	ingredients, err := json.Marshal(ingData)
	if err != nil {
		return fmt.Errorf("marshal ingredients: %w", err)
	}

	var stepData any
	if len(result.StepSections) > 0 {
		stepData = result.StepSections
	} else {
		stepData = result.Steps
	}
	steps, err := json.Marshal(stepData)
	if err != nil {
		return fmt.Errorf("marshal steps: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	_, err = r.db.Exec(`
		UPDATE recipes
		SET status        = 'ready',
		    title         = ?,
		    summary       = ?,
		    image_url     = ?,
		    site_name     = ?,
		    ingredients   = ?,
		    steps         = ?,
		    error_message = NULL,
		    extracted_at  = ?,
		    updated_at    = ?
		WHERE id = ?
	`, result.Title, result.Summary, result.ImageURL, result.SiteName,
		ingredients, steps, now, now, id)
	if err != nil {
		return fmt.Errorf("update extracted recipe: %w", err)
	}
	return nil
}

// UpdateStatus updates a recipe's status and optional error message.
func (r *RecipeRepo) UpdateStatus(id uuid.UUID, status model.Status, errMsg *string) error {
	_, err := r.db.Exec(`
		UPDATE recipes
		SET status        = ?,
		    error_message = ?,
		    updated_at    = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, status, errMsg, id)
	if err != nil {
		return fmt.Errorf("update recipe status: %w", err)
	}
	return nil
}

// Delete permanently removes a recipe.
func (r *RecipeRepo) Delete(id uuid.UUID) error {
	_, err := r.db.Exec(`DELETE FROM recipes WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete recipe: %w", err)
	}
	return nil
}

// TogglePin flips the pinned status of a recipe and returns the new value.
func (r *RecipeRepo) TogglePin(id uuid.UUID) (bool, error) {
	var pinned bool
	err := r.db.Get(&pinned, `
		UPDATE recipes
		SET pinned = NOT pinned,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
		RETURNING pinned
	`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("toggle pin: %w", err)
	}
	return pinned, nil
}

// RequeueFailed resets all failed recipes back to 'queued' status and clears error messages.
// Returns the number of recipes requeued.
func (r *RecipeRepo) RequeueFailed() (int64, error) {
	result, err := r.db.Exec(`
		UPDATE recipes
		SET status        = 'queued',
		    error_message = NULL,
		    updated_at    = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE status = 'failed'
	`)
	if err != nil {
		return 0, fmt.Errorf("requeue failed recipes: %w", err)
	}
	return result.RowsAffected()
}

// FindFailed returns all recipes with status 'failed' ordered by created_at.
func (r *RecipeRepo) FindFailed() ([]model.Recipe, error) {
	var recipes []model.Recipe
	err := r.db.Select(&recipes, `
		SELECT id, url, normalized_url, status, source_type,
		       title, summary, image_url, ingredients, steps,
		       site_name, extracted_at, error_message, pinned, created_at, updated_at
		FROM recipes
		WHERE status = 'failed'
		ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("find failed recipes: %w", err)
	}
	return recipes, nil
}


