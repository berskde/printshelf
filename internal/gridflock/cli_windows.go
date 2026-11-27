package gridflock

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

//go:embed native/openscad.zip
var openSCAD []byte

//go:embed native/OpenSCAD-COPYING
var copying []byte

func cliPath() (string, error) {
	const version = "OpenSCAD-2026.11.26-x86-64"
	return publishCache(version+"-da29c636", "openscad.com", func(dir string) error {
		archive, err := zip.NewReader(bytes.NewReader(openSCAD), int64(len(openSCAD)))
		if err != nil {
			return err
		}
		for _, member := range archive.File {
			name := strings.TrimPrefix(member.Name, version+"/")
			if name == "" || member.FileInfo().IsDir() {
				continue
			}
			local, err := filepath.Localize(name)
			if err != nil {
				return err
			}
			out := filepath.Join(dir, local)
			if err = os.MkdirAll(filepath.Dir(out), 0700); err != nil {
				return err
			}
			if err = extract(member, out); err != nil {
				return err
			}
		}
		return os.WriteFile(filepath.Join(dir, "OpenSCAD-COPYING.txt"), copying, 0600)
	})
}

func extract(member *zip.File, out string) error {
	src, err := member.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	closeErr := dst.Close()
	if err != nil {
		return err
	}
	return closeErr
}
func hideConsole(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
