package rebuilt

import "math"

var directions = [4]point{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}

func segmentDistance(p point, e line) float64 {
	dx, dy := e.b.x-e.a.x, e.b.y-e.a.y
	d := dx*dx + dy*dy
	if d == 0 {
		return math.Hypot(p.x-e.a.x, p.y-e.a.y)
	}
	t := max(0., min(1., ((p.x-e.a.x)*dx+(p.y-e.a.y)*dy)/d))
	return math.Hypot(p.x-e.a.x-t*dx, p.y-e.a.y-t*dy)
}

// A Rebuilt Refined foot admits a 5.86 mm wide side-loading channel and
// an adjoining 2.5 mm ejector slot in the Z range 0.4 ... 2.3 mm.
// only_corners can leave some quadrants closed on a multi-foot insert.
func (r ring) refined(cs []contour, pitch float64, best mismatch) mismatch {
	sep := pitch/2 - 8
	for _, c := range cs {
		if !c.encloses(r.center) {
			continue
		}
		for _, hand := range []float64{1, -1} {
			var open []point
			for _, d := range directions {
				mid := point{r.center.x + d.x*(r.hx+r.r) - d.y*sep*hand, r.center.y + d.y*(r.hy+r.r) + d.x*sep*hand}
				closed := false
				for _, e := range c.edges {
					if segmentDistance(mid, e) <= tol {
						closed = true
						break
					}
				}
				if !closed {
					open = append(open, d)
				}
			}
			if len(open) == 0 {
				continue
			}
			profile := func(p point) float64 {
				result := r.distance(p)
				x, y := p.x-r.center.x, p.y-r.center.y
				for _, d := range open {
					u, v := x*d.x+y*d.y-sep, -x*d.y+y*d.x-hand*sep
					magnet := math.Hypot(min(u, 0.), v) - 2.93
					ejector := math.Hypot(u-min(-2.53, max(-6.93, u)), v) - 1.25
					result = max(result, -min(magnet, ejector))
				}
				return result
			}
			m := r.compareProfile(c, profile)
			if math.Abs(m.delta) < math.Abs(best.delta) {
				best = m
			}
		}
	}
	return best
}
