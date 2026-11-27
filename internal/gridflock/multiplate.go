package gridflock

import (
	"context"
	"errors"

	"printshelf/internal/mesh"
)

// WriteMultiPlate places each saved segment on the bed with its segment number.
// Paths are resolved by the collection loader and correspond to manifest order.
func WriteMultiPlate(ctx context.Context, p Project, segmentFiles []string, output string) error {
	if len(segmentFiles) != len(p.Segments) {
		return errors.New("Die Segmentdateien passen nicht zur Grundplatte")
	}
	files := make([]string, len(segmentFiles))
	for i, s := range p.Segments {
		if s.Number < 1 || s.Number > len(files) || files[s.Number-1] != "" || segmentFiles[i] == "" {
			return errors.New("Die Segmentnummern müssen eindeutig und fortlaufend sein")
		}
		files[s.Number-1] = segmentFiles[i]
	}
	return mesh.WriteOrcaPlates(ctx, files, p.Params.BedWidth, p.Params.BedHeight, output)
}
