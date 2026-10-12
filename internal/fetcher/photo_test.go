package fetcher

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"testing"

	"recipe-shelf/internal/model"
	"recipe-shelf/internal/upload"
)

func TestPhotoFetcher_ReadsUpload(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	stored, err := upload.Save(dir, buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}

	f := &PhotoFetcher{mediaDir: dir}
	res, err := f.Fetch(context.Background(), model.Recipe{URL: stored.URL, SourceType: model.SourcePhoto})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if !bytes.Equal(res.ImageData, buf.Bytes()) {
		t.Error("ImageData does not match uploaded file")
	}
	if res.ImageMIMEType != "image/png" {
		t.Errorf("ImageMIMEType = %q, want image/png", res.ImageMIMEType)
	}
}

func TestPhotoFetcher_MissingFile(t *testing.T) {
	f := &PhotoFetcher{mediaDir: t.TempDir()}
	_, err := f.Fetch(context.Background(), model.Recipe{URL: upload.URLPrefix + "missing.jpg"})
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}
