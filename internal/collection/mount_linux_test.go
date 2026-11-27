package collection

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const localMount = "1 0 8:1 / / rw - ext4 /dev/sda1 rw\n"

func startWithMountTable(t *testing.T, root, cache, table string) *Store {
	t.Helper()
	s, err := newStore(root, cache, table)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func assertCachedShare(t *testing.T, s *Store, source, directory string) {
	t.Helper()
	var index map[string]json.RawMessage
	if err := json.Unmarshal(read(t, filepath.Join(s.Cache, "index-v2.json")), &index); err != nil {
		t.Fatal(err)
	}
	raw, present := index["networkShare"]
	if source == "" {
		if present {
			t.Fatalf("local collection has cached networkShare: %s", raw)
		}
	} else {
		var share struct{ Source, Directory string }
		if err := json.Unmarshal(raw, &share); err != nil || share.Source != source || share.Directory != directory {
			t.Fatalf("expected share %q at %q, got %s (%v)", source, directory, raw, err)
		}
	}
}

func TestUnmountedNetworkMountpoint(t *testing.T) {
	root := filepath.Join(t.TempDir(), "3D Archive")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	table := filepath.Join(t.TempDir(), "mountinfo")
	cache := t.TempDir()
	mount := func(id, source, directory string) {
		t.Helper()
		lines := localMount
		if source != "" {
			lines += id + " 1 0:43 " + directory + " " + strings.ReplaceAll(root, " ", `\040`) + " rw - cifs " + source + " rw\n"
		}
		write(t, table, []byte(lines))
	}
	start := func() *Store {
		t.Helper()
		return startWithMountTable(t, root, cache, table)
	}
	mount("7", "//nas/3D", "/")
	s := start()
	// Persist the identity even if the collection is empty and no scan has run.
	assertCachedShare(t, s, "//nas/3D", "/")
	s.Scan()
	assertCachedShare(t, s, "//nas/3D", "/")
	if err := os.Mkdir(filepath.Join(root, "Holders"), 0755); err != nil {
		t.Fatal(err)
	}
	modelPath := "Holders/insert.3mf"
	write(t, filepath.Join(root, modelPath), fixture(t))
	settled(s)
	if state := s.Snapshot(); !state.Online || len(state.Folders) != 1 || len(state.Models) != 1 {
		t.Fatalf("online scan: %+v", state)
	}
	assertCachedShare(t, s, "//nas/3D", "/")
	// The underlying local folder is still readable and completely empty.
	mount("", "", "")
	if err := os.Remove(filepath.Join(root, modelPath)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "Holders")); err != nil {
		t.Fatal(err)
	}
	for _, store := range []*Store{s, start()} {
		store.Scan()
		if state := store.Snapshot(); state.Online || len(state.Folders) != 1 || state.Folders[0] != "Holders" ||
			len(state.Models) != 1 || state.Models[0].Path != modelPath {
			t.Fatalf("unexpected offline collection: %+v", state)
		}
		if _, err := store.Change("category", Request{Name: "Wrong destination"}); err == nil {
			t.Fatal("wrote to unmounted folder")
		}
	}
	files, err := os.ReadDir(root)
	if err != nil || len(files) != 0 {
		t.Fatalf("marked local folder: %v %v", files, err)
	}
	for _, wrong := range []struct{ source, directory string }{
		{"//another/3D", "/"},
		{"//nas/3D", "/Other"},
	} {
		mount("9", wrong.source, wrong.directory)
		for _, store := range []*Store{s, start()} {
			if err := store.Available(); err == nil {
				t.Fatalf("accepted %s at %s", wrong.source, wrong.directory)
			}
		}
	}
	mount("11", "//nas/3D", "/")
	s.Scan()
	if state := s.Snapshot(); !state.Online || len(state.Folders) != 0 || len(state.Models) != 0 {
		t.Fatalf("failed to reconcile remounted share: %+v", state)
	}
	assertCachedShare(t, s, "//nas/3D", "/")
}

func TestLocalCollectionHasNoNetworkMetadata(t *testing.T) {
	table := filepath.Join(t.TempDir(), "mountinfo")
	write(t, table, []byte(localMount))
	s := startWithMountTable(t, t.TempDir(), t.TempDir(), table)
	if err := os.Mkdir(filepath.Join(s.Root, "Holders"), 0755); err != nil {
		t.Fatal(err)
	}
	s.Scan()
	assertCachedShare(t, s, "", "")
}

func TestCorruptOfflineIndexBlocksCollectionStartup(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	table := filepath.Join(t.TempDir(), "mountinfo")
	write(t, table, []byte(localMount))
	s := startWithMountTable(t, root, cache, table)
	index := filepath.Join(s.Cache, indexFilename)
	for _, damaged := range []string{
		`{"models":[],"networkShare":{"source":"//nas/models"`,
		`{"models":[],"networkShare":{}}`,
	} {
		write(t, index, []byte(damaged))
		if _, err := newStore(root, cache, table); err == nil {
			t.Fatal("started on the uncovered local directory after losing the cached share identity")
		}
		if got := string(read(t, index)); got != damaged {
			t.Fatalf("overwrote the damaged index: %q", got)
		}
	}
}
