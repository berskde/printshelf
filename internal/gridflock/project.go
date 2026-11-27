// Package gridflock creates self-contained, immutable drawer projects.
package gridflock

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const (
	Version  = "095d8c4388000eb2a1ea65148b81c114fc2cd2a4"
	area     = "Grundplatten"
	manifest = "gridflock.json"
)

type Params struct {
	Name        string  `json:"name"`
	PrinterName string  `json:"printerName,omitempty"`
	Width       float64 `json:"width"`
	Height      float64 `json:"height"`
	BedWidth    float64 `json:"bedWidth"`
	BedHeight   float64 `json:"bedHeight"`
	AlignX      float64 `json:"alignX"`
	AlignY      float64 `json:"alignY"`
	Connector   string  `json:"connector"`
	Magnets     bool    `json:"magnets"`
}

type Segment struct {
	Number      int     `json:"number"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Width       float64 `json:"width"`
	Height      float64 `json:"height"`
	File        string  `json:"file"`
	PrintWidth  float64 `json:"printWidth"`
	PrintHeight float64 `json:"printHeight"`
	// Translation from the centred print-bed coordinates to the assembled plate in mm.
	AssemblyOffset *[2]float64 `json:"assemblyOffset,omitempty"`
}

type Project struct {
	Params    Params    `json:"params"`
	Generator string    `json:"generator"`
	Folder    string    `json:"folder"`
	Segments  []Segment `json:"segments"`
}

func (p Params) validate() error {
	if slug(p.Name) == "" {
		return errors.New("Bitte einen Namen für die Grundplatte mit Buchstaben oder Ziffern angeben")
	}
	for _, dimension := range []float64{p.Width, p.Height, p.BedWidth, p.BedHeight} {
		if !(dimension > 0) || math.IsInf(dimension, 0) {
			return errors.New("Grundplatte und Druckbett benötigen positive Maße in mm")
		}
	}
	for _, align := range []float64{p.AlignX, p.AlignY} {
		if !(0 <= align && align <= 1) {
			return errors.New("Randaufteilung muss zwischen 0 und 1 liegen")
		}
	}
	switch p.Connector {
	case "edge", "intersection", "both", "none":
	default:
		return errors.New("Unbekannte Auswahl für die Puzzleverbinder")
	}
	return nil
}

func slug(text string) string {
	var b strings.Builder
	gap := false
	for _, c := range strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss").Replace(strings.ToLower(strings.TrimSpace(text))) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			if gap {
				b.WriteByte('-')
				gap = false
			}
			b.WriteRune(c)
		} else {
			gap = b.Len() > 0
		}
	}
	return b.String()
}

// List reads manifests after an atomic project publication. Collection-relative
// folder paths are resolved from the actual location, allowing folder renames.
func List(root string) ([]Project, error) {
	projects := []Project{}
	base, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer base.Close()
	plates, err := base.OpenRoot(area)
	if errors.Is(err, os.ErrNotExist) {
		return projects, nil
	}
	if err != nil {
		return nil, err
	}
	defer plates.Close()
	entries, err := os.ReadDir(plates.Name())
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		data, err := plates.ReadFile(filepath.Join(entry.Name(), manifest))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		project, err := DecodeProject(data, filepath.ToSlash(filepath.Join(area, entry.Name())))
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}
	return projects, nil
}

// DecodeProject uses the current folder in case the baseplate was moved or renamed.
func DecodeProject(data []byte, folder string) (Project, error) {
	var p Project
	if err := json.Unmarshal(data, &p); err != nil {
		return Project{}, fmt.Errorf("%s/%s: %w", folder, manifest, err)
	}
	for _, seg := range p.Segments {
		if !filepath.IsLocal(seg.File) || strings.ContainsAny(seg.File, "/\\:") || !strings.EqualFold(filepath.Ext(seg.File), ".3mf") {
			return Project{}, fmt.Errorf("%s: ungültiger Segmentpfad %q", folder, seg.File)
		}
	}
	p.Folder = folder
	return p, nil
}

func Generate(ctx context.Context, root string, p Params) (Project, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.PrinterName = strings.TrimSpace(p.PrinterName)
	if err := p.validate(); err != nil {
		return Project{}, err
	}
	base, err := os.OpenRoot(root)
	if err != nil {
		return Project{}, err
	}
	defer base.Close()
	if err = base.MkdirAll(area, 0755); err != nil {
		return Project{}, err
	}
	plates, err := base.OpenRoot(area)
	if err != nil {
		return Project{}, err
	}
	defer plates.Close()

	cli, err := cliPath()
	if err != nil {
		return Project{}, err
	}
	script, err := generatorPath()
	if err != nil {
		return Project{}, err
	}

	scratch, err := os.MkdirTemp("", "printshelf-gridflock-")
	if err != nil {
		return Project{}, err
	}
	defer os.RemoveAll(scratch)
	// Keep partially rendered projects out of both project and gallery scans.
	stage, err := os.MkdirTemp(plates.Name(), ".printshelf-project-")
	if err != nil {
		return Project{}, err
	}
	stageName := filepath.Base(stage)
	defer plates.RemoveAll(stageName)
	g := generator{cli: cli, script: script, params: p, scratch: scratch}
	segments, err := g.plan(ctx)
	if err != nil {
		return Project{}, err
	}
	stem := slug(p.Name)
	for i := range segments {
		s := &segments[i]
		s.File = fmt.Sprintf("gridflock_%s_segment-%02d.3mf", stem, s.Number)
		if err = g.render(ctx, s, filepath.Join(stage, s.File)); err != nil {
			return Project{}, fmt.Errorf("Segment %d: %w", s.Number, err)
		}
	}
	project := Project{Params: p, Generator: Version, Segments: segments}
	for suffix := 1; ; suffix++ {
		if err = ctx.Err(); err != nil {
			return Project{}, err
		}
		name := stem
		if suffix > 1 {
			name = fmt.Sprintf("%s-%d", stem, suffix)
		}
		if !filepath.IsLocal(name) {
			name = "gridflock-" + name
		}
		if _, err = plates.Lstat(name); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return Project{}, err
		}
		project.Folder = filepath.ToSlash(filepath.Join(area, name))
		data, err := json.MarshalIndent(project, "", "  ")
		if err != nil {
			return Project{}, err
		}
		if err = plates.WriteFile(filepath.Join(stageName, manifest), append(data, '\n'), 0644); err != nil {
			return Project{}, err
		}
		if err = plates.Rename(stageName, name); err == nil {
			return project, nil
		}
		if _, lookup := plates.Lstat(name); lookup != nil {
			return Project{}, err
		}
	}
}
