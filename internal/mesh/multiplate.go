package mesh

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"strconv"

	mf "github.com/3MFConsortium/lib3mf.go/v2"
)

type orcaMetadata struct {
	Key   string `xml:"key,attr"`
	Value string `xml:"value,attr"`
}

type orcaObject struct {
	ID       uint32         `xml:"id,attr"`
	Metadata []orcaMetadata `xml:"metadata"`
	Part     struct {
		ID      uint32 `xml:"id,attr"`
		Subtype string `xml:"subtype,attr"`
	} `xml:"part"`
}

type orcaPlate struct {
	Metadata []orcaMetadata `xml:"metadata"`
	Instance []orcaMetadata `xml:"model_instance>metadata"`
}

type orcaConfig struct {
	XMLName xml.Name     `xml:"config"`
	Objects []orcaObject `xml:"object"`
	Plates  []orcaPlate  `xml:"plate"`
}

// WriteOrcaPlates writes an unsliced multi-bed project with one GridFlock
// segment per numbered plate. The build transforms and the slicer's plate list
// must both describe the same layout; a core 3MF has no print-bed concept.
func WriteOrcaPlates(ctx context.Context, files []string, width, depth float64, output string) error {
	const maxPlates = 36 // OrcaSlicer PartPlateList::MAX_PLATES_COUNT.
	if len(files) == 0 || len(files) > maxPlates {
		return fmt.Errorf("OrcaSlicer unterstützt 1 bis %d Druckplatten pro Datei (%d Segmente)", maxPlates, len(files))
	}
	if !(width > 0 && depth > 0) || math.IsInf(width, 0) || math.IsInf(depth, 0) {
		return errors.New("Das Druckbett benötigt positive, endliche Maße")
	}
	w, err := sdk()
	if err != nil {
		return err
	}
	model, err := w.CreateModel()
	if err != nil {
		return err
	}
	defer model.Release()
	identity, err := w.GetIdentityTransform()
	if err != nil {
		return err
	}
	var config orcaConfig
	cols := int(math.Ceil(math.Sqrt(float64(len(files)))))
	for i, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := fmt.Sprintf("Segment %02d", i+1)
		// Orca's PartPlateList uses integer bed dimensions, a 20% gap,
		// and subsequent rows in the negative Y direction.
		placement := identity
		placement.Fields[3][0] = float32(float64(i%cols) * math.Trunc(width) * 1.2)
		placement.Fields[3][1] = -float32(float64(i/cols) * math.Trunc(depth) * 1.2)
		id, err := addPlateGeometry(model, file, name, width, depth, placement)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		obj := orcaObject{ID: id, Metadata: []orcaMetadata{{"name", name}, {"extruder", "1"}}}
		obj.Part.ID, obj.Part.Subtype = id, "normal_part"
		config.Objects = append(config.Objects, obj)
		// Let Orca label each bed by number. Its 2.3.1 headless slicer
		// tries to render a GUI texture for an explicit plater_name.
		number := strconv.Itoa(i + 1)
		config.Plates = append(config.Plates, orcaPlate{
			Metadata: []orcaMetadata{{"plater_id", number}},
			Instance: []orcaMetadata{{"object_id", strconv.FormatUint(uint64(id), 10)}, {"instance_id", "0"}, {"identify_id", number}},
		})
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := addOrcaSettings(model, config, width, depth); err != nil {
		return err
	}
	if err := writePublishedModel(model, output); err != nil {
		return fmt.Errorf("Druckplatten-3MF speichern: %w", err)
	}
	return nil
}

func addPlateGeometry(model mf.Model, file, name string, width, depth float64, placement mf.Transform) (uint32, error) {
	instances, err := Read(file)
	if err != nil {
		return 0, err
	}
	if len(instances) != 1 {
		return 0, errors.New("Die Segmentdatei muss genau einen Modellkörper enthalten")
	}
	lo, hi := Bounds(instances)
	const epsilon = 0.0001 // lib3mf positions are floats in mm.
	if float64(hi[0]-lo[0]) > width+epsilon || float64(hi[1]-lo[1]) > depth+epsilon {
		return 0, errors.New("Das Segment passt einschließlich seiner Verbinder nicht auf das Druckbett")
	}
	placement.Fields[3][0] += float32((width - float64(lo[0]) - float64(hi[0])) / 2)
	placement.Fields[3][1] += float32((depth - float64(lo[1]) - float64(hi[1])) / 2)
	placement.Fields[3][2] = -lo[2]
	obj, err := model.AddMeshObject()
	if err != nil {
		return 0, err
	}
	defer obj.Release()
	if err = setGeometry(obj, instances[0]); err != nil {
		return 0, err
	}
	if err = obj.SetName(name + "\x00"); err != nil {
		return 0, err
	}
	item, err := model.AddBuildItem(obj.Object, placement)
	if err != nil {
		return 0, err
	}
	defer item.Release()
	return obj.GetModelResourceID()
}

func addOrcaSettings(model mf.Model, config orcaConfig, width, depth float64) error {
	group, err := model.GetMetaDataGroup()
	if err != nil {
		return err
	}
	defer group.Release()
	// Older Orca versions recognize the multi-plate dialect by Application.
	for _, tag := range []orcaMetadata{{"Application", "OrcaSlicer-2.3.1"}, {"Designer", "PrintShelf"}} {
		entry, err := group.AddMetaData("\x00", tag.Key+"\x00", tag.Value+"\x00", "xs:string\x00", false)
		if err != nil {
			return fmt.Errorf("3MF-Feld %s: %w", tag.Key, err)
		}
		entry.Release()
	}
	modelSettings, err := xml.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	x, y := strconv.FormatFloat(width, 'f', -1, 64), strconv.FormatFloat(depth, 'f', -1, 64)
	// The older CLI expects the preset IDs and printable_height to exist.
	// Empty IDs let the user supply printer, process and material at slicing
	// time. The GUI's published-project flag preserves the selected profiles.
	settings := map[string]any{
		"printable_area":       []string{"0x0", x + "x0", x + "x" + y, "0x" + y},
		"printer_settings_id":  "",
		"print_settings_id":    "",
		"filament_settings_id": []string{""},
		"printable_height":     "0",
		"filament_colour":      []string{"#C7CAD0"},
	}
	projectSettings, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	if err := model.AddCustomContentType("config\x00", "application/octet-stream\x00"); err != nil {
		return fmt.Errorf("Dateityp für Druckplatteneinstellungen: %w", err)
	}
	for _, part := range []struct {
		name string
		data []byte
	}{
		{"model_settings.config", modelSettings}, {"project_settings.config", projectSettings},
	} {
		a, err := model.AddAttachment("/Metadata/"+part.name+"\x00", "urn:printshelf:relationships:slicer-settings\x00")
		if err != nil {
			return fmt.Errorf("%s: %w", part.name, err)
		}
		err = a.ReadFromBuffer(part.data)
		a.Release()
		if err != nil {
			return err
		}
	}
	return nil
}
