package collection

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"printshelf/internal/gridflock"
)

func storedProjectForDeletion(t *testing.T, s *Store) gridflock.Project {
	t.Helper()
	project := gridflock.Project{
		Params:    gridflock.Params{Name: "Top drawer", Width: 260, Height: 84},
		Generator: gridflock.Version,
		Folder:    "Grundplatten/drawer",
		Segments:  []gridflock.Segment{{Number: 1, File: "segment-01.3mf"}, {Number: 2, File: "segment-02.3mf"}},
	}
	dir := filepath.Join(s.Root, project.Folder)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(project, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, projectManifest), data)
	for _, seg := range project.Segments {
		write(t, filepath.Join(dir, seg.File), fixture(t))
	}
	return project
}

func TestDeleteCompleteProject(t *testing.T) {
	s := store(t)
	p := storedProjectForDeletion(t, s)
	// List exposes the new path while the original path stays in the manifest.
	if err := os.Rename(filepath.Join(s.Root, p.Folder), filepath.Join(s.Root, "Grundplatten/renamed")); err != nil {
		t.Fatal(err)
	}
	list, err := gridflock.List(s.Root)
	if err != nil || len(list) != 1 {
		t.Fatalf("list renamed project: %v %v", list, err)
	}
	p = list[0]
	write(t, filepath.Join(s.Root, "Grundplatten/spare.3mf"), fixture(t))
	records := map[string]Record{
		p.Folder + "/segment-01.3mf": {Title: "Segment"},
		"Grundplatten/spare.3mf":     {Title: "Spare"},
	}
	if err := s.saveRecords(records); err != nil {
		t.Fatal(err)
	}
	hashes, err := s.PrepareDeleteProject(p)
	if err != nil || len(hashes) != 3 {
		t.Fatalf("prepare deletion: %v %v", hashes, err)
	}
	settled(s)
	if err := s.DeleteProject(p, hashes); err != nil {
		t.Fatal(err)
	}
	if state := s.Snapshot(); len(state.Models) != 1 || state.Models[0].Path != "Grundplatten/spare.3mf" {
		t.Fatalf("unexpected snapshot after deletion: %+v", state)
	}
	entries, err := os.ReadDir(filepath.Join(s.Root, "Grundplatten"))
	if err != nil || len(entries) != 1 || entries[0].Name() != "spare.3mf" {
		t.Fatalf("unexpected remaining files: %v %v", entries, err)
	}
	got, err := s.records()
	if err != nil || len(got) != 1 || got["Grundplatten/spare.3mf"].Title != "Spare" {
		t.Fatalf("unexpected remaining records: %v %v", got, err)
	}
}

func TestDeleteProjectRefusesChangedContents(t *testing.T) {
	for _, modification := range []string{"segment", "manifest", "missing", "extra", "hidden", "directory", "symlink", "unconfirmed", "layout"} {
		t.Run(modification, func(t *testing.T) {
			s := store(t)
			p := storedProjectForDeletion(t, s)
			hashes, err := s.PrepareDeleteProject(p)
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(s.Root, p.Folder)
			segment := filepath.Join(dir, p.Segments[1].File)
			var preserved string
			switch modification {
			case "segment":
				preserved = segment
				write(t, segment, []byte("a different revision"))
			case "manifest":
				preserved = filepath.Join(dir, projectManifest)
				write(t, preserved, append(read(t, preserved), '\n'))
			case "missing":
				err = os.Remove(segment)
			case "extra", "hidden":
				name := "extra.txt"
				if modification == "hidden" {
					name = ".private"
				}
				preserved = filepath.Join(dir, name)
				write(t, preserved, []byte("user data"))
			case "directory":
				err = os.Mkdir(filepath.Join(dir, "subfolder"), 0755)
			case "symlink":
				outside := filepath.Join(t.TempDir(), "external.3mf")
				preserved = outside
				write(t, outside, fixture(t))
				if err = os.Remove(segment); err == nil {
					err = os.Symlink(outside, segment)
				}
			case "unconfirmed":
				delete(hashes, projectManifest)
			case "layout":
				preserved = filepath.Join(dir, DrawerFile)
				write(t, preserved, []byte(`{"version":1,"items":[]}`))
			}
			if err != nil {
				t.Fatal(err)
			}
			var before string
			if preserved != "" {
				before = string(read(t, preserved))
			}
			if err := s.DeleteProject(p, hashes); err == nil {
				t.Fatal("accepted unconfirmed project contents")
			}
			if _, err := os.Stat(filepath.Join(dir, p.Segments[0].File)); err != nil {
				t.Fatal("intact segment lost", err)
			}
			if preserved != "" && before != string(read(t, preserved)) {
				t.Fatal("changed an unconfirmed file")
			}
			entries, err := os.ReadDir(filepath.Dir(dir))
			if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(dir) {
				t.Fatalf("project folder was not restored: %v %v", entries, err)
			}
		})
	}
}

func TestPrepareProjectDeletionChecksManifestAndLocation(t *testing.T) {
	s := store(t)
	p := storedProjectForDeletion(t, s)
	for _, folder := range []string{"", "Grundplatten", "Grundplatten/.hidden", "Grundplatten/..", "Grundplatten/drawer/segment-01.3mf", "Gridfinity/drawer"} {
		q := p
		q.Folder = folder
		if _, err := s.PrepareDeleteProject(q); err == nil {
			t.Fatalf("accepted folder %q", folder)
		}
	}
	p.Params.Name = "Outdated drawer name"
	if _, err := s.PrepareDeleteProject(p); err == nil {
		t.Fatal("accepted a stale project")
	}
}
