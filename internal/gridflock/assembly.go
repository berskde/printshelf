package gridflock

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"

	"printshelf/internal/mesh"
)

// Assembly places the print-ready meshes in the coordinate system of the
// drawer. segmentFiles is resolved against the saved manifest by the caller.
func Assembly(ctx context.Context, project Project, segmentFiles []string) ([]mesh.Instance, error) {
	return readAssembly(ctx, project, segmentFiles, nil)
}

func readAssembly(ctx context.Context, project Project, segmentFiles []string, displayOffsets [][2]float64) ([]mesh.Instance, error) {
	if len(project.Segments) == 0 || len(segmentFiles) != len(project.Segments) {
		return nil, errors.New("Die Segmentliste der Grundplatte ist unvollständig")
	}
	parts := make([]mesh.Instance, 0, len(segmentFiles))
	triangles := 0
	for i, seg := range project.Segments {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		instances, err := mesh.Read(segmentFiles[i])
		if err != nil {
			return nil, fmt.Errorf("Segment %d: %w", seg.Number, err)
		}
		offset := seg.AssemblyOffset
		if offset == nil {
			x, okX := nominalEdge(instances, 0, seg.Width)
			y, okY := nominalEdge(instances, 1, seg.Height)
			if !okX || !okY {
				return nil, fmt.Errorf("Die Lage von Segment %d lässt sich aus seinen Seitenflächen nicht bestimmen", seg.Number)
			}
			offset = &[2]float64{seg.X - x, seg.Y - y}
		}
		placement := *offset
		if displayOffsets != nil {
			placement[0] += displayOffsets[i][0]
			placement[1] += displayOffsets[i][1]
		}
		for _, part := range instances {
			triangles += len(part.Triangles)
			if triangles > 16_000_000 {
				return nil, errors.New("Die Grundplatte überschreitet die Speichergrenze der 3D-Ansicht")
			}
			for j := range part.Vertices {
				part.Vertices[j][0] += float32(placement[0])
				part.Vertices[j][1] += float32(placement[1])
			}
			parts = append(parts, part)
		}
	}
	return parts, nil
}

// Older manifests store the nominal rectangle but omit its offset on the
// print bed. GridFlock cuts the perimeter from axis-aligned vertical planes.
// Locate the largest opposing faces at the recorded spacing; the outermost
// vertices can belong to puzzle teeth extending past either edge.
func nominalEdge(parts []mesh.Instance, axis int, span float64) (float64, bool) {
	walls := make(map[float64]float64)
	other := 1 - axis
	for _, part := range parts {
		for _, face := range part.Triangles {
			a, b, c := part.Vertices[face[0]], part.Vertices[face[1]], part.Vertices[face[2]]
			if a[axis] == b[axis] && a[axis] == c[axis] {
				twiceArea := float64(b[other]-a[other])*float64(c[2]-a[2]) - float64(c[other]-a[other])*float64(b[2]-a[2])
				walls[float64(a[axis])] += math.Abs(twiceArea)
			}
		}
	}
	coords := make([]float64, 0, len(walls))
	for x := range walls {
		coords = append(coords, x)
	}
	sort.Float64s(coords)
	// Account for float32 geometry and the six significant digits in GridFlock's layout echo.
	tolerance := max(.001, span*1e-5)
	var edge, best float64
	for _, x := range coords {
		for i := sort.SearchFloat64s(coords, x+span-tolerance); i < len(coords) && coords[i] <= x+span+tolerance; i++ {
			weight := min(walls[x], walls[coords[i]])
			if weight > best {
				edge, best = x, weight
			}
		}
	}
	return edge, best > 0
}
