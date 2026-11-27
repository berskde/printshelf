package mesh

import (
	_ "embed"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

//go:embed native/windows.zip
var nativeArchive []byte

// The binding's loader truncates its UTF-8 path at MAX_PATH before it
// converts it to UTF-16. Load the exact cache path with the wide Win32
// API first. Its dependencies are searched beside it and in System32.
// The SDK can then resolve the already loaded module by its short name.
func libraryPath(dir string) (string, error) {
	const name = "lib3mf.dll"
	path := filepath.Join(dir, name)
	if strings.HasPrefix(path, `\\`) {
		path = `\\?\UNC\` + strings.TrimPrefix(path, `\\`)
	} else {
		path = `\\?\` + path
	}
	_, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	return name, err
}
