package rebuilt

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"sort"

	"printshelf/internal/mesh"
)

// BodyKey is a conservative matching hint for a confirmation dialog. Sample
// the printable interior below the lip support plus the underside holes. Use
// cross-sections, rather than vertex IDs, since two exports may triangulate a
// coplanar face differently. A solid unresolved upper body yields no hint.
func BodyKey(inst mesh.Instance, r Report) string {
	if r.Grid.Status != Match || r.Height.Status != Match || r.Rim.Status != Match || r.U < 2 {
		return ""
	}
	s := aligned(inst)
	l, ok := detect(s)
	if !ok {
		return ""
	}
	b := l.body()
	// Upper guard geometry changes down to 3.8 mm below the grid plane.
	upper := float64(r.U)*7 - 3.85
	if upper < 7.2 {
		return ""
	}
	zlevels := []float64{.24, 1.37, 3.24, 5.43}
	for i := 0; i < 8; i++ {
		zlevels = append(zlevels, 7.15+(upper-7.15)*(float64(i)+.5)/8)
	}
	h := sha256.New()
	for _, x := range []float64{r.X, r.Y, float64(r.U)} {
		_ = binary.Write(h, binary.LittleEndian, x)
	}
	detail := false
	for _, z := range zlevels {
		level := z
		// bin_render positions compartment cutters 1.2 mm higher when
		// the inner support below the stacking lip is omitted.
		if level > 7 && r.Lip == "ohne-stapelrand" {
			level += 1.2
		}
		edges := s.slice(level)
		// Intersect scanlines at fixed physical positions within the lattice.
		// Limit work for very large inserts. Typical holders use ~1.6 mm pitch.
		height, width := 2*b.hy, 2*b.hx
		ny := min(80, max(3, int(height/1.6)))
		nx := min(120, max(3, int(width/1.6)))
		for row := 0; row < ny; row++ {
			y := b.center.y + height*((float64(row)+.537)/float64(ny)-.5)
			var hits []float64
			for _, e := range edges {
				if (e.a.y > y) != (e.b.y > y) {
					hits = append(hits, e.a.x+(y-e.a.y)*(e.b.x-e.a.x)/(e.b.y-e.a.y))
				}
			}
			sort.Float64s(hits)
			n := 0
			if len(hits)%2 != 0 {
				return ""
			}
			cells := make([]byte, (nx+7)/8)
			for col := 0; col < nx; col++ {
				x := b.center.x + width*((float64(col)+.471)/float64(nx)-.5)
				for n < len(hits) && hits[n] < x {
					n++
				}
				if n%2 != 0 {
					cells[col/8] |= 1 << uint(col%8)
				} else if z > 7 && math.Abs(x-b.center.x) < b.hx && math.Abs(y-b.center.y) < b.hy {
					detail = true
				}
			}
			h.Write(cells)
		}
	}
	if !detail {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
