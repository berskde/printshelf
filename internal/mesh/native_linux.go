package mesh

import (
	_ "embed"
	"path/filepath"
)

//go:embed native/linux.zip
var nativeArchive []byte

func libraryPath(dir string) (string, error) { return filepath.Join(dir, "lib3mf.so"), nil }
