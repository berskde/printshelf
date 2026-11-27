package gridflock

import (
	"cmp"
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"printshelf/internal/mesh"
)

// Millimetres between nominal segment edges in both 3D views.
const previewGap = 10

// Preview renders the printable segments together with GridFlock's display gap.
func Preview(ctx context.Context, p Params) ([]mesh.Instance, error) {
	p.Name = "Vorschau"
	if err := p.validate(); err != nil {
		return nil, err
	}
	cli, err := cliPath()
	if err != nil {
		return nil, err
	}
	script, err := generatorPath()
	if err != nil {
		return nil, err
	}
	scratch, err := os.MkdirTemp("", "printshelf-preview-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	g := generator{cli: cli, script: script, scratch: scratch, params: p}
	out := filepath.Join(scratch, "preview.3mf")
	if err := g.run(ctx, out, "-D", "_segment_gap="+strconv.Itoa(previewGap)); err != nil {
		return nil, err
	}
	return mesh.Read(out)
}

// SavedPreview applies GridFlock's compute_segment_position_standard layout
// to the saved meshes. Each column centres its own set of staggered rows.
func SavedPreview(ctx context.Context, project Project, files []string) ([]mesh.Instance, error) {
	columns := make(map[float64][]int)
	for i, seg := range project.Segments {
		columns[seg.X] = append(columns[seg.X], i)
	}
	shift := func(index, count int, span float64) float64 {
		return float64(2*index-(count-1))*previewGap/2 - span/2
	}
	offsets := make([][2]float64, len(project.Segments))
	for col, x := range slices.Sorted(maps.Keys(columns)) {
		rows := columns[x]
		slices.SortFunc(rows, func(i, j int) int {
			return cmp.Compare(project.Segments[i].Y, project.Segments[j].Y)
		})
		for row, i := range rows {
			offsets[i] = [2]float64{shift(col, len(columns), project.Params.Width), shift(row, len(rows), project.Params.Height)}
		}
	}
	return readAssembly(ctx, project, files, offsets)
}
