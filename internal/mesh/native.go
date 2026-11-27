package mesh

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	mf "github.com/3MFConsortium/lib3mf.go/v2"
)

var sdk = sync.OnceValues(loadSDK)

func loadSDK() (mf.Wrapper, error) {
	var zero mf.Wrapper
	cache, err := os.UserCacheDir()
	if err != nil {
		return zero, err
	}
	sum := sha256.Sum256(nativeArchive)
	dir := filepath.Join(cache, "PrintShelf", "lib3mf", fmt.Sprintf("2.5.0-%x", sum[:8]))
	if err = os.MkdirAll(dir, 0700); err != nil {
		return zero, err
	}
	z, err := zip.NewReader(bytes.NewReader(nativeArchive), int64(len(nativeArchive)))
	if err != nil {
		return zero, err
	}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			return zero, err
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return zero, err
		}
		dst := filepath.Join(dir, f.Name)
		if err = installAsset(dst, data); err != nil {
			return zero, err
		}
	}
	path, err := libraryPath(dir)
	if err != nil {
		return zero, err
	}
	lib, err := mf.LoadLibrary(path)
	if err == nil {
		err = lib.CheckBinaryVersion()
	}
	return lib, err
}

func installAsset(dst string, data []byte) error {
	valid := func() bool { old, err := os.ReadFile(dst); return err == nil && bytes.Equal(old, data) }
	if valid() {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(dst), ".lib-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closed := f.Close()
	if err != nil {
		return err
	}
	if closed != nil {
		return closed
	}
	if err = os.Rename(f.Name(), dst); err != nil && !valid() {
		return err
	}
	return nil
}
