// Package rebuilt compares horizontal mesh sections to the profiles in
// Gridfinity Rebuilt 2.0.0, in the object's physically scaled coordinate frame.
package rebuilt

import (
	"math"
	"printshelf/internal/mesh"
)

type point struct{ x, y float64 }
type line struct{ a, b point }
type box struct{ x0, y0, x1, y1 float64 }

func (b box) center() point  { return point{(b.x0 + b.x1) / 2, (b.y0 + b.y1) / 2} }
func (b box) width() float64 { return b.x1 - b.x0 }
func (b box) depth() float64 { return b.y1 - b.y0 }

type surface struct {
	v      [][3]float64
	f      [][3]uint32
	height float64
}

func normalize(v [3]float64) [3]float64 {
	n := math.Sqrt(dot(v, v))
	if n != 0 {
		for i := range v {
			v[i] /= n
		}
	}
	return v
}
func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func aligned(inst mesh.Instance) surface {
	s := surface{v: make([][3]float64, len(inst.Vertices)), f: inst.Triangles}
	axes := inst.Axes
	if dot(axes[0], axes[0]) == 0 {
		axes = [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	}
	x := normalize(axes[0])
	z := normalize(cross(x, axes[1]))
	if dot(z, axes[2]) < 0 {
		for i := range z {
			z[i] *= -1
		}
	}
	y := cross(z, x)
	low, high := math.Inf(1), math.Inf(-1)
	for i, v := range inst.Vertices {
		p := [3]float64{float64(v[0]), float64(v[1]), float64(v[2])}
		s.v[i] = [3]float64{dot(p, x), dot(p, y), dot(p, z)}
		low = min(low, s.v[i][2])
		high = max(high, s.v[i][2])
	}
	s.height = high - low
	for i := range s.v {
		s.v[i][2] -= low
	}
	// STL may already contain an in-plane rotation baked into the vertices.
	// The longest straight portion of a low foot section gives its grid axis.
	longest, angle := 0., 0.
	for _, e := range s.slice(.413) {
		dx, dy := e.b.x-e.a.x, e.b.y-e.a.y
		if l := dx*dx + dy*dy; l > longest {
			longest, angle = l, math.Atan2(dy, dx)
		}
	}
	angle = math.Remainder(angle, math.Pi/2)
	c, sn := math.Cos(angle), math.Sin(angle)
	for i, v := range s.v {
		s.v[i][0], s.v[i][1] = v[0]*c+v[1]*sn, -v[0]*sn+v[1]*c
	}
	return s
}
func (s surface) slice(z float64) []line {
	var result []line
	for _, t := range s.f {
		pts := [2]point{}
		n := 0
		for k, idx := range t {
			a, b := s.v[idx], s.v[t[(k+1)%3]]
			if (a[2] < z) == (b[2] < z) {
				continue
			}
			d := (z - a[2]) / (b[2] - a[2])
			pts[n] = point{a[0] + d*(b[0]-a[0]), a[1] + d*(b[1]-a[1])}
			n++
		}
		if n == 2 && pts[0] != pts[1] {
			result = append(result, line{pts[0], pts[1]})
		}
	}
	return result
}

type contour struct {
	box
	edges  []line
	closed bool
}
type key [2]int64

func node(p point) key { return key{int64(math.Round(p.x * 1e4)), int64(math.Round(p.y * 1e4))} }

// Welding is only used to trace connectivity. Distances use unrounded points.
func contours(edges []line) []contour {
	adjacent := map[key][]int{}
	for i, e := range edges {
		for _, p := range []point{e.a, e.b} {
			k := node(p)
			adjacent[k] = append(adjacent[k], i)
		}
	}
	visited := make([]bool, len(edges))
	var result []contour
	for i, l := range edges {
		if visited[i] {
			continue
		}
		c := contour{closed: true, box: box{l.a.x, l.a.y, l.a.x, l.a.y}}
		queue := []int{i}
		visited[i] = true
		for len(queue) > 0 {
			j := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			e := edges[j]
			c.edges = append(c.edges, e)
			for _, p := range []point{e.a, e.b} {
				c.x0 = min(c.x0, p.x)
				c.x1 = max(c.x1, p.x)
				c.y0 = min(c.y0, p.y)
				c.y1 = max(c.y1, p.y)
				joins := adjacent[node(p)]
				if len(joins)%2 != 0 {
					c.closed = false
				}
				for _, k := range joins {
					if !visited[k] {
						visited[k] = true
						queue = append(queue, k)
					}
				}
			}
		}
		result = append(result, c)
	}
	return result
}

// ring is the boundary of a rectangle swept by a disk of radius r.
type ring struct {
	center    point
	hx, hy, r float64
}

func (r ring) distance(p point) float64 {
	dx := math.Abs(p.x-r.center.x) - r.hx
	dy := math.Abs(p.y-r.center.y) - r.hy
	return math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - r.r
}

type mismatch struct {
	delta float64
	at    point
}

func (m *mismatch) note(d float64, at point) {
	if math.Abs(d) > math.Abs(m.delta) {
		m.delta, m.at = d, at
	}
}

// Extrema ensure an inner hole or an isolated arc cannot pass as an entire
// perimeter. Edge distances include the closest approach to each corner's
// centre, which measures the sagitta of polygonal corner approximations.
func (c contour) encloses(p point) bool {
	if !c.closed {
		return false
	}
	inside := false
	for _, e := range c.edges {
		if (e.a.y > p.y) != (e.b.y > p.y) && p.x < e.a.x+(p.y-e.a.y)*(e.b.x-e.a.x)/(e.b.y-e.a.y) {
			inside = !inside
		}
	}
	return inside
}

func (r ring) compare(c contour) mismatch { return r.compareProfile(c, r.distance) }
func (r ring) compareProfile(c contour, distance func(point) float64) mismatch {
	var m mismatch
	for _, axis := range [][2]float64{{c.x0, r.center.x - r.hx - r.r}, {c.x1, r.center.x + r.hx + r.r}, {c.y0, r.center.y - r.hy - r.r}, {c.y1, r.center.y + r.hy + r.r}} {
		m.note(axis[0]-axis[1], c.center())
	}
	for _, e := range c.edges {
		m.note(distance(e.a), e.a)
		m.note(distance(e.b), e.b)
		dx, dy := e.b.x-e.a.x, e.b.y-e.a.y
		len2 := dx*dx + dy*dy
		if len2 == 0 {
			continue
		}
		for _, sx := range []float64{-1, 1} {
			for _, sy := range []float64{-1, 1} {
				cx, cy := r.center.x+sx*r.hx, r.center.y+sy*r.hy
				u := max(0., min(1., ((cx-e.a.x)*dx+(cy-e.a.y)*dy)/len2))
				p := point{e.a.x + u*dx, e.a.y + u*dy}
				m.note(distance(p), p)
			}
		}
	}
	return m
}
func (r ring) best(cs []contour) (mismatch, bool) {
	var best mismatch
	ok := false
	for _, c := range cs {
		if !c.encloses(r.center) {
			continue
		}
		m := r.compare(c)
		if !ok || math.Abs(m.delta) < math.Abs(best.delta) {
			best = m
			ok = true
		}
	}
	return best, ok
}
