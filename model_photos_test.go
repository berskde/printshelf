package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"printshelf/internal/collection"
)

func TestModelPhotoRoutes(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Bibliothek + Werkzeug")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	store, err := collection.New(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("internal/mesh/testdata/materials.3mf")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Würfel.3mf", "zweite Variante.3mf"} {
		if err := os.WriteFile(filepath.Join(root, name), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	store.Scan()
	store.Scan()
	models := store.Snapshot().Models
	if len(models) != 2 {
		t.Fatal(models)
	}
	d := desktop{folders: &collectionFolder{store: store}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/{action}", d.api)
	mux.HandleFunc("GET /model-photo", d.modelPhoto)
	serve := func(r *http.Request, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s returned %d: %.200s", r.Method, r.URL, w.Code, w.Body.Bytes())
		}
		return w
	}
	var original bytes.Buffer
	if err := png.Encode(&original, image.NewRGBA(image.Rect(0, 0, 900, 450))); err != nil {
		t.Fatal(err)
	}
	model := models[0]
	pathAndHash := url.Values{"path": {model.Path}, "v": {model.Hash}}
	upload := func(collectionRoot string, status int) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		file, err := writer.CreateFormFile("photos", "Bohrung seitlich.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = file.Write(original.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err = writer.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/addModelPhotos?"+pathAndHash.Encode(), &body)
		req.Header.Set("X-PrintShelf-Collection", url.PathEscape(collectionRoot))
		req.Header.Set("Content-Type", writer.FormDataContentType())
		return serve(req, status)
	}
	upload(root+"-old", http.StatusBadRequest)
	var photos []collection.Photo
	if err := json.Unmarshal(upload(root, http.StatusOK).Body.Bytes(), &photos); err != nil || len(photos) != 1 {
		t.Fatalf("uploaded photos %v, err %v", photos, err)
	}
	q := url.Values{"path": {model.Path}, "v": {model.Hash}, "photo": {photos[0].Path}, "root": {root}}
	get := func(status int) *httptest.ResponseRecorder {
		t.Helper()
		return serve(httptest.NewRequest(http.MethodGet, "/model-photo?"+q.Encode(), nil), status)
	}
	w := get(http.StatusOK)
	if w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), original.Bytes()) {
		t.Fatal("original PNG changed")
	}
	q.Set("thumbnail", "1")
	w = get(http.StatusOK)
	cfg, err := jpeg.DecodeConfig(w.Body)
	if err != nil || w.Header().Get("Content-Type") != "image/jpeg" || cfg.Width >= 900 || cfg.Width != 2*cfg.Height {
		t.Fatalf("invalid thumbnail %v, %v", cfg, err)
	}
	q.Set("root", root+"-old")
	get(http.StatusNotFound)
	q.Set("root", root)
	q.Set("path", models[1].Path)
	get(http.StatusNotFound)
	q.Set("path", model.Path)
	q.Set("v", "outdated")
	get(http.StatusNotFound)
	q.Set("v", model.Hash)
	body, err := json.Marshal(map[string]string{"path": model.Path, "expectedHash": model.Hash, "photo": photos[0].Path})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/removeModelPhoto", bytes.NewReader(body))
	req.Header.Set("X-PrintShelf-Collection", url.PathEscape(root))
	serve(req, http.StatusOK)
	get(http.StatusNotFound)
}
