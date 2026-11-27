package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"printshelf/internal/gridflock"
)

func binPreview(w http.ResponseWriter, r *http.Request) {
	var p gridflock.BinParams
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&p); err != nil {
		http.Error(w, userMessage(err), http.StatusBadRequest)
		return
	}
	scratch, err := os.MkdirTemp("", "printshelf-bin-preview-")
	if err != nil {
		http.Error(w, userMessage(err), http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(scratch)
	parts, err := gridflock.RenderBin(r.Context(), p, filepath.Join(scratch, "preview.3mf"))
	if err != nil {
		http.Error(w, userMessage(err), http.StatusUnprocessableEntity)
		return
	}
	writeGeometry(w, parts)
}
