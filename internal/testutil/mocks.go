// Package testutil provides mock implementations for use in tests.
package testutil

import (
	"context"

	"recipe-shelf/internal/fetcher"
	"recipe-shelf/internal/gemini"
	"recipe-shelf/internal/model"
	"recipe-shelf/internal/repository"
)

// MockFetcher is a configurable Fetcher for tests.
type MockFetcher struct {
	Result fetcher.FetchResult
	Err    error
}

func (m *MockFetcher) Fetch(_ context.Context, _ model.Recipe) (fetcher.FetchResult, error) {
	return m.Result, m.Err
}

// MockExtractor is a configurable Extractor for tests.
type MockExtractor struct {
	Result gemini.ExtractionResult
	Err    error
}

func (m *MockExtractor) Extract(_ context.Context, _ fetcher.FetchResult) (gemini.ExtractionResult, error) {
	return m.Result, m.Err
}

// MockRepo implements a minimal in-memory recipe store for handler tests.
type MockRepo struct {
	recipes map[string]*model.Recipe
}

func NewMockRepo() *MockRepo {
	return &MockRepo{recipes: make(map[string]*model.Recipe)}
}

func (r *MockRepo) Store(recipe *model.Recipe) {
	r.recipes[recipe.ID.String()] = recipe
}

func (r *MockRepo) FindByID(id string) (*model.Recipe, error) {
	if rec, ok := r.recipes[id]; ok {
		return rec, nil
	}
	return nil, repository.ErrNotFound
}

func (r *MockRepo) FindByNormalizedURL(url string) (*model.Recipe, error) {
	for _, rec := range r.recipes {
		if rec.NormalizedURL == url {
			return rec, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (r *MockRepo) List(_ repository.ListOptions) ([]model.Recipe, int, error) {
	out := make([]model.Recipe, 0, len(r.recipes))
	for _, rec := range r.recipes {
		out = append(out, *rec)
	}
	return out, len(out), nil
}

func (r *MockRepo) Create(recipe *model.Recipe) error {
	r.Store(recipe)
	return nil
}

func (r *MockRepo) UpdateStatus(id string, status model.Status, errMsg *string) error {
	if rec, ok := r.recipes[id]; ok {
		rec.Status = status
		if errMsg != nil {
			rec.ErrorMessage.String = *errMsg
			rec.ErrorMessage.Valid = true
		}
		return nil
	}
	return repository.ErrNotFound
}

func (r *MockRepo) Delete(id string) error {
	delete(r.recipes, id)
	return nil
}

func (r *MockRepo) TogglePin(id string) (bool, error) {
	if rec, ok := r.recipes[id]; ok {
		rec.Pinned = !rec.Pinned
		return rec.Pinned, nil
	}
	return false, repository.ErrNotFound
}
