package gridflock

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"testing"

	"printshelf/internal/mesh"
)

func TestAssemblyPlacesSavedSegmentsAtTheirSeams(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires the local OpenSCAD CLI")
	}
	for _, connector := range []string{"intersection", "edge"} {
		t.Run(connector, func(t *testing.T) {
			root := t.TempDir()
			params := Params{Name: "Workbench", Width: 170, Height: 220, BedWidth: 135, BedHeight: 135,
				AlignX: .25, AlignY: .75, Connector: connector, Magnets: true}
			project, err := Generate(t.Context(), root, params)
			if err != nil {
				t.Fatal(err)
			}
			// Two rows in the first column, three in the second. GridFlock
			// centres each column independently in the spaced 3D view.
			if len(project.Segments) != 5 || project.Segments[1].X != 0 || project.Segments[2].X == 0 {
				t.Fatalf("expected staggered columns with two and three rows, got %+v", project.Segments)
			}
			files := make([]string, len(project.Segments))
			protrudes := false
			for i, seg := range project.Segments {
				files[i] = filepath.Join(root, project.Folder, seg.File)
				if seg.AssemblyOffset == nil {
					t.Fatalf("segment %d has no placement", seg.Number)
				}
				protrudes = protrudes || seg.PrintWidth-seg.Width > .1 || seg.PrintHeight-seg.Height > .1
			}
			if !protrudes {
				t.Fatal("test geometry is missing protruding connectors")
			}
			assembled, err := Assembly(t.Context(), project, files)
			if err != nil {
				t.Fatal(err)
			}
			lo, hi := mesh.Bounds(assembled)
			const tolerance = .002 // mm, for the OpenSCAD and 3MF coordinate rounding
			close := func(a, b float64) bool { return math.Abs(a-b) <= tolerance }
			if !close(float64(lo[0]), 0) || !close(float64(lo[1]), 0) || lo[2] != 0 ||
				!close(float64(hi[0]), params.Width) || !close(float64(hi[1]), params.Height) || hi[2] <= 0 {
				t.Fatalf("assembled geometry does not fill the drawer: %v to %v", lo, hi)
			}
			checkDraftSegments(t, project, files)
			for i := range project.Segments {
				project.Segments[i].AssemblyOffset = nil // manifests saved before placement was recorded
			}
			older, err := Assembly(t.Context(), project, files)
			if err != nil {
				t.Fatal(err)
			}
			for i, inst := range assembled {
				for j, point := range inst.Vertices {
					for axis, v := range point {
						if !close(float64(v), float64(older[i].Vertices[j][axis])) {
							t.Fatalf("segment %d: legacy placement %v, recorded placement %v", i+1, older[i].Vertices[j], point)
						}
					}
				}
			}
		})
	}
}

// Locate the draft triangles inside each saved, spaced segment and compare
// their bounds and volume, including any puzzle teeth along the seams.
func checkDraftSegments(t *testing.T, project Project, files []string) {
	t.Helper()
	printed, err := SavedPreview(t.Context(), project, files)
	if err != nil {
		t.Fatal(err)
	}
	if len(printed) != len(files) {
		t.Fatalf("expected %d printable segments, got %d", len(files), len(printed))
	}
	draft, err := Preview(t.Context(), project.Params)
	if err != nil {
		t.Fatal(err)
	}
	remaining := 0
	for _, part := range draft {
		remaining += len(part.Triangles)
	}
	const tolerance = .002 // mm, including the 3MF exporter's rounding
	for i, saved := range printed {
		lo, hi := mesh.Bounds([]mesh.Instance{saved})
		var piece []mesh.Instance
		count := 0
		for _, part := range draft {
			subset := mesh.Instance{Vertices: part.Vertices}
		faces:
			for _, face := range part.Triangles {
				for _, vertex := range face {
					v := part.Vertices[vertex]
					if v[0] < lo[0]-tolerance || v[0] > hi[0]+tolerance || v[1] < lo[1]-tolerance || v[1] > hi[1]+tolerance {
						continue faces
					}
				}
				subset.Triangles = append(subset.Triangles, face)
			}
			count += len(subset.Triangles)
			piece = append(piece, subset)
		}
		remaining -= count
		draftLo, draftHi := mesh.Bounds(piece)
		for axis := range lo {
			if math.Abs(float64((hi[axis]-lo[axis])-(draftHi[axis]-draftLo[axis]))) > tolerance {
				t.Fatalf("draft segment %d bounds %v to %v differ from the printable part %v to %v", i+1, draftLo, draftHi, lo, hi)
			}
		}
		wantVolume := volume([]mesh.Instance{saved})
		if v := volume(piece); math.Abs(v-wantVolume) > wantVolume*.0001 {
			t.Fatalf("draft segment %d volume %.3f mm³, printable segment %.3f mm³", i+1, v, wantVolume)
		}
	}
	if remaining != 0 {
		t.Fatalf("draft contains %d unaccounted triangles", remaining)
	}
}

// Signed tetrahedron volumes are invariant under translation of a closed mesh.
func volume(parts []mesh.Instance) float64 {
	var total float64
	for _, part := range parts {
		for _, face := range part.Triangles {
			a, b, c := part.Vertices[face[0]], part.Vertices[face[1]], part.Vertices[face[2]]
			for i := range a {
				j, k := (i+1)%3, (i+2)%3
				total += float64(a[i]) * (float64(b[j])*float64(c[k]) - float64(b[k])*float64(c[j]))
			}
		}
	}
	return math.Abs(total / 6)
}

func TestAssemblyMissingFileAndCancellation(t *testing.T) {
	project := Project{Segments: []Segment{{Number: 1}}}
	files := []string{filepath.Join(t.TempDir(), "missing.3mf")}
	if _, err := Assembly(t.Context(), project, files); err == nil {
		t.Fatal("expected an error for the missing segment")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Assembly(ctx, project, files); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation before reading the segment, got %v", err)
	}
}
