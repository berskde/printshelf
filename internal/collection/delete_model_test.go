package collection

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestDeleteModelKeepsSiblingAndClearsAnnotationAndIndex(t *testing.T) {
	s := store(t)
	for _, f := range []string{"Gridfinity", "Grundplatten"} {
		change(t, s, "category", Request{Name: f})
	}
	paths := []string{"Gridfinity/tray.3mf", "Grundplatten/loose.3mf", "sibling.3mf", "flat.stl"}
	for _, rel := range paths[:3] {
		write(t, filepath.Join(s.Root, rel), fixture(t))
	}
	const stl = "solid t\nfacet normal 0 0 1\nouter loop\nvertex 0 0 0\nvertex 1 0 0\nvertex 0 1 0\nendloop\nendfacet\nendsolid t\n"
	write(t, filepath.Join(s.Root, paths[3]), []byte(stl))
	for _, rel := range paths {
		change(t, s, "metadata", Request{Path: rel, Manual: Manual{Notes: rel}})
	}
	settled(s)
	previous := s.Snapshot()
	if len(previous.Models) != 4 {
		t.Fatal(previous)
	}
	for _, m := range previous.Models {
		if m.Path == "sibling.3mf" {
			continue
		}
		got := change(t, s, "deleteModel", Request{Path: m.Path, ExpectedHash: m.Hash}).(Result)
		if got.Status != "ok" || got.Path != m.Path {
			t.Fatal(got)
		}
		if _, err := os.Stat(filepath.Join(s.Root, m.Path)); !os.IsNotExist(err) {
			t.Fatalf("model still on disk: %s (%v)", m.Path, err)
		}
	}
	if len(previous.Models) != 4 || previous.Models[0].Path == "" {
		t.Fatal("previous snapshot mutated")
	}
	if m := s.Snapshot().Models; len(m) != 1 || m[0].Path != "sibling.3mf" {
		t.Fatalf("immediate snapshot: %+v", m)
	}
	restarted, err := New(s.Root, filepath.Dir(s.Cache))
	if err != nil || !reflect.DeepEqual(s.Snapshot().Models, restarted.Snapshot().Models) {
		t.Fatalf("deletion missing from the persisted index: %v", err)
	}
	records, err := s.records()
	if err != nil || len(records) != 1 || records["sibling.3mf"].Manual.Notes != "sibling.3mf" {
		t.Fatalf("unexpected model records: %v %v", records, err)
	}
}

func TestDeleteRejectsUnconfirmedAndProjectFiles(t *testing.T) {
	s := store(t)
	file := filepath.Join(s.Root, "holder.3mf")
	write(t, file, fixture(t))
	change(t, s, "metadata", Request{Path: "holder.3mf", Manual: Manual{Notes: "A"}})
	settled(s)
	hash := s.Snapshot().Models[0].Hash
	replacement := read(t, "../rebuilt/testdata/bin-false.3mf")
	write(t, file, replacement)
	for _, expected := range []string{"", hash} {
		if _, err := s.Change("deleteModel", Request{Path: "holder.3mf", ExpectedHash: expected}); err == nil {
			t.Fatal("accepted unconfirmed model")
		}
	}
	records, err := s.records()
	if err != nil || records["holder.3mf"].Manual.Notes != "A" || !bytes.Equal(read(t, file), replacement) {
		t.Fatal("stale confirmation changed the file or metadata")
	}
	project := filepath.Join(s.Root, "Grundplatten", "drawer")
	if err := os.MkdirAll(project, 0755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(project, "gridflock.json"), []byte("{}"))
	write(t, filepath.Join(project, "part.3mf"), fixture(t))
	if _, err := s.Change("deleteModel", Request{Path: "Grundplatten/drawer/part.3mf", ExpectedHash: hash}); err == nil {
		t.Fatal("deleted a segment of a saved project")
	}
	if _, err := os.Stat(filepath.Join(project, "part.3mf")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"../outside.3mf", "/outside.3mf", ".printshelf.json", "", "."} {
		if _, err := s.Change("deleteModel", Request{Path: rel, ExpectedHash: hash}); err == nil {
			t.Fatalf("accepted invalid model: %q", rel)
		}
	}
	if err := os.Symlink(file, filepath.Join(s.Root, "link.3mf")); err == nil {
		if _, err := s.Change("deleteModel", Request{Path: "link.3mf", ExpectedHash: hash}); err == nil {
			t.Fatal("accepted a symlink")
		}
	}
}

func TestDeleteOnlyEmptyCategory(t *testing.T) {
	s := store(t)
	for _, rel := range []string{"Tools", "Gridfinity", "Grundplatten"} {
		change(t, s, "category", Request{Name: rel})
	}
	change(t, s, "category", Request{Name: "Empty", Folder: "Tools"})
	change(t, s, "category", Request{Name: "Empty copy", Folder: "Tools"})
	write(t, filepath.Join(s.Root, "Tools", "note.txt"), []byte("keep"))
	s.Scan()
	for _, rel := range []string{"", ".", "Gridfinity", "Grundplatten", "Tools", "Tools/note.txt", "../other"} {
		if _, err := s.Change("deleteFolder", Request{Path: rel}); err == nil {
			t.Fatalf("accepted folder %q", rel)
		}
	}
	if got := string(read(t, filepath.Join(s.Root, "Tools", "note.txt"))); got != "keep" {
		t.Fatalf("removed unrelated contents: %q", got)
	}
	result := change(t, s, "deleteFolder", Request{Path: "Tools/Empty"}).(Result)
	if result.Path != "Tools/Empty" || result.Status != "ok" {
		t.Fatal(result)
	}
	if _, err := os.Stat(filepath.Join(s.Root, result.Path)); !os.IsNotExist(err) {
		t.Fatal("empty category still on disk")
	}
	dirs := s.Snapshot().Folders
	if slices.Contains(dirs, result.Path) || !slices.Contains(dirs, "Tools/Empty copy") {
		t.Fatal(dirs)
	}
}

func TestDeleteRestoresModelAfterMetadataWriteFailure(t *testing.T) {
	s := store(t)
	change(t, s, "category", Request{Name: "Tools"})
	rel := "Tools/bin.3mf"
	file := filepath.Join(s.Root, rel)
	data := fixture(t)
	write(t, file, data)
	change(t, s, "metadata", Request{Path: rel, Manual: Manual{Notes: "Storage"}})
	settled(s)
	before := s.Snapshot()
	metadata := filepath.Join(s.Root, ".printshelf.json")
	beforeMetadata := read(t, metadata)

	// The model's own directory stays writable, so staging succeeds while
	// publishing the replacement shared metadata in the root fails.
	if err := os.Chmod(s.Root, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(s.Root, 0755); err != nil {
			t.Error(err)
		}
	})
	if probe, err := os.CreateTemp(s.Root, ".probe-*"); err == nil {
		probe.Close()
		os.Remove(probe.Name())
		t.Skip("this user can write inside a read-only directory")
	}
	if _, err := s.Change("deleteModel", Request{Path: rel, ExpectedHash: before.Models[0].Hash}); err == nil {
		t.Fatal("ignored metadata write failure")
	}
	if !bytes.Equal(read(t, file), data) || !bytes.Equal(read(t, metadata), beforeMetadata) ||
		!reflect.DeepEqual(s.Snapshot().Models, before.Models) {
		t.Fatal("failed delete changed the model, metadata or gallery")
	}
	entries, err := os.ReadDir(filepath.Dir(file))
	if err != nil || len(entries) != 1 {
		t.Fatalf("staging file left behind: %+v %v", entries, err)
	}
}
