package worker

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"recipe-shelf/internal/fetcher"
	"recipe-shelf/internal/gemini"
	"recipe-shelf/internal/model"
	"recipe-shelf/internal/repository"
)

// --- Stub repo for worker tests ---

type stubRepo struct {
	mu      sync.Mutex
	queue   []*model.Recipe
	results map[string]model.Status
	errors  map[string]string
}

func newStubRepo() *stubRepo {
	return &stubRepo{
		results: make(map[string]model.Status),
		errors:  make(map[string]string),
	}
}

func (r *stubRepo) enqueue(recipe *model.Recipe) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.queue = append(r.queue, recipe)
}

func (r *stubRepo) ClaimQueued() (*model.Recipe, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rec := range r.queue {
		if rec.Status == model.StatusQueued {
			rec.Status = model.StatusProcessing
			return rec, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (r *stubRepo) UpdateExtracted(id uuid.UUID, _ repository.ExtractionResult) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results[id.String()] = model.StatusReady
	return nil
}

func (r *stubRepo) UpdateStatus(id uuid.UUID, status model.Status, errMsg *string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results[id.String()] = status
	if errMsg != nil {
		r.errors[id.String()] = *errMsg
	}
	return nil
}

func (r *stubRepo) statusOf(id uuid.UUID) model.Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.results[id.String()]
}

// Verify stubRepo satisfies the Repo interface.
var _ Repo = (*stubRepo)(nil)

// --- Helpers ---

func makeRecipe(sourceType model.SourceType) *model.Recipe {
	return &model.Recipe{
		ID:         uuid.New(),
		URL:        "https://example.com/recipe",
		SourceType: sourceType,
		Status:     model.StatusQueued,
	}
}

// --- Tests ---

func TestProcessOne_SuccessViaMockGemini(t *testing.T) {
	repo := newStubRepo()
	recipe := makeRecipe(model.SourceBlog)
	repo.enqueue(recipe)

	title := "Test Recipe"
	mf := &mockFetcher{result: fetcher.FetchResult{RawText: "Some recipe text"}}
	me := &mockExtractor{result: gemini.ExtractionResult{
		Title:       &title,
		Ingredients: []string{"200g flour", "2 eggs"},
		Steps:       []string{"Mix", "Bake"},
	}}

	p := &Pool{fetcher: mf, extractor: me}
	if err := p.processOneWith(context.Background(), repo); err != nil {
		t.Fatalf("processOne: %v", err)
	}

	if got := repo.statusOf(recipe.ID); got != model.StatusReady {
		t.Errorf("status: got %q, want %q", got, model.StatusReady)
	}
}

func TestProcessOne_FetchError(t *testing.T) {
	repo := newStubRepo()
	recipe := makeRecipe(model.SourceBlog)
	repo.enqueue(recipe)

	mf := &mockFetcher{err: errors.New("connection refused")}
	p := &Pool{fetcher: mf, extractor: &mockExtractor{}}
	p.processOneWith(context.Background(), repo) //nolint:errcheck

	if got := repo.statusOf(recipe.ID); got != model.StatusFailed {
		t.Errorf("status: got %q, want %q", got, model.StatusFailed)
	}
}

func TestProcessOne_ExtractorError(t *testing.T) {
	repo := newStubRepo()
	recipe := makeRecipe(model.SourceBlog)
	repo.enqueue(recipe)

	mf := &mockFetcher{result: fetcher.FetchResult{RawText: "text"}}
	me := &mockExtractor{err: errors.New("gemini quota exceeded")}
	p := &Pool{fetcher: mf, extractor: me}
	p.processOneWith(context.Background(), repo) //nolint:errcheck

	if got := repo.statusOf(recipe.ID); got != model.StatusFailed {
		t.Errorf("status: got %q, want %q", got, model.StatusFailed)
	}
}

func TestProcessOne_FastPath(t *testing.T) {
	repo := newStubRepo()
	recipe := makeRecipe(model.SourceBlog)
	repo.enqueue(recipe)

	mf := &mockFetcher{result: fetcher.FetchResult{
		PreExtracted: true,
		ExtractionResult: &fetcher.PreExtractedResult{
			Title:       "Fast Path Recipe",
			Ingredients: []string{"pasta", "sauce"},
			Steps:       []string{"Cook pasta", "Add sauce"},
		},
	}}
	// Extractor should NOT be called in fast path.
	me := &mockExtractor{err: errors.New("should not be called")}
	p := &Pool{fetcher: mf, extractor: me}

	if err := p.processOneWith(context.Background(), repo); err != nil {
		t.Fatalf("processOne: %v", err)
	}
	if got := repo.statusOf(recipe.ID); got != model.StatusReady {
		t.Errorf("status: got %q, want %q", got, model.StatusReady)
	}
}

func TestProcessOne_NoWork(t *testing.T) {
	repo := newStubRepo() // empty queue
	p := &Pool{fetcher: &mockFetcher{}, extractor: &mockExtractor{}}
	err := p.processOneWith(context.Background(), repo)
	if !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("expected ErrNotFound for empty queue, got %v", err)
	}
}

func TestPool_StopsOnCancel(t *testing.T) {
	repo := newStubRepo()
	p := &Pool{fetcher: &mockFetcher{}, extractor: &mockExtractor{}, workers: 1}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	done := make(chan struct{})
	go func() {
		p.runWith(ctx, 1, repo)
		close(done)
	}()

	select {
	case <-done:
		// stopped as expected
	case <-time.After(500 * time.Millisecond):
		t.Error("worker did not stop after context cancellation")
	}
}

// --- Local mock implementations ---

type mockFetcher struct {
	result fetcher.FetchResult
	err    error
}

func (m *mockFetcher) Fetch(_ context.Context, _ model.Recipe) (fetcher.FetchResult, error) {
	return m.result, m.err
}

type mockExtractor struct {
	result gemini.ExtractionResult
	err    error
}

func (m *mockExtractor) Extract(_ context.Context, _ fetcher.FetchResult) (gemini.ExtractionResult, error) {
	return m.result, m.err
}

func TestProcessOne_PhotoSavesThumbnailFromData(t *testing.T) {
	repo := newStubRepo()
	recipe := makeRecipe(model.SourcePhoto)
	repo.enqueue(recipe)

	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}

	title := "Photo Recipe"
	mf := &mockFetcher{result: fetcher.FetchResult{ImageData: buf.Bytes(), ImageMIMEType: "image/png"}}
	me := &mockExtractor{result: gemini.ExtractionResult{Title: &title}}

	mediaDir := t.TempDir()
	p := &Pool{fetcher: mf, extractor: me, mediaDir: mediaDir}
	if err := p.processOneWith(context.Background(), repo); err != nil {
		t.Fatalf("processOne: %v", err)
	}

	if got := repo.statusOf(recipe.ID); got != model.StatusReady {
		t.Errorf("status: got %q, want %q", got, model.StatusReady)
	}
	if _, err := os.Stat(filepath.Join(mediaDir, recipe.ID.String()+".jpg")); err != nil {
		t.Errorf("thumbnail not written: %v", err)
	}
}
