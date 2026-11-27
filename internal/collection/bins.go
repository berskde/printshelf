package collection

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"printshelf/internal/gridflock"
)

// BinRequest describes a new Rebuilt insert and its destination in the collection.
type BinRequest struct {
	Folder       string              `json:"folder"`
	Name         string              `json:"name"`
	Bin          gridflock.BinParams `json:"bin"`
	Replace      bool                `json:"replace"`
	ExpectedHash string              `json:"expectedHash"`
}

func (s *Store) CreateBin(ctx context.Context, q BinRequest, templates NamingTemplates) (any, error) {
	p := q.Bin
	if err := p.Validate(); err != nil {
		return nil, err
	}
	title := strings.TrimSpace(q.Name)
	if title == "" {
		return nil, errors.New("Bitte einen Namen für den Behälter eingeben")
	}
	if !IsGridfinity(q.Folder) {
		return nil, errors.New("Bitte einen Zielordner unter Gridfinity auswählen")
	}
	if q.Replace && q.ExpectedHash == "" {
		return nil, errors.New("Bitte das Ersetzen der aktuellen Datei bestätigen")
	}
	if err := s.Available(); err != nil {
		return nil, err
	}
	dir, err := s.Resolve(q.Folder)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(dir); err != nil {
		// The module root is created by the first import into an empty collection.
		if !os.IsNotExist(err) || !strings.EqualFold(q.Folder, "Gridfinity") {
			return nil, err
		}
	} else if !info.IsDir() {
		return nil, errors.New("Der Zielpfad ist kein Ordner")
	}
	if err := templates.Validate(); err != nil {
		return nil, err
	}
	fields := nameFields{
		grid: fmt.Sprintf("%dx%d", p.GridX, p.GridY), height: fmt.Sprintf("%du", p.HeightU),
		lip: "ohne-stapelrand",
	}
	if p.StackingLip {
		fields.lip = "mit-stapelrand"
	}
	name := fileName(fields.pattern(templates.Gridfinity, false), title)
	if !validName(name) {
		return nil, errors.New("Aus diesem Namen lässt sich kein gültiger Dateiname bilden")
	}

	// Render locally, leaving the network share and its write lock free until import.
	scratch, err := os.MkdirTemp(s.Cache, "bin-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	source := filepath.Join(scratch, "bin.3mf")
	if _, err := gridflock.RenderBin(ctx, p, source); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// OpenSCAD can assign new package UUIDs on each export. As with STL import,
	// match the generation inputs only while the saved file's own hash matches.
	key := fmt.Sprintf("rebuilt-2.0.0:%dx%dx%d:%dx%d:%t:%t",
		p.GridX, p.GridY, p.HeightU, p.CompartmentsX, p.CompartmentsY, p.StackingLip, p.MagnetHoles)
	return s.Change("import", Request{
		Source: source, Folder: q.Folder, Name: name, Title: title, generatedSource: key,
		Replace: q.Replace, ExpectedHash: q.ExpectedHash,
	})
}
