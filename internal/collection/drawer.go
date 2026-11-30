package collection

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"printshelf/internal/gridflock"
)

// DrawerFile holds the planned bin layout next to the baseplate manifest.
const DrawerFile = "drawer.json"

const drawerVersion = 1

// DrawerItem is one bin on the baseplate grid. X, Y, W and D measure the
// placed footprint in grid cells, in multiples of a quarter cell for half- and
// quarter-grid bins. The list order is the stacking order: each bin rests on
// the highest bin below its footprint that precedes it.
type DrawerItem struct {
	ID string `json:"id"`
	// Model is the collection path of the bin. Without it, the item is a
	// placeholder for a bin that does not exist yet.
	Model string  `json:"model,omitempty"`
	Label string  `json:"label,omitempty"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	D     float64 `json:"d"`
	U     int     `json:"u"`
	Lip   bool    `json:"lip"`
	// Rotation turns the bin clockwise seen from above, in degrees: 0, 90, 180
	// or 270. W and D already describe the turned footprint.
	Rotation int `json:"rotation,omitempty"`
}

type Drawer struct {
	Version int `json:"version"`
	// Height is the usable height above the drawer floor in mm, 0 if unknown.
	Height float64      `json:"height,omitempty"`
	Items  []DrawerItem `json:"items"`
}

type DrawerState struct {
	Drawer Drawer         `json:"drawer"`
	Hash   string         `json:"hash"`
	Grid   gridflock.Grid `json:"grid"`
}

type DrawerRequest struct {
	Folder       string `json:"folder"`
	Drawer       Drawer `json:"drawer"`
	ExpectedHash string `json:"expectedHash"`
}

func (s *Store) drawerGrid(folder string) (string, gridflock.Grid, error) {
	area, child, ok := strings.Cut(folder, "/")
	if !ok || area != "Grundplatten" || !validName(child) {
		return "", gridflock.Grid{}, errors.New("Ungültiger Ordner für eine GridFlock-Grundplatte")
	}
	dir, err := s.Resolve(folder)
	if err != nil {
		return "", gridflock.Grid{}, err
	}
	data, err := os.ReadFile(filepath.Join(dir, projectManifest))
	if err != nil {
		return "", gridflock.Grid{}, err
	}
	project, err := gridflock.DecodeProject(data, folder)
	if err != nil {
		return "", gridflock.Grid{}, err
	}
	return dir, project.Params.Grid(), nil
}

func readDrawer(dir string) (Drawer, string, error) {
	file := filepath.Join(dir, DrawerFile)
	info, err := os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Drawer{Version: drawerVersion, Items: []DrawerItem{}}, "", nil
	}
	if err != nil {
		return Drawer{}, "", err
	}
	if !info.Mode().IsRegular() {
		return Drawer{}, "", fmt.Errorf("%s ist keine reguläre Datei", DrawerFile)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return Drawer{}, "", err
	}
	sum := sha256.Sum256(data)
	var d Drawer
	if err := json.Unmarshal(data, &d); err != nil {
		return Drawer{}, "", fmt.Errorf("Die Schubladenanordnung kann nicht gelesen werden: %w", err)
	}
	if d.Version != drawerVersion {
		return Drawer{}, "", errors.New("Die Schubladenanordnung stammt aus einer neueren PrintShelf-Version")
	}
	if d.Items == nil {
		d.Items = []DrawerItem{}
	}
	return d, hex.EncodeToString(sum[:]), nil
}

// Drawer loads the saved layout of a GridFlock baseplate. A baseplate
// without a saved layout returns an empty one with an empty hash.
func (s *Store) Drawer(folder string) (DrawerState, error) {
	if err := s.Available(); err != nil {
		return DrawerState{}, err
	}
	dir, grid, err := s.drawerGrid(folder)
	if err != nil {
		return DrawerState{}, err
	}
	d, hash, err := readDrawer(dir)
	return DrawerState{Drawer: d, Hash: hash, Grid: grid}, err
}

func (d Drawer) validate(g gridflock.Grid) error {
	if d.Version != drawerVersion {
		return errors.New("Unbekannte Version der Schubladenanordnung")
	}
	if math.IsNaN(d.Height) || d.Height < 0 || d.Height > 2000 {
		return errors.New("Die Schubladenhöhe muss zwischen 0 und 2000 mm liegen")
	}
	if len(d.Items) > 2000 {
		return errors.New("Eine Schublade kann höchstens 2000 Behälter aufnehmen")
	}
	ids := make(map[string]bool, len(d.Items))
	for _, it := range d.Items {
		if it.ID == "" || len(it.ID) > 64 || ids[it.ID] {
			return errors.New("Jeder Behälter in der Schublade benötigt eine eindeutige Kennung")
		}
		ids[it.ID] = true
		if utf8.RuneCountInString(it.Label) > 200 || !utf8.ValidString(it.Label) {
			return errors.New("Eine Beschriftung darf höchstens 200 Zeichen lang sein")
		}
		if it.Model != "" {
			area, _, _ := strings.Cut(it.Model, "/")
			if !fs.ValidPath(it.Model) || strings.ContainsAny(it.Model, "\\:") || !strings.EqualFold(area, "Gridfinity") || !isModel(it.Model) {
				return fmt.Errorf("Ungültiger Behälterpfad: %s", it.Model)
			}
			for _, part := range strings.Split(it.Model, "/") {
				if strings.HasPrefix(part, ".") {
					return fmt.Errorf("Ungültiger Behälterpfad: %s", it.Model)
				}
			}
		}
		for _, v := range []float64{it.X, it.Y, it.W, it.D} {
			if !quarterCells(v) {
				return errors.New("Position und Größe der Behälter müssen Vielfache eines Viertel-Rasterfelds sein")
			}
		}
		if it.Rotation%90 != 0 || it.Rotation < 0 || it.Rotation >= 360 {
			return errors.New("Behälter lassen sich nur in Schritten von 90° drehen")
		}
		if it.W < .25 || it.D < .25 || it.U < 1 || it.U > 64 {
			return errors.New("Behälter benötigen mindestens ein Viertel-Rasterfeld und 1 bis 64 U")
		}
		// Half- and quarter-grid bins can use GridFlock's half-cell strip.
		width, depth := float64(g.Columns), float64(g.Rows)
		if g.HalfColumn {
			width += .5
		}
		if g.HalfRow {
			depth += .5
		}
		if it.X < 0 || it.Y < 0 || it.X+it.W > width || it.Y+it.D > depth {
			name := it.Label
			if name == "" {
				name = path.Base(it.Model)
			}
			if name == "." || name == "" {
				name = "Ein Platzhalter"
			}
			return fmt.Errorf("%s ragt über die Grundplatte hinaus", name)
		}
	}
	return nil
}

// quarterCells accepts finite multiples of a quarter grid cell.
func quarterCells(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && math.Abs(v) <= 1000 && v*4 == math.Trunc(v*4)
}

// SaveDrawer replaces the layout if nobody changed it since it was loaded.
func (s *Store) SaveDrawer(q DrawerRequest) (DrawerState, error) {
	if q.Drawer.Items == nil {
		q.Drawer.Items = []DrawerItem{}
	}
	s.disk.Lock()
	defer s.disk.Unlock()
	lock, err := s.writeLock()
	if err != nil {
		return DrawerState{}, err
	}
	defer lock.Close()
	dir, grid, err := s.drawerGrid(q.Folder)
	if err != nil {
		return DrawerState{}, err
	}
	if err := q.Drawer.validate(grid); err != nil {
		return DrawerState{}, err
	}
	_, current, err := readDrawer(dir)
	if err != nil {
		return DrawerState{}, err
	}
	if current != q.ExpectedHash {
		return DrawerState{}, errors.New("Die Anordnung wurde inzwischen an anderer Stelle geändert. Bitte die Schublade neu öffnen.")
	}
	data, err := json.MarshalIndent(q.Drawer, "", "  ")
	if err != nil {
		return DrawerState{}, err
	}
	data = append(data, '\n')
	if err := atomicWrite(filepath.Join(dir, DrawerFile), data); err != nil {
		return DrawerState{}, err
	}
	sum := sha256.Sum256(data)
	return DrawerState{Drawer: q.Drawer, Hash: hex.EncodeToString(sum[:]), Grid: grid}, nil
}
