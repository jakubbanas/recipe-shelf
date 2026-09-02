package fetcher

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	ytdlp "github.com/lrstanley/go-ytdlp"

	"recipe-shelf/internal/model"
)

// VideoFetcher uses yt-dlp to extract metadata from video platforms
// (Instagram, Facebook, and any other yt-dlp-supported site).
type VideoFetcher struct{}

// infoDict holds the yt-dlp fields we care about.
type infoDict struct {
	ID          string  `json:"id"`
	Ext         string  `json:"ext"`
	Description *string `json:"description"`
	Thumbnail   *string `json:"thumbnail"`
	Uploader    *string `json:"uploader"`
	UploaderID  *string `json:"uploader_id"`
	Channel     *string `json:"channel"`
	Creator     *string `json:"creator"`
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
	if info.Uploader != nil && *info.Uploader != "" {
		siteName = *info.Uploader
	} else if info.Channel != nil && *info.Channel != "" {
		siteName = *info.Channel
	} else if info.Creator != nil && *info.Creator != "" {
		siteName = *info.Creator
	} else if info.UploaderID != nil && *info.UploaderID != "" {
		siteName = *info.UploaderID
	}

	if recipe.SourceType == model.SourceInstagram && siteName != "" && !strings.Contains(siteName, " ") && !strings.HasPrefix(siteName, "@") {
		siteName = "@" + siteName
	}

	return FetchResult{
		RawText:  description,
		ImageURL: thumbnail,
		SiteName: siteName,
	}, nil
}
