// Package mesh reads STL and 3MF model geometry in millimetres. A mesh occurs
// once per placed instance, including repeated components in a build item.
package mesh

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	mf "github.com/3MFConsortium/lib3mf.go/v2"
)

type Instance struct {
	Name      string
	Vertices  [][3]float32
	Triangles [][3]uint32
	// Axes holds transformed object axes, including scale. Checkers can
	// remove rigid placement without silently undoing physical scaling.
	Axes [3][3]float64
}

// Bounds covers the placed triangles. Files can also contain unused vertices.
func Bounds(instances []Instance) (lo, hi [3]float32) {
	first := true
	for _, inst := range instances {
		for _, face := range inst.Triangles {
			for _, index := range face {
				v := inst.Vertices[index]
				if first {
					lo, hi, first = v, v, false
				}
				for i := range v {
					lo[i] = min(lo[i], v[i])
					hi[i] = max(hi[i], v[i])
				}
			}
		}
	}
	return
}

func Read(path string) ([]Instance, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	var signature [4]byte
	_, err = f.Read(signature[:])
	f.Close()
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(filepath.Ext(path), ".3mf") || string(signature[:]) == "PK\x03\x04" {
		return read3MF(path)
	}
	inst, err := readSTL(path, 1)
	if err != nil {
		return nil, err
	}
	return []Instance{inst}, nil
}

func read3MF(path string) ([]Instance, error) {
	w, err := sdk()
	if err != nil {
		return nil, fmt.Errorf("lib3mf: %w", err)
	}
	model, err := w.CreateModel()
	if err != nil {
		return nil, err
	}
	defer model.Release()
	reader, err := model.QueryReader("3mf\x00")
	if err != nil {
		return nil, err
	}
	defer reader.Release()
	if err = reader.ReadFromFile(path + "\x00"); err != nil {
		return nil, fmt.Errorf("3MF lesen: %w", err)
	}
	unit, err := model.GetUnit()
	if err != nil {
		return nil, err
	}
	units := [...]float64{0.001, 1, 10, 25.4, 304.8, 1000}
	if unit < 0 || int(unit) >= len(units) {
		return nil, errors.New("unbekannte 3MF-Einheit")
	}
	iter, err := model.GetBuildItems()
	if err != nil {
		return nil, err
	}
	defer iter.Release()
	placed := assembler{model: model, factor: units[unit], active: map[uint32]bool{}}
	for {
		ok, err := iter.MoveNext()
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		item, err := iter.GetCurrent()
		if err != nil {
			return nil, err
		}
		err = placed.build(item)
		item.Release()
		if err != nil {
			return nil, err
		}
	}
	if len(placed.meshes) == 0 {
		return nil, errors.New("3MF ohne druckbare Geometrie")
	}
	return placed.meshes, nil
}

type affine [4][3]float64

func matrix(t mf.Transform) (a affine) {
	for i, row := range t.Fields {
		for j, v := range row {
			a[i][j] = float64(v)
		}
	}
	return
}
func (a affine) compose(parent affine) (out affine) {
	for i, row := range a {
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				out[i][j] += row[k] * parent[k][j]
			}
			if i == 3 {
				out[i][j] += parent[3][j]
			}
		}
	}
	return
}

type assembler struct {
	model     mf.Model
	factor    float64
	active    map[uint32]bool
	meshes    []Instance
	triangles int
}

func (a *assembler) build(item mf.BuildItem) error {
	obj, err := item.GetObjectResource()
	if err != nil {
		return err
	}
	defer obj.Release()
	t, err := item.GetObjectTransform()
	if err != nil {
		return err
	}
	return a.visit(obj, matrix(t))
}
func (a *assembler) visit(obj mf.Object, placement affine) error {
	id, err := obj.GetUniqueResourceID()
	if err != nil {
		return err
	}
	if a.active[id] || len(a.active) >= 256 {
		return errors.New("zyklische oder zu tiefe Komponentenstruktur")
	}
	a.active[id] = true
	defer delete(a.active, id)
	isMesh, err := obj.IsMeshObject()
	if err != nil {
		return err
	}
	if isMesh {
		m, err := a.model.GetMeshObjectByID(id)
		if err != nil {
			return err
		}
		defer m.Release()
		return a.appendMesh(m, placement)
	}
	group, err := a.model.GetComponentsObjectByID(id)
	if err != nil {
		return err
	}
	defer group.Release()
	n, err := group.GetComponentCount()
	if err != nil {
		return err
	}
	for i := uint32(0); i < n; i++ {
		c, err := group.GetComponent(i)
		if err != nil {
			return err
		}
		err = a.component(c, placement)
		c.Release()
		if err != nil {
			return err
		}
	}
	return nil
}
func (a *assembler) component(c mf.Component, parent affine) error {
	child, err := c.GetObjectResource()
	if err != nil {
		return err
	}
	defer child.Release()
	t, err := c.GetTransform()
	if err != nil {
		return err
	}
	return a.visit(child, matrix(t).compose(parent))
}
func (a *assembler) appendMesh(m mf.MeshObject, t affine) error {
	n, err := m.GetTriangleCount()
	if err != nil {
		return err
	}
	nv, err := m.GetVertexCount()
	if err != nil {
		return err
	}
	if n == 0 || nv == 0 {
		return errors.New("leeres Dreiecksnetz")
	}
	// Bound expanded geometry before allocating, including shared components.
	if uint64(a.triangles)+uint64(n) > 16000000 || nv > 48000000 {
		return errors.New("Dreiecksnetz überschreitet die Speichergrenze")
	}
	a.triangles += int(n)
	vs, err := m.GetVertices(nil)
	if err != nil {
		return err
	}
	fs, err := m.GetTriangleIndices(nil)
	if err != nil {
		return err
	}
	name, err := m.GetName()
	if err != nil {
		return err
	}
	if name == "" {
		name = fmt.Sprintf("Objekt %d", len(a.meshes)+1)
	}
	inst := Instance{Name: name, Vertices: make([][3]float32, len(vs)), Triangles: make([][3]uint32, len(fs)), Axes: [3][3]float64(t[:3])}
	for i, p := range vs {
		for j := 0; j < 3; j++ {
			v := t[3][j]
			for k, x := range p.Coordinates {
				v += float64(x) * t[k][j]
			}
			inst.Vertices[i][j] = float32(v * a.factor)
			if !finite(inst.Vertices[i][j]) {
				return errors.New("ungültige Koordinate")
			}
		}
	}
	for i, f := range fs {
		for _, v := range f.Indices {
			if v >= nv {
				return errors.New("ungültiger Dreiecksindex")
			}
		}
		inst.Triangles[i] = f.Indices
	}
	a.meshes = append(a.meshes, inst)
	return nil
}
func finite(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
