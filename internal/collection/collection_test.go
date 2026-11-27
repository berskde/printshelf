package collection

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"printshelf/internal/mesh"
	"testing"
)

func write(t *testing.T, file string, data []byte) {
	t.Helper()
	if err := os.WriteFile(file, data, 0644); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, file string) []byte {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func store(t *testing.T) *Store {
	t.Helper()
	s, e := New(t.TempDir(), t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func change(t *testing.T, s *Store, act string, q Request) any {
	t.Helper()
	r, e := s.Change(act, q)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func settled(s *Store)            { s.Scan(); s.Scan() }
func fixture(t *testing.T) []byte { return read(t, "../rebuilt/testdata/bin-true.3mf") }
func TestPollingAndSharedMetadata(t *testing.T) {
	s := store(t)
	change(t, s, "category", Request{Name: "Gridfinity"})
	change(t, s, "category", Request{Folder: "Gridfinity", Name: "Tools"})
	rel := "Gridfinity/Tools/Insert.3mf"
	file := filepath.Join(s.Root, rel)
	data := fixture(t)
	write(t, file, data[:50])
	s.Scan()
	if len(s.Snapshot().Models) != 0 {
		t.Fatal("incomplete file appeared in the collection")
	}
	write(t, file, data)
	settled(s)
	models := s.Snapshot().Models
	if len(models) != 1 || len(models[0].Reports) != 1 || models[0].Path != rel {
		t.Fatal(models)
	}
	if f, e := os.Stat(s.PreviewPath(models[0].Hash)); e != nil || f.Size() < 100 {
		t.Fatal("missing preview", e)
	}
	change(t, s, "metadata", Request{Path: rel, Manual: Manual{Notes: "At the workbench"}})
	change(t, s, "move", Request{Path: rel, Folder: "Gridfinity"})
	settled(s)
	if _, e := os.Stat(file); !os.IsNotExist(e) {
		t.Fatal("file still exists at the original location")
	}
	if e := os.Rename(filepath.Join(s.Root, "Gridfinity/Insert.3mf"), filepath.Join(s.Root, "Holder.3mf")); e != nil {
		t.Fatal(e)
	}
	settled(s)
	if s.Snapshot().Models[0].Manual.Notes != "At the workbench" {
		t.Fatal("metadata lost after external rename")
	}
	lost := s.Root + ".disconnected"
	if e := os.Rename(s.Root, lost); e != nil {
		t.Fatal(e)
	}
	s.Scan()
	if s.Snapshot().Online || len(s.Snapshot().Models) != 1 {
		t.Fatal("lost the last collection snapshot")
	}
	if e := os.Rename(lost, s.Root); e != nil {
		t.Fatal(e)
	}
	if e := os.Remove(filepath.Join(s.Root, "Holder.3mf")); e != nil {
		t.Fatal(e)
	}
	s.Scan()
	if !s.Snapshot().Online || len(s.Snapshot().Models) != 0 {
		t.Fatal("failed to reconcile the collection after reconnecting")
	}
}
func TestProjectImportAndReplacement(t *testing.T) {
	s := store(t)
	src := filepath.Join(t.TempDir(), "Slicer.3mf")
	orig := fixture(t)
	write(t, src, orig)
	q := Request{Name: "holder.3mf", Source: src}
	check := func(status string) {
		t.Helper()
		got := change(t, s, "import", q).(Result)
		if got.Status != status {
			t.Fatalf("expected %s, got %+v", status, got)
		}
	}
	check("ok")
	check("duplicate")
	dst := filepath.Join(s.Root, q.Name)
	// Repack the same model with only a new slicer setting.
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	old, e := zip.NewReader(bytes.NewReader(orig), int64(len(orig)))
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range old.File {
		if e = z.Copy(f); e != nil {
			t.Fatal(e)
		}
	}
	w, e := z.Create("Metadata/print-profile.ini")
	if e != nil {
		t.Fatal(e)
	}
	_, _ = io.WriteString(w, "layer_height=0.16")
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	write(t, src, b.Bytes())
	check("conflict")
	if !bytes.Equal(read(t, dst), orig) {
		t.Fatal("replaced the file before confirmation")
	}
	q.Replace = true
	check("ok")
	if !bytes.Equal(read(t, dst), b.Bytes()) {
		t.Fatal("replacement changed the slicer project data")
	}
	write(t, src, []byte("invalid 3MF data"))
	if _, e = s.Change("import", q); e == nil || !bytes.Equal(read(t, dst), b.Bytes()) {
		t.Fatal("invalid replacement was accepted or changed the existing file")
	}
}
func tetrahedronSTL() []byte {
	faces := []string{"0 0 0|0 1 0|1 0 0", "0 0 0|1 0 0|0 0 1", "0 0 0|0 0 1|0 1 0", "1 0 0|0 1 0|0 0 1"}
	var b bytes.Buffer
	b.WriteString("solid holder\n")
	for _, face := range faces {
		b.WriteString("facet normal 0 0 0\nouter loop\n")
		for _, p := range bytes.Split([]byte(face), []byte("|")) {
			b.WriteString("vertex " + string(p) + "\n")
		}
		b.WriteString("endloop\nendfacet\n")
	}
	b.WriteString("endsolid holder\n")
	return b.Bytes()
}

func TestConvertSTL(t *testing.T) {
	s := store(t)
	src := filepath.Join(t.TempDir(), "Bracket.stl")
	stlData := tetrahedronSTL()
	write(t, src, stlData)
	q := Request{Source: src, Name: "bracket.3mf", Unit: "cm"}
	for _, expected := range []string{"ok", "duplicate"} {
		if r := change(t, s, "import", q).(Result); r.Status != expected {
			t.Fatal(r)
		}
	}
	parts, e := mesh.Read(filepath.Join(s.Root, q.Name))
	if e != nil {
		t.Fatal(e)
	}
	_, hi := mesh.Bounds(parts)
	if hi != [3]float32{10, 10, 10} {
		t.Fatal(hi)
	}
	if !bytes.Equal(read(t, src), stlData) {
		t.Fatal("import modified the original download")
	}
	stl := filepath.Join(s.Root, "second.stl")
	write(t, stl, stlData)
	settled(s)
	if _, e = os.Stat(stl); e != nil {
		t.Fatal(e)
	}
	change(t, s, "convert", Request{Path: "second.stl", Name: "second.3mf", Unit: "mm"})
	if _, e = os.Stat(stl); !os.IsNotExist(e) {
		t.Fatal("converted STL still exists in the collection")
	}
}

func TestPairPreviewBeforeRename(t *testing.T) {
	s := store(t)
	change(t, s, "category", Request{Name: "Gridfinity"})
	first := filepath.Join(s.Root, "Gridfinity", "Bit-holder.3mf")
	write(t, first, fixture(t))
	// The second download has a different name and arrives before the next poll.
	source := filepath.Join(t.TempDir(), "Download-17.3mf")
	write(t, source, read(t, "../rebuilt/testdata/bin-false.3mf"))
	q := Request{Source: source, Folder: "Gridfinity"}
	proposal, e := s.Suggest(q)
	if e != nil {
		t.Fatal(e)
	}
	if proposal.Paired == nil || proposal.Paired.Path != "Gridfinity/Bit-holder.3mf" || proposal.Paired.Name != "bit-holder_2x1_3u_mit-stapelrand.3mf" || proposal.Name != "bit-holder_2x1_3u_ohne-stapelrand.3mf" {
		t.Fatalf("unexpected variant proposal: %+v", proposal)
	}
	if _, e = os.Stat(first); e != nil {
		t.Fatal("generating a proposal changed the file")
	}
	q.Name = proposal.Name
	q.Paired = proposal.Paired
	change(t, s, "import", q)
	for _, name := range []string{proposal.Name, proposal.Paired.Name} {
		if _, e = mesh.Read(filepath.Join(s.Root, "Gridfinity", name)); e != nil {
			t.Fatal(e)
		}
	}
}
