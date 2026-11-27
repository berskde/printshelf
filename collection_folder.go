package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"printshelf/internal/collection"
)

// Each executable location has its own folder preference. This lets two
// portable copies open different collections under the same user account.
type collectionFolder struct {
	ctx         context.Context
	executable  string
	defaultRoot string
	cache       string
	preference  string

	mu     sync.RWMutex
	store  *collection.Store
	cancel context.CancelFunc
}

func newCollectionFolder(ctx context.Context, executable, configDir, cache string) (*collectionFolder, error) {
	identity := filepath.Clean(executable)
	if runtime.GOOS == "windows" {
		identity = strings.ToLower(identity)
	}
	c := &collectionFolder{
		ctx: ctx, executable: executable, defaultRoot: filepath.Dir(executable), cache: cache,
		preference: filepath.Join(configDir, "collections", fmt.Sprintf("%x.json", sha256.Sum256([]byte(identity)))),
	}
	root := c.defaultRoot
	b, err := os.ReadFile(c.preference)
	if err == nil {
		if err = json.Unmarshal(b, &root); err != nil || !filepath.IsAbs(root) {
			return nil, fmt.Errorf("Ungültiger Sammlungsordner in %s", c.preference)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	// An offline share can still have a local index from the previous run.
	store, err := c.open(root)
	if err != nil {
		return nil, err
	}
	c.activate(store)
	return c, nil
}

func (c *collectionFolder) open(root string) (*collection.Store, error) {
	store, err := collection.New(root, c.cache)
	if err == nil && root == c.defaultRoot {
		store.Sentinel = c.executable
	}
	return store, err
}

func (c *collectionFolder) activate(store *collection.Store) {
	if c.cancel != nil {
		c.cancel()
	}
	ctx, cancel := context.WithCancel(c.ctx)
	c.store, c.cancel = store, cancel
	go store.Run(ctx)
}

func (c *collectionFolder) current() *collection.Store {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.store
}

// storeFor pins the whole operation (including long-running exports) to one
// collection. Relative paths from an older form cannot target a newer store.
func (c *collectionFolder) storeFor(encodedRoot string) (*collection.Store, error) {
	store := c.current()
	if encodedRoot != "" {
		root, err := url.PathUnescape(encodedRoot)
		if err != nil || root != store.Root {
			return nil, errors.New("Der Sammlungsordner wurde gewechselt. Bitte die Datei erneut auswählen.")
		}
	}
	return store, nil
}

func (c *collectionFolder) persist(root string) error {
	if root == c.defaultRoot {
		err := os.Remove(c.preference)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return writePreference(c.preference, root)
}

func writePreference(filename string, value any) error {
	dir := filepath.Dir(filename)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".preference-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(value); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filename)
}

func (c *collectionFolder) selectRoot(root string) (string, error) {
	if root == "" {
		return c.current().Root, nil // native dialog cancelled
	}
	if !filepath.IsAbs(root) {
		return "", errors.New("Bitte einen vollständigen Ordnerpfad auswählen")
	}
	root = filepath.Clean(root)
	// WalkDir does not descend into a symlink passed as the root. Resolve a
	// chosen shortcut once while the folder is known to be reachable.
	if root != c.defaultRoot {
		var err error
		root, err = filepath.EvalSymlinks(root)
		if err != nil {
			return "", err
		}
	}
	dir, err := os.Open(root)
	if err != nil {
		return "", err
	}
	_, err = dir.ReadDir(1)
	dir.Close()
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("Sammlungsordner kann nicht gelesen werden: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if root == c.store.Root {
		return root, nil
	}
	next, err := c.open(root)
	if err != nil {
		return "", err
	}
	if err = c.persist(root); err != nil {
		return "", err
	}
	c.activate(next)
	return root, nil
}
