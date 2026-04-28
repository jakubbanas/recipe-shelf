package fetcher

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"google.golang.org/api/option"
	"google.golang.org/api/youtube/v3"

	"recipe-shelf/internal/model"
)

// YouTubeFetcher uses the YouTube Data API v3 to extract video metadata.
type YouTubeFetcher struct {
	apiKey string
}

// NewYouTubeFetcher creates a YouTubeFetcher with the given API key.
func NewYouTubeFetcher(apiKey string) *YouTubeFetcher {
	return &YouTubeFetcher{apiKey: apiKey}
}

func (f *YouTubeFetcher) Fetch(ctx context.Context, recipe model.Recipe) (FetchResult, error) {
	if f.apiKey == "" {
		return FetchResult{}, fmt.Errorf("YouTube API key not configured")
	}

	videoID, err := extractVideoID(recipe.URL)
	if err != nil {
		return FetchResult{}, fmt.Errorf("extract video id: %w", err)
	}

	service, err := youtube.NewService(ctx, option.WithAPIKey(f.apiKey))
	if err != nil {
		return FetchResult{}, fmt.Errorf("youtube service: %w", err)
	}

	call := service.Videos.List([]string{"snippet"}).Id(videoID)
	response, err := call.Context(ctx).Do()
	if err != nil {
		return FetchResult{}, fmt.Errorf("youtube api call: %w", err)
	}

	if len(response.Items) == 0 {
		return FetchResult{}, fmt.Errorf("video not found: %s", videoID)
	}

	item := response.Items[0]
	snippet := item.Snippet

	var thumbnailURL string
	if snippet.Thumbnails != nil {
		if snippet.Thumbnails.Maxres != nil {
			thumbnailURL = snippet.Thumbnails.Maxres.Url
		} else if snippet.Thumbnails.High != nil {
			thumbnailURL = snippet.Thumbnails.High.Url
		} else if snippet.Thumbnails.Medium != nil {
			thumbnailURL = snippet.Thumbnails.Medium.Url
		} else if snippet.Thumbnails.Default != nil {
			thumbnailURL = snippet.Thumbnails.Default.Url
		}
	}

	return FetchResult{
		RawText:  snippet.Description,
		ImageURL: thumbnailURL,
		SiteName: snippet.ChannelTitle,
	}, nil
}

func extractVideoID(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	host := strings.ToLower(u.Host)
	host = strings.TrimPrefix(host, "www.")

	switch host {
	case "youtube.com", "m.youtube.com":
		if u.Path == "/watch" {
			return u.Query().Get("v"), nil
		}
		if strings.HasPrefix(u.Path, "/embed/") {
			return strings.TrimPrefix(u.Path, "/embed/"), nil
		}
		if strings.HasPrefix(u.Path, "/v/") {
			return strings.TrimPrefix(u.Path, "/v/"), nil
		}
		if strings.HasPrefix(u.Path, "/shorts/") {
			return strings.TrimPrefix(u.Path, "/shorts/"), nil
		}
	case "youtu.be":
		return strings.TrimPrefix(u.Path, "/"), nil
	}

	return "", fmt.Errorf("could not extract video ID from URL: %s", rawURL)
}
