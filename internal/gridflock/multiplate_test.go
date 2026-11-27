package gridflock

import (
	"archive/zip"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"printshelf/internal/mesh"
)

func TestMultiPlateUsesSegmentNumbersAndIndividualBeds(t *testing.T) {
	dir := t.TempDir()
	p := Project{Params: Params{BedWidth: 81.5, BedHeight: 103.25}}
	var files []string
	for _, n := range []int{3, 1, 4, 2} {
		// Each off-centre model has a different size so an accidental
		// segment swap cannot pass even if the plate labels look correct.
		model := mesh.Instance{
			Vertices:  [][3]float32{{-9, 12, 3}, {-9 + float32(n), 12, 3}, {-9, 18, 3}, {-9, 12, 5}},
			Triangles: [][3]uint32{{0, 2, 1}, {0, 1, 3}, {1, 2, 3}, {2, 0, 3}},
		}
		name := fmt.Sprintf("source-%d.3mf", n)
		file := filepath.Join(dir, name)
		if err := mesh.Write3MF(model, file); err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
		p.Segments = append(p.Segments, Segment{Number: n, File: name})
	}
	out := filepath.Join(dir, "plates.3mf")
	if err := WriteMultiPlate(t.Context(), p, files, out); err != nil {
		t.Fatal(err)
	}
	instances, err := mesh.Read(out)
	if err != nil || len(instances) != 4 {
		t.Fatalf("reading placed geometry: %v (%d instances)", err, len(instances))
	}
	z, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var config struct {
		Objects []struct {
			ID int `xml:"id,attr"`
		} `xml:"object"`
		Plates []struct {
			Meta []struct {
				Key   string `xml:"key,attr"`
				Value string `xml:"value,attr"`
			} `xml:"metadata"`
			Instance []struct {
				Key   string `xml:"key,attr"`
				Value string `xml:"value,attr"`
			} `xml:"model_instance>metadata"`
		} `xml:"plate"`
	}
	f, err := z.Open("Metadata/model_settings.config")
	if err != nil {
		t.Fatal(err)
	}
	err = xml.NewDecoder(f).Decode(&config)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Objects) != 4 || len(config.Plates) != 4 {
		t.Fatalf("unexpected layout: %+v", config)
	}
	for i, inst := range instances {
		lo, hi := mesh.Bounds([]mesh.Instance{inst})
		x := float64(i%2)*97.2 + 40.75
		y := -float64(i/2)*123.6 + 51.625
		n := i + 1
		if inst.Name != fmt.Sprintf("Segment %02d", n) {
			t.Fatalf("unexpected name on plate %d: %q", n, inst.Name)
		}
		if hi[0]-lo[0] != float32(n) || math.Abs(float64(hi[0]+lo[0])/2-x) > .0001 || math.Abs(float64(hi[1]+lo[1])/2-y) > .0001 || lo[2] != 0 || hi[2] != 2 {
			t.Fatalf("wrong geometry/placement for segment %d: %v to %v", n, lo, hi)
		}
		plate := config.Plates[i]
		metadata := map[string]string{}
		for _, v := range plate.Meta {
			metadata[v.Key] = v.Value
		}
		for _, v := range plate.Instance {
			metadata[v.Key] = v.Value
		}
		if metadata["plater_id"] != fmt.Sprint(n) || metadata["plater_name"] != "" || metadata["instance_id"] != "0" || metadata["object_id"] != fmt.Sprint(config.Objects[i].ID) {
			t.Fatalf("segment %d assigned incorrectly: %+v", n, metadata)
		}
	}
	f, err = z.Open("Metadata/project_settings.config")
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Area    []string `json:"printable_area"`
		Printer string   `json:"printer_settings_id"`
		Process string   `json:"print_settings_id"`
	}
	err = json.NewDecoder(f).Decode(&settings)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(settings.Area, []string{"0x0", "81.5x0", "81.5x103.25", "0x103.25"}) || settings.Printer != "" || settings.Process != "" {
		t.Fatalf("unexpected project settings: %+v", settings)
	}
	f, err = z.Open("3D/3dmodel.model")
	if err != nil {
		t.Fatal(err)
	}
	var model struct {
		Meta []struct {
			Name  string `xml:"name,attr"`
			Value string `xml:",chardata"`
		} `xml:"metadata"`
	}
	err = xml.NewDecoder(f).Decode(&model)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range model.Meta {
		if tag.Name == "orca_published" && tag.Value == "1" {
			return
		}
	}
	t.Fatal("missing published-project flag for retaining local slicer presets")
}

func TestMultiPlateRejectsIncompleteProjects(t *testing.T) {
	p := Project{Params: Params{BedWidth: 100, BedHeight: 100}, Segments: []Segment{{Number: 1}, {Number: 2}}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	out := filepath.Join(t.TempDir(), "failed.3mf")
	if err := WriteMultiPlate(ctx, p, []string{"missing", "missing"}, out); err != context.Canceled {
		t.Fatal(err)
	}
	for _, n := range []int{0, 1, 3} {
		p.Segments[1].Number = n
		if err := WriteMultiPlate(t.Context(), p, []string{"a", "b"}, out); err == nil {
			t.Fatal("invalid number accepted", n)
		}
	}
	if err := mesh.WriteOrcaPlates(t.Context(), make([]string, 37), 100, 100, out); err == nil {
		t.Fatal("too many beds accepted")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("unexpected file after rejection: %v", err)
	}
}
