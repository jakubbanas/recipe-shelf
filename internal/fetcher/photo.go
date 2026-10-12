package fetcher

import (
	"context"
	"fmt"
	"os"

	"recipe-shelf/internal/model"
	"recipe-shelf/internal/upload"
)

// PhotoFetcher loads a user-uploaded photo or screenshot from disk so it can be
// sent to Gemini as an image.
type PhotoFetcher struct {
	mediaDir string
}

func (f *PhotoFetcher) Fetch(_ context.Context, recipe model.Recipe) (FetchResult, error) {
	path, err := upload.Path(f.mediaDir, recipe.URL)
	if err != nil {
		return FetchResult{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return FetchResult{}, fmt.Errorf("read uploaded photo: %w", err)
	}
	return FetchResult{
		ImageData:     data,
		ImageMIMEType: upload.MIMEType(data),
	}, nil
}
