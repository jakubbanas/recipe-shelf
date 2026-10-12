package thumbnail

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // register WebP decoder for image.Decode
)

const (
	maxDimension = 800
	jpegQuality  = 85
	httpTimeout  = 15 * time.Second
)

// Save downloads the image at imageURL, scales it so the longest side is at
// most maxDimension pixels, converts it to JPEG, and writes it to destPath.
// The parent directory of destPath must already exist.
func Save(ctx context.Context, imageURL, destPath string) error {
	img, err := download(ctx, imageURL)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}

	return saveImage(img, destPath)
}

// SaveData is like Save but takes raw image bytes (e.g. an uploaded photo)
// instead of downloading from a URL.
func SaveData(data []byte, destPath string) error {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	return saveImage(img, destPath)
}

func saveImage(img image.Image, destPath string) error {
	scaled := scale(img, maxDimension)

	if err := writeJPEG(scaled, destPath); err != nil {
		return fmt.Errorf("write jpeg: %w", err)
	}
	return nil
}

func download(ctx context.Context, imageURL string) (image.Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, err
	}

	client := &http.Client{Timeout: httpTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	ct := resp.Header.Get("Content-Type")
	return decodeImage(resp.Body, ct)
}

func decodeImage(r io.Reader, contentType string) (image.Image, error) {
	ct := strings.ToLower(contentType)
	switch {
	case strings.Contains(ct, "jpeg") || strings.Contains(ct, "jpg"):
		return jpeg.Decode(r)
	case strings.Contains(ct, "png"):
		return png.Decode(r)
	default:
		// Covers webp, gif, and anything else via registered decoders.
		img, _, err := image.Decode(r)
		return img, err
	}
}

func scale(src image.Image, maxSide int) image.Image {
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()

	if w <= maxSide && h <= maxSide {
		return src
	}

	var newW, newH int
	if w >= h {
		newW = maxSide
		newH = (h * maxSide) / w
	} else {
		newH = maxSide
		newW = (w * maxSide) / h
	}
	if newH < 1 {
		newH = 1
	}
	if newW < 1 {
		newW = 1
	}

	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	draw.BiLinear.Scale(dst, dst.Bounds(), src, bounds, draw.Over, nil)
	return dst
}

func writeJPEG(img image.Image, destPath string) error {
	tmp := destPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}

	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}

	return os.Rename(tmp, filepath.Clean(destPath))
}
