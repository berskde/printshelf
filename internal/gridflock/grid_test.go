package gridflock

import (
	"path/filepath"
	"testing"

	"printshelf/internal/mesh"
)

func TestGridCountsWholeAndHalfCells(t *testing.T) {
	for _, c := range []struct {
		width, align float64
		columns      int
		half         bool
		origin       float64
	}{
		{630, .5, 15, false, 0},
		{200, .25, 4, true, 2.75}, // 4 × 42 + 21 = 189 mm, 11 mm padding
		{130, 1, 3, false, 4},
		{62, 0, 1, false, 0},
		{63, 0, 1, true, 0},
	} {
		g := Params{Width: c.width, Height: 42, AlignX: c.align}.Grid()
		if g.Columns != c.columns || g.HalfColumn != c.half || g.OriginX != c.origin || g.Rows != 1 || g.HalfRow {
			t.Errorf("%v mm, alignment %v: got %+v", c.width, c.align, g)
		}
	}
}

// The planner places bins on the computed cells. Check them against the
// generated geometry: a plate without magnets is open at each cell centre and
// closed along the grid lines.
func TestGridMatchesGeneratedCells(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires the local OpenSCAD CLI")
	}
	root := t.TempDir()
	params := Params{Name: "Raster", Width: 200, Height: 130, BedWidth: 256, BedHeight: 256,
		AlignX: .25, AlignY: .75, Connector: "none"}
	project, err := Generate(t.Context(), root, params)
	if err != nil {
		t.Fatal(err)
	}
	files := make([]string, len(project.Segments))
	for i, seg := range project.Segments {
		files[i] = filepath.Join(root, project.Folder, seg.File)
	}
	parts, err := Assembly(t.Context(), project, files)
	if err != nil {
		t.Fatal(err)
	}
	g := params.Grid()
	if g.Columns != 4 || !g.HalfColumn || g.Rows != 3 || g.HalfRow {
		t.Fatalf("unexpected grid %+v", g)
	}
	for i := range g.Columns {
		for j := range g.Rows {
			x, y := g.OriginX+Pitch*(float64(i)+.5), g.OriginY+Pitch*(float64(j)+.5)
			if covered(parts, x, y) {
				t.Errorf("cell %d,%d: material at its centre %.2f, %.2f", i, j, x, y)
			}
		}
	}
	// Walls run along the grid lines. Probe each one between two crossings.
	for i := range g.Columns + 1 {
		for j := range g.Rows {
			x, y := g.OriginX+Pitch*float64(i), g.OriginY+Pitch*(float64(j)+.5)
			if !covered(parts, x, y) {
				t.Errorf("grid line x %d: no material at %.2f, %.2f", i, x, y)
			}
		}
	}
	for j := range g.Rows + 1 {
		for i := range g.Columns {
			x, y := g.OriginX+Pitch*(float64(i)+.5), g.OriginY+Pitch*float64(j)
			if !covered(parts, x, y) {
				t.Errorf("grid line y %d: no material at %.2f, %.2f", j, x, y)
			}
		}
	}
}

// covered reports whether any triangle covers the point in the XY plane.
func covered(parts []mesh.Instance, x, y float64) bool {
	for _, part := range parts {
		for _, f := range part.Triangles {
			a, b, c := part.Vertices[f[0]], part.Vertices[f[1]], part.Vertices[f[2]]
			side := func(p, q [3]float32) float64 {
				return (float64(q[0])-float64(p[0]))*(y-float64(p[1])) - (float64(q[1])-float64(p[1]))*(x-float64(p[0]))
			}
			d1, d2, d3 := side(a, b), side(b, c), side(c, a)
			neg, pos := d1 < 0 || d2 < 0 || d3 < 0, d1 > 0 || d2 > 0 || d3 > 0
			if !(neg && pos) && (d1 != 0 || d2 != 0 || d3 != 0) {
				return true
			}
		}
	}
	return false
}
