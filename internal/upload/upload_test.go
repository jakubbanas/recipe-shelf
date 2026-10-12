package upload

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSave_StoresAndResolves(t *testing.T) {
	dir := t.TempDir()
	data := pngBytes(t)

	s, err := Save(dir, data)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !strings.HasPrefix(s.URL, URLPrefix) || !strings.HasSuffix(s.URL, ".png") {
		t.Errorf("unexpected URL %q", s.URL)
	}
	if !strings.HasPrefix(s.Key, "upload:sha256:") {
		t.Errorf("unexpected key %q", s.Key)
	}

	p, err := Path(dir, s.URL)
	if err != nil {
		t.Fatalf("Path: %v", err)
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read stored file: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Error("stored content differs from input")
	}

	// Identical content yields the same key.
	s2, err := Save(dir, data)
	if err != nil {
		t.Fatalf("second Save: %v", err)
	}
	if s2 != s {
		t.Errorf("expected same result for identical content, got %+v vs %+v", s2, s)
	}
}

func TestSave_RejectsNonImage(t *testing.T) {
	_, err := Save(t.TempDir(), []byte("%PDF-1.4 not an image"))
	if !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("expected ErrUnsupportedType, got %v", err)
	}
}

func TestPath_RejectsTraversal(t *testing.T) {
	for _, u := range []string{
		"https://example.com/a.jpg",
		URLPrefix,
		URLPrefix + "../recipes.db",
		URLPrefix + "a/b.jpg",
	} {
		if _, err := Path("/data/media", u); err == nil {
			t.Errorf("expected error for %q", u)
		}
	}
}
