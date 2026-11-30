package gridflock

import "math"

// Pitch is the Gridfinity grid unit in mm.
const Pitch = 42.0

// Grid describes the whole cells of an assembled baseplate. The origin is the
// south-west corner of the first cell in the assembled plate coordinates.
type Grid struct {
	Columns int     `json:"columns"`
	Rows    int     `json:"rows"`
	OriginX float64 `json:"originX"`
	OriginY float64 `json:"originY"`
	// GridFlock fills a remaining strip of at least half a cell with half
	// cells on the east or north side. Full-size bins cannot use them.
	HalfColumn bool `json:"halfColumn"`
	HalfRow    bool `json:"halfRow"`
}

// Grid mirrors GridFlock's integer-fraction filler with a fraction of 2 and
// its padding alignment.
func (p Params) Grid() Grid {
	axis := func(length, align float64) (int, bool, float64) {
		halves := int(math.Floor(length / Pitch * 2))
		whole, half := halves/2, halves%2 == 1
		used := float64(whole) * Pitch
		if half {
			used += Pitch / 2
		}
		return whole, half, (length - used) * align
	}
	g := Grid{}
	g.Columns, g.HalfColumn, g.OriginX = axis(p.Width, p.AlignX)
	g.Rows, g.HalfRow, g.OriginY = axis(p.Height, p.AlignY)
	return g
}
