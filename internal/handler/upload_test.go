package handler_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"recipe-shelf/internal/handler"
	"recipe-shelf/internal/model"
	"recipe-shelf/internal/upload"
)

func pngData(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func uploadRequest(t *testing.T, field string, data []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile(field, "recipe.png")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write(data)
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/recipes/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func setupWithMedia(t *testing.T) (*fakeRepo, http.Handler, string) {
	t.Helper()
	h, repo, router := setup(t)
	dir := t.TempDir()
	h.SetMediaDir(dir)
	return repo, router, dir
}

func TestUploadHandler_CreatesPhotoRecipe(t *testing.T) {
	_, router, dir := setupWithMedia(t)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, uploadRequest(t, "image", pngData(t)))

	if w.Code != http.StatusCreated {
		t.Fatalf("status %d, want 201: %s", w.Code, w.Body)
	}
	var resp handler.RecipeResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.SourceType != string(model.SourcePhoto) || resp.Status != string(model.StatusQueued) {
		t.Errorf("got source=%q status=%q", resp.SourceType, resp.Status)
	}
	path, err := upload.Path(dir, resp.URL)
	if err != nil {
		t.Fatalf("response URL %q is not an upload URL: %v", resp.URL, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("uploaded file not stored: %v", err)
	}
}

func TestUploadHandler_DuplicateReturns409(t *testing.T) {
	_, router, _ := setupWithMedia(t)
	data := pngData(t)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, uploadRequest(t, "image", data))
	var first handler.RecipeResponse
	json.NewDecoder(w.Body).Decode(&first)

	w = httptest.NewRecorder()
	router.ServeHTTP(w, uploadRequest(t, "image", data))
	if w.Code != http.StatusConflict {
		t.Fatalf("status %d, want 409", w.Code)
	}
	var second handler.RecipeResponse
	json.NewDecoder(w.Body).Decode(&second)
	if second.ID != first.ID {
		t.Errorf("expected existing recipe %s, got %s", first.ID, second.ID)
	}
}

func TestUploadHandler_RejectsNonImage(t *testing.T) {
	_, router, _ := setupWithMedia(t)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, uploadRequest(t, "image", []byte("just some text")))
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("status %d, want 422", w.Code)
	}
}

func TestUploadHandler_MissingFile(t *testing.T) {
	_, router, _ := setupWithMedia(t)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, uploadRequest(t, "other", pngData(t)))
	if w.Code != http.StatusBadRequest {
		t.Errorf("status %d, want 400", w.Code)
	}
}

func TestUploadHandler_TooLarge(t *testing.T) {
	_, router, _ := setupWithMedia(t)
	big := append(pngData(t), make([]byte, upload.MaxSize)...)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, uploadRequest(t, "image", big))
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status %d, want 413", w.Code)
	}
}

func TestDeleteHandler_RemovesUploadedPhoto(t *testing.T) {
	_, router, dir := setupWithMedia(t)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, uploadRequest(t, "image", pngData(t)))
	var resp handler.RecipeResponse
	json.NewDecoder(w.Body).Decode(&resp)
	path, _ := upload.Path(dir, resp.URL)

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/recipes/"+resp.ID, nil))
	if w.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", w.Code)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("uploaded file still exists (err=%v)", err)
	}
}
