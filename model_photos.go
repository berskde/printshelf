package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"time"

	"printshelf/internal/collection"
)

func changeModelPhotos(store *collection.Store, r *http.Request) (any, error) {
	if r.Header.Get("X-PrintShelf-Collection") == "" {
		return nil, errors.New("Bitte das Modell erneut in der Sammlung öffnen.")
	}
	if r.PathValue("action") == "addModelPhotos" {
		if err := store.Available(); err != nil {
			return nil, err
		}
		images, err := readPhotoUpload(r)
		if err != nil {
			return nil, err
		}
		query := r.URL.Query()
		return store.AddPhotos(query.Get("path"), query.Get("v"), images)
	}
	var q struct{ Path, ExpectedHash, Photo string }
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		return nil, err
	}
	if r.PathValue("action") == "setModelCover" {
		return store.SetCoverPhoto(q.Path, q.ExpectedHash, q.Photo)
	}
	return store.RemovePhoto(q.Path, q.ExpectedHash, q.Photo)
}

func readPhotoUpload(r *http.Request) ([]collection.PhotoInput, error) {
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, errors.New("Die Bildauswahl konnte nicht gelesen werden.")
	}
	var images []collection.PhotoInput
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("Die Bildauswahl wurde unvollständig übertragen.")
		}
		if part.FormName() != "photos" || part.FileName() == "" {
			return nil, errors.New("Bitte Bilddateien auswählen.")
		}
		if len(images) >= collection.MaxPhotoBatch {
			return nil, fmt.Errorf("Bitte höchstens %d Bilder auf einmal auswählen.", collection.MaxPhotoBatch)
		}
		data, err := io.ReadAll(io.LimitReader(part, collection.MaxPhotoBytes+1))
		if err != nil {
			return nil, errors.New("Die Bilddatei wurde unvollständig übertragen.")
		}
		if len(data) > collection.MaxPhotoBytes {
			return nil, fmt.Errorf("„%s“ ist zu groß. Ein Bild darf höchstens %d MiB groß sein.", part.FileName(), collection.MaxPhotoBytes>>20)
		}
		images = append(images, collection.PhotoInput{Name: part.FileName(), Data: data})
	}
	if len(images) == 0 {
		return nil, errors.New("Bitte mindestens ein Bild auswählen.")
	}
	return images, nil
}

func (d *desktop) modelPhoto(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	store := d.folders.current()
	photo := q.Get("photo")
	if q.Get("root") != store.Root {
		http.NotFound(w, r)
		return
	}
	// Only serve images attached to the model in the requested collection revision.
	for _, model := range store.Snapshot().Models {
		if model.Path != q.Get("path") || model.Hash != q.Get("v") {
			continue
		}
		if !slices.ContainsFunc(model.Photos, func(p collection.Photo) bool { return p.Path == photo }) {
			break
		}
		thumbnail := q.Get("thumbnail") == "1"
		file, err := store.OpenPhoto(photo, thumbnail)
		if err != nil {
			break
		}
		defer file.Close()
		contentType := "image/jpeg"
		if !thumbnail {
			switch path.Ext(photo) {
			case ".webp":
				contentType = "image/webp"
			case ".png":
				contentType = "image/png"
			}
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("ETag", fmt.Sprintf(`"%s-%t"`, path.Base(photo), thumbnail))
		http.ServeContent(w, r, path.Base(photo), time.Time{}, file)
		return
	}
	http.NotFound(w, r)
}
