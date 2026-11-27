package main

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"printshelf/internal/collection"
)

func TestViewerGeometryOfColoredAssembly(t *testing.T) {
	root := t.TempDir()
	store, err := collection.New(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := desktop{folders: &collectionFolder{store: store}}
	source, err := os.ReadFile("internal/mesh/testdata/materials.3mf")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "materials.3mf")
	if err := os.WriteFile(path, source, 0644); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/mesh?path=materials.3mf", nil)
	// Previous viewers advertised this extra format even for uncolored models.
	request.Header.Set("Accept", "application/vnd.printshelf.mesh-rgb.v1, application/octet-stream")
	w := httptest.NewRecorder()
	d.geometry(w, request)
	// Four tetrahedron faces per instance, three XYZ float32 vertices per face.
	var positions [3][4][3][3]float32
	length := binary.Size(positions)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/octet-stream" ||
		w.Body.Len() != length || w.Header().Get("Content-Length") != strconv.Itoa(length) {
		t.Fatalf("HTTP %d, headers %v, payload length %d", w.Code, w.Header(), w.Body.Len())
	}
	if err := binary.Read(w.Body, binary.LittleEndian, &positions); err != nil {
		t.Fatal(err)
	}
	// The nested build places a painted part, a plain part and another copy of the painted part.
	for i, origin := range [][3]float32{{0, 0, 0}, {30, 0, 0}, {0, 30, 0}} {
		x, y, z := origin, origin, origin
		x[0] += 20
		y[1] += 20
		z[2] += 20
		want := [4][3][3]float32{{origin, y, x}, {origin, x, z}, {origin, z, y}, {x, y, z}}
		if positions[i] != want {
			t.Errorf("instance %d: got %v, want %v", i, positions[i], want)
		}
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, source) {
		t.Error("viewing the assembly modified its 3MF")
	}
}
