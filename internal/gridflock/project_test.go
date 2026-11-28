package gridflock

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"printshelf/internal/mesh"
)

func TestRenderAndReprintDrawer(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a local OpenSCAD CLI")
	}
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	params := Params{Name: "KULLEN top", PrinterName: " Werkbank ", Width: 260, Height: 78, BedWidth: 250, BedHeight: 250, AlignX: .5, AlignY: .25, Connector: "intersection", Magnets: true}
	project, err := Generate(context.Background(), root, params)
	if err != nil {
		t.Fatal(err)
	}
	if len(project.Segments) < 2 {
		t.Fatal("expected multiple segments for a plate wider than the print bed")
	}
	totalArea := 0.
	for i, s := range project.Segments {
		totalArea += s.Width * s.Height
		if s.Number != i+1 || s.X < 0 || s.Y < 0 || s.X+s.Width > 260.01 || s.Y+s.Height > 78.01 {
			t.Fatalf("invalid segment position: %+v", s)
		}
		filename := filepath.Join(root, project.Folder, s.File)
		data, err := mesh.Read(filename)
		if err != nil {
			t.Fatal(err)
		}
		lo, hi := mesh.Bounds(data)
		if lo[2] != 0 || hi[2] <= 0 || lo[0] < 0 || lo[1] < 0 || hi[0] > 250 || hi[1] > 250 || float64(hi[0]-lo[0]) != s.PrintWidth {
			t.Fatalf("segment bounds on the print bed: %v to %v", lo, hi)
		}
	}
	if totalArea != params.Width*params.Height {
		t.Fatalf("total segment area is %v, expected the area of the plate", totalArea)
	}
	path := filepath.Join(root, project.Folder, manifest)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	list, err := List(root)
	if err != nil || len(list) != 1 || !reflect.DeepEqual(list[0], project) {
		t.Fatalf("reading saved project: %v %v", list, err)
	}
	if list[0].Params.PrinterName != "Werkbank" {
		t.Fatalf("printer missing from saved project: %+v", list[0].Params)
	}
	draft := list[0].Params
	draft.Width = 190
	draft.Connector = "edge"
	draft.Magnets = false
	second, err := Generate(context.Background(), root, draft)
	if err != nil {
		t.Fatal(err)
	}
	if second.Folder == project.Folder || second.Params != draft {
		t.Fatal("project copy is missing or has different parameters")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatal("generating the copy modified the original project", err)
	}
	if len(second.Segments) != 1 {
		t.Fatalf("expected the smaller copy to fit on one bed, got %d segments", len(second.Segments))
	}
	checkDraftSegments(t, second, []string{filepath.Join(root, second.Folder, second.Segments[0].File)})
}

func TestCancelledProjectAndInvalidPath(t *testing.T) {
	root := t.TempDir()
	params := Params{Name: "Test", Width: 110, Height: 60, BedWidth: 100, BedHeight: 100, Connector: "edge"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Generate(ctx, root, params)
	if err == nil {
		t.Fatal("published a cancelled project")
	}
	list, err := List(root)
	if err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	dir := filepath.Join(root, area, "manual")
	if err = os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, manifest), []byte(`{"segments":[{"file":"../external.3mf"}]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = List(root); err == nil || !strings.Contains(err.Error(), "Segmentpfad") {
		t.Fatal(err)
	}
}

func TestRelativeManifest(t *testing.T) {
	p := Project{Folder: area + "/kullen-top", Segments: []Segment{{File: "gridflock_kullen-top_segment-01.3mf"}}}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"file":"gridflock_kullen-top_segment-01.3mf"`) {
		t.Fatal(string(b))
	}
}

func TestProjectWithoutPrinterName(t *testing.T) {
	legacy, err := DecodeProject([]byte(`{"params":{"bedWidth":180,"bedHeight":220}}`), "Grundplatten/legacy")
	if err != nil || legacy.Params.PrinterName != "" || legacy.Params.BedWidth != 180 || legacy.Params.BedHeight != 220 {
		t.Fatalf("legacy printer settings: %+v, %v", legacy.Params, err)
	}
	b, err := json.Marshal(legacy)
	if err != nil || strings.Contains(string(b), "printerName") {
		t.Fatalf("unexpected printer name in legacy manifest: %s, %v", b, err)
	}
}

func TestIndependentPuzzleConnectors(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a local OpenSCAD CLI")
	}
	cli, err := cliPath()
	if err != nil {
		t.Fatal(err)
	}
	script, err := generatorPath()
	if err != nil {
		t.Fatal(err)
	}
	counts := make(map[int]string)
	for _, connector := range []string{"none", "intersection", "edge", "both"} {
		params := Params{Name: "Drawer", Width: 170, Height: 174, BedWidth: 135, BedHeight: 135, Connector: connector}
		if err := params.validate(); err != nil {
			t.Fatal(err)
		}
		g := generator{params: params, scratch: t.TempDir(), script: script, cli: cli}
		segments, err := g.plan(t.Context())
		if err != nil || len(segments) != 4 {
			t.Fatalf("%s: expected four physical segments, got %v (%v)", connector, segments, err)
		}
		// The right column starts directly at the south edge and changes
		// its split when GridFlock reserves space for either connector.
		split := 126.
		if connector == "none" {
			split = 42.
		}
		rectangles := [][4]float64{{0, 0, 84, 84}, {0, 84, 84, 90}, {84, 0, 86, split}, {84, split, 86, 174 - split}}
		var files []string
		for i := range segments {
			seg := &segments[i]
			if seg.Number != i+1 || [4]float64{seg.X, seg.Y, seg.Width, seg.Height} != rectangles[i] {
				t.Fatalf("%s: unexpected segment %d: %+v", connector, i+1, *seg)
			}
			file := filepath.Join(t.TempDir(), "segment.3mf")
			if err := g.render(t.Context(), seg, file); err != nil {
				t.Fatalf("%s segment %d: %v", connector, seg.Number, err)
			}
			files = append(files, file)
		}
		parts, err := Assembly(t.Context(), Project{Params: params, Segments: segments}, files)
		if err != nil {
			t.Fatal(err)
		}
		lo, hi := mesh.Bounds(parts)
		if math.Abs(float64(lo[0])) > .001 || math.Abs(float64(lo[1])) > .001 ||
			math.Abs(float64(hi[0])-params.Width) > .001 || math.Abs(float64(hi[1])-params.Height) > .001 {
			t.Fatalf("%s: assembled outside edges %v to %v", connector, lo, hi)
		}
		checkDraftSegments(t, Project{Params: params, Segments: segments}, files)
		n := len(parts[0].Triangles)
		if previous, exists := counts[n]; exists {
			t.Fatalf("segment geometry has %d triangles for both %s and %s", n, previous, connector)
		}
		counts[n] = connector
	}
}

// A drawer of whole grid cells has no edge padding. The outer half of a
// corner connector must not leave a sliver that touches the plate only along
// a line, because lib3mf rejects such non-manifold segments.
func TestGenerateWithoutEdgePadding(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a local OpenSCAD CLI")
	}
	for _, connector := range []string{"intersection", "both"} {
		params := Params{Name: "Ganze Raster", Width: 630, Height: 336, BedWidth: 256, BedHeight: 256, AlignX: .5, AlignY: .5, Connector: connector}
		project, err := Generate(t.Context(), t.TempDir(), params)
		if err != nil {
			t.Fatalf("%s: %v", connector, err)
		}
		if len(project.Segments) != 6 {
			t.Fatalf("%s: expected six segments, got %d", connector, len(project.Segments))
		}
	}
}
