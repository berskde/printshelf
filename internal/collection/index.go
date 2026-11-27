package collection

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"printshelf/internal/mesh"
	"printshelf/internal/rebuilt"
)

type Manual struct {
	Grid  string `json:"grid"`
	U     string `json:"u"`
	Lip   string `json:"lip"`
	Notes string `json:"notes"`
}

// Dimensions are the axis-aligned extents of all placed triangles in millimetres.
type Dimensions struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}
type Model struct {
	Photos         []Photo          `json:"photos,omitempty"`
	BodyKey        string           `json:"bodyKey,omitempty"`
	Path           string           `json:"path"`
	Name           string           `json:"name"`
	Title          string           `json:"title"`
	Folder         string           `json:"folder"`
	Ext            string           `json:"ext"`
	Hash           string           `json:"hash"`
	PreviewVersion int              `json:"previewVersion,omitempty"`
	Dimensions     *Dimensions      `json:"dimensions,omitempty"`
	Error          string           `json:"error,omitempty"`
	Reports        []rebuilt.Report `json:"reports"`
	Manual         Manual           `json:"manual"`
	Stamp          Stamp            `json:"stamp"`
}
type Stamp struct{ Size, Modified int64 }
type State struct {
	Root     string   `json:"root"`
	Models   []Model  `json:"models"`
	Folders  []string `json:"folders"`
	Online   bool     `json:"online"`
	Scanning bool     `json:"scanning"`
}
type networkLocation struct {
	Source    string `json:"source"`
	Directory string `json:"directory"`
}
type cachedIndex struct {
	State
	NetworkShare   *networkLocation `json:"networkShare,omitempty"`
	PendingRenames map[string]bool  `json:"pendingRenames,omitempty"`
}

const indexFilename = "index-v2.json"

type Record struct {
	Photos []Photo `json:"photos,omitempty"`
	Title  string  `json:"title,omitempty"`
	Manual Manual  `json:"manual"`
	Hash   string  `json:"hash"`
	Source string  `json:"source,omitempty"`
}
type Store struct {
	Root, Cache, Sentinel string
	networkShare          *networkLocation
	mountAvailable        func() error
	mu                    sync.RWMutex
	state                 State
	disk                  sync.Mutex
	photoDecode           sync.Mutex
	pending               map[string]Stamp
	pendingRenames        map[string]bool
	rejected              map[string]Stamp
	lastAudit             map[string]time.Time
	wake                  chan struct{}
}

func New(root, cache string) (*Store, error) {
	return newStore(root, cache, "")
}

func newStore(root, cache, mountTable string) (*Store, error) {
	key := sha256.Sum256([]byte(root))
	s := &Store{Root: root, Cache: filepath.Join(cache, fmt.Sprintf("%x", key[:12])), pending: map[string]Stamp{}, rejected: map[string]Stamp{}, lastAudit: map[string]time.Time{}, wake: make(chan struct{}, 1)}
	if err := os.MkdirAll(s.Cache, 0700); err != nil {
		return nil, err
	}
	if err := s.loadIndex(); err != nil {
		return nil, err
	}
	if err := s.initMount(mountTable); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) loadIndex() error {
	var index cachedIndex
	data, err := os.ReadFile(filepath.Join(s.Cache, indexFilename))
	if err == nil {
		if err := json.Unmarshal(data, &index); err != nil {
			return fmt.Errorf("Ungültiger lokaler Sammlungsindex: %w", err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	s.state, s.networkShare = index.State, index.NetworkShare
	s.pendingRenames = index.PendingRenames
	s.state.Root = s.Root
	s.state.Online = false
	s.state.Scanning = true
	if s.state.Models == nil {
		s.state.Models = []Model{}
	}
	for i := range s.state.Models {
		model := &s.state.Models[i]
		if model.Title == "" {
			model.Title = titleFromFile(model.Name, model.Folder)
		}
	}
	if s.state.Folders == nil {
		s.state.Folders = []string{}
	}
	return nil
}

func (s *Store) saveIndex(state State) error {
	data, err := json.Marshal(cachedIndex{State: state, NetworkShare: s.networkShare, PendingRenames: s.pendingRenames})
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(s.Cache, indexFilename), data)
}

func (s *Store) Snapshot() State { s.mu.RLock(); defer s.mu.RUnlock(); return s.state }
func (s *Store) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *Store) Run(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		s.Scan()
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-ticker.C:
		}
	}
}
func (s *Store) modelFile(rel string) (string, error) {
	if !isModel(rel) {
		return "", errors.New("3MF- oder STL-Datei erforderlich")
	}
	return s.Resolve(rel)
}

// Resolve rejects symlinks and requires a portable, collection-relative path.
func (s *Store) Resolve(rel string) (string, error) {
	if rel == "" {
		return s.Root, nil
	}
	if !fs.ValidPath(rel) || !filepath.IsLocal(filepath.FromSlash(rel)) || strings.ContainsAny(rel, "\\:") {
		return "", errors.New("Ungültiger Sammlungspfad")
	}
	current := s.Root
	for _, p := range strings.Split(rel, "/") {
		if strings.HasPrefix(p, ".") {
			return "", errors.New("Verborgener Sammlungspfad")
		}
		current = filepath.Join(current, p)
		info, err := os.Lstat(current)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("Symbolischer Link im Sammlungspfad")
		}
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	return current, nil
}
func isModel(name string) bool {
	e := strings.ToLower(filepath.Ext(name))
	return e == ".3mf" || e == ".stl"
}
func digest(file string) (string, error) {
	f, e := os.Open(file)
	if e != nil {
		return "", e
	}
	defer f.Close()
	return digestReader(f)
}
func digestReader(r io.Reader) (string, error) {
	h := sha256.New()
	_, e := io.Copy(h, r)
	return hex.EncodeToString(h.Sum(nil)), e
}
func stamp(i fs.FileInfo) Stamp { return Stamp{i.Size(), i.ModTime().UnixNano()} }
func folder(p string) string {
	d := path.Dir(p)
	if d == "." {
		return ""
	}
	return d
}
func atomicWrite(file string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(file), ".printshelf-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	if e == nil {
		e = f.Sync()
	}
	e = errors.Join(e, f.Close())
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), file)
}

// Available checks the original mounted share even when the uncovered local
// mountpoint still exists after an unmount.
func (s *Store) Available() error {
	if s.mountAvailable != nil {
		if err := s.mountAvailable(); err != nil {
			return err
		}
	}
	target := s.Root
	if s.Sentinel != "" {
		target = s.Sentinel
	}
	_, err := os.Stat(target)
	return err
}

// Each app instance locks the same byte on the share before changing shared state.
func (s *Store) writeLock() (*os.File, error) {
	if err := s.Available(); err != nil {
		return nil, err
	}
	root, e := os.OpenRoot(s.Root)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	f, e := root.OpenFile(".printshelf.lock", os.O_RDWR|os.O_CREATE, 0666)
	if e != nil {
		return nil, e
	}
	if e = lockFile(f); e != nil {
		f.Close()
		return nil, fmt.Errorf("Sammlung momentan nicht zum Schreiben verfügbar: %w", e)
	}
	return f, nil
}
func (s *Store) records() (map[string]Record, error) {
	out := map[string]Record{}
	d, e := os.ReadFile(filepath.Join(s.Root, ".printshelf.json"))
	if os.IsNotExist(e) {
		return out, nil
	}
	if e != nil {
		return nil, e
	}
	e = json.Unmarshal(d, &out)
	if out == nil {
		e = errors.New("Ungültige Sammlungsmetadaten")
	}
	return out, e
}
func (s *Store) saveRecords(r map[string]Record) error {
	d, e := json.MarshalIndent(r, "", "  ")
	if e != nil {
		return e
	}
	return atomicWrite(filepath.Join(s.Root, ".printshelf.json"), d)
}
func (s *Store) Scan() {
	s.disk.Lock()
	defer s.disk.Unlock()
	old := s.Snapshot()
	previousRenames := s.pendingRenames
	s.mu.Lock()
	s.state.Scanning = true
	s.mu.Unlock()
	online := false
	defer func() { s.mu.Lock(); s.state.Online = online; s.state.Scanning = false; s.mu.Unlock() }()
	if err := s.Available(); err != nil {
		return
	}
	records, e := s.records()
	if e != nil {
		return
	}
	originalRecords := maps.Clone(records)
	seen := map[string]Stamp{}
	dirs := []string{}
	e = filepath.WalkDir(s.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == s.Root {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(s.Root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			dirs = append(dirs, rel)
			return nil
		}
		if !d.Type().IsRegular() || !isModel(rel) {
			return nil
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		seen[rel] = stamp(i)
		return nil
	})
	if e != nil {
		return
	}
	prior := map[string]Model{}
	for _, m := range old.Models {
		prior[m.Path] = m
	}
	models := []Model{}
	changedRecords := false
	for rel, st := range seen {
		m, exists := prior[rel]
		file := filepath.Join(s.Root, filepath.FromSlash(rel))
		dirty := !exists || m.Stamp != st || m.Dimensions == nil
		h := ""
		if !dirty && (!old.Online || time.Since(s.lastAudit[rel]) > 5*time.Minute) {
			// Copy tools can preserve both size and modification time.
			h, e = digest(file)
			if e != nil {
				return
			}
			dirty = h != m.Hash
			if !dirty {
				s.lastAudit[rel] = time.Now()
				if _, err := os.Stat(s.PreviewPath(h)); err == nil {
					m.PreviewVersion = PreviewFormatVersion
				} else if errors.Is(err, fs.ErrNotExist) {
					m.PreviewVersion = 0
				}
			}
		}
		if dirty || m.PreviewVersion != PreviewFormatVersion {
			prev, stable := s.pending[rel]
			rejected, invalid := s.rejected[rel]
			if !stable || prev != st || (invalid && rejected == st && time.Since(s.lastAudit[rel]) < time.Minute) {
				if exists {
					models = append(models, m)
				}
				continue
			}
			if h == "" {
				h, e = digest(file)
				if e != nil {
					return
				}
			}
			instances, err := mesh.Read(file)
			after, statErr := os.Stat(file)
			if statErr != nil {
				return
			}
			if stamp(after) != st || err != nil {
				if err != nil {
					s.rejected[rel] = st
					s.lastAudit[rel] = time.Now()
				}
				if exists {
					models = append(models, m)
				}
				continue
			}
			delete(s.rejected, rel)
			s.lastAudit[rel] = time.Now()
			if dirty || h != m.Hash {
				m = Model{Path: rel, Name: path.Base(rel), Folder: folder(rel), Ext: strings.ToLower(path.Ext(rel)[1:]), Hash: h, Stamp: st}
				lo, hi := mesh.Bounds(instances)
				m.Dimensions = &Dimensions{
					X: float64(hi[0]) - float64(lo[0]),
					Y: float64(hi[1]) - float64(lo[1]),
					Z: float64(hi[2]) - float64(lo[2]),
				}
				if IsGridfinity(m.Folder) {
					m.Reports = rebuilt.Check(instances)
					if len(instances) == 1 {
						m.BodyKey = rebuilt.BodyKey(instances[0], m.Reports[0])
					}
				}
			}
			target := s.PreviewPath(h)
			_, err = os.Stat(target)
			if errors.Is(err, fs.ErrNotExist) {
				err = preview(instances, target)
			}
			if err == nil {
				m.PreviewVersion = PreviewFormatVersion
			} else {
				s.rejected[rel] = st
			}
		}
		models = append(models, m)
	}
	// A hash alone cannot distinguish two identical variants. Only migrate
	// annotations when a single missing record matches a single new path.
	newPaths := make(map[string]int)
	renamed := make(map[string]bool)
	for _, m := range models {
		if _, annotated := records[m.Path]; !annotated && (prior[m.Path].Hash != m.Hash || s.pendingRenames[m.Path]) {
			newPaths[m.Hash]++
		}
	}
	for i := range models {
		m := &models[i]
		rel := m.Path
		rec, ok := records[rel]
		if !ok && (prior[rel].Hash != m.Hash || s.pendingRenames[rel]) && newPaths[m.Hash] == 1 {
			var from string
			for k, r := range records {
				if _, present := seen[k]; !present && r.Hash == m.Hash {
					if from != "" {
						from = ""
						break
					}
					from = k
				}
			}
			if from != "" {
				rec = records[from]
				records[rel] = rec
				renamed[rel] = true
				delete(records, from)
				changedRecords = true
			}
		} else if ok && rec.Hash != m.Hash && m.Stamp == seen[rel] {
			// A first scan after replacement can still display the previous mesh
			// until the new file is stable. Keep the new import record in that case.
			rec.Hash = m.Hash
			rec.Source = ""
			records[rel] = rec
			changedRecords = true
		}
		m.Manual = rec.Manual
		m.Title = rec.Title
		m.Photos = rec.Photos
		if m.Title == "" {
			m.Title = titleFromFile(m.Name, m.Folder)
		}
	}
	if err := s.Available(); err != nil {
		return
	}
	for rel := range s.pending {
		if _, ok := seen[rel]; !ok {
			delete(s.lastAudit, rel)
			delete(s.rejected, rel)
		}
	}
	s.pending = seen
	online = true
	if changedRecords {
		// Read-only collections can still display recovered annotations. Retry
		// their uncommitted moves even after the destination has been displayed.
		s.pendingRenames = renamed
		if lock, err := s.writeLock(); err == nil {
			defer lock.Close()
			current, err := s.records()
			if err == nil && !reflect.DeepEqual(current, originalRecords) {
				return // Another instance edited metadata while the scan was running.
			}
			if err == nil && s.saveRecords(records) == nil {
				s.pendingRenames = nil
			}
		}
	} else {
		s.pendingRenames = nil
	}
	sort.Slice(models, func(i, j int) bool { return models[i].Path < models[j].Path })
	sort.Strings(dirs)
	next := State{Root: s.Root, Models: models, Folders: dirs, Online: true}
	s.mu.Lock()
	s.state = next
	s.mu.Unlock()
	old.Online = true
	old.Scanning = false
	if !reflect.DeepEqual(old, next) || !maps.Equal(previousRenames, s.pendingRenames) {
		_ = s.saveIndex(next)
	}
}
