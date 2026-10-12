// Package upload stores user-uploaded recipe photos under MEDIA_DIR/uploads.
package upload

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// MaxSize is the largest accepted upload, in bytes.
const MaxSize = 10 << 20

// URLPrefix is the public path under which uploads are served (see the
// /media/* route in main.go).
const URLPrefix = "/media/uploads/"

// ErrUnsupportedType is returned when the data is not a supported image format.
var ErrUnsupportedType = errors.New("unsupported image type: use JPEG, PNG, or WebP")

// extensions maps the supported MIME types (as reported by
// http.DetectContentType) to file extensions. Gemini accepts all of these.
var extensions = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

// Stored describes a saved upload.
type Stored struct {
	// URL is the public path of the stored file, e.g. /media/uploads/<hash>.jpg.
	URL string
	// Key uniquely identifies the image content; used as the recipe's
	// normalized_url so identical uploads are deduplicated.
	Key string
}

// Save validates data as a supported image and writes it to
// <mediaDir>/uploads/<sha256>.<ext>. Saving identical content twice is a no-op.
func Save(mediaDir string, data []byte) (Stored, error) {
	ext, ok := extensions[http.DetectContentType(data)]
	if !ok {
		return Stored{}, ErrUnsupportedType
	}

	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:]) + ext

	dir := filepath.Join(mediaDir, "uploads")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Stored{}, fmt.Errorf("create upload dir: %w", err)
	}

	dest := filepath.Join(dir, name)
	if _, err := os.Stat(dest); errors.Is(err, os.ErrNotExist) {
		tmp := dest + ".tmp"
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			os.Remove(tmp)
			return Stored{}, fmt.Errorf("write upload: %w", err)
		}
		if err := os.Rename(tmp, dest); err != nil {
			os.Remove(tmp)
			return Stored{}, fmt.Errorf("write upload: %w", err)
		}
	}

	return Stored{
		URL: URLPrefix + name,
		Key: "upload:sha256:" + strings.TrimSuffix(name, ext),
	}, nil
}

// Path resolves a stored upload URL back to its location on disk.
func Path(mediaDir, url string) (string, error) {
	name, ok := strings.CutPrefix(url, URLPrefix)
	if !ok || name == "" || name != filepath.Base(name) {
		return "", fmt.Errorf("not an upload URL: %q", url)
	}
	return filepath.Join(mediaDir, "uploads", name), nil
}

// MIMEType returns the image MIME type of data.
func MIMEType(data []byte) string {
	return http.DetectContentType(data)
}
