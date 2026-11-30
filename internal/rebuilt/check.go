package rebuilt

import (
	"fmt"
	"math"
	"sort"

	"printshelf/internal/mesh"
)

const (
	Match     = "entspricht der Referenz"
	Different = "Abweichung"
	Unknown   = "nicht eindeutig prüfbar"
	tol       = .12 // mm, see REFERENCE.md
	capHeight = 3.548
)

type Finding struct {
	Status string `json:"status"`
	Detail string `json:"detail"`
}
type Report struct {
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	// Pitch is the distance between matching feet in mm: 42, 21 or 10.5.
	Pitch    float64 `json:"pitch,omitempty"`
	U        int     `json:"u"`
	Lip      string  `json:"lip"`
	HeightMM float64 `json:"heightMM"`
	Grid     Finding `json:"grid"`
	Height   Finding `json:"height"`
	Rim      Finding `json:"rim"`
}

func Check(instances []mesh.Instance) []Report {
	reports := make([]Report, 0, len(instances))
	for _, m := range instances {
		reports = append(reports, inspect(m))
	}
	return reports
}

type layout struct {
	origin point // centre of the first foot
	nx, ny int
	pitch  float64
}

func (l layout) body() ring {
	return ring{point{l.origin.x + float64(l.nx-1)*l.pitch/2, l.origin.y + float64(l.ny-1)*l.pitch/2}, float64(l.nx)*l.pitch/2 - 4, float64(l.ny)*l.pitch/2 - 4, 3.75}
}
func footRadius(z float64) float64 { return .8 + min(z, .8) + max(z-2.6, 0) }
func detect(s surface) (layout, bool) {
	const z = .413
	cs := contours(s.slice(z))
	if len(cs) == 0 {
		return layout{}, false
	}
	b := cs[0].box
	widest := 0.
	for _, c := range cs {
		b.x0 = min(b.x0, c.x0)
		b.y0 = min(b.y0, c.y0)
		b.x1 = max(b.x1, c.x1)
		b.y1 = max(b.y1, c.y1)
		widest = max(widest, c.width(), c.depth())
	}
	// Rebuilt divides the 42 mm grid for half- and quarter-grid feet and
	// keeps the base profile and the 0.5 mm gap between the feet.
	pitch := 42.
	for _, p := range []float64{21, 10.5} {
		if math.Abs(widest-(p-8+2*footRadius(z))) < .8 {
			pitch = p
		}
	}
	half := pitch/2 - 4 + footRadius(z)
	nx := max(1, int(math.Round((b.width()-2*half)/pitch))+1)
	ny := max(1, int(math.Round((b.depth()-2*half)/pitch))+1)
	if nx > 256 || ny > 256 || nx*ny > 4096 {
		return layout{}, false
	}
	return layout{point{b.center().x - float64(nx-1)*pitch/2, b.center().y - float64(ny-1)*pitch/2}, nx, ny, pitch}, true
}
func (l layout) feet(s surface) Finding {
	for _, z := range []float64{.04, .39, .42, .77, .84, 1.65, 2.55, 2.65, 3.55, 4.7} {
		cs := contours(s.slice(z))
		local := make(map[[2]int][]contour)
		for _, c := range cs {
			center := c.center()
			ix := int(math.Round((center.x - l.origin.x) / l.pitch))
			iy := int(math.Round((center.y - l.origin.y) / l.pitch))
			local[[2]int{ix, iy}] = append(local[[2]int{ix, iy}], c)
		}
		for y := 0; y < l.ny; y++ {
			for x := 0; x < l.nx; x++ {
				expected := ring{point{l.origin.x + float64(x)*l.pitch, l.origin.y + float64(y)*l.pitch}, l.pitch/2 - 4, l.pitch/2 - 4, footRadius(z)}
				cell := local[[2]int{x, y}]
				m, ok := expected.best(cell)
				if ok && math.Abs(m.delta) > tol && z > .4 && z < 2.3 {
					m = expected.refined(cell, l.pitch, m)
				}
				if !ok {
					return Finding{Different, fmt.Sprintf("Fuß %d × %d bei Z %.2f mm fehlt. Sollabstand %.1f mm.", x+1, y+1, z, l.pitch)}
				}
				if math.Abs(m.delta) > tol {
					return Finding{Different, fmt.Sprintf("Fuß %d × %d, Z %.2f mm, XY (%.2f, %.2f) mm. Soll Profilversatz 0, Ist %+.2f mm, Toleranz ±%.2f mm.", x+1, y+1, z, m.at.x, m.at.y, m.delta, tol)}
				}
			}
		}
	}
	return Finding{Match, fmt.Sprintf("%d × %d Füße im %g-mm-Raster, beide Fasen, Steg und Eckradien geprüft (±%.2f mm).", l.nx, l.ny, l.pitch, tol)}
}

func inspect(inst mesh.Instance) Report {
	blank := Finding{Unknown, "Keine messbare Referenzkontur."}
	r := Report{Name: inst.Name, Grid: blank, Height: blank, Rim: blank}
	if len(inst.Vertices) == 0 || len(inst.Triangles) == 0 {
		return r
	}
	s := aligned(inst)
	r.HeightMM = s.height
	l, ok := detect(s)
	if !ok {
		return r
	}
	r.Grid = l.feet(s)
	if r.Grid.Status == Match {
		r.X, r.Y = float64(l.nx)*l.pitch/42, float64(l.ny)*l.pitch/42
		r.Pitch = l.pitch
	}
	body := l.body()
	top, ok := perimeterHeight(s, body)
	if !ok {
		return r
	}
	// A complete Rebuilt lip crosses two broken slopes at the inner wall.
	// Find its signature at the observed height independently of the 7 mm grid.
	lipBase := top - capHeight
	samples := contours(s.slice(lipBase + 1.3))
	inner := body
	inner.r -= 1.9
	m, found := inner.best(samples)
	lipCandidate := found && math.Abs(m.delta) <= tol
	// A partial lip cannot produce a closed reference section. Also inspect
	// individual edges to recognise its surviving sides.
	if !lipCandidate {
		for _, c := range samples {
			for _, e := range c.edges {
				mid := point{(e.a.x + e.b.x) / 2, (e.a.y + e.b.y) / 2}
				if math.Abs(inner.distance(e.a)) < tol && math.Abs(inner.distance(e.b)) < tol && math.Abs(inner.distance(mid)) < tol && math.Hypot(e.a.x-e.b.x, e.a.y-e.b.y) > 3 {
					lipCandidate = true
					break
				}
			}
		}
	}
	nominal := top
	if lipCandidate {
		nominal = lipBase
		r.Rim = checkRim(s, body, nominal)
		if r.Rim.Status == Match {
			r.Lip = "mit-stapelrand"
		}
	}
	if !lipCandidate {
		r.Rim = checkFlat(s, body, top)
		if r.Rim.Status == Match {
			// A badly formed lip can terminate at the expected rounded-lip
			// height while lacking its section below. Do not call it lipless.
			if math.Abs(lipBase-math.Round(lipBase/7)*7) <= tol {
				r.Rim = Finding{Different, "Am erwarteten Stapelrand fehlt der innere Profilverlauf."}
				nominal = lipBase
			} else {
				r.Lip = "ohne-stapelrand"
			}
		}
	}
	u := int(math.Round(nominal / 7))
	if u > 0 && math.Abs(nominal-float64(u)*7) <= tol {
		r.U = u
		r.Height = Finding{Match, fmt.Sprintf("%d U · Rasterhöhe %.2f mm · Gesamthöhe %.2f mm.", u, nominal, s.height)}
	} else {
		r.Height = Finding{Different, fmt.Sprintf("Am Umfang: Soll %.2f mm (%d U), Ist %.2f mm Rasterhöhe. Toleranz ±%.2f mm, Gesamthöhe %.2f mm.", float64(u)*7, u, nominal, tol, s.height)}
	}
	return r
}
func perimeterHeight(s surface, b ring) (float64, bool) {
	var highs [4]float64
	var seen [4]bool
	for _, v := range s.v {
		d := b.distance(point{v[0], v[1]})
		if d < -1 || d > tol {
			continue
		}
		i := 0
		if v[0] > b.center.x {
			i++
		}
		if v[1] > b.center.y {
			i += 2
		}
		seen[i] = true
		highs[i] = max(highs[i], v[2])
	}
	for _, ok := range seen {
		if !ok {
			return 0, false
		}
	}
	sort.Float64s(highs[:])
	// Keep a lip that survives on two sides; ignore one tall local protrusion.
	return highs[2], highs[2] >= 6.8
}
func checkFlat(s surface, b ring, top float64) Finding {
	m, ok := b.best(contours(s.slice(top - .08)))
	if !ok || math.Abs(m.delta) > tol {
		return Finding{Unknown, "Oberkante endet nicht in einer durchgehenden Randkontur."}
	}
	for _, c := range contours(s.slice(top + .08)) {
		for _, e := range c.edges {
			if math.Abs(b.distance(e.a)) < tol && math.Abs(b.distance(e.b)) < tol {
				return Finding{Unknown, "Zusätzliche Geometrie durchschneidet die Oberkante."}
			}
		}
	}
	return Finding{Match, fmt.Sprintf("Umlaufende randlose Oberkante bei %.2f mm.", top)}
}

func checkRim(s surface, body ring, base float64) Finding {
	// Height above the nominal grid plane and radial inset from the outside
	// for the inner / outer loops. Crown values are taken from the reference
	// export (0.6 mm fillet). In the straight portions slopes are analytical.
	profile := [][3]float64{{.08, 2.52, .036}, {.64, 1.96, .039}, {.78, 1.9, .04}, {1.6, 1.9, .043}, {2.46, 1.9, .046}, {2.57, 1.83, .047}, {2.95, 1.45, .049}, {3.15, 1.25, .05}, {3.31, 1.09, .138}, {3.44, .926, .281}, {3.5, .837, .371}}
	for _, p := range profile {
		cs := contours(s.slice(base + p[0]))
		for _, side := range []struct {
			name   string
			offset float64
		}{{"Innenkante", p[1]}, {"Außenkante", p[2]}} {
			r := body
			r.r -= side.offset
			m, ok := r.best(cs)
			if !ok {
				return Finding{Different, fmt.Sprintf("Rand, Z %.2f mm: %s fehlt (Soll EIN umlaufendes Profil).", base+p[0], side.name)}
			}
			if math.Abs(m.delta) > tol {
				return Finding{Different, fmt.Sprintf("Rand, %s bei XY (%.2f, %.2f), Z %.2f mm: Soll Profilversatz 0, Ist %+.2f mm, Toleranz ±%.2f mm.", side.name, m.at.x, m.at.y, base+p[0], m.delta, tol)}
			}
		}
	}
	return Finding{Match, fmt.Sprintf("Umlaufender Stapelrand, Höhe %.2f mm über Rasterhöhe, Innen- und Außenprofil an Seiten und Ecken geprüft.", capHeight)}
}
