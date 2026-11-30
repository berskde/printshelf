package rebuilt

import (
	"math"
	"printshelf/internal/mesh"
	"testing"
)

func TestReferenceExports(t *testing.T) {
	for _, x := range []struct{ file, lip string }{{"true", "mit-stapelrand"}, {"false", "ohne-stapelrand"}} {
		ms, err := mesh.Read("testdata/bin-" + x.file + ".3mf")
		if err != nil {
			t.Fatal(err)
		}
		r := Check(ms)[0]
		if r.Grid.Status != Match || r.Height.Status != Match || r.Rim.Status != Match || r.X != 2 || r.Y != 1 || r.U != 3 || r.Lip != x.lip {
			t.Fatalf("%+v", r)
		}
	}
}
func TestReferenceModifications(t *testing.T) {
	for _, x := range []struct {
		file, grid, rim string
		x, y, pitch     float64
	}{
		{"two-sides", Match, Different, 2, 1, 42},
		{"square-feet", Different, Match, 0, 0, 0},
		{"overhang", Match, Match, 2, 1, 42},
		{"half-grid", Match, Match, 1.5, 1, 21},
		{"quarter-grid", Match, Match, 0.75, 0.25, 10.5},
		{"lite-magnets", Match, Match, 1, 1, 42},
		{"refined", Match, Match, 1, 1, 42},
	} {
		t.Run(x.file, func(t *testing.T) {
			ms, err := mesh.Read("testdata/" + x.file + ".3mf")
			if err != nil {
				t.Fatal(err)
			}
			r := Check(ms)[0]
			if r.Grid.Status != x.grid || r.Rim.Status != x.rim || r.X != x.x || r.Y != x.y || r.Pitch != x.pitch {
				t.Fatalf("%+v", r)
			}
		})
	}
}

func TestNestedPlacementInCentimetres(t *testing.T) {
	ms, err := mesh.Read("testdata/assembly.3mf")
	if err != nil {
		t.Fatal(err)
	}
	rs := Check(ms)
	if len(rs) != 2 {
		t.Fatalf("got %d instances, expected 2", len(rs))
	}
	r := rs[0]
	if r.Grid.Status != Match || r.Height.Status != Match || r.Rim.Status != Match || r.X != 2 || r.Y != 1 || r.U != 3 {
		t.Fatalf("rotated reference: %+v", r)
	}
	if rs[1].Grid.Status != Different || rs[1].HeightMM < 29 || rs[1].HeightMM > 30 {
		t.Fatalf("scaled reference: %+v", rs[1])
	}
	lo, hi := mesh.Bounds(ms[1:])
	// (raw × .1 + [1,2,3]) × 1.2 + [22,33,44], then cm → mm.
	if math.Abs(float64(lo[0])-181.9) > .001 || math.Abs(float64(hi[2])-(476+1.2*24.547928)) > .001 {
		t.Fatalf("placed instance bounds: %v to %v", lo, hi)
	}
}
func TestOppositeLipsHaveCommonBody(t *testing.T) {
	var keys []string
	for _, file := range []string{"bin-true", "bin-false", "assembly", "lite-magnets"} {
		ms, err := mesh.Read("testdata/" + file + ".3mf")
		if err != nil {
			t.Fatal(err)
		}
		key := BodyKey(ms[0], Check(ms[:1])[0])
		keys = append(keys, key)
	}
	if keys[0] == "" || keys[0] != keys[1] || keys[0] != keys[2] || keys[0] == keys[3] {
		t.Fatalf("unexpected body keys: %v", keys)
	}
}
