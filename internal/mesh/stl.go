package mesh

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	mf "github.com/3MFConsortium/lib3mf.go/v2"
)

type stlBuilder struct {
	Instance
	scale   float64
	indices map[[3]float32]uint32
}

func (b *stlBuilder) triangle(points [3][3]float32) error {
	if len(b.Triangles) >= 16000000 {
		return errors.New("STL überschreitet die Speichergrenze")
	}
	var face [3]uint32
	for i, p := range points {
		for j, v := range p {
			p[j] = float32(float64(v) * b.scale)
			if !finite(p[j]) {
				return errors.New("ungültige STL-Koordinate")
			}
		}
		idx, ok := b.indices[p]
		if !ok {
			idx = uint32(len(b.Vertices))
			b.indices[p] = idx
			b.Vertices = append(b.Vertices, p)
		}
		face[i] = idx
	}
	if face[0] == face[1] || face[1] == face[2] || face[0] == face[2] {
		return nil
	}
	b.Triangles = append(b.Triangles, face)
	return nil
}

func readSTL(path string, scale float64) (Instance, error) {
	b := stlBuilder{scale: scale, indices: map[[3]float32]uint32{}}
	b.Name = filepath.Base(path)
	f, err := os.Open(path)
	if err != nil {
		return Instance{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Instance{}, err
	}
	var header [84]byte
	_, headErr := io.ReadFull(f, header[:])
	count := binary.LittleEndian.Uint32(header[80:])
	if headErr == nil && int64(count)*50+84 == info.Size() {
		r := bufio.NewReaderSize(f, 128*1024)
		var buf [50]byte
		for i := uint32(0); i < count; i++ {
			if _, err = io.ReadFull(r, buf[:]); err != nil {
				return Instance{}, err
			}
			var p [3][3]float32
			for j := 0; j < 9; j++ {
				p[j/3][j%3] = math.Float32frombits(binary.LittleEndian.Uint32(buf[12+4*j:]))
			}
			if err = b.triangle(p); err != nil {
				return Instance{}, err
			}
		}
	} else {
		if _, err = f.Seek(0, io.SeekStart); err != nil {
			return Instance{}, err
		}
		if err = b.readText(f); err != nil {
			return Instance{}, err
		}
	}
	if len(b.Triangles) == 0 {
		return Instance{}, errors.New("STL enthält keine Dreiecke")
	}
	return b.Instance, nil
}

func (b *stlBuilder) readText(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	const (
		outside = iota
		solid
		facet
		loop
		afterLoop
	)
	state := outside
	var vertices [3][3]float32
	var n int
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 {
			continue
		}
		switch {
		case state == outside && fields[0] == "solid":
			state = solid
		case state == solid && fields[0] == "endsolid":
			state = outside
		case state == solid && len(fields) == 5 && fields[0] == "facet" && fields[1] == "normal":
			state = facet
		case state == facet && len(fields) == 2 && fields[0] == "outer" && fields[1] == "loop":
			state, n = loop, 0
		case state == loop && fields[0] == "vertex" && len(fields) == 4 && n < 3:
			for j, field := range fields[1:] {
				v, err := strconv.ParseFloat(field, 32)
				if err != nil {
					return err
				}
				vertices[n][j] = float32(v)
			}
			n++
		case state == loop && fields[0] == "endloop" && n == 3:
			state = afterLoop
		case state == afterLoop && fields[0] == "endfacet":
			if err := b.triangle(vertices); err != nil {
				return err
			}
			state = solid
		default:
			return errors.New("unvollständige oder ungültige STL")
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if state != outside {
		return errors.New("unvollständige STL")
	}
	return nil
}

// ConvertSTL writes to a caller-owned staging file, reopens the 3MF and
// verifies every coordinate and triangle before returning success.
func ConvertSTL(src, dst, unit string) error {
	factor, ok := map[string]float64{"mm": 1, "cm": 10, "in": 25.4, "inch": 25.4, "m": 1000}[unit]
	if !ok {
		return fmt.Errorf("unbekannte STL-Einheit %q", unit)
	}
	inst, err := readSTL(src, factor)
	if err != nil {
		return err
	}
	if err = Write3MF(inst, dst); err != nil {
		return err
	}
	actual, err := read3MF(dst)
	if err != nil {
		return err
	}
	if len(actual) != 1 || len(actual[0].Vertices) != len(inst.Vertices) || len(actual[0].Triangles) != len(inst.Triangles) {
		return errors.New("3MF-Prüfung: abweichende Netzgröße")
	}
	for i, face := range inst.Triangles {
		if actual[0].Triangles[i] != face {
			return errors.New("3MF-Prüfung: abweichende Topologie")
		}
	}
	for i, p := range inst.Vertices {
		for j, v := range p {
			// The SDK stores vertices as float32. Permit one adjacent
			// representable value on either side of the original coordinate.
			got := actual[0].Vertices[i][j]
			if math.Abs(float64(got-v)) > 1e-6 && (got < math.Nextafter32(v, float32(math.Inf(-1))) || got > math.Nextafter32(v, float32(math.Inf(1)))) {
				return errors.New("3MF-Prüfung: abweichende Maße")
			}
		}
	}
	return nil
}

// Write3MF creates a model 3MF for a validated, indexed mesh in millimetres.
func Write3MF(inst Instance, dst string) error {
	w, err := sdk()
	if err != nil {
		return err
	}
	model, err := w.CreateModel()
	if err != nil {
		return err
	}
	defer model.Release()
	m, err := model.AddMeshObject()
	if err != nil {
		return err
	}
	defer m.Release()
	if err = setGeometry(m, inst); err != nil {
		return err
	}
	id, err := w.GetIdentityTransform()
	if err != nil {
		return err
	}
	item, err := model.AddBuildItem(m.Object, id)
	if err != nil {
		return err
	}
	defer item.Release()
	return writeModel(model, dst)
}

func setGeometry(m mf.MeshObject, inst Instance) error {
	if len(inst.Vertices) == 0 || len(inst.Triangles) == 0 {
		return errors.New("leeres Dreiecksnetz")
	}
	for _, v := range inst.Vertices {
		for _, x := range v {
			if !finite(x) {
				return errors.New("ungültige Koordinate")
			}
		}
	}
	for _, f := range inst.Triangles {
		for _, idx := range f {
			if uint64(idx) >= uint64(len(inst.Vertices)) {
				return errors.New("ungültiger Dreiecksindex")
			}
		}
	}

	vertices := make([]mf.Position, len(inst.Vertices))
	for i, v := range inst.Vertices {
		vertices[i].Coordinates = v
	}
	faces := make([]mf.Triangle, len(inst.Triangles))
	for i, v := range inst.Triangles {
		faces[i].Indices = v
	}
	if err := m.SetGeometry(vertices, faces); err != nil {
		return err
	}
	good, err := m.IsValid()
	if err != nil {
		return err
	}
	if !good {
		return errors.New("Dreiecksnetz enthält keinen gültigen Modellkörper")
	}
	return nil
}

func writeModel(model mf.Model, dst string) error {
	writer, err := model.QueryWriter("3mf\x00")
	if err != nil {
		return err
	}
	defer writer.Release()
	if err = writer.SetDecimalPrecision(9); err != nil {
		return err
	}
	return writer.WriteToFile(dst + "\x00")
}
