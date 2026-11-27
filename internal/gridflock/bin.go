package gridflock

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"

	"printshelf/internal/mesh"
)

type BinParams struct {
	GridX         int  `json:"gridX"`
	GridY         int  `json:"gridY"`
	HeightU       int  `json:"heightU"`
	CompartmentsX int  `json:"compartmentsX"`
	CompartmentsY int  `json:"compartmentsY"`
	StackingLip   bool `json:"stackingLip"`
	MagnetHoles   bool `json:"magnetHoles"`
}

func (p BinParams) Validate() error {
	if p.GridX < 1 || p.GridY < 1 || p.GridX > 12 || p.GridY > 12 {
		return fmt.Errorf("das Rastermaß muss je Richtung zwischen 1 und 12 liegen")
	}
	// The first U contains the feet and floor. A bin needs room above them.
	if p.HeightU < 2 || p.HeightU > 64 {
		return fmt.Errorf("die Behälterhöhe muss zwischen 2 und 64 U liegen")
	}
	// At least a quarter of a grid cell per compartment leaves room for the
	// upstream wall and interior fillets. Limit the total work in each axis.
	maxX, maxY := min(12, p.GridX*4), min(12, p.GridY*4)
	if p.CompartmentsX < 1 || p.CompartmentsX > maxX || p.CompartmentsY < 1 || p.CompartmentsY > maxY {
		return fmt.Errorf("bei diesem Raster sind 1 bis %d Fächer in X und 1 bis %d Fächer in Y möglich", maxX, maxY)
	}
	return nil
}

// RenderBin writes a printable Rebuilt bin and returns the reopened geometry.
// The caller owns output. Publication happens only after the geometry checks.
func RenderBin(ctx context.Context, p BinParams, output string) ([]mesh.Instance, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	script, err := templatePath(filepath.Join("gridfinity-rebuilt-openscad", "gridfinity-rebuilt-bins.scad"))
	if err != nil {
		return nil, err
	}
	cli, err := cliPath()
	if err != nil {
		return nil, err
	}
	output, err = filepath.Abs(output)
	if err != nil {
		return nil, err
	}
	scratch, err := os.MkdirTemp(filepath.Dir(output), ".printshelf-bin-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	raw := filepath.Join(scratch, "render.3mf")
	err = runOpenSCAD(ctx, cli, script, raw,
		"-D", "gridx="+strconv.Itoa(p.GridX), "-D", "gridy="+strconv.Itoa(p.GridY),
		"-D", "gridz="+strconv.Itoa(p.HeightU),
		"-D", "divx="+strconv.Itoa(p.CompartmentsX), "-D", "divy="+strconv.Itoa(p.CompartmentsY),
		"-D", "include_lip="+strconv.FormatBool(p.StackingLip),
		"-D", "refined_holes=false", "-D", "magnet_holes="+strconv.FormatBool(p.MagnetHoles),
		"-D", "style_tab=5", "-D", "scoop=0",
	)
	if err != nil {
		return nil, err
	}
	parts, err := mesh.Read(raw)
	if err != nil {
		return nil, err
	}
	if len(parts) != 1 {
		return nil, fmt.Errorf("Gridfinity Rebuilt hat %d Modellkörper exportiert, erwartet wurde ein Behälter", len(parts))
	}
	checked := filepath.Join(scratch, "bin.3mf")
	if err = mesh.Write3MF(parts[0], checked); err != nil {
		return nil, err
	}
	parts, err = mesh.Read(checked)
	if err != nil {
		return nil, err
	}
	lo, hi := mesh.Bounds(parts)
	height := float64(7 * p.HeightU)
	if p.StackingLip {
		height += 3.548 // rounded Rebuilt 2.0.0 lip
	}
	// Grid pitch is 42 mm, with 0.5 mm clearance between adjacent bins.
	// Use the same millimetre tolerance as the collection's Rebuilt inspection.
	if len(parts) != 1 || math.Abs(float64(lo[2])) > .12 ||
		math.Abs(float64(hi[0]-lo[0])-(42*float64(p.GridX)-.5)) > .12 ||
		math.Abs(float64(hi[1]-lo[1])-(42*float64(p.GridY)-.5)) > .12 ||
		math.Abs(float64(hi[2]-lo[2])-height) > .12 {
		return nil, fmt.Errorf("die exportierten Maße %.2f × %.2f × %.2f mm passen nicht zum Entwurf", hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.Rename(checked, output); err != nil {
		return nil, err
	}
	return parts, nil
}
