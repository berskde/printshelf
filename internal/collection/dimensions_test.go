package collection

import (
	"math"
	"path/filepath"
	"testing"
)

func TestIndexedDimensionsIncludeAllPlacedInstances(t *testing.T) {
	s := store(t)
	file := filepath.Join(s.Root, "tool.3mf")
	write(t, file, fixture(t))
	settled(s)
	check := func(expected Dimensions) {
		t.Helper()
		models := s.Snapshot().Models
		if len(models) != 1 || models[0].Dimensions == nil {
			t.Fatalf("missing model dimensions: %+v", models)
		}
		d := *models[0].Dimensions
		if math.Abs(d.X-expected.X) > 0.001 || math.Abs(d.Y-expected.Y) > 0.001 || math.Abs(d.Z-expected.Z) > 0.001 {
			t.Fatalf("dimensions %+v, want %+v mm", d, expected)
		}
	}
	check(Dimensions{83.5, 41.5, 24.547928})

	// The replacement has centimetre units and two scaled instances. One is
	// rotated in a nested component. Distances include both build placements.
	write(t, file, read(t, "../rebuilt/testdata/assembly.3mf"))
	settled(s)
	check(Dimensions{170.878222, 215.833082, 326.207514})
}

func TestIndexBackfillsDimensionsFromSTL(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	s, err := New(root, cache)
	if err != nil {
		t.Fatal(err)
	}
	// The decoded STL includes a vertex from a discarded degenerate triangle.
	// The remaining triangle is flat and extends across the origin.
	const stl = `solid plate
facet normal 0 0 1
outer loop
vertex -2 -3 7
vertex 3 -3 7
vertex -2 9 7
endloop
endfacet
facet normal 0 0 0
outer loop
vertex 90 90 90
vertex 90 90 90
vertex -2 -3 7
endloop
endfacet
endsolid plate
`
	write(t, filepath.Join(root, "plate.stl"), []byte(stl))
	settled(s)
	state := s.Snapshot()
	if len(state.Models) != 1 {
		t.Fatal("STL absent from the index")
	}
	// Older cached entries have the same stamp and hash but no measurements.
	state.Models[0].Dimensions = nil
	if err := s.saveIndex(state); err != nil {
		t.Fatal(err)
	}
	s, err = New(root, cache)
	if err != nil {
		t.Fatal(err)
	}
	settled(s)
	s, err = New(root, cache)
	if err != nil {
		t.Fatal(err)
	}
	models := s.Snapshot().Models
	if len(models) != 1 || models[0].Dimensions == nil || *models[0].Dimensions != (Dimensions{5, 12, 0}) {
		t.Fatalf("expected 5 × 12 × 0 mm in the backfilled index, got %+v", models)
	}
}
