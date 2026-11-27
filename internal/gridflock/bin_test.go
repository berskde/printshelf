package gridflock

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"

	"printshelf/internal/mesh"
	"printshelf/internal/rebuilt"
)

func TestBinParameters(t *testing.T) {
	baseline := BinParams{GridX: 1, GridY: 1, HeightU: 2, CompartmentsX: 4, CompartmentsY: 4}
	if err := baseline.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (BinParams{GridX: 12, GridY: 12, HeightU: 64, CompartmentsX: 12, CompartmentsY: 12}).Validate(); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(*BinParams){
		func(p *BinParams) { p.GridX = 0 },
		func(p *BinParams) { p.GridY = 13 },
		func(p *BinParams) { p.HeightU = 1 },
		func(p *BinParams) { p.HeightU = 65 },
		func(p *BinParams) { p.CompartmentsX = 0 },
		func(p *BinParams) { p.CompartmentsY = 5 },
	} {
		p := baseline
		edit(&p)
		if p.Validate() == nil {
			t.Fatalf("accepted invalid bin parameters %+v", p)
		}
	}
}

func TestBinGeometry(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires the local OpenSCAD CLI")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	output := filepath.Join(t.TempDir(), "bin.3mf")
	render := func(p BinParams, lip string) []mesh.Instance {
		t.Helper()
		parts, err := RenderBin(t.Context(), p, output)
		if err != nil {
			t.Fatal(err)
		}
		fromFile, err := mesh.Read(output)
		if err != nil {
			t.Fatal(err)
		}
		report := rebuilt.Check(fromFile)[0]
		if report.Grid.Status != rebuilt.Match || report.Height.Status != rebuilt.Match || report.Rim.Status != rebuilt.Match ||
			report.X != float64(p.GridX) || report.Y != float64(p.GridY) || report.U != p.HeightU || report.Lip != lip {
			t.Fatalf("reopened bin differs from Rebuilt reference: %+v", report)
		}
		if len(parts) != 1 || volume(parts) != volume(fromFile) {
			t.Fatal("the preview mesh differs from the saved bin")
		}
		return parts
	}
	p := BinParams{GridX: 2, GridY: 1, HeightU: 3, CompartmentsX: 1, CompartmentsY: 1, StackingLip: true}
	plain := volume(render(p, "mit-stapelrand"))
	p.CompartmentsX, p.CompartmentsY = 2, 2
	divided := volume(render(p, "mit-stapelrand"))
	if divided <= plain+500 {
		t.Fatalf("missing compartment walls: one compartment %.1f, four compartments %.1f mm³", plain, divided)
	}
	p.MagnetHoles = true
	withHoles := volume(render(p, "mit-stapelrand"))
	// standard.scad gives each of the eight pockets a 3.25 mm radius and
	// 2.4 mm nominal depth. Chamfers, ribs and the stepped ceiling affect volume.
	nominal := 8 * math.Pi * 3.25 * 3.25 * 2.4
	if removed := divided - withHoles; math.Abs(removed-nominal) > nominal*.2 {
		t.Fatalf("magnet pockets removed %.1f mm³, expected about %.1f mm³", removed, nominal)
	}
	p.StackingLip, p.HeightU = false, 2
	render(p, "ohne-stapelrand")
}

func TestBinCancelledRenderPreservesOutput(t *testing.T) {
	output := filepath.Join(t.TempDir(), "bin.3mf")
	if err := os.WriteFile(output, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := RenderBin(ctx, BinParams{GridX: 1, GridY: 1, HeightU: 3, CompartmentsX: 1, CompartmentsY: 1}, output)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	got, err := os.ReadFile(output)
	if err != nil || string(got) != "original" {
		t.Fatalf("cancelled render changed the original: %q, %v", got, err)
	}
}
