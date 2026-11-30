package collection

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDrawerRoundTrip(t *testing.T) {
	s := store(t)
	p := storedProjectForDeletion(t, s)
	state, err := s.Drawer(p.Folder)
	if err != nil {
		t.Fatal(err)
	}
	// 260 × 84 mm hold 6 × 2 whole cells and no half cells.
	if state.Hash != "" || len(state.Drawer.Items) != 0 || state.Grid.Columns != 6 || state.Grid.Rows != 2 || state.Grid.HalfColumn || state.Grid.HalfRow {
		t.Fatalf("unexpected empty drawer: %+v", state)
	}
	layout := state.Drawer
	layout.Height = 60
	layout.Items = []DrawerItem{
		{ID: "a", Model: "Gridfinity/Schrauben_2x1_3.3mf", X: 0, Y: 0, W: 2, D: 1, U: 3, Lip: true},
		{ID: "b", Label: "Akkus", X: 0, Y: 0, W: 1, D: 1, U: 6},
	}
	saved, err := s.SaveDrawer(DrawerRequest{Folder: p.Folder, Drawer: layout})
	if err != nil || saved.Hash == "" {
		t.Fatalf("save drawer: %+v %v", saved, err)
	}
	loaded, err := s.Drawer(p.Folder)
	if err != nil || loaded.Hash != saved.Hash || len(loaded.Drawer.Items) != 2 || loaded.Drawer.Items[1].Label != "Akkus" || loaded.Drawer.Height != 60 {
		t.Fatalf("reload drawer: %+v %v", loaded, err)
	}
	// A second window still holds the empty layout.
	if _, err := s.SaveDrawer(DrawerRequest{Folder: p.Folder, Drawer: state.Drawer}); err == nil || !strings.Contains(err.Error(), "geändert") {
		t.Fatalf("overwrote a newer layout: %v", err)
	}
	if _, err := s.SaveDrawer(DrawerRequest{Folder: p.Folder, Drawer: state.Drawer, ExpectedHash: saved.Hash}); err != nil {
		t.Fatal(err)
	}

	hashes, err := s.PrepareDeleteProject(p)
	if err != nil || len(hashes) != 4 || hashes[DrawerFile] == "" {
		t.Fatalf("prepare deletion with layout: %v %v", hashes, err)
	}
	settled(s)
	if err := s.DeleteProject(p, hashes); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(filepath.Join(s.Root, "Grundplatten")); err != nil || len(entries) != 0 {
		t.Fatalf("project folder remains: %v %v", entries, err)
	}
}

func TestDrawerRejectsInvalidLayouts(t *testing.T) {
	s := store(t)
	p := storedProjectForDeletion(t, s)
	bin := DrawerItem{ID: "a", X: 0, Y: 0, W: 1, D: 1, U: 3}
	for name, change := range map[string]func(*Drawer){
		"outside":   func(d *Drawer) { d.Items[0].X = 6 },
		"too wide":  func(d *Drawer) { d.Items[0].W = 7 },
		"too deep":  func(d *Drawer) { d.Items[0].Y, d.Items[0].D = 1, 2 },
		"negative":  func(d *Drawer) { d.Items[0].Y = -1 },
		"no height": func(d *Drawer) { d.Items[0].U = 0 },
		"duplicate": func(d *Drawer) { d.Items = append(d.Items, d.Items[0]) },
		"no id":     func(d *Drawer) { d.Items[0].ID = "" },
		"escape":    func(d *Drawer) { d.Items[0].Model = "Gridfinity/../geheim.3mf" },
		"elsewhere": func(d *Drawer) { d.Items[0].Model = "Werkstatt/halter.3mf" },
		"hidden":    func(d *Drawer) { d.Items[0].Model = "Gridfinity/.alt/behälter.3mf" },
		"not model": func(d *Drawer) { d.Items[0].Model = "Gridfinity/notiz.txt" },
		"version":   func(d *Drawer) { d.Version = 2 },
		"fraction":  func(d *Drawer) { d.Items[0].W = 1.1 },
		"offset":    func(d *Drawer) { d.Items[0].X = 0.3 },
		"sliver":    func(d *Drawer) { d.Items[0].W = 0 },
		"drawer":    func(d *Drawer) { d.Height = -1 },
		"angle":     func(d *Drawer) { d.Items[0].Rotation = 45 },
		"full turn": func(d *Drawer) { d.Items[0].Rotation = 360 },
	} {
		d := Drawer{Version: 1, Items: []DrawerItem{bin}}
		change(&d)
		if _, err := s.SaveDrawer(DrawerRequest{Folder: p.Folder, Drawer: d}); err == nil {
			t.Errorf("%s: accepted %+v", name, d)
		}
	}
	for _, folder := range []string{"Grundplatten", "Grundplatten/drawer/x", "Gridfinity/drawer", "Grundplatten/.."} {
		if _, err := s.Drawer(folder); err == nil {
			t.Errorf("opened a drawer at %q", folder)
		}
	}
	if _, err := os.Stat(filepath.Join(s.Root, p.Folder, DrawerFile)); !os.IsNotExist(err) {
		t.Fatalf("saved an invalid layout: %v", err)
	}
}

// Half- and quarter-grid bins sit between whole cells and may use the half
// strip that GridFlock adds at the east or north edge.
func TestDrawerAcceptsPartialCells(t *testing.T) {
	s := store(t)
	p := storedProjectForDeletion(t, s)
	// 260 mm hold six whole cells and no half cell, so extend the plate.
	p.Params.Width = 280
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(s.Root, p.Folder, projectManifest), data)
	state, err := s.Drawer(p.Folder)
	if err != nil || state.Grid.Columns != 6 || !state.Grid.HalfColumn {
		t.Fatalf("expected a half column: %+v %v", state.Grid, err)
	}
	d := Drawer{Version: 1, Items: []DrawerItem{
		{ID: "half", X: 5.5, Y: 0, W: 1, D: 1.5, U: 3},
		{ID: "half feet", X: 4.5, Y: 0.5, W: 1, D: 1, U: 3},
		{ID: "quarter", X: 6.25, Y: 1.75, W: .25, D: .25, U: 2},
	}}
	if _, err := s.SaveDrawer(DrawerRequest{Folder: p.Folder, Drawer: d}); err != nil {
		t.Fatal(err)
	}
	d.Items[1].X = 6.5 // ends a quarter cell beyond the half strip
	if _, err := s.SaveDrawer(DrawerRequest{Folder: p.Folder, Drawer: d}); err == nil {
		t.Fatal("accepted a bin beyond the half strip")
	}
}
