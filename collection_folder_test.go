package main

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestCollectionFolderSelection(t *testing.T) {
	profile, cache := t.TempDir(), t.TempDir()
	executable := filepath.Join(t.TempDir(), "printshelf")
	otherCopy := filepath.Join(t.TempDir(), "printshelf")
	if err := os.WriteFile(executable, nil, 0600); err != nil {
		t.Fatal(err)
	}
	library := filepath.Join(t.TempDir(), "Maker’s parts")
	if err := os.Mkdir(library, 0755); err != nil {
		t.Fatal(err)
	}
	start := func(exe string) *collectionFolder {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		c, err := newCollectionFolder(ctx, exe, profile, cache)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := start(executable)
	initial := c.current()
	if initial.Root != filepath.Dir(executable) || initial.Sentinel != executable {
		t.Fatalf("default: %+v", initial)
	}
	if _, err := c.selectRoot(library); err != nil {
		t.Fatal(err)
	}
	selected := c.current()
	if selected.Root != library || selected.Sentinel != "" || selected.Cache == initial.Cache {
		t.Fatalf("selection: %+v", selected)
	}
	if root, err := c.selectRoot(""); err != nil || root != library || c.current() != selected {
		t.Fatalf("cancel: %q, %v", root, err)
	}
	if _, err := c.selectRoot(executable); err == nil || c.current() != selected {
		t.Fatal("regular file accepted")
	}
	if _, err := c.storeFor(url.PathEscape(initial.Root)); err == nil {
		t.Fatal("accepted action for old collection")
	}
	if active, err := c.storeFor(url.PathEscape(library)); err != nil || active != selected {
		t.Fatalf("selected collection: %v", err)
	}
	if other := start(otherCopy); other.current().Root != filepath.Dir(otherCopy) {
		t.Fatal("changed other portable copy")
	}
	if err := os.Rename(library, library+".offline"); err != nil {
		t.Fatal(err)
	}
	reopened := start(executable)
	if reopened.current().Root != library {
		t.Fatal("offline collection lost on restart")
	}
	if _, err := reopened.selectRoot(reopened.defaultRoot); err != nil {
		t.Fatal(err)
	}
	if got := start(executable).current().Root; got != initial.Root {
		t.Fatalf("reset: %s", got)
	}
}

func TestCollectionFolderPreferenceWriteFailure(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "printshelf")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	profile := t.TempDir()
	c, err := newCollectionFolder(ctx, exe, profile, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(profile, "collections"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = c.selectRoot(t.TempDir()); err == nil || c.current().Root != filepath.Dir(exe) {
		t.Fatal("changed active collection after failed save")
	}
}
