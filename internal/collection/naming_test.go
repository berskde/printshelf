package collection

import (
	"os"
	"path/filepath"
	"testing"
)

func TestModelTitlesFromExistingFiles(t *testing.T) {
	for _, tc := range []struct{ folder, file, want string }{
		{"Tools", "Bit-Einsatz_8mm.3mf", "Bit-Einsatz 8mm"},
		{"", "Kästen_80x40x20mm.STL", "Kästen"},
		{"Gridfinity/Tools", "gridfinity_Bit-Halter_10fach_2x1_3u_ohne-stapelrand.3mf", "Bit-Halter 10fach"},
		{"gRiDfInItY", "Schräge_2,5 x 1_2 U.STL", "Schräge"},
		{"GridfinityLike", "Block_2x1_3u.3mf", "Block 2x1 3u"},
	} {
		if got := titleFromFile(tc.file, tc.folder); got != tc.want {
			t.Errorf("%q: title %q, want %q", tc.file, got, tc.want)
		}
	}
}

func TestNamingTemplates(t *testing.T) {
	defaults := DefaultNamingTemplates()
	for _, invalid := range []NamingTemplates{
		{"{name}{name}", defaults.Gridfinity}, {"{grid}_{name}", defaults.Gridfinity},
		{defaults.Model, "{name}_{size}"}, {"{name}.3mf", defaults.Gridfinity},
		{defaults.Model, "../{name}"}, {defaults.Model, "{grid}_{u}"},
	} {
		if invalid.Validate() == nil {
			t.Errorf("accepted %+v", invalid)
		}
	}
	fields := nameFields{grid: "2x1"}
	if got := fields.pattern("{u}-bin_{name}_{grid}_{lip}", false); got != "bin_{name}_2x1.3mf" {
		t.Fatalf("partial measurements yielded %q", got)
	}
}

func TestNamingThroughImportRenameAndMove(t *testing.T) {
	s := store(t)
	source := filepath.Join(t.TempDir(), "Schräge_8mm_80x40x20mm.3mf")
	write(t, source, fixture(t))
	templates := NamingTemplates{"druck_{name}", "einsatz_{u}_{name}_{grid}_{lip}"}
	q := Request{Source: source, Templates: templates}
	proposal, err := s.Suggest(q)
	if err != nil || proposal.Title != "Schräge 8mm" || proposal.Name != "druck_schraege_8mm.3mf" {
		t.Fatalf("model proposal %+v, %v", proposal, err)
	}
	q.Folder = "Gridfinity"
	proposal, err = s.Suggest(q)
	if err != nil || proposal.Pattern != "einsatz_3u_{name}_2x1_mit-stapelrand.3mf" {
		t.Fatalf("Gridfinity proposal %+v, %v", proposal, err)
	}
	if _, err = os.Stat(filepath.Join(s.Root, "Gridfinity")); !os.IsNotExist(err) {
		t.Fatalf("preview created Gridfinity directory: %v", err)
	}
	q.Title = "Kleiner Lötkolben"
	q.Name = fileName(proposal.Pattern, q.Title)
	imported := change(t, s, "import", q).(Result)
	settled(s)
	model := s.Snapshot().Models[0]
	if model.Title != q.Title || model.Name != "einsatz_3u_kleiner_loetkolben_2x1_mit-stapelrand.3mf" {
		t.Fatal(model)
	}
	q.Source = imported.Path
	again, err := s.Suggest(q)
	if err != nil || again.Title != q.Title || again.Name != model.Name {
		t.Fatalf("repeated proposal %+v, %v", again, err)
	}
	change(t, s, "metadata", Request{Path: model.Path, Manual: Manual{Grid: "4 x 2", U: "7"}})
	again, err = s.Suggest(q)
	if err != nil || again.Name != "einsatz_7u_kleiner_loetkolben_4x2_mit-stapelrand.3mf" {
		t.Fatalf("manual Gridfinity values %+v, %v", again, err)
	}
	change(t, s, "rename", Request{Path: model.Path, Name: model.Name, Title: "Lötkolben für Anna"})
	moved := change(t, s, "move", Request{Path: model.Path}).(Result)
	change(t, s, "metadata", Request{Path: moved.Path, Manual: Manual{Grid: "should be ignored", Notes: "Workbench"}})
	settled(s)
	model = s.Snapshot().Models[0]
	if model.Title != "Lötkolben für Anna" || model.Manual.Grid != "4 x 2" || model.Manual.Notes != "Workbench" || len(model.Reports) != 0 {
		t.Fatalf("moved model %+v", model)
	}
	if err := os.Rename(filepath.Join(s.Root, moved.Path), filepath.Join(s.Root, "extern.3mf")); err != nil {
		t.Fatal(err)
	}
	settled(s)
	if got := s.Snapshot().Models[0].Title; got != model.Title {
		t.Fatalf("title after external rename: %s", got)
	}
}
