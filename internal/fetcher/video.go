package fetcher

import (
	"context"
	"encoding/json"
	"fmt"

	ytdlp "github.com/lrstanley/go-ytdlp"

	"recipe-shelf/internal/model"
)

// VideoFetcher uses yt-dlp to extract metadata from video platforms
// (Instagram, YouTube, Facebook, and any other yt-dlp-supported site).
type VideoFetcher struct{}

// infoDict holds the yt-dlp fields we care about.
type infoDict struct {
	ID          string  `json:"id"`
	Ext         string  `json:"ext"`
	Description *string `json:"description"`
	Thumbnail   *string `json:"thumbnail"`
	Uploader    *string `json:"uploader"`
	UploaderID  *string `json:"uploader_id"`
}

func (f *VideoFetcher) Fetch(ctx context.Context, recipe model.Recipe) (FetchResult, error) {
	// extract metadata without downloading.
	metaResult, err := ytdlp.New().DumpSingleJSON().NoPlaylist().Run(ctx, recipe.URL)
	if err != nil {
		return FetchResult{}, fmt.Errorf("yt-dlp metadata: %w", err)
	}

	var info infoDict
	if err := json.Unmarshal([]byte(metaResult.Stdout), &info); err != nil {
		return FetchResult{}, fmt.Errorf("yt-dlp metadata parse: %w", err)
	}

	var description, thumbnail, siteName string

	if info.Description != nil {
		description = *info.Description
	}
	if info.Thumbnail != nil {
		thumbnail = *info.Thumbnail
	}
	if info.Uploader != nil {
		siteName = *info.Uploader
	} else if info.UploaderID != nil {
		siteName = *info.UploaderID
	}

	return FetchResult{
		RawText:  description,
		ImageURL: thumbnail,
		SiteName: siteName,
	}, nil
}
