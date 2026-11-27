package collection

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

func (s *Store) deleteModel(q Request, records map[string]Record) (Result, error) {
	if q.ExpectedHash == "" {
		return Result{}, errors.New("Bitte die aktuelle Modelldatei zum Löschen bestätigen")
	}
	file, err := s.modelFile(q.Path)
	if err != nil {
		return Result{}, err
	}
	root, err := os.OpenRoot(s.Root)
	if err != nil {
		return Result{}, err
	}
	defer root.Close()
	rel := filepath.FromSlash(q.Path)
	info, err := root.Lstat(rel)
	if err != nil {
		return Result{}, err
	}
	if !info.Mode().IsRegular() {
		return Result{}, errors.New("Zum Löschen eine reguläre Modelldatei auswählen")
	}

	// Claim the directory entry before checking its contents. A file copied to
	// the original name during confirmation or hashing must never be unlinked.
	temp := filepath.Join(filepath.Dir(rel), ".printshelf-delete-"+rand.Text())
	if err = root.Rename(rel, temp); err != nil {
		return Result{}, err
	}
	restore := func(cause error) error {
		restoreErr := s.Available()
		if restoreErr == nil {
			_, restoreErr = s.Resolve(q.Path)
		}
		if restoreErr == nil {
			restoreErr = renameNew(filepath.Join(s.Root, temp), file)
		}
		if restoreErr != nil {
			return errors.Join(cause, fmt.Errorf("Modelldatei zur Wiederherstellung unter %s: %w", temp, restoreErr))
		}
		return cause
	}
	staged, err := root.Lstat(temp)
	if err != nil {
		return Result{}, restore(err)
	}
	if !os.SameFile(info, staged) {
		return Result{}, restore(errors.New("Die Modelldatei wurde zwischenzeitlich ausgetauscht"))
	}
	f, err := root.Open(temp)
	if err != nil {
		return Result{}, restore(err)
	}
	hash, err := digestReader(f)
	after, statErr := f.Stat()
	if err = errors.Join(err, statErr, f.Close()); err != nil {
		return Result{}, restore(err)
	}
	if hash != q.ExpectedHash || stamp(after) != stamp(staged) {
		return Result{}, restore(errors.New("Die Modelldatei wurde geändert. Bitte erneut öffnen und prüfen."))
	}
	if err = s.Available(); err != nil {
		return Result{}, restore(err)
	}
	record, annotated := records[q.Path]
	if annotated {
		delete(records, q.Path)
		if err = s.saveRecords(records); err != nil {
			return Result{}, restore(err)
		}
	}
	current, err := root.Lstat(temp)
	if err == nil && (!os.SameFile(staged, current) || stamp(current) != stamp(after)) {
		err = errors.New("Die Modelldatei wurde während des Löschens geändert")
	}
	if err == nil {
		err = root.Remove(temp)
	}
	if err != nil {
		if annotated {
			records[q.Path] = record
			rollbackErr := s.Available()
			if rollbackErr == nil {
				rollbackErr = s.saveRecords(records)
			}
			err = errors.Join(err, rollbackErr)
		}
		return Result{}, restore(err)
	}
	s.discardUnusedPhotos(records, record.Photos)
	s.forgetDeletedPath(q.Path)
	return Result{Status: "ok", Path: q.Path}, nil
}

func (s *Store) deleteFolder(rel string) (Result, error) {
	if rel == "" || strings.EqualFold(rel, "Gridfinity") || strings.EqualFold(rel, "Grundplatten") {
		return Result{}, errors.New("Dieser Sammlungsordner kann nicht gelöscht werden")
	}
	dir, err := s.Resolve(rel)
	if err != nil {
		return Result{}, err
	}
	// Windows shares can expose the same module directory under a short name.
	if !strings.Contains(rel, "/") && (sameFile(dir, filepath.Join(s.Root, "Gridfinity")) || sameFile(dir, filepath.Join(s.Root, "Grundplatten"))) {
		return Result{}, errors.New("Dieser Sammlungsordner kann nicht gelöscht werden")
	}
	// Rmdir atomically rejects both files and non-empty directories.
	if err = syscall.Rmdir(dir); err != nil {
		if errors.Is(err, syscall.ENOTEMPTY) || os.IsExist(err) {
			return Result{}, errors.New("Nur leere Ordner können gelöscht werden")
		}
		return Result{}, &os.PathError{Op: "rmdir", Path: rel, Err: err}
	}
	s.forgetDeletedPath(rel)
	return Result{Status: "ok", Path: rel}, nil
}

// Called with the disk lock held. Publish fresh slices so readers of the
// previous snapshot can finish using them while the gallery updates.
func (s *Store) forgetDeletedPath(rel string) {
	within := func(p string) bool { return p == rel || strings.HasPrefix(p, rel+"/") }
	state := s.Snapshot()
	state.Models = slices.DeleteFunc(slices.Clone(state.Models), func(m Model) bool { return within(m.Path) })
	state.Folders = slices.DeleteFunc(slices.Clone(state.Folders), within)
	for p := range s.pending {
		if within(p) {
			delete(s.pending, p)
			delete(s.rejected, p)
			delete(s.lastAudit, p)
		}
	}
	s.mu.Lock()
	s.state = state
	s.mu.Unlock()
	_ = s.saveIndex(state)
}
