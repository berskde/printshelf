package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"printshelf/internal/collection"
)

func TestPrinterPreferenceAPI(t *testing.T) {
	root := filepath.Join(t.TempDir(), "offline")
	store, err := collection.New(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := desktop{config: filepath.Join(t.TempDir(), "slicer.json"), folders: &collectionFolder{store: store}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/{action}", d.api)
	call := func(action, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/"+action, strings.NewReader(body))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s returned %d: %s", action, w.Code, w.Body.String())
		}
		return w
	}
	checkState := func(want printerProfile) {
		t.Helper()
		var state struct {
			Printer *printerProfile `json:"printer"`
		}
		if err := json.Unmarshal(call("state", "{}", http.StatusOK).Body.Bytes(), &state); err != nil || state.Printer == nil || *state.Printer != want {
			t.Fatalf("printer in state: %v, want %v, err %v", state.Printer, want, err)
		}
	}
	checkState(printerProfile{})
	named := printerProfile{Name: "Werkbank", BedWidth: 165.5, BedHeight: 220}
	call("savePrinter", `{"name":"  Werkbank  ","bedWidth":165.5,"bedHeight":220}`, http.StatusOK)
	checkState(named)
	for _, invalid := range []string{
		`{"name":"Werkbank"}`, `{"bedWidth":0.09,"bedHeight":150}`, `{"bedWidth":200,"bedHeight":-1}`,
		`{"bedWidth":1e999,"bedHeight":200}`, `null`,
	} {
		call("savePrinter", invalid, http.StatusBadRequest)
	}
	checkState(named)
	if saved := readPrinter(d.printerFile()); saved != named {
		t.Fatalf("saved preference %v, want %v", saved, named)
	}
	// Force a write failure and check the in-memory setting used for new drafts.
	config := d.config
	if err := os.WriteFile(config, nil, 0600); err != nil {
		t.Fatal(err)
	}
	d.config = filepath.Join(config, "blocked")
	call("savePrinter", `{"bedWidth":100,"bedHeight":100}`, http.StatusBadRequest)
	checkState(named)
	d.config = config
	call("savePrinter", `{"bedWidth":0.1,"bedHeight":190}`, http.StatusOK)
	checkState(printerProfile{BedWidth: 0.1, BedHeight: 190})
	call("savePrinter", `{"name":"","bedWidth":0,"bedHeight":0}`, http.StatusOK)
	checkState(printerProfile{})
	if saved := readPrinter(d.printerFile()); saved != (printerProfile{}) {
		t.Fatalf("reset preference %v", saved)
	}
}
