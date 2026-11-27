package gridflock

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed assets
var templates embed.FS

//go:embed assets.sha256
var resourceChecksums []byte

// publishCache builds in a sibling directory so a second running copy sees
// either the complete resources or no resources at all.
func publishCache(version, entry string, populate func(string) error) (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	base = filepath.Join(base, "PrintShelf", "tools")
	if err = os.MkdirAll(base, 0700); err != nil {
		return "", err
	}
	dst := filepath.Join(base, version)
	ready := filepath.Join(dst, entry)
	if info, err := os.Stat(ready); err == nil && info.Mode().IsRegular() {
		return ready, nil
	}
	stage, err := os.MkdirTemp(base, ".staging-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	if err = populate(stage); err != nil {
		return "", err
	}
	if err = os.Rename(stage, dst); err != nil {
		if info, lookup := os.Stat(ready); lookup != nil || !info.Mode().IsRegular() {
			return "", err
		}
	}
	return ready, nil
}

func generatorPath() (string, error) {
	return templatePath("gridflock.scad")
}

func templatePath(entry string) (string, error) {
	// A PrintShelf adapter change can update the assets at the same upstream commit.
	digest := sha256.Sum256(resourceChecksums)
	cacheVersion := fmt.Sprintf("gridflock-%s-%x", Version, digest[:8])
	return publishCache(cacheVersion, entry, func(dir string) error {
		src, err := fs.Sub(templates, "assets")
		if err != nil {
			return err
		}
		return os.CopyFS(dir, src)
	})
}
