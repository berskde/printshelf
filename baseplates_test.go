package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"printshelf/internal/collection"
	"printshelf/internal/gridflock"
	"printshelf/internal/mesh"
)

func TestSavedBaseplateViewerAndSlicerHandoff(t *testing.T) {
	root := filepath.Join(t.TempDir(), "100% Druck")
	folder := "Grundplatten/Schublade"
	dir := filepath.Join(root, folder)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	store, err := collection.New(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := desktop{folders: &collectionFolder{store: store}}
	project := gridflock.Project{
		Params: gridflock.Params{Name: "Schublade", Width: 20, Height: 10, BedWidth: 10, BedHeight: 10},
		Segments: []gridflock.Segment{
			{File: "links.3mf", Number: 1, Width: 10, Height: 10, AssemblyOffset: &[2]float64{}},
			{File: "rechts.3mf", Number: 2, X: 10, Width: 10, Height: 10, AssemblyOffset: &[2]float64{10, 0}},
		},
	}
	manifest, err := json.Marshal(project)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "gridflock.json"), manifest, 0644); err != nil {
		t.Fatal(err)
	}
	part := mesh.Instance{
		Vertices:  [][3]float32{{0, 0, 0}, {10, 0, 0}, {0, 10, 0}, {0, 0, 3}},
		Triangles: [][3]uint32{{0, 2, 1}, {0, 1, 3}, {1, 2, 3}, {2, 0, 3}},
	}
	for _, s := range project.Segments {
		if err = mesh.Write3MF(part, filepath.Join(dir, s.File)); err != nil {
			t.Fatal(err)
		}
	}
	get := func(collection, folder string) *httptest.ResponseRecorder {
		t.Helper()
		q := url.Values{"root": {collection}, "folder": {folder}}
		w := httptest.NewRecorder()
		d.baseplateMesh(w, httptest.NewRequest(http.MethodGet, "/baseplate-mesh?"+q.Encode(), nil))
		return w
	}
	w := get(root, folder)
	if w.Code != http.StatusOK || w.Body.Len() != 2*len(part.Triangles)*36 {
		t.Fatalf("saved mesh: HTTP %d, %d bytes", w.Code, w.Body.Len())
	}
	// The seam runs from x=-5 to x=5 in the centred viewer.
	for i, want := range [][2]float32{{-15, -5}, {5, 15}} {
		size := len(part.Triangles) * 36
		piece := w.Body.Bytes()[i*size : (i+1)*size]
		lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
		for v := 0; v < len(piece); v += 12 {
			x := math.Float32frombits(binary.LittleEndian.Uint32(piece[v:]))
			lo, hi = min(lo, x), max(hi, x)
		}
		if [2]float32{lo, hi} != want {
			t.Fatalf("viewer segment %d spans %v..%v, want %v", i+1, lo, hi, want)
		}
	}
	if w := get(root+"/other", folder); w.Code != http.StatusConflict {
		t.Fatalf("stale collection selection: HTTP %d", w.Code)
	}
	if w := get(root, "Grundplatten/.."); w.Code == http.StatusOK {
		t.Fatal("viewer accepted a path outside the baseplate directory")
	}
	p, files, err := savedBaseplate(store, folder)
	if err != nil || p.Folder != folder {
		t.Fatalf("loading renamed baseplate: %s, %v", p.Folder, err)
	}
	file, err := multiPlateFile(t.Context(), store.Cache, p, files)
	if err != nil {
		t.Fatal(err)
	}
	if relative, err := filepath.Rel(store.Cache, file); err != nil || !filepath.IsLocal(relative) {
		t.Fatalf("slicer handoff is outside the cache: %s", file)
	}
	if all, err := mesh.Read(file); err != nil || len(all) != 2 {
		t.Fatalf("reading the slicer file: %d segments, %v", len(all), err)
	}
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files[1], []byte("broken"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := multiPlateFile(t.Context(), store.Cache, p, files); err == nil {
		t.Fatal("export accepted a broken segment")
	}
	if after, err := os.ReadFile(file); err != nil || !bytes.Equal(after, before) {
		t.Fatal("failed export damaged the previous handoff", err)
	}
	part.Vertices[3][2] = 5
	if err := mesh.Write3MF(part, files[1]); err != nil {
		t.Fatal(err)
	}
	revised, err := multiPlateFile(t.Context(), store.Cache, p, files)
	if err != nil {
		t.Fatal(err)
	}
	all, err := mesh.Read(revised)
	if err != nil || len(all) != 2 {
		t.Fatal("missing updated handoff", err)
	}
	if _, hi := mesh.Bounds(all); hi[2] != 5 {
		t.Fatalf("slicer handoff contains stale geometry: %v", hi)
	}
}
