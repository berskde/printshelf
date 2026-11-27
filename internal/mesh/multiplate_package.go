package mesh

import (
	"archive/zip"
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	mf "github.com/3MFConsortium/lib3mf.go/v2"
)

// Orca's published-project flag preserves the user's active slicing profiles.
// Orca requires an unqualified orca_published metadata name; lib3mf accepts
// only standard core names without a namespace. Add this one vendor tag to
// the SDK's completed package, streaming the model and copying all other
// compressed package parts verbatim.
func writePublishedModel(model mf.Model, dst string) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".sdk-*.3mf")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := writeModel(model, tmp.Name()); err != nil {
		return err
	}
	sdkZIP, err := zip.OpenReader(tmp.Name())
	if err != nil {
		return err
	}
	defer sdkZIP.Close()
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for _, part := range sdkZIP.File {
		if part.Name == "3D/3dmodel.model" {
			err = copyPublishedXML(zw, part)
		} else {
			err = zw.Copy(part)
		}
		if err != nil {
			break
		}
	}
	return errors.Join(err, zw.Close(), f.Close())
}

func copyPublishedXML(zw *zip.Writer, part *zip.File) error {
	r, err := part.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := zw.CreateHeader(&part.FileHeader)
	if err != nil {
		return err
	}
	reader := bufio.NewReader(r)
	for {
		tag, err := reader.ReadString('>')
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, tag); err != nil {
			return err
		}
		if strings.HasPrefix(strings.TrimSpace(tag), "<model ") {
			break
		}
	}
	if _, err := io.WriteString(w, "\n\t"+`<metadata name="orca_published">1</metadata>`); err != nil {
		return err
	}
	_, err = io.Copy(w, reader)
	return err
}
