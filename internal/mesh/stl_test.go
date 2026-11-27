package mesh

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func tetraSTL(t *testing.T, binaryFile bool) []byte {
	t.Helper()
	vertices := [][3]float32{{0, 0, 0}, {2, 0, 0}, {0, 1, 0}, {0, 0, 3}}
	faces := [][3]int{{0, 2, 1}, {0, 1, 3}, {0, 3, 2}, {1, 2, 3}}
	var out bytes.Buffer
	if binaryFile {
		header := [80]byte{}
		copy(header[:], "solid binary – sample")
		out.Write(header[:])
		binary.Write(&out, binary.LittleEndian, uint32(len(faces)))
	} else {
		fmt.Fprintln(&out, "solid model")
	}
	for _, f := range faces {
		if binaryFile {
			binary.Write(&out, binary.LittleEndian, [3]float32{})
			for _, idx := range f {
				binary.Write(&out, binary.LittleEndian, vertices[idx])
			}
			binary.Write(&out, binary.LittleEndian, uint16(0))
		} else {
			fmt.Fprintln(&out, "facet normal 0 0 0\nouter loop")
			for _, idx := range f {
				v := vertices[idx]
				fmt.Fprintf(&out, "vertex %g %g %g\n", v[0], v[1], v[2])
			}
			fmt.Fprintln(&out, "endloop\nendfacet")
		}
	}
	if !binaryFile {
		fmt.Fprintln(&out, "endsolid model")
	}
	return out.Bytes()
}
func TestConvertSTL(t *testing.T) {
	for _, binaryFile := range []bool{true, false} {
		for _, tc := range []struct {
			unit  string
			scale float32
		}{{"mm", 1}, {"cm", 10}, {"in", 25.4}} {
			t.Run(fmt.Sprintf("%v-%s", binaryFile, tc.unit), func(t *testing.T) {
				dir := t.TempDir()
				src := filepath.Join(dir, "Holder Ø8 mm.stl")
				dst := filepath.Join(dir, "Sample №2.tmp")
				data := tetraSTL(t, binaryFile)
				if err := os.WriteFile(src, data, 0600); err != nil {
					t.Fatal(err)
				}
				if err := ConvertSTL(src, dst, tc.unit); err != nil {
					t.Fatal(err)
				}
				got, err := Read(dst)
				if err != nil {
					t.Fatal(err)
				}
				lo, hi := Bounds(got)
				expected := [3]float32{2 * tc.scale, tc.scale, 3 * tc.scale}
				for j, v := range expected {
					if math.Abs(float64(hi[j]-v)) > 1e-5 {
						t.Fatalf("dimension %g, expected %g", hi[j], v)
					}
				}
				if lo != [3]float32{} || len(got) != 1 || len(got[0].Triangles) != 4 {
					t.Fatalf("unexpected mesh with bounds %v to %v", lo, hi)
				}
				after, err := os.ReadFile(src)
				if err != nil || !bytes.Equal(after, data) {
					t.Fatal("conversion modified the source STL")
				}
			})
		}
	}
}
func TestDamagedSTL(t *testing.T) {
	for _, binaryFile := range []bool{true, false} {
		raw := tetraSTL(t, binaryFile)
		dir := t.TempDir()
		src := filepath.Join(dir, "partial.stl")
		dst := filepath.Join(dir, "candidate.3mf")
		if err := os.WriteFile(src, raw[:len(raw)-8], 0600); err != nil {
			t.Fatal(err)
		}
		if err := ConvertSTL(src, dst, "mm"); err == nil {
			t.Fatal("accepted an incomplete STL")
		}
		if _, err := os.Stat(dst); !os.IsNotExist(err) {
			t.Fatal("wrote an invalid model")
		}
	}
}

func TestOpenShellRejected(t *testing.T) {
	data := tetraSTL(t, true)
	binary.LittleEndian.PutUint32(data[80:], 3)
	dir := t.TempDir()
	src := filepath.Join(dir, "open.stl")
	if err := os.WriteFile(src, data[:84+3*50], 0600); err != nil {
		t.Fatal(err)
	}
	if err := ConvertSTL(src, filepath.Join(dir, "candidate.3mf"), "mm"); err == nil {
		t.Fatal("accepted an open shell as a printable model")
	}
}
