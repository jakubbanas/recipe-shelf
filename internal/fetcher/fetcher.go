package fetcher

import (
	"context"
	"fmt"

	"recipe-shelf/internal/model"
)

// FetchResult holds the raw content extracted from a URL before Gemini processing.
type FetchResult struct {
	// RawText is the minimal text content to send to the Gemini API.
	RawText string
	// ImageURL is a pre-populated image URL (e.g. from oEmbed or og:image).
	ImageURL string
	// SiteName is the publisher/author name.
	SiteName string
	// PreExtracted indicates the fetcher already produced structured recipe data,
	// so the Gemini extraction step should be skipped.
	PreExtracted bool
	// ExtractionResult is populated when PreExtracted is true.
	ExtractionResult *PreExtractedResult
}

// PreExtractedResult holds structured recipe data extracted without Gemini (e.g. JSON-LD).
type PreExtractedResult struct {
	Title              string
	Summary            string
	Ingredients        []string
	Steps              []string
	IngredientSections []model.Section
	StepSections       []model.Section
	Author             string
}

// Fetcher is the interface for retrieving recipe content from a URL.
type Fetcher interface {
	Fetch(ctx context.Context, recipe model.Recipe) (FetchResult, error)
}

// Default is the concrete fetcher that dispatches based on source type.
type Default struct {
	video   *VideoFetcher
	youtube *YouTubeFetcher
	blog    *BlogFetcher
}

// New creates a Default fetcher.
func New(youtubeAPIKey string) *Default {
	return &Default{
		video:   &VideoFetcher{},
		youtube: NewYouTubeFetcher(youtubeAPIKey),
		blog:    &BlogFetcher{},
	}
}

// Fetch dispatches to the appropriate fetcher based on source type.
func (f *Default) Fetch(ctx context.Context, recipe model.Recipe) (FetchResult, error) {
	switch recipe.SourceType {
	case model.SourceYouTube:
		return f.youtube.Fetch(ctx, recipe)
	case model.SourceInstagram, model.SourceFacebook:
		return f.video.Fetch(ctx, recipe)
	case model.SourceBlog:
		return f.blog.Fetch(ctx, recipe)
	default:
		return FetchResult{}, fmt.Errorf("unsupported source type: %s", recipe.SourceType)
	}
}
