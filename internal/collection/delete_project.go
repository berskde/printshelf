package collection

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"

	"printshelf/internal/gridflock"
)

const projectManifest = "gridflock.json"

// ErrProjectRemoved marks cleanup errors after the project was removed from the collection.
var ErrProjectRemoved = errors.New("Die Grundplatte wurde aus der Sammlung entfernt.")

func (s *Store) projectDeletionPath(project gridflock.Project) (string, error) {
	area, name, ok := strings.Cut(project.Folder, "/")
	if !ok || area != "Grundplatten" || !validName(name) || project.Params.Name == "" || project.Generator == "" || len(project.Segments) == 0 {
		return "", errors.New("Ungültige Grundplatte")
	}
	dir, err := s.Resolve(project.Folder)
	if err != nil {
		return "", err
	}
	return filepath.Rel(s.Root, dir)
}

// The confirmation covers the exact manifest and every segment, including
// slicer settings. Only the explicit delete workflow reads all their bytes.
func (s *Store) PrepareDeleteProject(project gridflock.Project) (map[string]string, error) {
	if err := s.Available(); err != nil {
		return nil, err
	}
	dir, err := s.projectDeletionPath(project)
	if err != nil {
		return nil, err
	}
	base, err := os.OpenRoot(s.Root)
	if err != nil {
		return nil, err
	}
	defer base.Close()
	root, err := openProjectDirectory(base, dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return projectHashes(root, project)
}

func openProjectDirectory(base *os.Root, dir string) (*os.Root, error) {
	info, err := base.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("Unter dem Pfad der Grundplatte wurde kein Ordner gefunden")
	}
	return base.OpenRoot(dir)
}

func projectHashes(root *os.Root, expected gridflock.Project) (map[string]string, error) {
	files := map[string]string{projectManifest: ""}
	for _, seg := range expected.Segments {
		if !validName(seg.File) || !strings.EqualFold(filepath.Ext(seg.File), ".3mf") {
			return nil, fmt.Errorf("Ungültiger Segmentname: %s", seg.File)
		}
		if _, duplicate := files[seg.File]; duplicate {
			return nil, fmt.Errorf("Doppelter Segmentname: %s", seg.File)
		}
		files[seg.File] = ""
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.Name() == DrawerFile && entry.Type().IsRegular() {
			files[DrawerFile] = "" // the optional bin layout belongs to the project
		}
	}
	for _, entry := range entries {
		if _, owned := files[entry.Name()]; !owned || !entry.Type().IsRegular() {
			return nil, fmt.Errorf("Der Ordner der Grundplatte enthält einen zusätzlichen oder verknüpften Eintrag: %s", path.Join(expected.Folder, entry.Name()))
		}
	}
	if len(entries) != len(files) {
		return nil, fmt.Errorf("In %s fehlen Dateien der Grundplatte. Bitte die Grundplatte erneut öffnen.", expected.Folder)
	}

	data, err := root.ReadFile(projectManifest)
	if err != nil {
		return nil, err
	}
	var current gridflock.Project
	if err := json.Unmarshal(data, &current); err != nil {
		return nil, err
	}
	// List uses the actual folder if the user renamed it in their file manager.
	current.Folder = expected.Folder
	if !reflect.DeepEqual(expected, current) {
		return nil, errors.New("Die Einstellungen oder die Segmentliste wurden geändert. Bitte die Grundplatte erneut öffnen.")
	}
	manifestHash := sha256.Sum256(data)
	files[projectManifest] = hex.EncodeToString(manifestHash[:])
	for _, seg := range current.Segments {
		f, err := root.Open(seg.File)
		if err != nil {
			return nil, err
		}
		hash, err := digestReader(f)
		if err = errors.Join(err, f.Close()); err != nil {
			return nil, err
		}
		files[seg.File] = hash
	}
	if _, planned := files[DrawerFile]; planned {
		data, err := root.ReadFile(DrawerFile)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(data)
		files[DrawerFile] = hex.EncodeToString(sum[:])
	}
	return files, nil
}

func (s *Store) DeleteProject(project gridflock.Project, hashes map[string]string) error {
	s.disk.Lock()
	defer s.disk.Unlock()
	defer s.Wake()
	lock, err := s.writeLock()
	if err != nil {
		return err
	}
	defer lock.Close()

	dir, err := s.projectDeletionPath(project)
	if err != nil {
		return err
	}
	if n := len(project.Segments) + 1; len(hashes) != n && len(hashes) != n+1 {
		return errors.New("Bitte das Löschen der Grundplatte mit allen Segmenten bestätigen")
	}
	records, err := s.records()
	if err != nil {
		return err
	}

	// Detach the entire project in one rename. A new file at its old path
	// cannot enter the deletion, and a failed check can restore the directory.
	base, err := os.OpenRoot(s.Root)
	if err != nil {
		return err
	}
	defer base.Close()
	staged := filepath.Join(filepath.Dir(dir), ".printshelf-delete-"+rand.Text())
	if err := base.Rename(dir, staged); err != nil {
		return err
	}
	rollback := func(cause error) error {
		if err := s.Available(); err != nil {
			return errors.Join(cause, fmt.Errorf("Die Dateien der Grundplatte liegen zur Wiederherstellung unter %s: %w", staged, err))
		}
		original, err := s.Resolve(project.Folder)
		if err == nil {
			err = renameNew(filepath.Join(s.Root, staged), original)
		}
		if err != nil {
			return errors.Join(cause, fmt.Errorf("Die Dateien der Grundplatte liegen zur Wiederherstellung unter %s: %w", staged, err))
		}
		return cause
	}
	root, err := openProjectDirectory(base, staged)
	if err != nil {
		return rollback(err)
	}
	defer root.Close()
	restore := func(cause error) error {
		root.Close() // Windows requires directory handles to close before renaming.
		return rollback(cause)
	}
	current, err := projectHashes(root, project)
	if err != nil {
		return restore(err)
	}
	if len(current) != len(hashes) {
		return restore(fmt.Errorf("Die Schubladenanordnung in %s wurde geändert. Bitte die Grundplatte erneut öffnen.", project.Folder))
	}
	for file, got := range current {
		if hashes[file] != got {
			return restore(fmt.Errorf("Die Datei %s wurde geändert. Bitte die Grundplatte erneut öffnen.", path.Join(project.Folder, file)))
		}
	}
	if err := s.Available(); err != nil {
		return restore(err)
	}
	count := len(records)
	for _, seg := range project.Segments {
		delete(records, path.Join(project.Folder, seg.File))
	}
	if len(records) != count {
		if err := s.saveRecords(records); err != nil {
			return restore(err)
		}
	}
	s.forgetDeletedPath(project.Folder)

	// The deletion is committed. Purge only confirmed files, even if an open
	// directory handle allowed a file manager to add another entry meanwhile.
	cleanupError := func(err error) error {
		return errors.Join(ErrProjectRemoved, fmt.Errorf("Verbliebene Dateien unter %s: %w", staged, err))
	}
	for _, seg := range project.Segments {
		if err := root.Remove(seg.File); err != nil {
			return cleanupError(err)
		}
	}
	if _, planned := current[DrawerFile]; planned {
		if err := root.Remove(DrawerFile); err != nil {
			return cleanupError(err)
		}
	}
	if err := root.Remove(projectManifest); err != nil {
		return cleanupError(err)
	}
	root.Close()
	if err := base.Remove(staged); err != nil {
		return cleanupError(err)
	}
	return nil
}
