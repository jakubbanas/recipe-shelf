package worker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"recipe-shelf/internal/fetcher"
	"recipe-shelf/internal/gemini"
	"recipe-shelf/internal/model"
	"recipe-shelf/internal/repository"
	"recipe-shelf/internal/thumbnail"
)

const pollInterval = 2 * time.Second

// Repo is the subset of repository.RecipeRepo used by the worker.
// Defined as an interface to allow mocking in tests.
type Repo interface {
	ClaimQueued() (*model.Recipe, error)
	UpdateExtracted(id uuid.UUID, result repository.ExtractionResult) error
	UpdateStatus(id uuid.UUID, status model.Status, errMsg *string) error
}

// Pool runs N goroutines that claim queued recipes and process them.
type Pool struct {
	repo      Repo
	fetcher   fetcher.Fetcher
	extractor gemini.Extractor
	workers   int
	mediaDir  string
}

// New creates a worker Pool.
func New(repo Repo, f fetcher.Fetcher, e gemini.Extractor, workers int, mediaDir string) *Pool {
	return &Pool{
		repo:      repo,
		fetcher:   f,
		extractor: e,
		workers:   workers,
		mediaDir:  mediaDir,
	}
}

// Start launches worker goroutines that run until ctx is cancelled.
func (p *Pool) Start(ctx context.Context) {
	for i := range p.workers {
		go p.runWith(ctx, i+1, p.repo)
	}
}

func (p *Pool) run(ctx context.Context, id int) {
	p.runWith(ctx, id, p.repo)
}

func (p *Pool) runWith(ctx context.Context, id int, repo Repo) {
	log.Printf("worker %d: started", id)
	for {
		select {
		case <-ctx.Done():
			log.Printf("worker %d: stopped", id)
			return
		default:
		}

		if err := p.processOneWith(ctx, repo); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				// No work available — wait before polling again.
				select {
				case <-ctx.Done():
					return
				case <-time.After(pollInterval):
				}
				continue
			}
			log.Printf("worker %d: error: %v", id, err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
	}
}

// ProcessRecipe processes a single recipe (fetch -> extract -> save thumbnail -> update db).
func (p *Pool) ProcessRecipe(ctx context.Context, recipe model.Recipe) error {
	return p.processRecipeWith(ctx, recipe, p.repo)
}

func (p *Pool) processOneWith(ctx context.Context, repo Repo) error {
	recipe, err := repo.ClaimQueued()
	if err != nil {
		return err // ErrNotFound or DB error
	}
	_ = p.processRecipeWith(ctx, *recipe, repo)
	return nil
}

func (p *Pool) processRecipeWith(ctx context.Context, recipe model.Recipe, repo Repo) error {
	log.Printf("worker: processing recipe %s source=%s url=%s", recipe.ID, recipe.SourceType, recipe.URL)

	failWith := func(msg string) error {
		log.Printf("worker: recipe %s failed: %s", recipe.ID, msg)
		if err := repo.UpdateStatus(recipe.ID, model.StatusFailed, &msg); err != nil {
			log.Printf("worker: update failed status for %s: %v", recipe.ID, err)
		}
		return errors.New(msg)
	}

	// Fetch content from source.
	log.Printf("worker: recipe %s fetching content", recipe.ID)
	fetchResult, err := p.fetcher.Fetch(ctx, recipe)
	if err != nil {
		return failWith("fetch failed: " + err.Error())
	}
	log.Printf("worker: recipe %s fetch done text_len=%d image=%v pre_extracted=%v",
		recipe.ID, len(fetchResult.RawText), fetchResult.ImageURL != "", fetchResult.PreExtracted)

	// JSON-LD fast path: skip Gemini entirely.
	if fetchResult.PreExtracted && fetchResult.ExtractionResult != nil {
		pre := fetchResult.ExtractionResult
		log.Printf("worker: recipe %s using json-ld fast path title=%q ingredients=%d steps=%d",
			recipe.ID, pre.Title, len(pre.Ingredients), len(pre.Steps))
		siteName := fetchResult.SiteName
		if siteName == "" && pre.Author != "" {
			siteName = pre.Author
		}
		if siteName == "" {
			siteName = fallbackHostname(recipe.URL)
		}
		localImage := p.saveThumbnail(ctx, recipe.ID.String(), fetchResult)
		if err := repo.UpdateExtracted(recipe.ID, repository.ExtractionResult{
			Title:              ptrOrNil(pre.Title),
			Summary:            ptrOrNil(pre.Summary),
			ImageURL:           ptrOrNil(localImage),
			SiteName:           ptrOrNil(siteName),
			Ingredients:        pre.Ingredients,
			Steps:              pre.Steps,
			IngredientSections: pre.IngredientSections,
			StepSections:       pre.StepSections,
		}); err != nil {
			log.Printf("worker: update extracted for %s: %v", recipe.ID, err)
			return err
		}
		log.Printf("worker: recipe %s ready (json-ld)", recipe.ID)
		return nil
	}

	// Gemini extraction.
	log.Printf("worker: recipe %s sending to gemini text_len=%d", recipe.ID, len(fetchResult.RawText))
	extraction, err := p.extractor.Extract(ctx, fetchResult)
	if err != nil {
		return failWith("extraction failed: " + err.Error())
	}
	log.Printf("worker: recipe %s gemini done title=%q ingredients=%d steps=%d",
		recipe.ID, strDeref(extraction.Title), len(extraction.Ingredients), len(extraction.Steps))

	siteName := extraction.SiteName
	if siteName == "" {
		siteName = fetchResult.SiteName
	}
	if siteName == "" {
		siteName = fallbackHostname(recipe.URL)
	}

	localImage := p.saveThumbnail(ctx, recipe.ID.String(), fetchResult)
	if err := repo.UpdateExtracted(recipe.ID, repository.ExtractionResult{
		Title:              extraction.Title,
		Summary:            extraction.Summary,
		ImageURL:           ptrOrNil(localImage),
		SiteName:           ptrOrNil(siteName),
		Ingredients:        extraction.Ingredients,
		Steps:              extraction.Steps,
		IngredientSections: extraction.IngredientSections,
		StepSections:       extraction.StepSections,
	}); err != nil {
		log.Printf("worker: update extracted for %s: %v", recipe.ID, err)
		return err
	}

	log.Printf("worker: recipe %s ready (gemini)", recipe.ID)
	return nil
}

func fallbackHostname(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

// saveThumbnail converts the fetched image (downloaded from fetch.ImageURL, or
// taken from fetch.ImageData for uploads) to a local JPEG file under
// p.mediaDir. It returns the local URL path (/media/<id>.jpg) on success, or an
// empty string on failure or when there is no image.
func (p *Pool) saveThumbnail(ctx context.Context, id string, fetch fetcher.FetchResult) string {
	if (fetch.ImageURL == "" && len(fetch.ImageData) == 0) || p.mediaDir == "" {
		return ""
	}
	if err := os.MkdirAll(p.mediaDir, 0o755); err != nil {
		log.Printf("worker: thumbnail mkdir %s: %v", p.mediaDir, err)
		return ""
	}
	destPath := filepath.Join(p.mediaDir, fmt.Sprintf("%s.jpg", id))
	var err error
	if len(fetch.ImageData) > 0 {
		err = thumbnail.SaveData(fetch.ImageData, destPath)
	} else {
		err = thumbnail.Save(ctx, fetch.ImageURL, destPath)
	}
	if err != nil {
		log.Printf("worker: thumbnail save for %s: %v", id, err)
		return ""
	}
	return fmt.Sprintf("/media/%s.jpg", id)
}

// ptrOrNil returns a pointer to s if s is non-empty, otherwise nil.
func ptrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// strDeref safely dereferences a *string for logging.
func strDeref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
