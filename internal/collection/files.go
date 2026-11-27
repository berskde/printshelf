package collection

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"

	"printshelf/internal/mesh"
	"printshelf/internal/rebuilt"
)

type Pair struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Pattern string `json:"pattern,omitempty"`
}
type Request struct {
	Path         string
	Folder       string
	Name         string
	Title        string
	Templates    NamingTemplates `json:"-"`
	Source       string
	Unit         string
	Replace      bool
	ExpectedHash string
	Manual       Manual
	Paired       *Pair

	generatedSource string
}
type Suggestion struct {
	Title   string `json:"title"`
	Pattern string `json:"pattern"`
	Name    string `json:"name"`
	Paired  *Pair  `json:"paired,omitempty"`
}
type Result struct {
	CurrentHash string `json:"currentHash,omitempty"`
	Status      string `json:"status"`
	Path        string `json:"path"`
}

func validName(n string) bool {
	if n == "" || strings.HasPrefix(n, ".") || strings.Trim(n, " .") != n || strings.ContainsAny(n, `<>:"/\|?*`) || strings.IndexFunc(n, func(r rune) bool { return r < 32 }) >= 0 {
		return false
	}
	base := strings.ToUpper(strings.Split(n, ".")[0])
	return !reserved.MatchString(base)
}

var reserved = regexp.MustCompile(`^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])$`)

func (s *Store) Suggest(q Request) (Suggestion, error) {
	templates := q.Templates
	if templates == (NamingTemplates{}) {
		templates = DefaultNamingTemplates()
	}
	if err := templates.Validate(); err != nil {
		return Suggestion{}, err
	}
	source := q.Source
	gridfinity := IsGridfinity(q.Folder)
	title, values := splitFileName(filepath.Base(source), gridfinity)
	var manual Manual
	var records map[string]Record
	if !filepath.IsAbs(source) || gridfinity {
		var err error
		records, err = s.records()
		if err != nil {
			return Suggestion{}, err
		}
	}
	if !filepath.IsAbs(source) {
		var err error
		source, err = s.modelFile(q.Source)
		if err != nil {
			return Suggestion{}, err
		}
		record := records[q.Source]
		manual = record.Manual
		if record.Title != "" {
			title = record.Title
		}
	}
	out := Suggestion{Title: title, Pattern: templates.Model + ".3mf"}
	out.Name = fileName(out.Pattern, out.Title)
	if !gridfinity {
		return out, nil
	}
	parts, e := mesh.Read(source)
	if e != nil {
		return out, e
	}
	if strings.EqualFold(filepath.Ext(source), ".stl") && q.Unit != "" {
		factor, ok := map[string]float32{"mm": 1, "cm": 10, "in": 25.4}[q.Unit]
		if !ok {
			return out, errors.New("Unbekannte STL-Einheit")
		}
		for _, part := range parts {
			for i := range part.Vertices {
				for j := range part.Vertices[i] {
					part.Vertices[i][j] *= factor
				}
			}
		}
	}
	rs := rebuilt.Check(parts)
	values = values.withMeasurements(rs, manual)
	out.Pattern = values.pattern(templates.Gridfinity, false)
	out.Name = fileName(out.Pattern, out.Title)
	if len(rs) != 1 || lipTag(rs[0].Lip) == "" {
		return out, nil
	}
	key := rebuilt.BodyKey(parts[0], rs[0])
	dir, e := s.Resolve(q.Folder)
	if e != nil {
		return out, e
	}
	entries, e := os.ReadDir(dir)
	if os.IsNotExist(e) && strings.EqualFold(q.Folder, "Gridfinity") {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	indexed := map[string]Model{}
	for _, m := range s.Snapshot().Models {
		if m.Folder == q.Folder {
			indexed[m.Name] = m
		}
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || strings.HasPrefix(entry.Name(), ".") || !strings.EqualFold(filepath.Ext(entry.Name()), ".3mf") {
			continue
		}
		file := filepath.Join(dir, entry.Name())
		if source == file || sameFile(source, file) {
			continue
		}
		m := indexed[entry.Name()]
		info, e := entry.Info()
		if e != nil {
			return out, e
		}
		if m.Hash == "" || m.Stamp != stamp(info) {
			placed, e := mesh.Read(file)
			if e != nil || len(placed) != 1 {
				continue
			}
			m.Name = entry.Name()
			m.Path = path.Join(q.Folder, m.Name)
			m.Reports = rebuilt.Check(placed)
			m.BodyKey = rebuilt.BodyKey(placed[0], m.Reports[0])
		}
		if len(m.Reports) != 1 {
			continue
		}
		otherLip := lipTag(m.Reports[0].Lip)
		if otherLip == "" || otherLip == lipTag(rs[0].Lip) {
			continue
		}
		otherTitle, otherValues := splitFileName(m.Name, true)
		record := records[m.Path]
		if record.Title != "" {
			otherTitle = record.Title
		}
		otherValues = otherValues.withMeasurements(m.Reports, record.Manual)
		sameName := slugTitle(otherTitle) == slugTitle(title) && otherValues.grid == values.grid && otherValues.height == values.height
		if !sameName && (key == "" || key != m.BodyKey) {
			continue
		}
		// The geometric pair must keep two distinct names even with manual overrides.
		values.lip = lipTag(rs[0].Lip)
		otherValues.lip = otherLip
		out.Title = otherTitle
		out.Pattern = values.pattern(templates.Gridfinity, true)
		out.Name = fileName(out.Pattern, out.Title)
		pattern := otherValues.pattern(templates.Gridfinity, true)
		out.Paired = &Pair{Path: m.Path, Name: fileName(pattern, otherTitle), Pattern: pattern}
		break
	}
	return out, nil
}
func (s *Store) Change(action string, q Request) (any, error) {
	q.Title = strings.TrimSpace(q.Title)
	s.disk.Lock()
	defer s.disk.Unlock()
	defer s.Wake()
	lock, e := s.writeLock()
	if e != nil {
		return nil, e
	}
	defer lock.Close()
	records, e := s.records()
	if e != nil {
		return nil, e
	}
	dir, e := s.Resolve(q.Folder)
	if e != nil {
		return nil, e
	}
	if e := s.checkProjectFiles(q.Path, q.Folder); e != nil {
		return nil, e
	}
	switch action {
	case "deleteModel":
		return s.deleteModel(q, records)
	case "deleteFolder":
		return s.deleteFolder(q.Path)
	case "category":
		if !validName(q.Name) {
			return nil, errors.New("Ungültiger Ordnername")
		}
		if e = ensureModuleFolder(dir, q.Folder); e != nil {
			return nil, e
		}
		return struct{}{}, os.Mkdir(filepath.Join(dir, q.Name), 0755)
	case "metadata":
		p, e := s.modelFile(q.Path)
		if e != nil {
			return nil, e
		}
		h, e := digest(p)
		if e != nil {
			return nil, e
		}
		r := records[q.Path]
		if r.Hash != h {
			r.Source = ""
		}
		r.Hash = h
		if IsGridfinity(folder(q.Path)) {
			r.Manual = q.Manual
		} else {
			r.Manual.Notes = q.Manual.Notes
		}
		if q.Title != "" {
			r.Title = q.Title
		}
		records[q.Path] = r
		return struct{}{}, s.saveRecords(records)
	case "move", "rename":
		p, e := s.modelFile(q.Path)
		if e != nil {
			return nil, e
		}
		name := q.Name
		if action == "move" {
			name = path.Base(q.Path)
			q.Title = ""
			if records[q.Path].Title == "" && IsGridfinity(folder(q.Path)) && !IsGridfinity(q.Folder) {
				q.Title = titleFromFile(name, folder(q.Path))
			}
			if e = ensureModuleFolder(dir, q.Folder); e != nil {
				return nil, e
			}
		} else {
			dir = filepath.Dir(p)
			q.Folder = folder(q.Path)
		}
		if !validName(name) || !strings.EqualFold(path.Ext(q.Path), path.Ext(name)) {
			return nil, errors.New("Ungültiger Dateiname oder Dateityp")
		}
		target := path.Join(q.Folder, name)
		if target == q.Path && q.Paired == nil && (q.Title == "" || q.Title == records[q.Path].Title) {
			return Result{Status: "ok", Path: target}, nil
		}
		if e = rememberTitle(records, q.Path, p, q.Title); e != nil {
			return nil, e
		}
		undo, e := s.renamePair(q, records)
		if e != nil {
			return nil, e
		}
		if target != q.Path {
			if e = renameModel(p, filepath.Join(dir, name)); e != nil {
				return nil, errors.Join(e, undo())
			}
			moveRecord(records, q.Path, target)
		}
		if e = s.saveRecords(records); e != nil {
			if target != q.Path {
				e = errors.Join(e, renameModel(filepath.Join(dir, name), p))
			}
			return nil, errors.Join(e, undo())
		}
		return Result{Status: "ok", Path: target}, nil
	case "convert", "import":
		return s.install(action, q, records)
	}
	return nil, errors.New("Unbekannte Aktion")
}
func (s *Store) checkProjectFiles(paths ...string) error {
	for _, rel := range paths {
		parts := strings.Split(rel, "/")
		if len(parts) < 2 || !strings.EqualFold(parts[0], "Grundplatten") {
			continue
		}
		projectDir, e := s.Resolve(path.Join(parts[0], parts[1]))
		if e != nil {
			return e
		}
		info, e := os.Stat(projectDir)
		if os.IsNotExist(e) || e == nil && !info.IsDir() {
			// Loose plates directly inside Grundplatten have no project manifest.
			continue
		}
		if e != nil {
			return e
		}
		if _, e = os.Lstat(filepath.Join(projectDir, "gridflock.json")); e == nil {
			return errors.New("Die Dateien dieser Grundplatte gehören zusammen. Bitte die Grundplatte unter „Grundplatten“ öffnen.")
		} else if !os.IsNotExist(e) {
			return e
		}
	}
	return nil
}

func ensureModuleFolder(dir, folder string) error {
	if strings.EqualFold(folder, "Gridfinity") || folder == "Grundplatten" {
		return os.MkdirAll(dir, 0755)
	}
	return nil
}

func rememberTitle(records map[string]Record, rel, file, title string) error {
	if title == "" {
		return nil
	}
	r := records[rel]
	if r.Hash == "" {
		h, err := digest(file)
		if err != nil {
			return err
		}
		r.Hash = h
	}
	r.Title = title
	records[rel] = r
	return nil
}

func moveRecord(records map[string]Record, from, to string) {
	delete(records, to)
	if r, ok := records[from]; ok {
		records[to] = r
		delete(records, from)
	}
}
func (s *Store) renamePair(q Request, records map[string]Record) (func() error, error) {
	nop := func() error { return nil }
	if q.Paired == nil {
		return nop, nil
	}
	pair := q.Paired
	if !validName(pair.Name) || !IsGridfinity(q.Folder) || folder(pair.Path) != q.Folder || !strings.EqualFold(path.Ext(pair.Name), ".3mf") || pair.Path == q.Path || strings.EqualFold(q.Name, pair.Name) {
		return nop, errors.New("Ungültige zweite Variante")
	}
	from, e := s.modelFile(pair.Path)
	if e != nil {
		return nop, e
	}
	rel := path.Join(q.Folder, pair.Name)
	to, e := s.Resolve(rel)
	if e != nil {
		return nop, e
	}
	if e = rememberTitle(records, pair.Path, from, q.Title); e != nil {
		return nop, e
	}
	if from == to {
		return nop, nil
	}
	if e = renameNew(from, to); e != nil {
		return nop, e
	}
	moveRecord(records, pair.Path, rel)
	return func() error { return renameNew(to, from) }, nil
}
func copyFile(src, dst string) error {
	in, e := os.Open(src)
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := os.OpenFile(dst, os.O_WRONLY|os.O_TRUNC, 0600)
	if e != nil {
		return e
	}
	_, e = io.Copy(out, in)
	return errors.Join(e, out.Sync(), out.Close())
}
func (s *Store) install(action string, q Request, records map[string]Record) (Result, error) {
	var result Result
	originalRecords := maps.Clone(records)
	src := q.Source
	if action == "convert" {
		var e error
		src, e = s.modelFile(q.Path)
		if e != nil {
			return result, e
		}
		if !strings.EqualFold(path.Ext(q.Path), ".stl") {
			return result, errors.New("Nur STL umwandelbar")
		}
		q.Folder = folder(q.Path)
	}
	if !filepath.IsAbs(src) || !isModel(src) || !validName(q.Name) || !strings.EqualFold(path.Ext(q.Name), ".3mf") {
		return result, errors.New("Quelle oder 3MF-Zielname ungültig")
	}
	dir, e := s.Resolve(q.Folder)
	if e != nil {
		return result, e
	}
	if e = ensureModuleFolder(dir, q.Folder); e != nil {
		return result, e
	}
	rel := path.Join(q.Folder, q.Name)
	dst, e := s.Resolve(rel)
	if e != nil {
		return result, e
	}
	inputHash, e := digest(src)
	if e != nil {
		return result, e
	}
	sourceKey := q.generatedSource
	isSTL := strings.EqualFold(filepath.Ext(src), ".stl")
	if isSTL {
		if q.Unit == "" {
			q.Unit = "mm"
		}
		sourceKey = inputHash + ":" + q.Unit
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		return result, e
	}
	var targetHash string
	for _, entry := range entries {
		if !entry.Type().IsRegular() || strings.HasPrefix(entry.Name(), ".") || !strings.EqualFold(path.Ext(entry.Name()), ".3mf") {
			continue
		}
		f := path.Join(q.Folder, entry.Name())
		r := records[f]
		isTarget := f == rel || strings.EqualFold(f, rel) && sameFile(filepath.Join(dir, entry.Name()), dst)
		if !isTarget && sourceKey != "" && r.Source != sourceKey {
			continue
		}
		h, e := digest(filepath.Join(dir, entry.Name()))
		if e != nil {
			return result, e
		}
		if isTarget {
			rel = f
			dst = filepath.Join(dir, entry.Name())
			targetHash = h
		}
		if (!isSTL && h == inputHash) || (sourceKey != "" && r.Hash == h && r.Source == sourceKey) {
			if action == "convert" {
				if _, e := mesh.Read(filepath.Join(dir, entry.Name())); e != nil {
					return result, e
				}
				if old, ok := records[q.Path]; ok {
					r.Manual = old.Manual
					r.Photos = mergePhotos(r.Photos, old.Photos)
					if r.Title == "" {
						r.Title = old.Title
					}
					delete(records, q.Path)
				}
				if r.Title == "" {
					r.Title = q.Title
				}
				r.Hash = h
				records[f] = r
				if !reflect.DeepEqual(originalRecords, records) {
					if e = s.saveRecords(records); e != nil {
						return result, e
					}
				}
				if e = removeVerified(src, inputHash); e != nil {
					if !reflect.DeepEqual(originalRecords, records) {
						e = errors.Join(e, s.saveRecords(originalRecords))
					}
					return result, e
				}
			}
			return Result{Status: "duplicate", Path: f}, nil
		}
	}
	if targetHash != "" && (!q.Replace || q.ExpectedHash != "" && targetHash != q.ExpectedHash) {
		return Result{Status: "conflict", Path: rel, CurrentHash: targetHash}, nil
	}
	temp, e := os.CreateTemp(dir, ".printshelf-*.3mf")
	if e != nil {
		return result, e
	}
	stage := temp.Name()
	defer os.Remove(stage)
	if e = temp.Close(); e != nil {
		return result, e
	}
	if isSTL {
		e = mesh.ConvertSTL(src, stage, q.Unit)
	} else {
		e = copyFile(src, stage)
	}
	if e != nil {
		return result, e
	}
	if _, e = mesh.Read(stage); e != nil {
		return result, fmt.Errorf("3MF-Prüfung: %w", e)
	}
	hash, e := digest(stage)
	if e != nil {
		return result, e
	}
	if now, e := digest(src); e != nil || now != inputHash || !isSTL && hash != inputHash {
		return result, errors.New("Quelldatei wurde während des Imports geändert")
	}
	undo, e := s.renamePair(q, records)
	if e != nil {
		return result, e
	}
	// Keep a verified backup until both model and annotations are committed.
	backup := ""
	if targetHash != "" {
		backupFile, err := os.CreateTemp(dir, ".printshelf-backup-*")
		if err != nil {
			return result, errors.Join(err, undo())
		}
		backup = backupFile.Name()
		err = backupFile.Close()
		if err == nil {
			err = copyFile(dst, backup)
		}
		if err == nil {
			var h string
			h, err = digest(backup)
			if h != targetHash {
				err = errors.New("Zieldatei hat sich geändert")
			}
		}
		if err != nil {
			_ = os.Remove(backup)
			return result, errors.Join(err, undo())
		}
		e = os.Rename(stage, dst)
	} else {
		e = renameNew(stage, dst)
	}
	if e != nil {
		if backup != "" {
			_ = os.Remove(backup)
		}
		return result, errors.Join(e, undo())
	}
	r := records[rel]
	if action == "convert" {
		if old, ok := records[q.Path]; ok {
			r.Manual = old.Manual
			r.Photos = mergePhotos(r.Photos, old.Photos)
			if old.Title != "" {
				r.Title = old.Title
			}
		}
		delete(records, q.Path)
	}
	r.Hash = hash
	r.Source = sourceKey
	if q.Title != "" {
		r.Title = q.Title
	}
	records[rel] = r
	e = s.saveRecords(records)
	if e == nil && action == "convert" {
		if e = removeVerified(src, inputHash); e != nil {
			e = errors.Join(e, s.saveRecords(originalRecords))
		}
	}
	if e != nil {
		var rollback error
		if backup != "" {
			rollback = os.Rename(backup, dst)
		} else {
			rollback = os.Remove(dst)
		}
		return result, errors.Join(e, rollback, undo())
	}
	if backup != "" {
		_ = os.Remove(backup)
	}
	delete(s.lastAudit, rel)
	return Result{Status: "ok", Path: rel}, nil
}
func removeVerified(file, expected string) error {
	hash, e := digest(file)
	if e != nil {
		return e
	}
	if hash != expected {
		return errors.New("Die STL wurde zwischenzeitlich geändert und bleibt erhalten")
	}
	return os.Remove(file)
}

func sameFile(a, b string) bool {
	i, e := os.Stat(a)
	if e != nil {
		return false
	}
	j, e := os.Stat(b)
	return e == nil && os.SameFile(i, j)
}

// Some shares compare filenames case-insensitively. A spelling-only rename
// can use the original directory entry when there is no distinct target.
func renameModel(from, to string) error {
	if strings.EqualFold(from, to) && sameFile(from, to) {
		entries, e := os.ReadDir(filepath.Dir(from))
		if e != nil {
			return e
		}
		for _, entry := range entries {
			if entry.Name() == filepath.Base(to) {
				return os.ErrExist
			}
		}
		return os.Rename(from, to)
	}
	return renameNew(from, to)
}
