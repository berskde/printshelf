package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"printshelf/internal/collection"
	"printshelf/internal/gridflock"
)

func savedBaseplate(s *collection.Store, folder string) (gridflock.Project, []string, error) {
	area, child, ok := strings.Cut(folder, "/")
	if !ok || area != "Grundplatten" || child == "" || strings.Contains(child, "/") {
		return gridflock.Project{}, nil, errors.New("Ungültiger Ordner für eine GridFlock-Grundplatte")
	}
	manifest, err := s.Resolve(folder + "/gridflock.json")
	if err != nil {
		return gridflock.Project{}, nil, err
	}
	data, err := os.ReadFile(manifest)
	if err != nil {
		return gridflock.Project{}, nil, err
	}
	project, err := gridflock.DecodeProject(data, folder)
	if err != nil {
		return gridflock.Project{}, nil, err
	}
	files := make([]string, len(project.Segments))
	for i, seg := range project.Segments {
		file, err := s.Resolve(folder + "/" + seg.File)
		if err != nil {
			return gridflock.Project{}, nil, err
		}
		info, err := os.Stat(file)
		if err != nil {
			return gridflock.Project{}, nil, err
		}
		if !info.Mode().IsRegular() {
			return gridflock.Project{}, nil, fmt.Errorf("Segment %d ist keine reguläre Datei", seg.Number)
		}
		files[i] = file
	}
	return project, files, nil
}

func (d *desktop) baseplateMesh(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s, err := d.folders.storeFor(url.PathEscape(q.Get("root")))
	if err != nil {
		http.Error(w, userMessage(err), http.StatusConflict)
		return
	}
	if err := s.Available(); err != nil {
		http.Error(w, userMessage(err), http.StatusServiceUnavailable)
		return
	}
	project, files, err := savedBaseplate(s, q.Get("folder"))
	if err != nil {
		http.Error(w, userMessage(err), http.StatusBadRequest)
		return
	}
	// The drawer planner places bins on the assembled plate.
	preview := gridflock.SavedPreview
	if q.Get("assembled") == "1" {
		preview = gridflock.Assembly
	}
	parts, err := preview(r.Context(), project, files)
	if err != nil {
		http.Error(w, userMessage(err), http.StatusUnprocessableEntity)
		return
	}
	writeGeometry(w, parts)
}

func (d *desktop) baseplatePreview(w http.ResponseWriter, r *http.Request) {
	var p gridflock.Params
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&p); err != nil {
		http.Error(w, userMessage(err), http.StatusBadRequest)
		return
	}
	parts, err := gridflock.Preview(r.Context(), p)
	if err != nil {
		http.Error(w, userMessage(err), http.StatusUnprocessableEntity)
		return
	}
	writeGeometry(w, parts)
}

// Always build from the saved segments. Publish the finished 3MF in the local
// cache so a slicer can keep it open even when the collection goes offline.
func multiPlateFile(ctx context.Context, cache string, p gridflock.Project, files []string) (string, error) {
	name := filepath.Base(p.Folder)
	dir := filepath.Join(cache, "slicer", name)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(dir, ".prepare-")
	if err != nil {
		return "", err
	}
	output := filepath.Join(stage, name+".3mf")
	if err := gridflock.WriteMultiPlate(ctx, p, files, output); err != nil {
		os.RemoveAll(stage)
		return "", err
	}
	target := filepath.Join(dir, name+".3mf")
	if err := os.Rename(output, target); err != nil {
		// A slicer on Windows may still hold the previous handoff open.
		// Keep the new, complete file available to the second slicer window.
		if info, statErr := os.Stat(target); statErr == nil && info.Mode().IsRegular() {
			return output, nil
		}
		os.RemoveAll(stage)
		return "", err
	}
	os.Remove(stage)
	return target, nil
}
