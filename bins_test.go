package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"printshelf/internal/collection"
	"printshelf/internal/gridflock"
	"printshelf/internal/rebuilt"
)

func TestBinDraftAndCollection(t *testing.T) {
	if testing.Short() {
		t.Skip("requires OpenSCAD")
	}
	root := t.TempDir()
	store, err := collection.New(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	templates := collection.NamingTemplates{Model: "{name}", Gridfinity: "{grid}_{name}_{u}"}
	d := desktop{folders: &collectionFolder{store: store}, templates: templates}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/{action}", d.api)
	mux.HandleFunc("POST /bin-preview", binPreview)
	post := func(endpoint, root string, body any) *httptest.ResponseRecorder {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", endpoint, bytes.NewReader(b))
		req.Header.Set("X-PrintShelf-Collection", url.PathEscape(root))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	q := collection.BinRequest{
		Folder: "Gridfinity/Werkstatt", Name: "Nägel",
		Bin: gridflock.BinParams{GridX: 1, GridY: 1, HeightU: 2, CompartmentsX: 1, CompartmentsY: 1, StackingLip: true},
	}
	draft := post("/bin-preview", root, q.Bin)
	if draft.Code != http.StatusOK || draft.Header().Get("Content-Type") != "application/octet-stream" || draft.Body.Len() == 0 || draft.Body.Len()%36 != 0 {
		t.Fatalf("draft response: HTTP %d, %d bytes", draft.Code, draft.Body.Len())
	}
	if w := post("/bin-preview", root, gridflock.BinParams{}); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid dimensions: HTTP %d", w.Code)
	}
	if w := post("/api/createBin", root+"-old", q); w.Code == http.StatusOK {
		t.Fatal("accepted a draft for a previously opened collection")
	}
	for _, folder := range []string{"Grundplatten", "Gridfinity/../Modelle", "Gridfinity/Unbekannt"} {
		invalid := q
		invalid.Folder = folder
		if w := post("/api/createBin", root, invalid); w.Code == http.StatusOK {
			t.Fatalf("accepted invalid destination %q", folder)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "Gridfinity")); !os.IsNotExist(err) {
		t.Fatalf("preview or rejected save touched the collection: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, q.Folder), 0755); err != nil {
		t.Fatal(err)
	}
	create := func(want string) collection.Result {
		t.Helper()
		w := post("/api/createBin", root, q)
		var result collection.Result
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusOK || result.Status != want {
			t.Fatalf("want %s, HTTP %d: %s", want, w.Code, w.Body.String())
		}
		return result
	}
	saved := create("ok")
	if saved.Path != q.Folder+"/1x1_naegel_2u.3mf" {
		t.Fatalf("filename ignores template: %q", saved.Path)
	}
	scan := func() collection.Model {
		t.Helper()
		store.Scan()
		store.Scan()
		models := store.Snapshot().Models
		if len(models) != 1 || models[0].Path != saved.Path || models[0].Title != q.Name || len(models[0].Reports) != 1 || models[0].Reports[0].Grid.Status != rebuilt.Match {
			t.Fatalf("generated model missing from gallery or check: %+v", models)
		}
		return models[0]
	}
	before := scan()
	create("duplicate")
	q.Bin.CompartmentsX = 2
	conflict := create("conflict")
	if conflict.CurrentHash != before.Hash {
		t.Fatal("replacement did not identify the current file")
	}
	q.Replace, q.ExpectedHash = true, conflict.CurrentHash
	create("ok")
	after := scan()
	if after.Hash == before.Hash {
		t.Fatal("extra wall did not change the bin")
	}
	q.Replace, q.ExpectedHash = false, ""
	create("duplicate")

	// A slicer can update the 3MF before the next scan. Editing its notes must
	// not cause a regeneration with the original settings to count as a duplicate.
	external, err := os.ReadFile("internal/mesh/testdata/materials.3mf")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, filepath.FromSlash(saved.Path))
	if err := os.WriteFile(file, external, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Change("metadata", collection.Request{Path: saved.Path, Manual: collection.Manual{Notes: "Werkbank"}}); err != nil {
		t.Fatal(err)
	}
	q.Replace, q.ExpectedHash = true, after.Hash
	latest := create("conflict")
	if latest.CurrentHash == after.Hash || latest.CurrentHash == "" {
		t.Fatal("stale replacement confirmation accepted")
	}
	if data, err := os.ReadFile(file); err != nil || !bytes.Equal(external, data) {
		t.Fatal("conflict modified the file", err)
	}
	q.ExpectedHash = latest.CurrentHash
	create("ok")
	if model := scan(); model.Manual.Notes != "Werkbank" {
		t.Fatalf("replacement lost the notes: %+v", model.Manual)
	}
}
