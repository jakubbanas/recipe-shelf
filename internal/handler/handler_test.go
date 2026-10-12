package handler_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"recipe-shelf/internal/handler"
	"recipe-shelf/internal/model"
	"recipe-shelf/internal/repository"
)

// --- Fake repo implementing handler.Repo ---

type fakeRepo struct {
	byID  map[string]*model.Recipe
	byURL map[string]*model.Recipe
	all   []*model.Recipe
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		byID:  make(map[string]*model.Recipe),
		byURL: make(map[string]*model.Recipe),
	}
}

func (r *fakeRepo) add(recipe *model.Recipe) {
	r.byID[recipe.ID.String()] = recipe
	r.byURL[recipe.NormalizedURL] = recipe
	r.all = append(r.all, recipe)
}

func (r *fakeRepo) Create(recipe *model.Recipe) error {
	if _, exists := r.byURL[recipe.NormalizedURL]; exists {
		return repository.ErrDuplicate
	}
	recipe.ID = uuid.New()
	r.add(recipe)
	return nil
}

func (r *fakeRepo) FindByID(id uuid.UUID) (*model.Recipe, error) {
	if rec, ok := r.byID[id.String()]; ok {
		return rec, nil
	}
	return nil, repository.ErrNotFound
}

func (r *fakeRepo) FindByNormalizedURL(u string) (*model.Recipe, error) {
	if rec, ok := r.byURL[u]; ok {
		return rec, nil
	}
	return nil, repository.ErrNotFound
}

func (r *fakeRepo) List(_ repository.ListOptions) ([]model.Recipe, int, error) {
	out := make([]model.Recipe, len(r.all))
	for i, rec := range r.all {
		out[i] = *rec
	}
	return out, len(out), nil
}

func (r *fakeRepo) UpdateStatus(id uuid.UUID, status model.Status, _ *string) error {
	if rec, ok := r.byID[id.String()]; ok {
		rec.Status = status
		return nil
	}
	return repository.ErrNotFound
}

func (r *fakeRepo) Delete(id uuid.UUID) error {
	rec, ok := r.byID[id.String()]
	if !ok {
		return repository.ErrNotFound
	}
	delete(r.byID, id.String())
	delete(r.byURL, rec.NormalizedURL)
	newAll := r.all[:0]
	for _, r2 := range r.all {
		if r2.ID != id {
			newAll = append(newAll, r2)
		}
	}
	r.all = newAll
	return nil
}

func (r *fakeRepo) TogglePin(id uuid.UUID) (bool, error) {
	if rec, ok := r.byID[id.String()]; ok {
		rec.Pinned = !rec.Pinned
		return rec.Pinned, nil
	}
	return false, repository.ErrNotFound
}

// Compile-time interface check.
var _ handler.Repo = (*fakeRepo)(nil)

// --- Router setup ---

func newTestRouter(h *handler.Handler) http.Handler {
	r := chi.NewRouter()
	r.Get("/api/recipes", h.List)
	r.Post("/api/recipes", h.Create)
	r.Post("/api/recipes/upload", h.Upload)
	r.Get("/api/recipes/{id}", h.Get)
	r.Delete("/api/recipes/{id}", h.Delete)
	r.Patch("/api/recipes/{id}/pin", h.TogglePin)
	r.Post("/api/recipes/{id}/retry", h.Retry)
	return r
}

func setup(t *testing.T) (*handler.Handler, *fakeRepo, http.Handler) {
	t.Helper()
	repo := newFakeRepo()
	h := handler.New(repo)
	return h, repo, newTestRouter(h)
}

func jsonBody(t *testing.T, v any) *bytes.Buffer {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal JSON: %v", err)
	}
	return bytes.NewBuffer(b)
}

// --- Tests ---

func TestListHandler_EmptyShelf(t *testing.T) {
	_, _, router := setup(t)
	req := httptest.NewRequest(http.MethodGet, "/api/recipes", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GET /api/recipes: status %d, want 200", w.Code)
	}
	var resp handler.ListResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Recipes) != 0 {
		t.Errorf("expected 0 recipes, got %d", len(resp.Recipes))
	}
}

func TestListHandler_ReturnsList(t *testing.T) {
	_, repo, router := setup(t)
	repo.add(&model.Recipe{
		ID:            uuid.New(),
		URL:           "https://example.com/recipe",
		NormalizedURL: "https://example.com/recipe",
		Status:        model.StatusReady,
		SourceType:    model.SourceBlog,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/recipes", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status %d, want 200", w.Code)
	}
	var resp handler.ListResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Recipes) != 1 {
		t.Errorf("expected 1 recipe, got %d", len(resp.Recipes))
	}
}

func TestCreateHandler_InvalidURL(t *testing.T) {
	_, _, router := setup(t)
	req := httptest.NewRequest(http.MethodPost, "/api/recipes",
		jsonBody(t, map[string]string{"url": "ftp://example.com/recipe"}))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("POST /api/recipes (ftp URL): status %d, want 422", w.Code)
	}
	var resp handler.ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if resp.Error == "" {
		t.Error("expected non-empty error message")
	}
}

func TestCreateHandler_MissingURL(t *testing.T) {
	_, _, router := setup(t)
	req := httptest.NewRequest(http.MethodPost, "/api/recipes",
		jsonBody(t, map[string]string{}))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("status %d, want 422", w.Code)
	}
}

func TestCreateHandler_ValidURL_Returns201(t *testing.T) {
	_, _, router := setup(t)
	req := httptest.NewRequest(http.MethodPost, "/api/recipes",
		jsonBody(t, map[string]string{"url": "https://example.com/my-recipe"}))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("POST /api/recipes (valid URL): status %d, want 201", w.Code)
	}
	var resp handler.RecipeResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.ID == "" {
		t.Error("expected non-empty ID in response")
	}
	if resp.Status != string(model.StatusQueued) {
		t.Errorf("status %q, want %q", resp.Status, model.StatusQueued)
	}
}

func TestCreateHandler_DuplicateURL_Returns409(t *testing.T) {
	_, repo, router := setup(t)

	existing := &model.Recipe{
		ID:            uuid.New(),
		URL:           "https://example.com/pasta",
		NormalizedURL: "https://example.com/pasta",
		Status:        model.StatusQueued,
		SourceType:    model.SourceBlog,
	}
	repo.add(existing)

	req := httptest.NewRequest(http.MethodPost, "/api/recipes",
		jsonBody(t, map[string]string{"url": "https://example.com/pasta"}))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("status %d, want 409", w.Code)
	}
	var resp handler.RecipeResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.ID != existing.ID.String() {
		t.Errorf("conflict response ID %q, want %q", resp.ID, existing.ID.String())
	}
}

func TestGetHandler_NotFound(t *testing.T) {
	_, _, router := setup(t)
	req := httptest.NewRequest(http.MethodGet, "/api/recipes/"+uuid.New().String(), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404", w.Code)
	}
}

func TestGetHandler_InvalidID(t *testing.T) {
	_, _, router := setup(t)
	req := httptest.NewRequest(http.MethodGet, "/api/recipes/not-a-uuid", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404", w.Code)
	}
}

func TestGetHandler_Found(t *testing.T) {
	_, repo, router := setup(t)
	recipe := &model.Recipe{
		ID:            uuid.New(),
		URL:           "https://example.com/recipe",
		NormalizedURL: "https://example.com/recipe",
		Status:        model.StatusReady,
		SourceType:    model.SourceBlog,
		Title:         sql.NullString{String: "My Recipe", Valid: true},
	}
	repo.add(recipe)

	req := httptest.NewRequest(http.MethodGet, "/api/recipes/"+recipe.ID.String(), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status %d, want 200", w.Code)
	}
	var resp handler.RecipeResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.ID != recipe.ID.String() {
		t.Errorf("ID %q, want %q", resp.ID, recipe.ID.String())
	}
	if resp.Title == nil || *resp.Title != "My Recipe" {
		t.Errorf("title %v, want 'My Recipe'", resp.Title)
	}
}

func TestRetryHandler_AlreadyProcessing(t *testing.T) {
	_, repo, router := setup(t)

	for _, status := range []model.Status{model.StatusQueued, model.StatusProcessing} {
		rec := &model.Recipe{
			ID:            uuid.New(),
			URL:           "https://example.com/recipe-" + string(status),
			NormalizedURL: "https://example.com/recipe-" + string(status),
			Status:        status,
			SourceType:    model.SourceBlog,
		}
		repo.add(rec)

		req := httptest.NewRequest(http.MethodPost, "/api/recipes/"+rec.ID.String()+"/retry", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusConflict {
			t.Errorf("status for %s: got %d, want 409", status, w.Code)
		}
	}
}

func TestRetryHandler_ResetsReadyRecipe(t *testing.T) {
	_, repo, router := setup(t)

	recipe := &model.Recipe{
		ID:            uuid.New(),
		URL:           "https://example.com/recipe",
		NormalizedURL: "https://example.com/recipe",
		Status:        model.StatusReady,
		SourceType:    model.SourceBlog,
		Title:         sql.NullString{String: "Old Title", Valid: true},
	}
	repo.add(recipe)

	req := httptest.NewRequest(http.MethodPost, "/api/recipes/"+recipe.ID.String()+"/retry", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status %d, want 200", w.Code)
	}
	var resp handler.RecipeResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Status != string(model.StatusQueued) {
		t.Errorf("response status %q, want queued", resp.Status)
	}
	if recipe.Status != model.StatusQueued {
		t.Errorf("repo recipe status %q, want queued", recipe.Status)
	}
}

func TestRetryHandler_ResetsFailed(t *testing.T) {
	_, repo, router := setup(t)

	recipe := &model.Recipe{
		ID:            uuid.New(),
		URL:           "https://example.com/recipe",
		NormalizedURL: "https://example.com/recipe",
		Status:        model.StatusFailed,
		SourceType:    model.SourceBlog,
	}
	repo.add(recipe)

	req := httptest.NewRequest(http.MethodPost, "/api/recipes/"+recipe.ID.String()+"/retry", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status %d, want 200", w.Code)
	}
	var resp handler.RecipeResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Status != string(model.StatusQueued) {
		t.Errorf("status %q, want queued", resp.Status)
	}
}

func TestDeleteHandler_NotFound(t *testing.T) {
	_, _, router := setup(t)
	req := httptest.NewRequest(http.MethodDelete, "/api/recipes/"+uuid.New().String(), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404", w.Code)
	}
}

func TestDeleteHandler_DeletesRecipe(t *testing.T) {
	_, repo, router := setup(t)

	recipe := &model.Recipe{
		ID:            uuid.New(),
		URL:           "https://example.com/recipe",
		NormalizedURL: "https://example.com/recipe",
		Status:        model.StatusReady,
		SourceType:    model.SourceBlog,
	}
	repo.add(recipe)

	req := httptest.NewRequest(http.MethodDelete, "/api/recipes/"+recipe.ID.String(), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Errorf("status %d, want 204", w.Code)
	}
	if _, err := repo.FindByID(recipe.ID); err != repository.ErrNotFound {
		t.Error("recipe not deleted")
	}
}

func TestTogglePinHandler(t *testing.T) {
	_, repo, router := setup(t)

	recipe := &model.Recipe{
		ID:            uuid.New(),
		URL:           "https://example.com/recipe",
		NormalizedURL: "https://example.com/recipe",
		Status:        model.StatusReady,
		SourceType:    model.SourceBlog,
		Pinned:        false,
	}
	repo.add(recipe)

	// Pin it
	req := httptest.NewRequest(http.MethodPatch, "/api/recipes/"+recipe.ID.String()+"/pin", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Pin: status %d, want 200", w.Code)
	}
	var resp map[string]bool
	json.NewDecoder(w.Body).Decode(&resp)
	if !resp["pinned"] {
		t.Error("expected pinned: true")
	}
	if !recipe.Pinned {
		t.Error("model not updated to pinned")
	}

	// Unpin it
	req = httptest.NewRequest(http.MethodPatch, "/api/recipes/"+recipe.ID.String()+"/pin", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Unpin: status %d, want 200", w.Code)
	}
	json.NewDecoder(w.Body).Decode(&resp)
	if resp["pinned"] {
		t.Error("expected pinned: false")
	}
	if recipe.Pinned {
		t.Error("model not updated to unpinned")
	}
}

func TestVersionHandler(t *testing.T) {
	repo := newFakeRepo()
	h := handler.New(repo)
	h.SetYtdlpVersionFn(func() string {
		return "2026.08.19"
	})

	req := httptest.NewRequest(http.MethodGet, "/api/version", nil)
	w := httptest.NewRecorder()
	h.Version(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	var resp handler.VersionResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if resp.Ytdlp != "2026.08.19" {
		t.Fatalf("expected ytdlp 2026.08.19, got %q", resp.Ytdlp)
	}
}

func TestGetRecipe_WithSections(t *testing.T) {
	_, repo, router := setup(t)

	ingJSON := `[{"title":"Dough","items":["500g flour","325ml water"]},{"title":"Toppings","items":["200g sauce","250g cheese"]}]`
	stepJSON := `[{"title":"Dough","items":["Mix and knead."]},{"title":"Baking","items":["Bake at 250C."]}]`

	recipe := &model.Recipe{
		ID:            uuid.New(),
		URL:           "https://example.com/pizza",
		NormalizedURL: "https://example.com/pizza",
		Status:        model.StatusReady,
		SourceType:    model.SourceBlog,
		Title:         sql.NullString{String: "Pizza", Valid: true},
		Ingredients:   []byte(ingJSON),
		Steps:         []byte(stepJSON),
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	repo.add(recipe)

	req := httptest.NewRequest(http.MethodGet, "/api/recipes/"+recipe.ID.String(), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", w.Code)
	}

	var resp handler.RecipeResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(resp.Ingredients) != 4 {
		t.Errorf("flat ingredients: got %d, want 4", len(resp.Ingredients))
	}
	if len(resp.IngredientSections) != 2 {
		t.Fatalf("ingredient sections: got %d, want 2", len(resp.IngredientSections))
	}
	if resp.IngredientSections[0].Title != "Dough" {
		t.Errorf("section 0 title: got %q, want 'Dough'", resp.IngredientSections[0].Title)
	}
	if len(resp.IngredientSections[0].Items) != 2 {
		t.Errorf("section 0 items: got %d, want 2", len(resp.IngredientSections[0].Items))
	}

	if len(resp.Steps) != 2 {
		t.Errorf("flat steps: got %d, want 2", len(resp.Steps))
	}
	if len(resp.StepSections) != 2 {
		t.Fatalf("step sections: got %d, want 2", len(resp.StepSections))
	}
	if resp.StepSections[0].Title != "Dough" {
		t.Errorf("step section 0 title: got %q, want 'Dough'", resp.StepSections[0].Title)
	}
}

func TestGetRecipe_LegacyFlat(t *testing.T) {
	_, repo, router := setup(t)

	ingJSON := `["200g pasta","100g cheese"]`
	stepJSON := `["Boil pasta.","Add cheese."]`

	recipe := &model.Recipe{
		ID:            uuid.New(),
		URL:           "https://example.com/pasta",
		NormalizedURL: "https://example.com/pasta",
		Status:        model.StatusReady,
		SourceType:    model.SourceBlog,
		Title:         sql.NullString{String: "Pasta", Valid: true},
		Ingredients:   []byte(ingJSON),
		Steps:         []byte(stepJSON),
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	repo.add(recipe)

	req := httptest.NewRequest(http.MethodGet, "/api/recipes/"+recipe.ID.String(), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", w.Code)
	}

	var resp handler.RecipeResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(resp.Ingredients) != 2 {
		t.Errorf("flat ingredients: got %d, want 2", len(resp.Ingredients))
	}
	if len(resp.IngredientSections) != 1 {
		t.Fatalf("ingredient sections: got %d, want 1", len(resp.IngredientSections))
	}
	if resp.IngredientSections[0].Title != "" {
		t.Errorf("legacy section title: got %q, want ''", resp.IngredientSections[0].Title)
	}

	if len(resp.Steps) != 2 {
		t.Errorf("flat steps: got %d, want 2", len(resp.Steps))
	}
	if len(resp.StepSections) != 1 {
		t.Fatalf("step sections: got %d, want 1", len(resp.StepSections))
	}
}
